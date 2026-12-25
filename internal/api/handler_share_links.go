package api

import (
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"paperless-go/internal/config"
	"paperless-go/internal/crypto"
	"paperless-go/internal/database"
	"paperless-go/internal/models"
)

type ShareLinksHandler struct {
	db  *database.DB
	cfg *config.Config
}

func NewShareLinksHandler(db *database.DB, cfg *config.Config) *ShareLinksHandler {
	return &ShareLinksHandler{
		db:  db,
		cfg: cfg,
	}
}

// List returns a paginated list of share links (supports ?document={id}&ordering={field})
func (h *ShareLinksHandler) List(w http.ResponseWriter, r *http.Request) {
	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	if page < 1 {
		page = 1
	}
	pageSize, _ := strconv.Atoi(r.URL.Query().Get("page_size"))
	if pageSize < 1 {
		pageSize = 25
	}
	offset := (page - 1) * pageSize

	user := GetUserFromContext(r.Context())
	var conditions []string
	var args []interface{}

	// Multi-user object permissions
	if user != nil && !user.IsSuperuser {
		conditions = append(conditions, "(d.owner_id IS NULL OR d.owner_id = ?)")
		args = append(args, user.ID)
	}

	// Filter by document ID
	if docFilter := r.URL.Query().Get("document"); docFilter != "" {
		if docID, err := strconv.Atoi(docFilter); err == nil {
			conditions = append(conditions, "sl.document_id = ?")
			args = append(args, docID)
		}
	}

	whereClause := ""
	if len(conditions) > 0 {
		whereClause = "WHERE " + strings.Join(conditions, " AND ")
	}

	// Count total
	countQuery := fmt.Sprintf("SELECT COUNT(*) FROM share_links sl JOIN documents d ON sl.document_id = d.id %s", whereClause)
	var total int
	_ = h.db.QueryRow(countQuery, args...).Scan(&total)

	// Ordering
	ordering := r.URL.Query().Get("ordering")
	orderClause := "ORDER BY sl.created DESC"
	switch ordering {
	case "created":
		orderClause = "ORDER BY sl.created ASC"
	case "-created":
		orderClause = "ORDER BY sl.created DESC"
	case "expiration":
		orderClause = "ORDER BY sl.expiration ASC"
	case "-expiration":
		orderClause = "ORDER BY sl.expiration DESC"
	case "document__title":
		orderClause = "ORDER BY d.title ASC"
	case "-document__title":
		orderClause = "ORDER BY d.title DESC"
	}

	dataQuery := fmt.Sprintf(`
		SELECT sl.id, sl.created, sl.expiration, sl.slug, sl.document_id, d.title, sl.file_format
		FROM share_links sl
		JOIN documents d ON sl.document_id = d.id
		%s
		%s
		LIMIT ? OFFSET ?
	`, whereClause, orderClause)

	queryArgs := append(args, pageSize, offset)
	rows, err := h.db.Query(dataQuery, queryArgs...)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	defer rows.Close()

	results := make([]models.ShareLink, 0)
	allIDs := make([]int, 0)
	for rows.Next() {
		var sl models.ShareLink
		var exp *time.Time
		if err := rows.Scan(&sl.ID, &sl.Created, &exp, &sl.Slug, &sl.Document, &sl.DocumentTitle, &sl.FileFormat); err != nil {
			continue
		}
		sl.Expiration = exp
		sl.FileVersion = sl.FileFormat
		results = append(results, sl)
		allIDs = append(allIDs, sl.ID)
	}
	if err := rows.Err(); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(models.PaginatedResponse{
		Count:    total,
		All:      allIDs,
		Results:  results,
		Next:     nil,
		Previous: nil,
	})
}

