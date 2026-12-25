package api

import (
	"archive/zip"
	"bytes"
	"crypto/subtle"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"paperless-go/internal/ai"
	"paperless-go/internal/compress"
	"paperless-go/internal/config"
	"paperless-go/internal/consumer"
	"paperless-go/internal/crypto"
	"paperless-go/internal/database"
	"paperless-go/internal/mail"
	"paperless-go/internal/models"
	"paperless-go/internal/queue"
	"paperless-go/internal/search"
	"paperless-go/internal/vault"
	"paperless-go/internal/workflow"
)

type DocumentsHandler struct {
	db       *database.DB
	cfg      *config.Config
	consumer *consumer.Consumer
	queue    *queue.Queue
	wsHub    *WebSocketHub
	vm       *vault.VaultManager
}

func (h *DocumentsHandler) SetVaultManager(vm *vault.VaultManager) {
	h.vm = vm
}

func (h *DocumentsHandler) isVaultLockedFor(user *models.User) bool {
	if h.vm == nil {
		return false
	}
	if user == nil {
		return !h.vm.IsUnlocked()
	}
	return !h.vm.IsUnlockedForUser(user.ID)
}

func NewDocumentsHandler(db *database.DB, cfg *config.Config, c *consumer.Consumer, q *queue.Queue, ws *WebSocketHub) *DocumentsHandler {
	return &DocumentsHandler{db: db, cfg: cfg, consumer: c, queue: q, wsHub: ws}
}

func sanitizeFTSQuery(q string) string {
	return search.SanitizeFTS5Query(q)
}

func (h *DocumentsHandler) List(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	page, _ := strconv.Atoi(q.Get("page"))
	if page < 1 {
		page = 1
	}
	pageSize, _ := strconv.Atoi(q.Get("page_size"))
	if pageSize < 1 {
		pageSize = 25
	}
	offset := (page - 1) * pageSize
	truncateContent := q.Get("truncate_content") == "true"

	var conditions []string
	var args []interface{}

	// Exclude soft-deleted documents from regular list
	conditions = append(conditions, "d.deleted_at IS NULL")

	// Multi-user Object-level permissions (Feature 4)
	user := GetUserFromContext(r.Context())
	if user != nil && !user.IsSuperuser {
		conditions = append(conditions, "(d.owner_id IS NULL OR d.owner_id = ?)")
		args = append(args, user.ID)
	}

	// Owner filters
	if ownerStr := q.Get("owner__id"); ownerStr != "" {
		if oid, err := strconv.Atoi(ownerStr); err == nil {
			conditions = append(conditions, "d.owner_id = ?")
			args = append(args, oid)
		}
	}
	if ownerNull := q.Get("owner__isnull"); ownerNull != "" {
		if ownerNull == "true" || ownerNull == "1" {
			conditions = append(conditions, "d.owner_id IS NULL")
		} else {
			conditions = append(conditions, "d.owner_id IS NOT NULL")
		}
	}

	// Full text search with query sanitization
	var safeFTS string
	searchQuery := q.Get("query")
	if searchQuery != "" {
		safeFTS = sanitizeFTSQuery(searchQuery)
		if safeFTS != "" {
			conditions = append(conditions, "d.id IN (SELECT rowid FROM documents_fts WHERE documents_fts MATCH ?)")
			args = append(args, safeFTS)
			if h.isVaultLockedFor(user) {
				conditions = append(conditions, "d.is_vault = 0")
			}
		}
	}

	// More-like-this similarity filter
	if moreLikeStr := q.Get("more_like_id"); moreLikeStr != "" {
		if moreID, err := strconv.Atoi(moreLikeStr); err == nil && moreID > 0 {
			conditions = append(conditions, "d.id != ?")
			args = append(args, moreID)
			conditions = append(conditions, `(
				(d.correspondent_id IS NOT NULL AND d.correspondent_id = (SELECT correspondent_id FROM documents WHERE id = ?))
				OR (d.document_type_id IS NOT NULL AND d.document_type_id = (SELECT document_type_id FROM documents WHERE id = ?))
				OR EXISTS (SELECT 1 FROM document_tags dt1 JOIN document_tags dt2 ON dt1.tag_id = dt2.tag_id WHERE dt1.document_id = d.id AND dt2.document_id = ?)
			)`)
			args = append(args, moreID, moreID, moreID)
		}
	}

	// Checksum filter for deduplication inspection
	if cs := q.Get("checksum"); cs != "" {
		conditions = append(conditions, "d.checksum = ?")
		args = append(args, cs)
	}

	// Correspondent filters
	if corrStr := q.Get("correspondent__id"); corrStr != "" {
		if corrID, err := strconv.Atoi(corrStr); err == nil {
			conditions = append(conditions, "d.correspondent_id = ?")
			args = append(args, corrID)
		}
	}
	if corrNull := q.Get("correspondent__isnull"); corrNull != "" {
		if corrNull == "true" || corrNull == "1" {
			conditions = append(conditions, "d.correspondent_id IS NULL")
		} else {
			conditions = append(conditions, "d.correspondent_id IS NOT NULL")
		}
	}
	if corrIn := q.Get("correspondent__id__in"); corrIn != "" {
		ids := strings.Split(corrIn, ",")
		var placeholders []string
		for _, idStr := range ids {
			if id, err := strconv.Atoi(strings.TrimSpace(idStr)); err == nil {
				placeholders = append(placeholders, "?")
				args = append(args, id)
			}
		}
		if len(placeholders) > 0 {
			conditions = append(conditions, fmt.Sprintf("d.correspondent_id IN (%s)", strings.Join(placeholders, ",")))
		}
	}
	if corrNone := q.Get("correspondent__id__none"); corrNone != "" {
		ids := strings.Split(corrNone, ",")
		var placeholders []string
		for _, idStr := range ids {
			if id, err := strconv.Atoi(strings.TrimSpace(idStr)); err == nil {
				placeholders = append(placeholders, "?")
				args = append(args, id)
			}
		}
		if len(placeholders) > 0 {
			conditions = append(conditions, fmt.Sprintf("(d.correspondent_id NOT IN (%s) OR d.correspondent_id IS NULL)", strings.Join(placeholders, ",")))
		}
	}

	// Document type filters
	if typeStr := q.Get("document_type__id"); typeStr != "" {
		if typeID, err := strconv.Atoi(typeStr); err == nil {
			conditions = append(conditions, "d.document_type_id = ?")
			args = append(args, typeID)
		}
	}
	if typeNull := q.Get("document_type__isnull"); typeNull != "" {
		if typeNull == "true" || typeNull == "1" {
			conditions = append(conditions, "d.document_type_id IS NULL")
		} else {
			conditions = append(conditions, "d.document_type_id IS NOT NULL")
		}
	}
	if typeIn := q.Get("document_type__id__in"); typeIn != "" {
		ids := strings.Split(typeIn, ",")
		var placeholders []string
		for _, idStr := range ids {
			if id, err := strconv.Atoi(strings.TrimSpace(idStr)); err == nil {
				placeholders = append(placeholders, "?")
				args = append(args, id)
			}
		}
		if len(placeholders) > 0 {
			conditions = append(conditions, fmt.Sprintf("d.document_type_id IN (%s)", strings.Join(placeholders, ",")))
		}
	}
	if typeNone := q.Get("document_type__id__none"); typeNone != "" {
		ids := strings.Split(typeNone, ",")
		var placeholders []string
		for _, idStr := range ids {
			if id, err := strconv.Atoi(strings.TrimSpace(idStr)); err == nil {
				placeholders = append(placeholders, "?")
				args = append(args, id)
			}
		}
		if len(placeholders) > 0 {
			conditions = append(conditions, fmt.Sprintf("(d.document_type_id NOT IN (%s) OR d.document_type_id IS NULL)", strings.Join(placeholders, ",")))
		}
	}

	// Storage path filters
	if pathStr := q.Get("storage_path__id"); pathStr != "" {
		if pathID, err := strconv.Atoi(pathStr); err == nil {
			conditions = append(conditions, "d.storage_path_id = ?")
			args = append(args, pathID)
		}
	}
	if pathNull := q.Get("storage_path__isnull"); pathNull != "" {
		if pathNull == "true" || pathNull == "1" {
			conditions = append(conditions, "d.storage_path_id IS NULL")
		} else {
			conditions = append(conditions, "d.storage_path_id IS NOT NULL")
		}
	}
	if pathIn := q.Get("storage_path__id__in"); pathIn != "" {
		ids := strings.Split(pathIn, ",")
		var placeholders []string
		for _, idStr := range ids {
			if id, err := strconv.Atoi(strings.TrimSpace(idStr)); err == nil {
				placeholders = append(placeholders, "?")
				args = append(args, id)
			}
		}
		if len(placeholders) > 0 {
			conditions = append(conditions, fmt.Sprintf("d.storage_path_id IN (%s)", strings.Join(placeholders, ",")))
		}
	}
	if pathNone := q.Get("storage_path__id__none"); pathNone != "" {
		ids := strings.Split(pathNone, ",")
		var placeholders []string
		for _, idStr := range ids {
			if id, err := strconv.Atoi(strings.TrimSpace(idStr)); err == nil {
				placeholders = append(placeholders, "?")
				args = append(args, id)
			}
		}
		if len(placeholders) > 0 {
			conditions = append(conditions, fmt.Sprintf("(d.storage_path_id NOT IN (%s) OR d.storage_path_id IS NULL)", strings.Join(placeholders, ",")))
		}
	}

	// Inbox tag filter (is_in_inbox)
	if inInbox := q.Get("is_in_inbox"); inInbox != "" {
		if inInbox == "true" || inInbox == "1" {
			conditions = append(conditions, "EXISTS (SELECT 1 FROM document_tags dt JOIN tags t ON dt.tag_id = t.id WHERE dt.document_id = d.id AND t.is_inbox_tag = 1)")
		} else if inInbox == "false" || inInbox == "0" {
			conditions = append(conditions, "NOT EXISTS (SELECT 1 FROM document_tags dt JOIN tags t ON dt.tag_id = t.id WHERE dt.document_id = d.id AND t.is_inbox_tag = 1)")
		}
	}

	// Tag filters (tags__id__all)
	if tagsAll := q.Get("tags__id__all"); tagsAll != "" {
		tagIDs := strings.Split(tagsAll, ",")
		for _, tidStr := range tagIDs {
			if tid, err := strconv.Atoi(strings.TrimSpace(tidStr)); err == nil {
				conditions = append(conditions, "EXISTS (SELECT 1 FROM document_tags dt WHERE dt.document_id = d.id AND dt.tag_id = ?)")
				args = append(args, tid)
			}
		}
	}

	// Tag filters (tags__id__in)
	if tagsIn := q.Get("tags__id__in"); tagsIn != "" {
		tagIDs := strings.Split(tagsIn, ",")
		var placeholders []string
		for _, tidStr := range tagIDs {
			if tid, err := strconv.Atoi(strings.TrimSpace(tidStr)); err == nil {
				placeholders = append(placeholders, "?")
				args = append(args, tid)
			}
		}
		if len(placeholders) > 0 {
			conditions = append(conditions, fmt.Sprintf("EXISTS (SELECT 1 FROM document_tags dt WHERE dt.document_id = d.id AND dt.tag_id IN (%s))", strings.Join(placeholders, ",")))
		}
	}

	// Tag filters (tags__id__none)
	if tagsNone := q.Get("tags__id__none"); tagsNone != "" {
		tagIDs := strings.Split(tagsNone, ",")
		for _, tidStr := range tagIDs {
			if tid, err := strconv.Atoi(strings.TrimSpace(tidStr)); err == nil {
				conditions = append(conditions, "NOT EXISTS (SELECT 1 FROM document_tags dt WHERE dt.document_id = d.id AND dt.tag_id = ?)")
				args = append(args, tid)
			}
		}
	}

	// Tag presence (is_tagged)
	if isTagged := q.Get("is_tagged"); isTagged != "" {
		if isTagged == "true" || isTagged == "1" {
			conditions = append(conditions, "EXISTS (SELECT 1 FROM document_tags dt WHERE dt.document_id = d.id)")
		} else {
			conditions = append(conditions, "NOT EXISTS (SELECT 1 FROM document_tags dt WHERE dt.document_id = d.id)")
		}
	}

	// Date range filters (created)
	if createdGte := q.Get("created__date__gte"); createdGte != "" {
		conditions = append(conditions, "date(d.created) >= date(?)")
		args = append(args, createdGte)
	}
	if createdLte := q.Get("created__date__lte"); createdLte != "" {
		conditions = append(conditions, "date(d.created) <= date(?)")
		args = append(args, createdLte)
	}
	if createdLt := q.Get("created__date__lt"); createdLt != "" {
		conditions = append(conditions, "date(d.created) < date(?)")
		args = append(args, createdLt)
	}
	if createdGt := q.Get("created__date__gt"); createdGt != "" {
		conditions = append(conditions, "date(d.created) > date(?)")
		args = append(args, createdGt)
	}

	// Date range filters (added)
	if addedGte := q.Get("added__date__gte"); addedGte != "" {
		conditions = append(conditions, "date(d.added) >= date(?)")
		args = append(args, addedGte)
	}
	if addedLte := q.Get("added__date__lte"); addedLte != "" {
		conditions = append(conditions, "date(d.added) <= date(?)")
		args = append(args, addedLte)
	}
	if addedLt := q.Get("added__date__lt"); addedLt != "" {
		conditions = append(conditions, "date(d.added) < date(?)")
		args = append(args, addedLt)
	}
	if addedGt := q.Get("added__date__gt"); addedGt != "" {
		conditions = append(conditions, "date(d.added) > date(?)")
		args = append(args, addedGt)
	}

	// Title icontains filter
	if titleContains := q.Get("title__icontains"); titleContains != "" {
		conditions = append(conditions, "d.title LIKE ?")
		args = append(args, "%"+titleContains+"%")
	}

	// Content icontains filter
	if contentContains := q.Get("content__icontains"); contentContains != "" {
		conditions = append(conditions, "d.content LIKE ?")
		args = append(args, "%"+contentContains+"%")
		if h.isVaultLockedFor(user) {
			conditions = append(conditions, "d.is_vault = 0")
		}
	}

	// ASN filters
	if asnStr := q.Get("archive_serial_number"); asnStr != "" {
		if asnVal, err := strconv.Atoi(asnStr); err == nil {
			conditions = append(conditions, "d.archive_serial_number = ?")
			args = append(args, asnVal)
		}
	}
	if asnNull := q.Get("archive_serial_number__isnull"); asnNull != "" {
		if asnNull == "true" || asnNull == "1" {
			conditions = append(conditions, "d.archive_serial_number IS NULL")
		} else {
			conditions = append(conditions, "d.archive_serial_number IS NOT NULL")
		}
	}

	// Ordering
	ordering := q.Get("ordering")
	orderClause := "ORDER BY d.created DESC"
	var orderArgs []interface{}
	switch ordering {
	case "created":
		orderClause = "ORDER BY d.created ASC"
	case "-created":
		orderClause = "ORDER BY d.created DESC"
	case "added":
		orderClause = "ORDER BY d.added ASC"
	case "-added":
		orderClause = "ORDER BY d.added DESC"
	case "title":
		orderClause = "ORDER BY d.title COLLATE NOCASE ASC"
	case "-title":
		orderClause = "ORDER BY d.title COLLATE NOCASE DESC"
	case "archive_serial_number":
		orderClause = "ORDER BY d.archive_serial_number ASC"
	case "-archive_serial_number":
		orderClause = "ORDER BY d.archive_serial_number DESC"
	case "score", "-score":
		if safeFTS != "" {
			orderClause = "ORDER BY (SELECT bm25(documents_fts, 5.0, 1.0) FROM documents_fts WHERE documents_fts.rowid = d.id AND documents_fts MATCH ?) ASC, d.created DESC"
			orderArgs = append(orderArgs, safeFTS)
		}
	default:
		if safeFTS != "" && ordering == "" {
			orderClause = "ORDER BY (SELECT bm25(documents_fts, 5.0, 1.0) FROM documents_fts WHERE documents_fts.rowid = d.id AND documents_fts MATCH ?) ASC, d.created DESC"
			orderArgs = append(orderArgs, safeFTS)
		}
	}

	whereClause := ""
	if len(conditions) > 0 {
		whereClause = "WHERE " + strings.Join(conditions, " AND ")
	}

	// Count total via COUNT(*) and cap `all` IDs list to protect memory on very large archives
	var totalCount int
	countQuery := fmt.Sprintf("SELECT COUNT(*) FROM documents d %s", whereClause)
	if err := h.db.QueryRow(countQuery, args...).Scan(&totalCount); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	const maxAllIDs = 10000
	allIDsArgs := append(args, orderArgs...)
	allIDsArgs = append(allIDsArgs, maxAllIDs)
	allIDsQuery := fmt.Sprintf("SELECT d.id FROM documents d %s %s LIMIT ?", whereClause, orderClause)
	rowsAll, err := h.db.Query(allIDsQuery, allIDsArgs...)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	defer rowsAll.Close()

	var allIDs []int
	for rowsAll.Next() {
		var id int
		if err := rowsAll.Scan(&id); err == nil {
			allIDs = append(allIDs, id)
		}
	}
	if err := rowsAll.Err(); err != nil {
		http.Error(w, fmt.Sprintf("cursor error counting documents: %v", err), http.StatusInternalServerError)
		return
	}
	if allIDs == nil {
		allIDs = []int{}
	}

	// Fetch paginated results
	pageArgs := append(args, orderArgs...)
	pageArgs = append(pageArgs, pageSize, offset)
	pageQuery := fmt.Sprintf(`
		SELECT d.id, d.title, d.content, d.correspondent_id, d.document_type_id, d.storage_path_id,
		       d.created, d.modified, d.added, d.archive_serial_number, d.original_filename, d.archive_filename,
		       d.mime_type, d.owner_id, d.page_count, d.is_vault
		FROM documents d %s %s LIMIT ? OFFSET ?
	`, whereClause, orderClause)
	rows, err := h.db.Query(pageQuery, pageArgs...)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	defer rows.Close()

	var results []models.Document
	for rows.Next() {
		var doc models.Document
		var corr, docType, storPath, owner, asn, isVault sql.NullInt64
		var archFile sql.NullString

		if err := rows.Scan(
			&doc.ID, &doc.Title, &doc.Content, &corr, &docType, &storPath,
			&doc.Created, &doc.Modified, &doc.Added, &asn, &doc.OriginalFileName, &archFile,
			&doc.MimeType, &owner, &doc.PageCount, &isVault,
		); err == nil {
			if isVault.Valid && isVault.Int64 == 1 {
				doc.IsVault = true
				if h.isVaultLockedFor(user) {
					doc.Content = "[VAULT PROTECTED - UNLOCK TO VIEW]"
				}
			}
			if corr.Valid {
				c := int(corr.Int64)
				doc.Correspondent = &c
			}
			if docType.Valid {
				dt := int(docType.Int64)
				doc.DocumentType = &dt
			}
			if storPath.Valid {
				sp := int(storPath.Int64)
				doc.StoragePath = &sp
			}
			if owner.Valid {
				o := int(owner.Int64)
				doc.Owner = &o
			}
			if asn.Valid {
				a := int(asn.Int64)
				doc.ArchiveSerialNumber = &a
			}
			if archFile.Valid {
				doc.ArchivedFileName = &archFile.String
			}

			// Transparently decompress content if Zstandard compressed (Feature #2)
			doc.Content = compress.DecompressText(doc.Content)

			// If truncate_content is requested by Angular UI, don't dump entire OCR text
			if truncateContent {
				runes := []rune(doc.Content)
				if len(runes) > 100 {
					doc.Content = string(runes[:100]) + "..."
				}
			}

			doc.CreatedDate = doc.Created.Format("2006-01-02")
			doc.UserCanChange = true
			if user != nil && !user.IsSuperuser {
				doc.UserCanChange = (doc.Owner == nil || *doc.Owner == user.ID)
			}
			doc.IsSharedByRequester = (user != nil && doc.Owner != nil && *doc.Owner == user.ID)
			doc.Notes = []models.DocumentNote{}
			doc.CustomFields = []models.DocumentCustomFieldValue{}
			doc.Tags = []int{}

			results = append(results, doc)
		}
	}
	if err := rows.Err(); err != nil {
		http.Error(w, fmt.Sprintf("cursor error fetching documents: %v", err), http.StatusInternalServerError)
		return
	}
	rows.Close()

	h.batchLoadDocTagsAndFields(results)

	if searchQuery != "" {
		docPtrs := make([]*models.Document, len(results))
		for i := range results {
			docPtrs[i] = &results[i]
		}
		BuildSearchHits(h.db, docPtrs, searchQuery)
	} else if moreLikeID := q.Get("more_like_id"); moreLikeID != "" {
		for i := range results {
			results[i].SearchHit = &models.SearchHit{
				Score:          1.0,
				Highlights:     []string{},
				NoteHighlights: []string{},
			}
		}
	}

	if results == nil {
		results = []models.Document{}
	}

	var nextURL, prevURL *string
	if offset+pageSize < totalCount {
		u := fmt.Sprintf("?page=%d&page_size=%d", page+1, pageSize)
		nextURL = &u
	}
	if page > 1 {
		u := fmt.Sprintf("?page=%d&page_size=%d", page-1, pageSize)
		prevURL = &u
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(models.PaginatedResponse{
		Count:    totalCount,
		Next:     nextURL,
		Previous: prevURL,
		All:      allIDs,
		Results:  results,
	})
}

func (h *DocumentsHandler) checkDocumentAccess(r *http.Request, docID int) (bool, bool) {
	var ownerID sql.NullInt64
	err := h.db.QueryRow("SELECT owner_id FROM documents WHERE id = ?", docID).Scan(&ownerID)
	if err != nil {
		return false, false
	}
	user := GetUserFromContext(r.Context())
	if user == nil || user.IsSuperuser {
		return true, true
	}
	if !ownerID.Valid || int(ownerID.Int64) == user.ID {
		return true, true
	}
	return true, false
}

func (h *DocumentsHandler) filterAllowedDocuments(docIDs []int, user *models.User) []int {
	if user == nil || user.IsSuperuser {
		return docIDs
	}
	var allowed []int
	for _, id := range docIDs {
		var ownerID sql.NullInt64
		err := h.db.QueryRow("SELECT owner_id FROM documents WHERE id = ?", id).Scan(&ownerID)
		if err == nil && (!ownerID.Valid || int(ownerID.Int64) == user.ID) {
			allowed = append(allowed, id)
		}
	}
	return allowed
}

func (h *DocumentsHandler) Get(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.Atoi(chi.URLParam(r, "id"))
	exists, allowed := h.checkDocumentAccess(r, id)
	if !exists {
		http.NotFound(w, r)
		return
	}
	if !allowed {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`{"detail": "You do not have permission to perform this action."}`))
		return
	}

	user := GetUserFromContext(r.Context())
	var isVault int
	_ = h.db.QueryRow("SELECT is_vault FROM documents WHERE id = ?", id).Scan(&isVault)
	if isVault == 1 && h.isVaultLockedFor(user) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusLocked)
		_, _ = w.Write([]byte(`{"detail": "This document is stored in the secure vault. Please unlock the vault to access it."}`))
		return
	}

	doc, err := h.fetchDocumentWithUser(id, user)
	if err != nil {
		http.NotFound(w, r)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(doc)
}