// GetForDocument returns all share links specifically for one document
func (h *ShareLinksHandler) GetForDocument(w http.ResponseWriter, r *http.Request) {
	docID, err := strconv.Atoi(chi.URLParam(r, "id"))
	if err != nil {
		http.NotFound(w, r)
		return
	}

	user := GetUserFromContext(r.Context())
	var ownerID *int
	var title string
	err = h.db.QueryRow("SELECT owner_id, title FROM documents WHERE id = ? AND deleted_at IS NULL", docID).Scan(&ownerID, &title)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	if user != nil && !user.IsSuperuser && ownerID != nil && *ownerID != user.ID {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`{"detail": "You do not have permission to access this document."}`))
		return
	}

	rows, err := h.db.Query(`
		SELECT id, created, expiration, slug, file_format
		FROM share_links
		WHERE document_id = ?
		ORDER BY created DESC
	`, docID)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	defer rows.Close()

	links := make([]models.ShareLink, 0)
	for rows.Next() {
		var sl models.ShareLink
		var exp *time.Time
		if err := rows.Scan(&sl.ID, &sl.Created, &exp, &sl.Slug, &sl.FileFormat); err != nil {
			continue
		}
		sl.Document = docID
		sl.DocumentTitle = title
		sl.Expiration = exp
		sl.FileVersion = sl.FileFormat
		links = append(links, sl)
	}
	if err := rows.Err(); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(links)
}

// Create creates a new share link for a document
func (h *ShareLinksHandler) Create(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Document    int        `json:"document"`
		FileVersion string     `json:"file_version"`
		FileFormat  string     `json:"file_format"`
		Expiration  *time.Time `json:"expiration"`
	}

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid request body: "+err.Error(), http.StatusBadRequest)
		return
	}

	if req.Document <= 0 {
		http.Error(w, `{"document": ["This field is required."]}`, http.StatusBadRequest)
		return
	}

	fileFormat := req.FileVersion
	if fileFormat == "" {
		fileFormat = req.FileFormat
	}
	if fileFormat == "" {
		fileFormat = "archive"
	}

	user := GetUserFromContext(r.Context())
	var ownerID *int
	var title string
	err := h.db.QueryRow("SELECT owner_id, title FROM documents WHERE id = ? AND deleted_at IS NULL", req.Document).Scan(&ownerID, &title)
	if err != nil {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string][]string{"document": {"Invalid document ID."}})
		return
	}
	if user != nil && !user.IsSuperuser && ownerID != nil && *ownerID != user.ID {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`{"detail": "You do not have permission to share this document."}`))
		return
	}

	// Generate secure 40-character hexadecimal slug
	b := make([]byte, 20)
	_, _ = rand.Read(b)
	slug := hex.EncodeToString(b)

	res, err := h.db.Exec(`
		INSERT INTO share_links (document_id, slug, expiration, file_format)
		VALUES (?, ?, ?, ?)
	`, req.Document, slug, req.Expiration, fileFormat)
	if err != nil {
		http.Error(w, "Failed to create share link: "+err.Error(), http.StatusInternalServerError)
		return
	}

	linkID64, _ := res.LastInsertId()
	linkID := int(linkID64)

	var created time.Time
	_ = h.db.QueryRow("SELECT created FROM share_links WHERE id = ?", linkID).Scan(&created)

	sl := models.ShareLink{
		ID:            linkID,
		Created:       created,
		Expiration:    req.Expiration,
		Slug:          slug,
		Document:      req.Document,
		DocumentTitle: title,
		FileVersion:   fileFormat,
		FileFormat:    fileFormat,
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(sl)
}

// Get returns details for a single share link
func (h *ShareLinksHandler) Get(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(chi.URLParam(r, "id"))
	if err != nil {
		http.NotFound(w, r)
		return
	}

	var sl models.ShareLink
	var exp *time.Time
	var ownerID *int
	err = h.db.QueryRow(`
		SELECT sl.id, sl.created, sl.expiration, sl.slug, sl.document_id, d.title, sl.file_format, d.owner_id
		FROM share_links sl
		JOIN documents d ON sl.document_id = d.id
		WHERE sl.id = ?
	`, id).Scan(&sl.ID, &sl.Created, &exp, &sl.Slug, &sl.Document, &sl.DocumentTitle, &sl.FileFormat, &ownerID)
	if err != nil {
		http.NotFound(w, r)
		return
	}

	user := GetUserFromContext(r.Context())
	if user != nil && !user.IsSuperuser && ownerID != nil && *ownerID != user.ID {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`{"detail": "You do not have permission to access this share link."}`))
		return
	}

	sl.Expiration = exp
	sl.FileVersion = sl.FileFormat

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(sl)
}

// Delete removes a share link
func (h *ShareLinksHandler) Delete(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(chi.URLParam(r, "id"))
	if err != nil {
		http.NotFound(w, r)
		return
	}

	var ownerID *int
	err = h.db.QueryRow(`
		SELECT d.owner_id
		FROM share_links sl
		JOIN documents d ON sl.document_id = d.id
		WHERE sl.id = ?
	`, id).Scan(&ownerID)
	if err != nil {
		http.NotFound(w, r)
		return
	}

	user := GetUserFromContext(r.Context())
	if user != nil && !user.IsSuperuser && ownerID != nil && *ownerID != user.ID {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`{"detail": "You do not have permission to delete this share link."}`))
		return
	}

	_, _ = h.db.Exec("DELETE FROM share_links WHERE id = ?", id)
	w.WriteHeader(http.StatusNoContent)
}

func formatFileSize(bytes int64) string {
	const unit = 1024
	if bytes < unit {
		return fmt.Sprintf("%d B", bytes)
	}
	div, exp := int64(unit), 0
	for n := bytes / unit; n >= unit; n /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %cB", float64(bytes)/float64(div), "KMGTPE"[exp])
}

func sanitizeShareExt(name string) string {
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

// PublicAccess streams the shared document or renders an elegant landing page for browser visits
func (h *ShareLinksHandler) PublicAccess(w http.ResponseWriter, r *http.Request) {
	slug := chi.URLParam(r, "slug")
	if slug == "" {
		http.NotFound(w, r)
		return
	}
	var linkID, docID, isVault int
	var exp *time.Time
	var fileFormat, title, origName string
	var archName, mimeType *string
	err := h.db.QueryRow(`
		SELECT sl.id, sl.expiration, sl.file_format, d.id, d.title, d.original_filename, d.archive_filename, d.mime_type, d.is_vault
		FROM share_links sl
		JOIN documents d ON sl.document_id = d.id
		WHERE sl.slug = ? AND d.deleted_at IS NULL
	`, slug).Scan(&linkID, &exp, &fileFormat, &docID, &title, &origName, &archName, &mimeType, &isVault)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	if isVault == 1 {
		http.Error(w, "Shared document is protected by the secure vault.", http.StatusLocked)
		return
	}
	ps := getPortalStrings(r)
	isHtmlClient := strings.Contains(r.Header.Get("Accept"), "text/html")
	if exp != nil && time.Now().After(*exp) {
		if isHtmlClient {
			renderPortalTemplate(w, http.StatusGone, "error.html", struct {
				S              PortalStrings
				Code           string
				Heading        string
				Message        string
				ShowHomeButton bool
			}{S: ps, Heading: ps.ShareExpired, Message: ps.ShareExpiredMsg})
		} else {
			http.Error(w, "This share link has expired.", http.StatusGone)
		}
		return
	}
	cleanMedia := filepath.Clean(h.cfg.MediaDir)
	ext := sanitizeShareExt(origName)
	origPath := filepath.Join(cleanMedia, "documents", "originals", fmt.Sprintf("%07d%s", docID, ext))
	targetPath := origPath
	targetMime := "application/octet-stream"
	if mimeType != nil && *mimeType != "" {
		targetMime = *mimeType
	}
	downloadName := origName
	if (fileFormat == "archive" || strings.ToLower(fileFormat) == "pdf") && archName != nil && *archName != "" {
		archPath := filepath.Join(cleanMedia, "documents", "archive", fmt.Sprintf("%07d.pdf", docID))
		if strings.HasPrefix(filepath.Clean(archPath), cleanMedia+string(os.PathSeparator)) {
			if _, err := os.Stat(archPath); err == nil {
				targetPath = archPath
				targetMime = "application/pdf"
				downloadName = title + ".pdf"
			}
		}
	}
	if !strings.HasPrefix(filepath.Clean(targetPath), cleanMedia+string(os.PathSeparator)) {
		http.NotFound(w, r)
		return
	}
	info, err := os.Stat(targetPath)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	isDownload := r.URL.Query().Get("download") == "true" || r.URL.Query().Get("download") == "1"
	isRaw := r.URL.Query().Get("raw") == "true" || r.URL.Query().Get("raw") == "1"
	if isDownload || isRaw || !isHtmlClient {
		encKey := ""
		if h.cfg != nil {
			encKey = h.cfg.EncryptionKey
		}
		stream, err := crypto.OpenDecryptedStream(targetPath, encKey)
		if err != nil {
			http.Error(w, "Failed to read shared document", http.StatusInternalServerError)
			return
		}
		defer stream.Close()
		safeName := strings.NewReplacer(`"`, "_", "\r", "", "\n", "").Replace(filepath.Base(downloadName))
		w.Header().Set("Content-Type", targetMime)
		w.Header().Set("X-Content-Type-Options", "nosniff")
		if isDownload || !isSafeInlineMime(targetMime) {
			w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, safeName))
		} else {
			w.Header().Set("Content-Disposition", fmt.Sprintf(`inline; filename="%s"`, safeName))
		}
		_, _ = io.Copy(w, stream)
		return
	}
	expText := ps.ShareNoExp
	if exp != nil {
		expText = ps.ShareExpiresOn + " " + exp.Format("2006-01-02")
	}
	renderPortalTemplate(w, http.StatusOK, "share.html", struct {
		S              PortalStrings
		Title          string
		DownloadName   string
		FileExt        string
		FileSize       string
		ExpirationText string
		IsPDF          bool
		IsImage        bool
	}{
		S:              ps,
		Title:          title,
		DownloadName:   downloadName,
		FileExt:        strings.ToUpper(strings.TrimPrefix(ext, ".")),
		FileSize:       formatFileSize(info.Size()),
		ExpirationText: expText,
		IsPDF:          targetMime == "application/pdf",
		IsImage:        strings.HasPrefix(targetMime, "image/"),
	})
}