func (h *DocumentsHandler) Update(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.Atoi(chi.URLParam(r, "id"))
	exists, allowed := h.checkDocumentAccess(r, id)
	if !exists {
		http.NotFound(w, r)
		return
	}
	if !allowed {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`{"detail": "You do not have permission to perform this action."}`))
		return
	}

	user := GetUserFromContext(r.Context())
	var isVault int
	_ = h.db.QueryRow("SELECT is_vault FROM documents WHERE id = ?", id).Scan(&isVault)
	if isVault == 1 && h.isVaultLockedFor(user) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusLocked)
		_, _ = w.Write([]byte(`{"detail": "This document is stored in the secure vault. Please unlock the vault to access it."}`))
		return
	}

	var input struct {
		Title               *string                            `json:"title"`
		Correspondent       *int                               `json:"correspondent"`
		DocumentType        *int                               `json:"document_type"`
		StoragePath         *int                               `json:"storage_path"`
		ArchiveSerialNumber *int                               `json:"archive_serial_number"`
		CreatedDate         *string                            `json:"created_date"`
		Tags                *[]int                             `json:"tags"`
		CustomFields        *[]models.DocumentCustomFieldValue `json:"custom_fields"`
		Owner               *int                               `json:"owner"`
		RemoveInboxTags     *bool                              `json:"remove_inbox_tags"`
	}

	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	txErr := h.db.WithTx(r.Context(), func(tx *sql.Tx) error {
		if input.Owner != nil && (user == nil || user.IsSuperuser || *input.Owner == user.ID) {
			if *input.Owner == 0 {
				if _, err := tx.ExecContext(r.Context(), "UPDATE documents SET owner_id = NULL, modified = CURRENT_TIMESTAMP WHERE id = ?", id); err != nil {
					return fmt.Errorf("failed to reset owner: %w", err)
				}
			} else {
				if _, err := tx.ExecContext(r.Context(), "UPDATE documents SET owner_id = ?, modified = CURRENT_TIMESTAMP WHERE id = ?", *input.Owner, id); err != nil {
					return fmt.Errorf("failed to update owner: %w", err)
				}
			}
		}

		if input.Title != nil {
			if _, err := tx.ExecContext(r.Context(), "UPDATE documents SET title = ?, modified = CURRENT_TIMESTAMP WHERE id = ?", *input.Title, id); err != nil {
				return fmt.Errorf("failed to update title: %w", err)
			}
			if _, err := tx.ExecContext(r.Context(), "UPDATE documents_fts SET title = ? WHERE rowid = ?", *input.Title, id); err != nil {
				return fmt.Errorf("failed to update fts title: %w", err)
			}
		}
		if input.Correspondent != nil {
			if *input.Correspondent <= 0 {
				if _, err := tx.ExecContext(r.Context(), "UPDATE documents SET correspondent_id = NULL, modified = CURRENT_TIMESTAMP WHERE id = ?", id); err != nil {
					return fmt.Errorf("failed to reset correspondent: %w", err)
				}
			} else {
				if _, err := tx.ExecContext(r.Context(), "UPDATE documents SET correspondent_id = ?, modified = CURRENT_TIMESTAMP WHERE id = ?", *input.Correspondent, id); err != nil {
					return fmt.Errorf("failed to update correspondent: %w", err)
				}
			}
		}
		if input.DocumentType != nil {
			if *input.DocumentType <= 0 {
				if _, err := tx.ExecContext(r.Context(), "UPDATE documents SET document_type_id = NULL, modified = CURRENT_TIMESTAMP WHERE id = ?", id); err != nil {
					return fmt.Errorf("failed to reset document_type: %w", err)
				}
			} else {
				if _, err := tx.ExecContext(r.Context(), "UPDATE documents SET document_type_id = ?, modified = CURRENT_TIMESTAMP WHERE id = ?", *input.DocumentType, id); err != nil {
					return fmt.Errorf("failed to update document_type: %w", err)
				}
			}
		}
		if input.StoragePath != nil {
			if *input.StoragePath <= 0 {
				if _, err := tx.ExecContext(r.Context(), "UPDATE documents SET storage_path_id = NULL, modified = CURRENT_TIMESTAMP WHERE id = ?", id); err != nil {
					return fmt.Errorf("failed to reset storage_path: %w", err)
				}
			} else {
				if _, err := tx.ExecContext(r.Context(), "UPDATE documents SET storage_path_id = ?, modified = CURRENT_TIMESTAMP WHERE id = ?", *input.StoragePath, id); err != nil {
					return fmt.Errorf("failed to update storage_path: %w", err)
				}
			}
		}
		if input.ArchiveSerialNumber != nil {
			if *input.ArchiveSerialNumber <= 0 {
				if _, err := tx.ExecContext(r.Context(), "UPDATE documents SET archive_serial_number = NULL, modified = CURRENT_TIMESTAMP WHERE id = ?", id); err != nil {
					return fmt.Errorf("failed to reset archive_serial_number: %w", err)
				}
			} else {
				if _, err := tx.ExecContext(r.Context(), "UPDATE documents SET archive_serial_number = ?, modified = CURRENT_TIMESTAMP WHERE id = ?", *input.ArchiveSerialNumber, id); err != nil {
					return fmt.Errorf("failed to update archive_serial_number: %w", err)
				}
			}
		}
		if input.CreatedDate != nil {
			if t, err := time.Parse("2006-01-02", *input.CreatedDate); err == nil {
				if _, err := tx.ExecContext(r.Context(), "UPDATE documents SET created = ?, modified = CURRENT_TIMESTAMP WHERE id = ?", t, id); err != nil {
					return fmt.Errorf("failed to update created date: %w", err)
				}
			}
		}

		if input.Tags != nil {
			if _, err := tx.ExecContext(r.Context(), "DELETE FROM document_tags WHERE document_id = ?", id); err != nil {
				return fmt.Errorf("failed to clear document_tags: %w", err)
			}
			for _, tagID := range *input.Tags {
				if _, err := tx.ExecContext(r.Context(), "INSERT OR IGNORE INTO document_tags (document_id, tag_id) VALUES (?, ?)", id, tagID); err != nil {
					return fmt.Errorf("failed to insert document_tag %d: %w", tagID, err)
				}
			}
		}

		if input.RemoveInboxTags != nil && *input.RemoveInboxTags {
			if _, err := tx.ExecContext(r.Context(), "DELETE FROM document_tags WHERE document_id = ? AND tag_id IN (SELECT id FROM tags WHERE is_inbox_tag = 1)", id); err != nil {
				return fmt.Errorf("failed to remove inbox tags: %w", err)
			}
		}

		if input.CustomFields != nil {
			if _, err := tx.ExecContext(r.Context(), "DELETE FROM document_custom_fields WHERE document_id = ?", id); err != nil {
				return fmt.Errorf("failed to clear document_custom_fields: %w", err)
			}
			for _, cf := range *input.CustomFields {
				valJSON, err := json.Marshal(cf.Value)
				if err != nil {
					return fmt.Errorf("failed to marshal custom field value: %w", err)
				}
				if _, err := tx.ExecContext(r.Context(), "INSERT INTO document_custom_fields (document_id, field_id, value_text) VALUES (?, ?, ?)", id, cf.Field, string(valJSON)); err != nil {
					return fmt.Errorf("failed to insert custom field %d: %w", cf.Field, err)
				}
			}
		}

		return nil
	})

	if txErr != nil {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusInternalServerError)
		_ = json.NewEncoder(w).Encode(map[string]string{"detail": txErr.Error()})
		return
	}

	doc, err := h.fetchDocumentWithUser(id, user)
	if err != nil {
		http.NotFound(w, r)
		return
	}

	// Trigger Native Workflows on Document Update (Feature #10)
	if h.consumer != nil && h.consumer.GetWorkflowEngine() != nil {
		_ = h.consumer.GetWorkflowEngine().ExecuteWorkflows(doc, workflow.TriggerDocumentUpdated, workflow.SourceWebUI)
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(doc)
}