// Share Link Bundles (/api/share_link_bundles/)

func (h *ShareLinksHandler) ListBundles(w http.ResponseWriter, r *http.Request) {
	user := GetUserFromContext(r.Context())
	var whereClause string
	var args []interface{}
	if user != nil && !user.IsSuperuser {
		whereClause = "WHERE (owner_id IS NULL OR owner_id = ?)"
		args = append(args, user.ID)
	}

	rows, err := h.db.Query(fmt.Sprintf(`
		SELECT id, slug, description, expiration, file_version, created, owner_id
		FROM share_link_bundles
		%s
		ORDER BY created DESC
	`, whereClause), args...)
	if err != nil {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(models.PaginatedResponse{Count: 0, Results: []models.ShareLinkBundle{}})
		return
	}
	defer rows.Close()

	var results []models.ShareLinkBundle
	var allIDs []int
	for rows.Next() {
		var b models.ShareLinkBundle
		var exp sql.NullTime
		var owner sql.NullInt64
		if err := rows.Scan(&b.ID, &b.Slug, &b.Description, &exp, &b.FileVersion, &b.Created, &owner); err == nil {
			if exp.Valid {
				b.Expiration = &exp.Time
			}
			if owner.Valid {
				v := int(owner.Int64)
				b.Owner = &v
			}
			docRows, err := h.db.Query("SELECT document_id FROM share_link_bundle_items WHERE bundle_id = ?", b.ID)
			if err == nil {
				for docRows.Next() {
					var docID int
					if err := docRows.Scan(&docID); err == nil {
						b.Documents = append(b.Documents, docID)
					}
				}
				docRows.Close()
			}
			if b.Documents == nil {
				b.Documents = []int{}
			}
			b.DocumentCount = len(b.Documents)
			results = append(results, b)
			allIDs = append(allIDs, b.ID)
		}
	}
	if results == nil {
		results = []models.ShareLinkBundle{}
		allIDs = []int{}
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(models.PaginatedResponse{
		Count:   len(results),
		All:     allIDs,
		Results: results,
	})
}

func (h *ShareLinksHandler) GetBundle(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.Atoi(chi.URLParam(r, "id"))
	var b models.ShareLinkBundle
	var exp sql.NullTime
	var owner sql.NullInt64
	err := h.db.QueryRow(`
		SELECT id, slug, description, expiration, file_version, created, owner_id
		FROM share_link_bundles WHERE id = ?
	`, id).Scan(&b.ID, &b.Slug, &b.Description, &exp, &b.FileVersion, &b.Created, &owner)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	if exp.Valid {
		b.Expiration = &exp.Time
	}
	if owner.Valid {
		v := int(owner.Int64)
		b.Owner = &v
	}
	user := GetUserFromContext(r.Context())
	if user != nil && !user.IsSuperuser && b.Owner != nil && *b.Owner != user.ID {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`{"detail": "You do not have permission to access this bundle."}`))
		return
	}
	docRows, err := h.db.Query("SELECT document_id FROM share_link_bundle_items WHERE bundle_id = ?", b.ID)
	if err == nil {
		for docRows.Next() {
			var docID int
			if err := docRows.Scan(&docID); err == nil {
				b.Documents = append(b.Documents, docID)
			}
		}
		docRows.Close()
	}
	if b.Documents == nil {
		b.Documents = []int{}
	}
	b.DocumentCount = len(b.Documents)
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(b)
}