func (h *DocumentsHandler) Delete(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.Atoi(chi.URLParam(r, "id"))
	exists, allowed := h.checkDocumentAccess(r, id)
	if !exists {
		http.NotFound(w, r)
		return
	}
	if !allowed {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`{"detail": "You do not have permission to perform this action."}`))
		return
	}

	var isVault int
	_ = h.db.QueryRow("SELECT is_vault FROM documents WHERE id = ?", id).Scan(&isVault)
	if isVault == 1 && h.isVaultLockedFor(GetUserFromContext(r.Context())) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusLocked)
		_, _ = w.Write([]byte(`{"detail": "This document is stored in the secure vault. Please unlock the vault to access it."}`))
		return
	}

	// Soft delete matches paperless trash mechanism
	_, _ = h.db.Exec("UPDATE documents SET deleted_at = CURRENT_TIMESTAMP WHERE id = ?", id)

	if h.wsHub != nil {
		h.wsHub.BroadcastDocumentsDeleted()
	}

	w.WriteHeader(http.StatusNoContent)
}

func (h *DocumentsHandler) DeleteDocuments(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Documents []int `json:"documents"`
	}
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	user := GetUserFromContext(r.Context())
	allowedDocs := h.filterAllowedDocuments(input.Documents, user)
	for _, id := range allowedDocs {
		_, _ = h.db.Exec("UPDATE documents SET deleted_at = CURRENT_TIMESTAMP WHERE id = ?", id)
	}

	if h.wsHub != nil {
		h.wsHub.BroadcastDocumentsDeleted()
	}

	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write([]byte(`"OK"`))
}

func (h *DocumentsHandler) ReprocessDocuments(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Documents []int `json:"documents"`
		RemoteOCR bool  `json:"remote_ocr"`
	}
	_ = json.NewDecoder(r.Body).Decode(&input)

	user := GetUserFromContext(r.Context())
	allowedDocs := h.filterAllowedDocuments(input.Documents, user)

	for _, id := range allowedDocs {
		docID := id
		var origName, mimeType string
		var isVault int
		err := h.db.QueryRow("SELECT original_filename, mime_type, is_vault FROM documents WHERE id = ?", docID).Scan(&origName, &mimeType, &isVault)
		if err == nil && isVault == 0 {
			filePath, _, err := h.getOriginalFilePath(docID)
			if err == nil {
				h.queue.Enqueue(fmt.Sprintf("Reprocess document %d", docID), origName, filePath, func(tid string) (int, error) {
					text, _ := consumer.ExtractText(filePath, mimeType)
					if text != "" {
						compressed := compress.CompressText(text)
						_, _ = h.db.Exec("UPDATE documents SET content = ?, modified = CURRENT_TIMESTAMP WHERE id = ?", compressed, docID)
						_, _ = h.db.Exec("INSERT OR REPLACE INTO documents_fts (rowid, title, content) VALUES (?, (SELECT title FROM documents WHERE id = ?), ?)", docID, docID, text)
					}
					thumbPath := filepath.Join(h.cfg.MediaDir, "documents", "thumbnails", fmt.Sprintf("%07d.png", docID))
					_ = consumer.GenerateThumbnail(filePath, thumbPath, mimeType)

					if h.consumer != nil && h.consumer.GetWorkflowEngine() != nil {
						_, _ = h.consumer.GetWorkflowEngine().ExecuteWorkflowsOnDocumentID(docID, workflow.TriggerDocumentUpdated, workflow.SourceWebUI)
					}

					return docID, nil
				})
			}
		}
	}

	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write([]byte(`"OK"`))
}

func (h *DocumentsHandler) NextASN(w http.ResponseWriter, r *http.Request) {
	var nextASN int
	_ = h.db.QueryRow("SELECT COALESCE(MAX(archive_serial_number), 0) + 1 FROM documents WHERE archive_serial_number IS NOT NULL").Scan(&nextASN)
	if nextASN < 1 {
		nextASN = 1
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(nextASN)
}

func (h *DocumentsHandler) logHistory(docID int, action string, changes map[string]interface{}, actorID *int) {
	changesJSON, _ := json.Marshal(changes)
	_, _ = h.db.Exec(`
		INSERT INTO document_history (document_id, action, changes_json, actor_id, timestamp)
		VALUES (?, ?, ?, ?, CURRENT_TIMESTAMP)
	`, docID, action, string(changesJSON), actorID)
}

func (h *DocumentsHandler) History(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.Atoi(chi.URLParam(r, "id"))
	exists, allowed := h.checkDocumentAccess(r, id)
	if !exists {
		http.NotFound(w, r)
		return
	}
	if !allowed {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`{"detail": "You do not have permission to perform this action."}`))
		return
	}

	var isVault int
	_ = h.db.QueryRow("SELECT is_vault FROM documents WHERE id = ?", id).Scan(&isVault)
	if isVault == 1 && h.isVaultLockedFor(GetUserFromContext(r.Context())) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusLocked)
		_, _ = w.Write([]byte(`{"detail": "This document is stored in the secure vault. Please unlock the vault to access it."}`))
		return
	}

	rows, err := h.db.Query(`
		SELECT dh.id, dh.action, dh.timestamp, dh.changes_json, u.id, u.username
		FROM document_history dh
		LEFT JOIN users u ON dh.actor_id = u.id
		WHERE dh.document_id = ?
		ORDER BY dh.id DESC
	`, id)
	if err != nil {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode([]interface{}{})
		return
	}
	defer rows.Close()

	var entries []models.DocumentHistoryEntry
	for rows.Next() {
		var entry models.DocumentHistoryEntry
		var changesStr string
		var uID sql.NullInt64
		var uName sql.NullString
		if err := rows.Scan(&entry.ID, &entry.Action, &entry.Timestamp, &changesStr, &uID, &uName); err == nil {
			if uID.Valid {
				entry.Actor = map[string]interface{}{
					"id":       int(uID.Int64),
					"username": uName.String,
				}
			}
			var changes map[string]interface{}
			_ = json.Unmarshal([]byte(changesStr), &changes)
			if changes == nil {
				changes = map[string]interface{}{}
			}
			entry.Changes = changes
			entries = append(entries, entry)
		}
	}
	if entries == nil {
		entries = []models.DocumentHistoryEntry{}
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(entries)
}

func (h *DocumentsHandler) AISuggestions(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.Atoi(chi.URLParam(r, "id"))
	exists, allowed := h.checkDocumentAccess(r, id)
	if !exists {
		http.NotFound(w, r)
		return
	}
	if !allowed {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`{"detail": "You do not have permission to perform this action."}`))
		return
	}

	var isVault int
	_ = h.db.QueryRow("SELECT is_vault FROM documents WHERE id = ?", id).Scan(&isVault)
	if isVault == 1 && h.isVaultLockedFor(GetUserFromContext(r.Context())) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusLocked)
		_, _ = w.Write([]byte(`{"detail": "This document is stored in the secure vault. Please unlock the vault to access it."}`))
		return
	}

	doc, err := h.fetchDocument(id)
	if err != nil {
		http.NotFound(w, r)
		return
	}

	res := map[string]interface{}{
		"tags":          []int{},
		"correspondent": nil,
		"document_type": nil,
		"storage_path":  nil,
	}

	if h.consumer != nil && h.consumer.GetClassifier() != nil {
		pred := h.consumer.GetClassifier().Classify(doc.Content + " " + doc.Title)
		res["tags"] = pred.SuggestedTags
		res["correspondent"] = pred.SuggestedCorrespondent
		res["document_type"] = pred.SuggestedDocType
		res["storage_path"] = pred.SuggestedStoragePath
		res["tag_scores"] = pred.TagScores
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(res)
}

func (h *DocumentsHandler) Chat(w http.ResponseWriter, r *http.Request) {
	var input struct {
		DocumentID *int             `json:"document_id"`
		Q          string           `json:"q"`
		Message    string           `json:"message"`
		Documents  []int            `json:"documents"`
		History    []ai.ChatMessage `json:"history"`
	}
	_ = json.NewDecoder(r.Body).Decode(&input)

	if input.Message == "" && input.Q != "" {
		input.Message = input.Q
	}
	if input.DocumentID != nil && *input.DocumentID > 0 {
		input.Documents = append(input.Documents, *input.DocumentID)
	}

	isStreaming := input.Q != "" || strings.Contains(r.Header.Get("Accept"), "text/plain")

	if h.consumer == nil || h.consumer.GetRAGService() == nil {
		if isStreaming {
			w.Header().Set("Content-Type", "text/plain; charset=utf-8")
			_, _ = io.WriteString(w, "AI assistant is not configured on this instance. Configure PAPERLESS_AI_ENABLED=true and PAPERLESS_AI_PROVIDER.")
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]interface{}{
			"message": "AI assistant is not configured on this instance. Configure PAPERLESS_AI_ENABLED=true and PAPERLESS_AI_PROVIDER.",
			"sources": []interface{}{},
		})
		return
	}

	if strings.TrimSpace(input.Message) == "" {
		http.Error(w, "Valid 'message' or 'q' is required", http.StatusBadRequest)
		return
	}

	user := GetUserFromContext(r.Context())

	var docContexts []ai.DocumentContext
	// 1. If explicit documents provided:
	if len(input.Documents) > 0 {
		allowed := h.filterAllowedDocuments(input.Documents, user)
		for _, docID := range allowed {
			doc, err := h.fetchDocumentWithUser(docID, user)
			if err == nil && doc != nil {
				docContexts = append(docContexts, ai.DocumentContext{
					ID:      doc.ID,
					Title:   doc.Title,
					Created: doc.CreatedDate,
					Content: doc.Content,
				})
			}
		}
	} else {
		// 2. RAG retrieval: Find top matching documents via FTS5 / Search (respecting ownership & vault lock)
		cleanQuery := sanitizeFTSQuery(input.Message)
		ragConds := []string{"d.deleted_at IS NULL"}
		var ragArgs []interface{}
		if user != nil && !user.IsSuperuser {
			ragConds = append(ragConds, "(d.owner_id IS NULL OR d.owner_id = ?)")
			ragArgs = append(ragArgs, user.ID)
		}
		if h.isVaultLockedFor(user) {
			ragConds = append(ragConds, "d.is_vault = 0")
		}
		if cleanQuery != "" {
			ragConds = append(ragConds, "(d.id IN (SELECT rowid FROM documents_fts WHERE documents_fts MATCH ?) OR d.title LIKE ?)")
			ragArgs = append(ragArgs, cleanQuery, "%"+input.Message+"%")
		}
		ragQuery := fmt.Sprintf(`
			SELECT d.id, d.title, d.content, d.created
			FROM documents d
			WHERE %s
			ORDER BY d.created DESC LIMIT 5
		`, strings.Join(ragConds, " AND "))
		rows, err := h.db.Query(ragQuery, ragArgs...)
		if err == nil {
			defer rows.Close()
			for rows.Next() {
				var id int
				var title, rawContent string
				var created time.Time
				if err := rows.Scan(&id, &title, &rawContent, &created); err == nil {
					docContexts = append(docContexts, ai.DocumentContext{
						ID:      id,
						Title:   title,
						Created: created.Format("2006-01-02"),
						Content: compress.DecompressText(rawContent),
					})
				}
			}
		}
	}

	response, err := h.consumer.GetRAGService().ChatWithDocuments(r.Context(), input.Message, docContexts, input.History)
	if err != nil {
		if isStreaming {
			w.Header().Set("Content-Type", "text/plain; charset=utf-8")
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = io.WriteString(w, "Error: "+err.Error())
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusInternalServerError)
		_ = json.NewEncoder(w).Encode(map[string]interface{}{
			"error": err.Error(),
		})
		return
	}

	type RefItem struct {
		ID    int    `json:"id"`
		Title string `json:"title"`
	}
	var refs []RefItem
	for _, dc := range docContexts {
		refs = append(refs, RefItem{
			ID:    dc.ID,
			Title: dc.Title,
		})
	}

	if isStreaming {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		metaJSON, _ := json.Marshal(map[string]interface{}{"references": refs})
		flusher, ok := w.(http.Flusher)
		_, _ = io.WriteString(w, response)
		if ok {
			flusher.Flush()
		}
		_, _ = fmt.Fprintf(w, "\n\n__PAPERLESS_CHAT_METADATA__%s", string(metaJSON))
		if ok {
			flusher.Flush()
		}
		return
	}

	var sources []map[string]interface{}
	for _, dc := range docContexts {
		sources = append(sources, map[string]interface{}{
			"id":      dc.ID,
			"title":   dc.Title,
			"created": dc.Created,
		})
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"message":    response,
		"sources":    sources,
		"references": refs,
	})
}

func (h *DocumentsHandler) ExtractMetadata(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.Atoi(chi.URLParam(r, "id"))
	exists, allowed := h.checkDocumentAccess(r, id)
	if !exists {
		http.NotFound(w, r)
		return
	}
	if !allowed {
		http.Error(w, "Forbidden", http.StatusForbidden)
		return
	}
	if h.hasLockedVaultDoc([]int{id}, GetUserFromContext(r.Context())) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusLocked)
		_, _ = w.Write([]byte(`{"detail": "This document is stored in the secure vault. Please unlock the vault to access it."}`))
		return
	}

	if h.consumer == nil || h.consumer.GetExtractorService() == nil {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusServiceUnavailable)
		_ = json.NewEncoder(w).Encode(map[string]string{
			"error": "AI Extractor is not configured on this instance.",
		})
		return
	}

	doc, err := h.fetchDocument(id)
	if err != nil {
		http.NotFound(w, r)
		return
	}

	meta, err := h.consumer.GetExtractorService().ExtractMetadata(r.Context(), doc.Title, doc.Content)
	if err != nil {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusInternalServerError)
		_ = json.NewEncoder(w).Encode(map[string]string{
			"error": err.Error(),
		})
		return
	}

	metaJSON, _ := json.Marshal(meta)
	_, _ = h.db.Exec("UPDATE documents SET extracted_metadata_json = ? WHERE id = ?", string(metaJSON), id)

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(meta)
}

func (h *DocumentsHandler) Summary(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.Atoi(chi.URLParam(r, "id"))
	exists, allowed := h.checkDocumentAccess(r, id)
	if !exists {
		http.NotFound(w, r)
		return
	}
	if !allowed {
		http.Error(w, "Forbidden", http.StatusForbidden)
		return
	}
	if h.hasLockedVaultDoc([]int{id}, GetUserFromContext(r.Context())) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusLocked)
		_, _ = w.Write([]byte(`{"detail": "This document is stored in the secure vault. Please unlock the vault to access it."}`))
		return
	}

	if h.consumer == nil || h.consumer.GetRAGService() == nil {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusServiceUnavailable)
		_ = json.NewEncoder(w).Encode(map[string]string{
			"error": "AI is not configured on this instance.",
		})
		return
	}

	doc, err := h.fetchDocument(id)
	if err != nil {
		http.NotFound(w, r)
		return
	}

	summary, err := h.consumer.GetRAGService().SummarizeDocument(r.Context(), doc.Title, doc.Content)
	if err != nil {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusInternalServerError)
		_ = json.NewEncoder(w).Encode(map[string]string{
			"error": err.Error(),
		})
		return
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"id":      doc.ID,
		"title":   doc.Title,
		"summary": summary,
	})
}

func (h *DocumentsHandler) PostDocument(w http.ResponseWriter, r *http.Request) {
	// Guard against unconstrained memory/disk exhaustion
	r.Body = http.MaxBytesReader(w, r.Body, 500<<20)
	err := r.ParseMultipartForm(50 << 20) // 50MB max in RAM
	if err != nil {
		http.Error(w, "Failed to parse form: "+err.Error(), http.StatusBadRequest)
		return
	}

	file, header, err := r.FormFile("document")
	if err != nil {
		http.Error(w, "Missing document file in request", http.StatusBadRequest)
		return
	}
	defer file.Close()

	fileName := consumer.SanitizeAttachmentFilename(header.Filename)
	ext := strings.ToLower(filepath.Ext(fileName))
	if consumer.DangerousExtensions[ext] || !consumer.AllowedExtensions[ext] {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]string{
			"detail": fmt.Sprintf("Unsupported or disallowed file extension %q.", ext),
		})
		return
	}
	nameWithoutExt := strings.TrimSuffix(fileName, ext)
	if secondExt := strings.ToLower(filepath.Ext(nameWithoutExt)); secondExt != "" && consumer.DangerousExtensions[secondExt] {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]string{
			"detail": fmt.Sprintf("Disallowed double extension detected in filename %q.", fileName),
		})
		return
	}

	tmpFile, err := os.CreateTemp("", "paperless-upload-*"+ext)
	if err != nil {
		http.Error(w, "Failed to create temp file", http.StatusInternalServerError)
		return
	}
	defer tmpFile.Close()

	if _, err := io.Copy(tmpFile, file); err != nil {
		_ = os.Remove(tmpFile.Name())
		http.Error(w, "Failed to write temp file", http.StatusInternalServerError)
		return
	}

	tmpPath := tmpFile.Name()

	var opts consumer.ConsumeOptions
	user := GetUserFromContext(r.Context())
	if user != nil {
		opts.Owner = &user.ID
	}
	if ownerStr := r.FormValue("owner"); ownerStr != "" && user != nil && user.IsSuperuser {
		if oID, err := strconv.Atoi(ownerStr); err == nil {
			opts.Owner = &oID
		}
	}
	if t := r.FormValue("title"); t != "" {
		opts.Title = t
	}
	if cStr := r.FormValue("correspondent"); cStr != "" {
		if cID, err := strconv.Atoi(cStr); err == nil {
			opts.Correspondent = &cID
		}
	}
	if dtStr := r.FormValue("document_type"); dtStr != "" {
		if dtID, err := strconv.Atoi(dtStr); err == nil {
			opts.DocumentType = &dtID
		}
	}
	if spStr := r.FormValue("storage_path"); spStr != "" {
		if spID, err := strconv.Atoi(spStr); err == nil {
			opts.StoragePath = &spID
		}
	}
	if asnStr := r.FormValue("archive_serial_number"); asnStr != "" {
		if asn, err := strconv.Atoi(asnStr); err == nil {
			opts.ArchiveSerialNumber = &asn
		}
	}
	if crStr := r.FormValue("created"); crStr != "" {
		if crTime, err := time.Parse(time.RFC3339, crStr); err == nil {
			opts.Created = &crTime
		} else if crDate, err := time.Parse("2006-01-02", crStr); err == nil {
			opts.Created = &crDate
		}
	}
	if r.MultipartForm != nil {
		if tagVals, ok := r.MultipartForm.Value["tags"]; ok {
			for _, tv := range tagVals {
				for _, part := range strings.Split(tv, ",") {
					if tid, err := strconv.Atoi(strings.TrimSpace(part)); err == nil {
						opts.Tags = append(opts.Tags, tid)
					}
				}
			}
		}
	}

	// Verify magic bytes for binary document formats before enqueuing
	if ext == ".pdf" || ext == ".png" || ext == ".jpg" || ext == ".jpeg" || ext == ".docx" || ext == ".xlsx" {
		hdr := make([]byte, 8)
		if fChk, err := os.Open(tmpPath); err == nil {
			n, _ := io.ReadFull(fChk, hdr)
			_ = fChk.Close()
			hdr = hdr[:n]
			validSig := true
			switch ext {
			case ".pdf":
				validSig = bytes.HasPrefix(hdr, []byte("%PDF"))
			case ".png":
				validSig = bytes.HasPrefix(hdr, []byte("\x89PNG\r\n\x1a\n"))
			case ".jpg", ".jpeg":
				validSig = bytes.HasPrefix(hdr, []byte("\xff\xd8\xff"))
			case ".docx", ".xlsx":
				validSig = bytes.HasPrefix(hdr, []byte("PK\x03\x04"))
			}
			if !validSig {
				_ = os.Remove(tmpPath)
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusBadRequest)
				_ = json.NewEncoder(w).Encode(map[string]string{
					"detail": fmt.Sprintf("File signature mismatch for extension %q.", ext),
				})
				return
			}
		}
	}

	// Pre-upload deduplication check if requested by client
	if r.URL.Query().Get("check_duplicate") == "true" {
		chk, err := consumer.CalculateChecksum(tmpPath)
		if err == nil {
			var existingID int
			var existingTitle string
			err = h.db.QueryRow("SELECT id, title FROM documents WHERE checksum = ? AND deleted_at IS NULL", chk).Scan(&existingID, &existingTitle)
			if err == nil {
				_ = os.Remove(tmpPath)
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusBadRequest)
				_ = json.NewEncoder(w).Encode(map[string]interface{}{
					"detail":      fmt.Sprintf("Not consuming %s: It is a duplicate of %s (#%d)", fileName, existingTitle, existingID),
					"existing_id": existingID,
					"title":       existingTitle,
				})
				return
			}
		}
	}

	taskID := h.queue.Enqueue("Consume document", fileName, tmpPath, func(tid string) (int, error) {
		defer os.Remove(tmpPath)
		return h.consumer.ConsumeFile(tmpPath, fileName, &opts)
	})

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(taskID)
}