func (h *ShareLinksHandler) CreateBundle(w http.ResponseWriter, r *http.Request) {
	var input struct {
		DocumentIDs    []int  `json:"document_ids"`
		FileVersion    string `json:"file_version"`
		ExpirationDays *int   `json:"expiration_days"`
		Description    string `json:"description"`
	}
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if input.FileVersion == "" {
		input.FileVersion = "original"
	}

	slugBytes := make([]byte, 16)
	_, _ = rand.Read(slugBytes)
	slug := hex.EncodeToString(slugBytes)

	var expiration *time.Time
	if input.ExpirationDays != nil && *input.ExpirationDays > 0 {
		exp := time.Now().AddDate(0, 0, *input.ExpirationDays)
		expiration = &exp
	}

	user := GetUserFromContext(r.Context())
	if user != nil && !user.IsSuperuser {
		for _, docID := range input.DocumentIDs {
			var docOwner sql.NullInt64
			if err := h.db.QueryRow("SELECT owner_id FROM documents WHERE id = ? AND deleted_at IS NULL", docID).Scan(&docOwner); err != nil {
				http.Error(w, `{"detail": "Invalid document ID."}`, http.StatusBadRequest)
				return
			}
			if docOwner.Valid && int(docOwner.Int64) != user.ID {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusForbidden)
				_, _ = w.Write([]byte(`{"detail": "You do not have permission to share one or more selected documents."}`))
				return
			}
		}
	}
	var ownerID *int
	if user != nil {
		ownerID = &user.ID
	}

	res, err := h.db.Exec(`
		INSERT INTO share_link_bundles (slug, description, expiration, file_version, created, owner_id)
		VALUES (?, ?, ?, ?, CURRENT_TIMESTAMP, ?)
	`, slug, input.Description, expiration, input.FileVersion, ownerID)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	bundleID, _ := res.LastInsertId()

	for _, docID := range input.DocumentIDs {
		_, _ = h.db.Exec("INSERT OR IGNORE INTO share_link_bundle_items (bundle_id, document_id) VALUES (?, ?)", bundleID, docID)
	}

	var createdBundle models.ShareLinkBundle
	createdBundle.ID = int(bundleID)
	createdBundle.Slug = slug
	createdBundle.Description = input.Description
	createdBundle.Expiration = expiration
	createdBundle.FileVersion = input.FileVersion
	createdBundle.Created = time.Now()
	createdBundle.Owner = ownerID
	createdBundle.Documents = input.DocumentIDs
	createdBundle.DocumentCount = len(input.DocumentIDs)

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(createdBundle)
}

func (h *ShareLinksHandler) DeleteBundle(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.Atoi(chi.URLParam(r, "id"))
	var ownerID sql.NullInt64
	if err := h.db.QueryRow("SELECT owner_id FROM share_link_bundles WHERE id = ?", id).Scan(&ownerID); err != nil {
		http.NotFound(w, r)
		return
	}
	user := GetUserFromContext(r.Context())
	if user != nil && !user.IsSuperuser && ownerID.Valid && int(ownerID.Int64) != user.ID {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`{"detail": "You do not have permission to delete this bundle."}`))
		return
	}
	_, _ = h.db.Exec("DELETE FROM share_link_bundles WHERE id = ?", id)
	w.WriteHeader(http.StatusNoContent)
}