// PostDocumentWebhook handles mobile capture and external scanner ingestion webhooks.
// It verifies authentication via a dedicated secret token (Authorization: Bearer <token> or X-Ingestion-Token),
// applies security sandboxing on uploaded files (size limits, dangerous & double extension blocking, magic bytes verification),
// and pushes valid files to the background ingestion queue.
func (h *DocumentsHandler) PostDocumentWebhook(w http.ResponseWriter, r *http.Request) {
	expectedToken := ""
	if h.cfg != nil {
		expectedToken = h.cfg.WebhookIngestionToken
	}

	if expectedToken == "" {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusForbidden)
		_ = json.NewEncoder(w).Encode(map[string]string{
			"error":  "forbidden",
			"detail": "Mobile ingestion webhook is disabled (PAPERLESS_INGESTION_WEBHOOK_TOKEN is not configured)",
		})
		return
	}

	// Extract token from Authorization header or X-Ingestion-Token
	var providedToken string
	authHeader := r.Header.Get("Authorization")
	if strings.HasPrefix(strings.ToLower(authHeader), "bearer ") {
		providedToken = strings.TrimSpace(authHeader[7:])
	} else if xToken := r.Header.Get("X-Ingestion-Token"); xToken != "" {
		providedToken = strings.TrimSpace(xToken)
	}

	if subtle.ConstantTimeCompare([]byte(providedToken), []byte(expectedToken)) != 1 {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusUnauthorized)
		_ = json.NewEncoder(w).Encode(map[string]string{
			"error":  "unauthorized",
			"detail": "Invalid or missing webhook ingestion token",
		})
		return
	}

	// Guard against unconstrained memory/disk exhaustion (Max 50MB)
	r.Body = http.MaxBytesReader(w, r.Body, 50<<20)
	if err := r.ParseMultipartForm(32 << 20); err != nil {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]string{
			"error":  "bad_request",
			"detail": "Failed to parse multipart form: " + err.Error(),
		})
		return
	}

	// Look for 'file' or 'document' multipart field
	file, header, err := r.FormFile("document")
	if err != nil {
		file, header, err = r.FormFile("file")
	}
	if err != nil {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]string{
			"error":  "bad_request",
			"detail": "Missing file in multipart form (expected field 'document' or 'file')",
		})
		return
	}
	defer file.Close()

	fileBytes, err := io.ReadAll(file)
	if err != nil {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusInternalServerError)
		_ = json.NewEncoder(w).Encode(map[string]string{
			"error":  "read_failed",
			"detail": "Failed to read uploaded file: " + err.Error(),
		})
		return
	}

	// Rigorous security validation (Size limit, dangerous/double extensions, magic bytes)
	sanitizedName, err := consumer.ValidateAttachment(header.Filename, fileBytes)
	if err != nil {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]string{
			"error":  "security_violation",
			"detail": err.Error(),
		})
		return
	}

	tmpFile, err := os.CreateTemp("", "paperless-webhook-*"+filepath.Ext(sanitizedName))
	if err != nil {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusInternalServerError)
		_ = json.NewEncoder(w).Encode(map[string]string{
			"error":  "temp_file_failed",
			"detail": "Failed to create temp file: " + err.Error(),
		})
		return
	}
	defer tmpFile.Close()

	if _, err := tmpFile.Write(fileBytes); err != nil {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusInternalServerError)
		_ = json.NewEncoder(w).Encode(map[string]string{
			"error":  "temp_write_failed",
			"detail": "Failed to write temp file: " + err.Error(),
		})
		return
	}

	tmpPath := tmpFile.Name()
	fileName := sanitizedName

	var opts consumer.ConsumeOptions
	if t := r.FormValue("title"); t != "" {
		opts.Title = t
	}
	if cStr := r.FormValue("correspondent"); cStr != "" {
		if cID, err := strconv.Atoi(cStr); err == nil {
			opts.Correspondent = &cID
		}
	}
	if dtStr := r.FormValue("document_type"); dtStr != "" {
		if dtID, err := strconv.Atoi(dtStr); err == nil {
			opts.DocumentType = &dtID
		}
	}
	if spStr := r.FormValue("storage_path"); spStr != "" {
		if spID, err := strconv.Atoi(spStr); err == nil {
			opts.StoragePath = &spID
		}
	}
	if asnStr := r.FormValue("archive_serial_number"); asnStr != "" {
		if asn, err := strconv.Atoi(asnStr); err == nil {
			opts.ArchiveSerialNumber = &asn
		}
	}
	if crStr := r.FormValue("created"); crStr != "" {
		if crTime, err := time.Parse(time.RFC3339, crStr); err == nil {
			opts.Created = &crTime
		} else if crDate, err := time.Parse("2006-01-02", crStr); err == nil {
			opts.Created = &crDate
		}
	}
	if r.MultipartForm != nil {
		if tagVals, ok := r.MultipartForm.Value["tags"]; ok {
			for _, tv := range tagVals {
				for _, part := range strings.Split(tv, ",") {
					if tid, err := strconv.Atoi(strings.TrimSpace(part)); err == nil {
						opts.Tags = append(opts.Tags, tid)
					}
				}
			}
		}
	}

	taskID := h.queue.Enqueue("Mobile Webhook Ingestion", fileName, tmpPath, func(tid string) (int, error) {
		defer os.Remove(tmpPath)
		return h.consumer.ConsumeFile(tmpPath, fileName, &opts)
	})

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"status":   "queued",
		"task_id":  taskID,
		"filename": fileName,
	})
}

func (h *DocumentsHandler) CheckDuplicate(w http.ResponseWriter, r *http.Request) {
	checksum := r.URL.Query().Get("checksum")
	if checksum == "" {
		checksum = r.URL.Query().Get("md5")
	}

	pHash := r.URL.Query().Get("phash")
	user := GetUserFromContext(r.Context())
	if checksum == "" && pHash != "" {
		// Check visual duplicate by perceptual hash (respecting ownership & vault lock)
		pConds := []string{"phash != ''", "deleted_at IS NULL"}
		var pArgs []interface{}
		if user != nil && !user.IsSuperuser {
			pConds = append(pConds, "(owner_id IS NULL OR owner_id = ?)")
			pArgs = append(pArgs, user.ID)
		}
		if h.isVaultLockedFor(user) {
			pConds = append(pConds, "is_vault = 0")
		}
		rows, err := h.db.Query("SELECT id, title, original_filename, created, phash FROM documents WHERE "+strings.Join(pConds, " AND "), pArgs...)
		if err == nil {
			defer rows.Close()
			for rows.Next() {
				var dID int
				var dTitle, dOrig, dPHash string
				var dCreated time.Time
				if err := rows.Scan(&dID, &dTitle, &dOrig, &dCreated, &dPHash); err == nil {
					if consumer.IsVisualDuplicate(pHash, dPHash, 5) {
						w.Header().Set("Content-Type", "application/json")
						_ = json.NewEncoder(w).Encode(map[string]interface{}{
							"duplicate":         true,
							"visual_duplicate":  true,
							"document_id":       dID,
							"title":             dTitle,
							"original_filename": dOrig,
							"created":           dCreated,
						})
						return
					}
				}
			}
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]interface{}{
			"duplicate": false,
		})
		return
	}

	if checksum == "" {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]string{"detail": "Missing checksum query parameter"})
		return
	}

	var id int
	var title, origName string
	var created time.Time
	var err error

	if user != nil && !user.IsSuperuser {
		err = h.db.QueryRow("SELECT id, title, original_filename, created FROM documents WHERE checksum = ? AND (owner_id IS NULL OR owner_id = ?) AND deleted_at IS NULL", checksum, user.ID).Scan(&id, &title, &origName, &created)
	} else {
		err = h.db.QueryRow("SELECT id, title, original_filename, created FROM documents WHERE checksum = ? AND deleted_at IS NULL", checksum).Scan(&id, &title, &origName, &created)
	}

	w.Header().Set("Content-Type", "application/json")
	if err == nil {
		_ = json.NewEncoder(w).Encode(map[string]interface{}{
			"duplicate":         true,
			"document_id":       id,
			"title":             title,
			"original_filename": origName,
			"created":           created,
		})
	} else {
		_ = json.NewEncoder(w).Encode(map[string]interface{}{
			"duplicate": false,
		})
	}
}

// GetDuplicates (/api/documents/{id}/duplicates/) returns all exact and fuzzy duplicates with similarity scores
func (h *DocumentsHandler) GetDuplicates(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.Atoi(chi.URLParam(r, "id"))
	exists, allowed := h.checkDocumentAccess(r, id)
	if !exists {
		http.NotFound(w, r)
		return
	}
	if !allowed {
		http.Error(w, `{"detail": "Forbidden"}`, http.StatusForbidden)
		return
	}

	var checksum, content string
	_ = h.db.QueryRow("SELECT checksum, content FROM documents WHERE id = ?", id).Scan(&checksum, &content)
	content = compress.DecompressText(content)

	user := GetUserFromContext(r.Context())
	var results []consumer.FuzzyDuplicateMatch

	// 1. Exact checksum duplicates (respecting ownership & vault lock)
	if checksum != "" {
		dConds := []string{"checksum = ?", "id != ?", "deleted_at IS NULL"}
		dArgs := []interface{}{checksum, id}
		if user != nil && !user.IsSuperuser {
			dConds = append(dConds, "(owner_id IS NULL OR owner_id = ?)")
			dArgs = append(dArgs, user.ID)
		}
		if h.isVaultLockedFor(user) {
			dConds = append(dConds, "is_vault = 0")
		}
		rows, err := h.db.Query("SELECT id, title, original_filename FROM documents WHERE "+strings.Join(dConds, " AND "), dArgs...)
		if err == nil {
			defer rows.Close()
			for rows.Next() {
				var dupID int
				var title, origName string
				if err := rows.Scan(&dupID, &title, &origName); err == nil {
					results = append(results, consumer.FuzzyDuplicateMatch{
						ID:               dupID,
						Title:            title,
						Similarity:       1.0,
						Reason:           "exact_checksum",
						OriginalFileName: origName,
					})
				}
			}
		}
	}

	// 2. Fuzzy text duplicates (threshold 0.85)
	if content != "" {
		fuzzyMatches, err := consumer.FindFuzzyDuplicates(h.db, id, content, 0.85)
		if err == nil {
			for _, fm := range fuzzyMatches {
				alreadyAdded := false
				for _, res := range results {
					if res.ID == fm.ID {
						alreadyAdded = true
						break
					}
				}
				if !alreadyAdded {
					results = append(results, fm)
				}
			}
		}
	}

	if results == nil {
		results = []consumer.FuzzyDuplicateMatch{}
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(results)
}

func (h *DocumentsHandler) Preview(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.Atoi(chi.URLParam(r, "id"))
	exists, allowed := h.checkDocumentAccess(r, id)
	if !exists {
		http.NotFound(w, r)
		return
	}
	if !allowed {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`{"detail": "You do not have permission to perform this action."}`))
		return
	}

	var isVault int
	_ = h.db.QueryRow("SELECT is_vault FROM documents WHERE id = ?", id).Scan(&isVault)
	if isVault == 1 && h.isVaultLockedFor(GetUserFromContext(r.Context())) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusLocked)
		_, _ = w.Write([]byte(`{"detail": "This document is stored in the secure vault. Please unlock the vault to access it."}`))
		return
	}

	filePath, mimeType, err := h.getBestFilePath(id, r.URL.Query().Get("original") == "true")
	if err != nil {
		http.NotFound(w, r)
		return
	}

	var stream io.ReadCloser
	if isVault == 1 && h.vm != nil {
		stream, err = h.vm.OpenDecryptedStream(filePath)
	} else {
		stream, err = crypto.OpenDecryptedStream(filePath, h.cfg.EncryptionKey)
	}
	if err != nil {
		http.Error(w, "Error accessing document: "+err.Error(), http.StatusInternalServerError)
		return
	}
	defer stream.Close()

	w.Header().Set("Content-Type", mimeType)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	if isSafeInlineMime(mimeType) {
		w.Header().Set("Content-Disposition", "inline")
	} else {
		w.Header().Set("Content-Disposition", "attachment")
	}
	_, _ = io.Copy(w, stream)
}

func (h *DocumentsHandler) Download(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.Atoi(chi.URLParam(r, "id"))
	exists, allowed := h.checkDocumentAccess(r, id)
	if !exists {
		http.NotFound(w, r)
		return
	}
	if !allowed {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`{"detail": "You do not have permission to perform this action."}`))
		return
	}

	var isVault int
	_ = h.db.QueryRow("SELECT is_vault FROM documents WHERE id = ?", id).Scan(&isVault)
	if isVault == 1 && h.isVaultLockedFor(GetUserFromContext(r.Context())) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusLocked)
		_, _ = w.Write([]byte(`{"detail": "This document is stored in the secure vault. Please unlock the vault to access it."}`))
		return
	}

	filePath, mimeType, err := h.getBestFilePath(id, r.URL.Query().Get("original") == "true")
	if err != nil {
		http.NotFound(w, r)
		return
	}

	var origName, checksum string
	_ = h.db.QueryRow("SELECT original_filename, checksum FROM documents WHERE id = ?", id).Scan(&origName, &checksum)

	// Bit Rot / Integrity Guard: Verify SHA-256 integrity on download
	var valid bool
	if isVault == 1 && h.vm != nil {
		if vmek, vErr := h.vm.GetActiveVMEK(); vErr == nil {
			valid, err = crypto.VerifyVaultFileIntegrity(filePath, checksum, vmek)
		} else {
			valid, err = crypto.VerifyFileIntegrity(filePath, checksum, h.cfg.EncryptionKey)
		}
	} else {
		valid, err = crypto.VerifyFileIntegrity(filePath, checksum, h.cfg.EncryptionKey)
	}
	if err == nil && !valid {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusConflict)
		_ = json.NewEncoder(w).Encode(map[string]string{
			"error": "CRITICAL: Silent file corruption detected! The file checksum does not match the database signature.",
		})
		return
	}

	var stream io.ReadCloser
	if isVault == 1 && h.vm != nil {
		stream, err = h.vm.OpenDecryptedStream(filePath)
	} else {
		stream, err = crypto.OpenDecryptedStream(filePath, h.cfg.EncryptionKey)
	}
	if err != nil {
		http.Error(w, "Error accessing document: "+err.Error(), http.StatusInternalServerError)
		return
	}
	defer stream.Close()

	safeName := strings.NewReplacer(`"`, "_", "\r", "", "\n", "").Replace(filepath.Base(origName))
	w.Header().Set("Content-Type", mimeType)
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, safeName))
	_, _ = io.Copy(w, stream)
}

func (h *DocumentsHandler) Thumb(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.Atoi(chi.URLParam(r, "id"))
	exists, allowed := h.checkDocumentAccess(r, id)
	if !exists {
		http.NotFound(w, r)
		return
	}
	if !allowed {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`{"detail": "You do not have permission to perform this action."}`))
		return
	}

	var isVault int
	_ = h.db.QueryRow("SELECT is_vault FROM documents WHERE id = ?", id).Scan(&isVault)
	if isVault == 1 && h.isVaultLockedFor(GetUserFromContext(r.Context())) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusLocked)
		_, _ = w.Write([]byte(`{"detail": "This document is stored in the secure vault. Please unlock the vault to access it."}`))
		return
	}

	thumbPath := filepath.Join(h.cfg.MediaDir, "documents", "thumbnails", fmt.Sprintf("%07d.png", id))

	if _, err := os.Stat(thumbPath); err != nil {
		if srcPath, mType, err := h.getOriginalFilePath(id); err == nil {
			_ = consumer.GenerateThumbnail(srcPath, thumbPath, mType)
		} else {
			_ = consumer.GenerateThumbnail("", thumbPath, "application/pdf")
		}
	}

	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Cache-Control", "private, max-age=86400")
	http.ServeFile(w, r, thumbPath)
}

func extractMetadataForFile(filePath string) []map[string]interface{} {
	var meta []map[string]interface{}
	data, err := os.ReadFile(filePath)
	if err != nil {
		return []map[string]interface{}{}
	}
	keys := []string{"Title", "Author", "Subject", "Creator", "Producer", "CreationDate", "ModDate"}
	for _, k := range keys {
		needle := "/" + k + " ("
		idx := bytes.Index(data, []byte(needle))
		if idx != -1 {
			start := idx + len(needle)
			end := bytes.IndexByte(data[start:], ')')
			if end != -1 {
				val := string(data[start : start+end])
				meta = append(meta, map[string]interface{}{
					"namespace": "",
					"prefix":    "",
					"key":       k,
					"value":     val,
				})
			}
		}
	}
	if len(meta) == 0 {
		info, err := os.Stat(filePath)
		if err == nil {
			meta = append(meta, map[string]interface{}{
				"namespace": "",
				"prefix":    "",
				"key":       "Filesize",
				"value":     strconv.FormatInt(info.Size(), 10),
			})
			meta = append(meta, map[string]interface{}{
				"namespace": "",
				"prefix":    "",
				"key":       "ModifyDate",
				"value":     info.ModTime().Format(time.RFC3339),
			})
		}
	}
	if meta == nil {
		meta = []map[string]interface{}{}
	}
	return meta
}

func (h *DocumentsHandler) Metadata(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.Atoi(chi.URLParam(r, "id"))
	exists, allowed := h.checkDocumentAccess(r, id)
	if !exists {
		http.NotFound(w, r)
		return
	}
	if !allowed {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`{"detail": "You do not have permission to perform this action."}`))
		return
	}

	var isVault int
	_ = h.db.QueryRow("SELECT is_vault FROM documents WHERE id = ?", id).Scan(&isVault)
	if isVault == 1 && h.isVaultLockedFor(GetUserFromContext(r.Context())) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusLocked)
		_, _ = w.Write([]byte(`{"detail": "This document is stored in the secure vault. Please unlock the vault to access it."}`))
		return
	}

	filePath, mimeType, err := h.getOriginalFilePath(id)
	if err != nil {
		http.NotFound(w, r)
		return
	}

	var checksum, origName string
	var archFileName sql.NullString
	_ = h.db.QueryRow("SELECT checksum, original_filename, archive_filename FROM documents WHERE id = ?", id).Scan(&checksum, &origName, &archFileName)

	info, _ := os.Stat(filePath)
	size := int64(0)
	if info != nil {
		size = info.Size()
	}

	hasArchive := archFileName.Valid && archFileName.String != ""
	var archSize int64
	var archChecksum, archMediaFilename string
	var archMeta []map[string]interface{}
	if hasArchive {
		archPath := filepath.Join(h.cfg.MediaDir, "documents", "archive", archFileName.String)
		if aInfo, err := os.Stat(archPath); err == nil {
			archSize = aInfo.Size()
			archChecksum, _ = consumer.CalculateChecksum(archPath)
			archMediaFilename = archFileName.String
			archMeta = extractMetadataForFile(archPath)
		}
	}
	if archMeta == nil {
		archMeta = []map[string]interface{}{}
	}
	origMeta := extractMetadataForFile(filePath)
	if origMeta == nil {
		origMeta = []map[string]interface{}{}
	}

	resp := map[string]interface{}{
		"original_checksum":      checksum,
		"original_size":          size,
		"original_mime_type":     mimeType,
		"original_filename":      origName,
		"media_filename":         filepath.Base(filePath),
		"has_archive_version":    hasArchive,
		"archive_checksum":       archChecksum,
		"archive_size":           archSize,
		"archive_media_filename": archMediaFilename,
		"original_metadata":      origMeta,
		"archive_metadata":       archMeta,
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(resp)
}

// Suggestions endpoint (/api/documents/{id}/suggestions/)
func (h *DocumentsHandler) Suggestions(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.Atoi(chi.URLParam(r, "id"))
	exists, allowed := h.checkDocumentAccess(r, id)
	if !exists {
		http.NotFound(w, r)
		return
	}
	if !allowed {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`{"detail": "You do not have permission to perform this action."}`))
		return
	}

	var isVault int
	_ = h.db.QueryRow("SELECT is_vault FROM documents WHERE id = ?", id).Scan(&isVault)
	if isVault == 1 && h.isVaultLockedFor(GetUserFromContext(r.Context())) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusLocked)
		_, _ = w.Write([]byte(`{"detail": "This document is stored in the secure vault. Please unlock the vault to access it."}`))
		return
	}
	doc, err := h.fetchDocument(id)
	if err != nil {
		http.NotFound(w, r)
		return
	}

	resp := models.SuggestionsResponse{
		Tags:           []int{},
		Correspondents: []int{},
		DocumentTypes:  []int{},
		StoragePaths:   []int{},
		Dates:          []string{},
	}

	// Auto-detect dates from content
	if detected := consumer.ExtractDocumentDate(doc.Content); detected != nil {
		resp.Dates = append(resp.Dates, detected.Format("2006-01-02"))
	}

	// Match tags against content & title
	rowsT, err := h.db.Query("SELECT id, name, match, matching_algorithm, is_insensitive FROM tags WHERE match != ''")
	if err == nil {
		defer rowsT.Close()
		for rowsT.Next() {
			var tid, algo int
			var name, match string
			var insensitive bool
			if err := rowsT.Scan(&tid, &name, &match, &algo, &insensitive); err == nil {
				if consumer.MatchesRule(doc.Content, doc.Title, match, algo, insensitive) {
					resp.Tags = append(resp.Tags, tid)
				}
			}
		}
		if err := rowsT.Err(); err != nil {
			log.Printf("[WARN] suggestions tags cursor error: %v", err)
		}
	}

	// Match correspondents against content & title
	rowsC, err := h.db.Query("SELECT id, name, match, matching_algorithm, is_insensitive FROM correspondents WHERE match != ''")
	if err == nil {
		defer rowsC.Close()
		for rowsC.Next() {
			var cid, algo int
			var name, match string
			var insensitive bool
			if err := rowsC.Scan(&cid, &name, &match, &algo, &insensitive); err == nil {
				if consumer.MatchesRule(doc.Content, doc.Title, match, algo, insensitive) {
					resp.Correspondents = append(resp.Correspondents, cid)
				}
			}
		}
		if err := rowsC.Err(); err != nil {
			log.Printf("[WARN] suggestions correspondents cursor error: %v", err)
		}
	}

	// Match document types against content & title
	rowsDT, err := h.db.Query("SELECT id, name, match, matching_algorithm, is_insensitive FROM document_types WHERE match != ''")
	if err == nil {
		defer rowsDT.Close()
		for rowsDT.Next() {
			var dtid, algo int
			var name, match string
			var insensitive bool
			if err := rowsDT.Scan(&dtid, &name, &match, &algo, &insensitive); err == nil {
				if consumer.MatchesRule(doc.Content, doc.Title, match, algo, insensitive) {
					resp.DocumentTypes = append(resp.DocumentTypes, dtid)
				}
			}
		}
		if err := rowsDT.Err(); err != nil {
			log.Printf("[WARN] suggestions document_types cursor error: %v", err)
		}
	}

	// Match storage paths against content & title
	rowsSP, err := h.db.Query("SELECT id, name, match, matching_algorithm, is_insensitive FROM storage_paths WHERE match != ''")
	if err == nil {
		defer rowsSP.Close()
		for rowsSP.Next() {
			var spid, algo int
			var name, match string
			var insensitive bool
			if err := rowsSP.Scan(&spid, &name, &match, &algo, &insensitive); err == nil {
				if consumer.MatchesRule(doc.Content, doc.Title, match, algo, insensitive) {
					resp.StoragePaths = append(resp.StoragePaths, spid)
				}
			}
		}
		if err := rowsSP.Err(); err != nil {
			log.Printf("[WARN] suggestions storage_paths cursor error: %v", err)
		}
	}

	// Semantic Vector Classifier integration (Feature #6)
	if h.consumer != nil && h.consumer.GetClassifier() != nil {
		pred := h.consumer.GetClassifier().Classify(doc.Content + " " + doc.Title)
		tagSet := make(map[int]bool)
		for _, t := range resp.Tags {
			tagSet[t] = true
		}
		for _, t := range pred.SuggestedTags {
			if !tagSet[t] {
				resp.Tags = append(resp.Tags, t)
				tagSet[t] = true
			}
		}
		if len(resp.Correspondents) == 0 && pred.SuggestedCorrespondent != nil {
			resp.Correspondents = append(resp.Correspondents, *pred.SuggestedCorrespondent)
		}
		if len(resp.DocumentTypes) == 0 && pred.SuggestedDocType != nil {
			resp.DocumentTypes = append(resp.DocumentTypes, *pred.SuggestedDocType)
		}
		if len(resp.StoragePaths) == 0 && pred.SuggestedStoragePath != nil {
			resp.StoragePaths = append(resp.StoragePaths, *pred.SuggestedStoragePath)
		}
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(resp)
}

// Notes endpoints (/api/documents/{id}/notes/)
func (h *DocumentsHandler) GetNotes(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.Atoi(chi.URLParam(r, "id"))
	exists, allowed := h.checkDocumentAccess(r, id)
	if !exists {
		http.NotFound(w, r)
		return
	}
	if !allowed {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`{"detail": "You do not have permission to perform this action."}`))
		return
	}

	var isVault int
	_ = h.db.QueryRow("SELECT is_vault FROM documents WHERE id = ?", id).Scan(&isVault)
	if isVault == 1 && h.isVaultLockedFor(GetUserFromContext(r.Context())) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusLocked)
		_, _ = w.Write([]byte(`{"detail": "This document is stored in the secure vault. Please unlock the vault to access it."}`))
		return
	}

	notes := h.getDocNotes(id)

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(notes)
}

func (h *DocumentsHandler) CreateNote(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.Atoi(chi.URLParam(r, "id"))
	exists, allowed := h.checkDocumentAccess(r, id)
	if !exists {
		http.NotFound(w, r)
		return
	}
	if !allowed {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`{"detail": "You do not have permission to perform this action."}`))
		return
	}

	var isVault int
	_ = h.db.QueryRow("SELECT is_vault FROM documents WHERE id = ?", id).Scan(&isVault)
	if isVault == 1 && h.isVaultLockedFor(GetUserFromContext(r.Context())) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusLocked)
		_, _ = w.Write([]byte(`{"detail": "This document is stored in the secure vault. Please unlock the vault to access it."}`))
		return
	}

	var input struct {
		Note string `json:"note"`
	}
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil || strings.TrimSpace(input.Note) == "" {
		http.Error(w, "Note text is required", http.StatusBadRequest)
		return
	}

	user := GetUserFromContext(r.Context())
	var userID *int
	if user != nil {
		userID = &user.ID
	}

	res, err := h.db.Exec(`
		INSERT INTO document_notes (document_id, note, user_id, created)
		VALUES (?, ?, ?, CURRENT_TIMESTAMP)
	`, id, input.Note, userID)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	noteID, _ := res.LastInsertId()
	note := models.DocumentNote{
		ID:      int(noteID),
		Note:    input.Note,
		Created: time.Now(),
		User:    userID,
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(note)
}

func (h *DocumentsHandler) DeleteNote(w http.ResponseWriter, r *http.Request) {
	noteIDStr := chi.URLParam(r, "note_id")
	if noteIDStr == "" {
		noteIDStr = r.URL.Query().Get("id")
	}
	noteID, _ := strconv.Atoi(noteIDStr)

	user := GetUserFromContext(r.Context())
	if user != nil && !user.IsSuperuser {
		var docID int
		var noteUserID sql.NullInt64
		err := h.db.QueryRow("SELECT document_id, user_id FROM document_notes WHERE id = ?", noteID).Scan(&docID, &noteUserID)
		if err == nil {
			_, allowed := h.checkDocumentAccess(r, docID)
			if !allowed && (!noteUserID.Valid || int(noteUserID.Int64) != user.ID) {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusForbidden)
				_, _ = w.Write([]byte(`{"detail": "You do not have permission to perform this action."}`))
				return
			}
		}
	}

	_, _ = h.db.Exec("DELETE FROM document_notes WHERE id = ?", noteID)

	w.WriteHeader(http.StatusNoContent)
}


func (h *DocumentsHandler) fetchDocumentWithUser(id int, user *models.User) (*models.Document, error) {
	var doc models.Document
	var corr, docType, storPath, owner, asn sql.NullInt64
	var archFile, checksum sql.NullString
	var deletedAt sql.NullTime

	err := h.db.QueryRow(`
		SELECT d.id, d.title, d.content, d.correspondent_id, d.document_type_id, d.storage_path_id,
		       d.created, d.modified, d.added, d.archive_serial_number, d.original_filename, d.archive_filename,
		       d.mime_type, d.owner_id, d.page_count, d.checksum, d.deleted_at
		FROM documents d WHERE d.id = ?
	`, id).Scan(
		&doc.ID, &doc.Title, &doc.Content, &corr, &docType, &storPath,
		&doc.Created, &doc.Modified, &doc.Added, &asn, &doc.OriginalFileName, &archFile,
		&doc.MimeType, &owner, &doc.PageCount, &checksum, &deletedAt,
	)
	if err != nil {
		return nil, err
	}

	if corr.Valid {
		c := int(corr.Int64)
		doc.Correspondent = &c
	}
	if docType.Valid {
		dt := int(docType.Int64)
		doc.DocumentType = &dt
	}
	if storPath.Valid {
		sp := int(storPath.Int64)
		doc.StoragePath = &sp
	}
	if owner.Valid {
		o := int(owner.Int64)
		doc.Owner = &o
	}
	if asn.Valid {
		a := int(asn.Int64)
		doc.ArchiveSerialNumber = &a
	}
	if archFile.Valid {
		doc.ArchivedFileName = &archFile.String
	}
	if checksum.Valid {
		doc.Checksum = checksum.String
	}
	if deletedAt.Valid {
		doc.DeletedAt = &deletedAt.Time
	}

	doc.Content = compress.DecompressText(doc.Content)
	doc.CreatedDate = doc.Created.Format("2006-01-02")
	doc.OriginalFileNameOld = doc.OriginalFileName
	doc.UserCanChange = true
	if user != nil && !user.IsSuperuser {
		doc.UserCanChange = (doc.Owner == nil || *doc.Owner == user.ID)
	}
	doc.IsSharedByRequester = (user != nil && doc.Owner != nil && *doc.Owner == user.ID)
	doc.Permissions = &models.ObjectPermissions{
		View:   models.PermissionsSet{Users: []int{}, Groups: []int{}},
		Change: models.PermissionsSet{Users: []int{}, Groups: []int{}},
	}
	if doc.Owner != nil {
		doc.Permissions.View.Users = []int{*doc.Owner}
		doc.Permissions.Change.Users = []int{*doc.Owner}
	}
	doc.DuplicateDocuments = []int{}
	if doc.Checksum != "" {
		rowsDup, err := h.db.Query("SELECT id FROM documents WHERE checksum = ? AND id != ? AND deleted_at IS NULL", doc.Checksum, doc.ID)
		if err == nil {
			defer rowsDup.Close()
			for rowsDup.Next() {
				var dupID int
				if err := rowsDup.Scan(&dupID); err == nil {
					doc.DuplicateDocuments = append(doc.DuplicateDocuments, dupID)
				}
			}
			if err := rowsDup.Err(); err != nil {
				log.Printf("[WARN] find duplicate checksums cursor error for doc %d: %v", doc.ID, err)
			}
		}
	}
	// Fuzzy duplicate detection (>90% text similarity)
	if doc.Content != "" {
		if fMatches, err := consumer.FindFuzzyDuplicates(h.db, doc.ID, doc.Content, 0.90); err == nil {
			for _, fm := range fMatches {
				isAlreadyIn := false
				for _, existingID := range doc.DuplicateDocuments {
					if existingID == fm.ID {
						isAlreadyIn = true
						break
					}
				}
				if !isAlreadyIn {
					doc.DuplicateDocuments = append(doc.DuplicateDocuments, fm.ID)
				}
			}
		}
	}
	doc.Versions = []models.DocumentVersionInfo{}
	doc.Notes = h.getDocNotes(doc.ID)
	doc.CustomFields = h.getDocCustomFields(doc.ID)
	doc.Tags = h.getDocTags(doc.ID)

	return &doc, nil
}

func (h *DocumentsHandler) batchLoadDocTagsAndFields(docs []models.Document) {
	if len(docs) == 0 {
		return
	}
	idxByID := make(map[int]int, len(docs))
	placeholders := make([]string, len(docs))
	args := make([]interface{}, len(docs))
	for i := range docs {
		idxByID[docs[i].ID] = i
		placeholders[i] = "?"
		args[i] = docs[i].ID
	}
	inClause := strings.Join(placeholders, ",")

	if rows, err := h.db.Query(fmt.Sprintf("SELECT document_id, tag_id FROM document_tags WHERE document_id IN (%s) ORDER BY tag_id ASC", inClause), args...); err == nil {
		defer rows.Close()
		for rows.Next() {
			var docID, tagID int
			if err := rows.Scan(&docID, &tagID); err == nil {
				if idx, ok := idxByID[docID]; ok {
					docs[idx].Tags = append(docs[idx].Tags, tagID)
				}
			}
		}
	}

	if rows, err := h.db.Query(fmt.Sprintf("SELECT document_id, field_id, value_text FROM document_custom_fields WHERE document_id IN (%s)", inClause), args...); err == nil {
		defer rows.Close()
		for rows.Next() {
			var docID, fieldID int
			var val sql.NullString
			if err := rows.Scan(&docID, &fieldID, &val); err == nil {
				if idx, ok := idxByID[docID]; ok {
					var vPtr *string
					if val.Valid {
						s := val.String
						vPtr = &s
					}
					docs[idx].CustomFields = append(docs[idx].CustomFields, models.DocumentCustomFieldValue{
						Field: fieldID,
						Value: vPtr,
					})
				}
			}
		}
	}
}

func (h *DocumentsHandler) fetchDocument(id int) (*models.Document, error) {
	return h.fetchDocumentWithUser(id, nil)
}

func (h *DocumentsHandler) getDocTags(docID int) []int {
	rows, err := h.db.Query("SELECT tag_id FROM document_tags WHERE document_id = ?", docID)
	if err != nil {
		return []int{}
	}
	defer rows.Close()

	var tags []int
	for rows.Next() {
		var tid int
		if err := rows.Scan(&tid); err == nil {
			tags = append(tags, tid)
		}
	}
	if err := rows.Err(); err != nil {
		log.Printf("[WARN] getDocTags cursor error for doc %d: %v", docID, err)
	}
	if tags == nil {
		tags = []int{}
	}
	return tags
}

func (h *DocumentsHandler) getDocNotes(docID int) []models.DocumentNote {
	rows, err := h.db.Query("SELECT id, note, created, user_id FROM document_notes WHERE document_id = ? ORDER BY created ASC", docID)
	if err != nil {
		return []models.DocumentNote{}
	}
	defer rows.Close()

	var notes []models.DocumentNote
	for rows.Next() {
		var n models.DocumentNote
		var uid sql.NullInt64
		if err := rows.Scan(&n.ID, &n.Note, &n.Created, &uid); err == nil {
			if uid.Valid {
				u := int(uid.Int64)
				n.User = &u
			}
			notes = append(notes, n)
		}
	}
	if err := rows.Err(); err != nil {
		log.Printf("[WARN] getDocNotes cursor error for doc %d: %v", docID, err)
	}
	if notes == nil {
		notes = []models.DocumentNote{}
	}
	return notes
}

func (h *DocumentsHandler) getDocCustomFields(docID int) []models.DocumentCustomFieldValue {
	rows, err := h.db.Query("SELECT field_id, value_text FROM document_custom_fields WHERE document_id = ?", docID)
	if err != nil {
		return []models.DocumentCustomFieldValue{}
	}
	defer rows.Close()

	var cfs []models.DocumentCustomFieldValue
	for rows.Next() {
		var cf models.DocumentCustomFieldValue
		var valStr string
		if err := rows.Scan(&cf.Field, &valStr); err == nil {
			cf.Value = valStr
			cfs = append(cfs, cf)
		}
	}
	if err := rows.Err(); err != nil {
		log.Printf("[WARN] getDocCustomFields cursor error for doc %d: %v", docID, err)
	}
	if cfs == nil {
		cfs = []models.DocumentCustomFieldValue{}
	}
	return cfs
}

func sanitizeFileExt(name string) string {
	ext := strings.ToLower(filepath.Ext(name))
	var sb strings.Builder
	for _, r := range ext {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '.' {
			sb.WriteRune(r)
		}
	}
	res := sb.String()
	if len(res) > 10 || !strings.HasPrefix(res, ".") {
		return ".pdf"
	}
	return res
}

func isSafeInlineMime(mimeType string) bool {
	m := strings.ToLower(strings.TrimSpace(strings.Split(mimeType, ";")[0]))
	if m == "application/pdf" || m == "text/plain" {
		return true
	}
	if strings.HasPrefix(m, "image/") && m != "image/svg+xml" {
		return true
	}
	return false
}

func (h *DocumentsHandler) getBestFilePath(docID int, forceOriginal bool) (string, string, error) {
	var origName, mimeType string
	var archFileName sql.NullString
	err := h.db.QueryRow("SELECT original_filename, mime_type, archive_filename FROM documents WHERE id = ?", docID).Scan(&origName, &mimeType, &archFileName)
	if err != nil {
		return "", "", err
	}

	cleanMedia := filepath.Clean(h.cfg.MediaDir)

	if !forceOriginal && archFileName.Valid && archFileName.String != "" {
		cleanArch := filepath.Base(archFileName.String)
		archivePath := filepath.Join(cleanMedia, "documents", "archive", cleanArch)
		if strings.HasPrefix(filepath.Clean(archivePath), cleanMedia) {
			if _, err := os.Stat(archivePath); err == nil {
				return archivePath, "application/pdf", nil
			}
		}
	}

	ext := sanitizeFileExt(origName)
	path := filepath.Join(cleanMedia, "documents", "originals", fmt.Sprintf("%07d%s", docID, ext))
	if !strings.HasPrefix(filepath.Clean(path), cleanMedia) {
		return "", "", fmt.Errorf("invalid file path")
	}
	return path, mimeType, nil
}

func (h *DocumentsHandler) getOriginalFilePath(docID int) (string, string, error) {
	var origName, mimeType string
	err := h.db.QueryRow("SELECT original_filename, mime_type FROM documents WHERE id = ?", docID).Scan(&origName, &mimeType)
	if err != nil {
		return "", "", err
	}
	cleanMedia := filepath.Clean(h.cfg.MediaDir)
	ext := sanitizeFileExt(origName)
	path := filepath.Join(cleanMedia, "documents", "originals", fmt.Sprintf("%07d%s", docID, ext))
	if !strings.HasPrefix(filepath.Clean(path), cleanMedia) {
		return "", "", fmt.Errorf("invalid file path")
	}
	return path, mimeType, nil
}

// SystemIntegrityCheck scans all stored documents to detect bit-rot, missing files or silent disk corruption
func (h *DocumentsHandler) SystemIntegrityCheck(w http.ResponseWriter, r *http.Request) {
	if !requireSuperuser(w, r) {
		return
	}
	rows, err := h.db.Query("SELECT id, title, original_filename, checksum, is_vault FROM documents WHERE deleted_at IS NULL ORDER BY id ASC")
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	defer rows.Close()

	type IntegrityDetail struct {
		DocumentID int    `json:"document_id"`
		Title      string `json:"title"`
		FileName   string `json:"file_name"`
		Status     string `json:"status"` // "OK", "CORRUPTED", "MISSING"
		Detail     string `json:"detail,omitempty"`
	}

	var results []IntegrityDetail
	totalChecked := 0
	corruptedCount := 0
	missingCount := 0

	for rows.Next() {
		var id, isVault int
		var title, origName, checksum string
		if err := rows.Scan(&id, &title, &origName, &checksum, &isVault); err != nil {
			continue
		}
		totalChecked++

		filePath, _, err := h.getOriginalFilePath(id)
		if err != nil || filePath == "" {
			missingCount++
			results = append(results, IntegrityDetail{
				DocumentID: id,
				Title:      title,
				FileName:   origName,
				Status:     "MISSING",
				Detail:     "Original file not found on disk",
			})
			continue
		}

		if _, err := os.Stat(filePath); os.IsNotExist(err) {
			missingCount++
			results = append(results, IntegrityDetail{
				DocumentID: id,
				Title:      title,
				FileName:   origName,
				Status:     "MISSING",
				Detail:     "File missing from originals directory",
			})
			continue
		}

		var valid bool
		if isVault == 1 {
			if h.vm == nil || !h.vm.IsUnlocked() {
				results = append(results, IntegrityDetail{
					DocumentID: id,
					Title:      title,
					FileName:   origName,
					Status:     "LOCKED",
					Detail:     "Vault is locked; unlock vault to verify cryptographic integrity",
				})
				continue
			}
			vmek, vErr := h.vm.GetActiveVMEK()
			if vErr != nil {
				valid = false
				err = vErr
			} else {
				valid, err = crypto.VerifyVaultFileIntegrity(filePath, checksum, vmek)
			}
		} else {
			valid, err = crypto.VerifyFileIntegrity(filePath, checksum, h.cfg.EncryptionKey)
		}
		if err != nil || !valid {
			corruptedCount++
			results = append(results, IntegrityDetail{
				DocumentID: id,
				Title:      title,
				FileName:   origName,
				Status:     "CORRUPTED",
				Detail:     "Checksum verification failed (potential bit rot or unauthorized tampering)",
			})
		} else {
			results = append(results, IntegrityDetail{
				DocumentID: id,
				Title:      title,
				FileName:   origName,
				Status:     "OK",
			})
		}
	}

	resp := map[string]interface{}{
		"healthy":         corruptedCount == 0 && missingCount == 0,
		"total_checked":   totalChecked,
		"corrupted_count": corruptedCount,
		"missing_count":   missingCount,
		"results":         results,
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(resp)
}

// SystemBackup creates a frozen atomic snapshot of SQLite WAL and streams a zip archive
func (h *DocumentsHandler) SystemBackup(w http.ResponseWriter, r *http.Request) {
	user := GetUserFromContext(r.Context())
	if user != nil && !user.IsSuperuser {
		http.Error(w, `{"detail": "Only superusers can initiate system backups"}`, http.StatusForbidden)
		return
	}

	tmpSnapshot, err := os.CreateTemp("", "paperless-snapshot-*.db")
	if err != nil {
		http.Error(w, "Failed to create temporary backup file: "+err.Error(), http.StatusInternalServerError)
		return
	}
	snapshotPath := tmpSnapshot.Name()
	_ = tmpSnapshot.Close()
	defer os.Remove(snapshotPath)

	// Perform SQLite online backup using VACUUM INTO (guaranteed 100% atomic & consistent)
	if err := h.db.BackupTo(snapshotPath); err != nil {
		http.Error(w, "SQLite online backup failed: "+err.Error(), http.StatusInternalServerError)
		return
	}

	nowStr := time.Now().Format("2006-01-02-150405")
	backupFileName := fmt.Sprintf("paperless-backup-%s.zip", nowStr)

	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, backupFileName))

	zipWriter := zip.NewWriter(w)
	defer zipWriter.Close()

	// 1. Add database snapshot to zip
	dbFile, err := os.Open(snapshotPath)
	if err != nil {
		log.Printf("[ERROR] SystemBackup failed opening DB snapshot: %v", err)
		return
	}
	entryWriter, err := zipWriter.Create("paperless.db")
	if err != nil {
		_ = dbFile.Close()
		log.Printf("[ERROR] SystemBackup failed creating DB entry in zip: %v", err)
		return
	}
	_, _ = io.Copy(entryWriter, dbFile)
	_ = dbFile.Close()

	// 2. Include recovery instructions regarding encryption-at-rest keys
	if readmeEntry, err := zipWriter.Create("BACKUP_README.txt"); err == nil {
		_, _ = io.WriteString(readmeEntry, "paperless-go Backup Archive\n"+
			"Contains: paperless.db (SQLite VACUUM INTO snapshot), documents/originals/, documents/archive/, documents/thumbnails/.\n"+
			"IMPORTANT: If PAPERLESS_ENCRYPTION_AT_REST=true, keep a separate offline copy of data/.secret_key or PAPERLESS_ENCRYPTION_KEY.\n"+
			"Vault-encrypted documents (PPLX:VAULT:1) require your Vault Master Password or Emergency Recovery Key to decrypt.\n")
	}

	// 3. Add originals, archive, and thumbnails directories
	for _, sub := range []string{"originals", "archive", "thumbnails"} {
		subDir := filepath.Join(h.cfg.MediaDir, "documents", sub)
		if _, statErr := os.Stat(subDir); os.IsNotExist(statErr) {
			continue
		}
		walkErr := filepath.Walk(subDir, func(path string, info os.FileInfo, err error) error {
			if err != nil {
				return err
			}
			if info.IsDir() {
				return nil
			}
			rel, err := filepath.Rel(h.cfg.MediaDir, path)
			if err != nil {
				return err
			}
			entry, err := zipWriter.Create(filepath.ToSlash(rel))
			if err != nil {
				return err
			}
			f, err := os.Open(path)
			if err != nil {
				return err
			}
			defer f.Close()
			_, err = io.Copy(entry, f)
			return err
		})
		if walkErr != nil {
			log.Printf("[ERROR] SystemBackup error walking %s: %v", subDir, walkErr)
		}
	}
}

// EmailDocuments (/api/documents/email/ and /api/documents/email_documents/)
func (h *DocumentsHandler) EmailDocuments(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Documents         []int  `json:"documents"`
		Addresses         string `json:"addresses"`
		Subject           string `json:"subject"`
		Message           string `json:"message"`
		UseArchiveVersion bool   `json:"use_archive_version"`
	}
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	h.sendDocumentsEmail(w, r, input.Documents, input.Addresses, input.Subject, input.Message, input.UseArchiveVersion)
}

// EmailDocument (/api/documents/{id}/email/ and /api/documents/{id}/email_document/)
func (h *DocumentsHandler) EmailDocument(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.Atoi(chi.URLParam(r, "id"))
	var input struct {
		Addresses         string `json:"addresses"`
		Subject           string `json:"subject"`
		Message           string `json:"message"`
		UseArchiveVersion bool   `json:"use_archive_version"`
	}
	_ = json.NewDecoder(r.Body).Decode(&input)
	h.sendDocumentsEmail(w, r, []int{id}, input.Addresses, input.Subject, input.Message, input.UseArchiveVersion)
}

func (h *DocumentsHandler) sendDocumentsEmail(w http.ResponseWriter, r *http.Request, docIDs []int, addresses, subject, message string, useArchive bool) {
	if h.cfg == nil || strings.TrimSpace(h.cfg.SMTPHost) == "" {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusNotImplemented)
		_ = json.NewEncoder(w).Encode(map[string]string{
			"detail": "SMTP is not configured on this server (set PAPERLESS_SMTP_HOST).",
		})
		return
	}
	user := GetUserFromContext(r.Context())
	for _, id := range docIDs {
		exists, allowed := h.checkDocumentAccess(r, id)
		if !exists || !allowed {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusForbidden)
			_, _ = w.Write([]byte(`{"detail": "Insufficient permissions"}`))
			return
		}
	}
	if h.hasLockedVaultDoc(docIDs, user) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusLocked)
		_, _ = w.Write([]byte(`{"detail": "One or more documents are in the locked vault."}`))
		return
	}

	var recipients []string
	for _, addr := range strings.Split(addresses, ",") {
		if trimmed := strings.TrimSpace(addr); trimmed != "" {
			recipients = append(recipients, trimmed)
		}
	}
	if len(recipients) == 0 {
		http.Error(w, `{"detail": "At least one recipient address is required."}`, http.StatusBadRequest)
		return
	}

	var attachments []mail.Attachment
	for _, id := range docIDs {
		filePath, mimeType, err := h.getBestFilePath(id, !useArchive)
		if err != nil {
			continue
		}
		var isVault int
		var origName string
		_ = h.db.QueryRow("SELECT is_vault, original_filename FROM documents WHERE id = ?", id).Scan(&isVault, &origName)
		var stream io.ReadCloser
		if isVault == 1 && h.vm != nil {
			stream, err = h.vm.OpenDecryptedStream(filePath)
		} else {
			stream, err = crypto.OpenDecryptedStream(filePath, h.cfg.EncryptionKey)
		}
		if err != nil {
			continue
		}
		data, readErr := io.ReadAll(stream)
		_ = stream.Close()
		if readErr != nil {
			continue
		}
		if origName == "" {
			origName = filepath.Base(filePath)
		}
		attachments = append(attachments, mail.Attachment{
			Filename: origName,
			MimeType: mimeType,
			Data:     data,
		})
	}

	smtpCfg := mail.SMTPConfig{
		Host:     h.cfg.SMTPHost,
		Port:     h.cfg.SMTPPort,
		Username: h.cfg.SMTPUser,
		Password: h.cfg.SMTPPassword,
		From:     h.cfg.SMTPFrom,
		UseTLS:   h.cfg.SMTPUseTLS,
	}
	if err := mail.SendEmail(smtpCfg, recipients, subject, message, attachments); err != nil {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadGateway)
		_ = json.NewEncoder(w).Encode(map[string]string{
			"detail": "Failed to send email: " + err.Error(),
		})
		return
	}

	var uID *int
	if user != nil {
		uID = &user.ID
	}
	for _, id := range docIDs {
		h.logHistory(id, "email", map[string]interface{}{"to": addresses, "subject": subject}, uID)
		_, _ = h.db.Exec(`
			INSERT INTO processed_mail (account_id, folder, uid, subject, status, error, received, processed, owner_id)
			VALUES (NULL, 'SENT', ?, ?, 'SUCCESS', '', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP, ?)
		`, fmt.Sprintf("doc-%d", id), subject, uID)
	}

	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write([]byte(`{"message": "Email sent", "result": "OK"}`))
}
