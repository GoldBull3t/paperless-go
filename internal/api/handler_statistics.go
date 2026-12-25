package api

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"runtime"
	"strings"

	"paperless-go/internal/compress"
	"paperless-go/internal/database"
	"paperless-go/internal/models"
)

type StatisticsHandler struct {
	db *database.DB
}

func NewStatisticsHandler(db *database.DB) *StatisticsHandler {
	return &StatisticsHandler{db: db}
}

func (h *StatisticsHandler) Get(w http.ResponseWriter, r *http.Request) {
	var totalDocs, inboxDocs, charCount int
	var tagCount, corrCount, docTypeCount, storPathCount int
	var inboxTagID sql.NullInt64
	var maxASN sql.NullInt64

	user := GetUserFromContext(r.Context())
	docScope := "deleted_at IS NULL"
	var docArgs []interface{}
	if user != nil && !user.IsSuperuser {
		docScope += " AND (owner_id IS NULL OR owner_id = ?)"
		docArgs = append(docArgs, user.ID)
	}

	_ = h.db.QueryRow("SELECT COUNT(*) FROM documents WHERE "+docScope, docArgs...).Scan(&totalDocs)
	_ = h.db.QueryRow("SELECT id FROM tags WHERE is_inbox_tag = 1 LIMIT 1").Scan(&inboxTagID)
	_ = h.db.QueryRow("SELECT COUNT(*) FROM tags").Scan(&tagCount)
	_ = h.db.QueryRow("SELECT COUNT(*) FROM correspondents").Scan(&corrCount)
	_ = h.db.QueryRow("SELECT COUNT(*) FROM document_types").Scan(&docTypeCount)
	_ = h.db.QueryRow("SELECT COUNT(*) FROM storage_paths").Scan(&storPathCount)
	_ = h.db.QueryRow("SELECT MAX(archive_serial_number) FROM documents WHERE "+docScope, docArgs...).Scan(&maxASN)

	var inboxTags []int
	var singleInboxTag *int
	var inboxDocsPtr *int
	if inboxTagID.Valid {
		tagID := int(inboxTagID.Int64)
		singleInboxTag = &tagID
		inboxTags = append(inboxTags, tagID)
		inboxArgs := append([]interface{}{tagID}, docArgs...)
		inboxWhere := "dt.tag_id = ? AND d.deleted_at IS NULL"
		if user != nil && !user.IsSuperuser {
			inboxWhere += " AND (d.owner_id IS NULL OR d.owner_id = ?)"
		}
		_ = h.db.QueryRow(fmt.Sprintf(`
			SELECT COUNT(DISTINCT d.id)
			FROM documents d
			JOIN document_tags dt ON dt.document_id = d.id
			WHERE %s
		`, inboxWhere), inboxArgs...).Scan(&inboxDocs)
		inboxDocsPtr = &inboxDocs
	}
	if inboxTags == nil {
		inboxTags = []int{}
	}

	if cRows, err := h.db.Query("SELECT content FROM documents WHERE "+docScope, docArgs...); err == nil {
		defer cRows.Close()
		for cRows.Next() {
			var raw string
			if err := cRows.Scan(&raw); err == nil {
				if strings.HasPrefix(raw, compress.Prefix) {
					charCount += len([]rune(compress.DecompressText(raw)))
				} else {
					charCount += len([]rune(raw))
				}
			}
		}
	}

	var fileTypeCounts []models.DocumentFileTypeCountItem
	rows, err := h.db.Query("SELECT mime_type, COUNT(*) FROM documents WHERE "+docScope+" GROUP BY mime_type", docArgs...)
	if err == nil {
		defer rows.Close()
		for rows.Next() {
			var item models.DocumentFileTypeCountItem
			if err := rows.Scan(&item.MimeType, &item.MimeTypeCount); err == nil {
				fileTypeCounts = append(fileTypeCounts, item)
			}
		}
		if err := rows.Err(); err != nil {
			log.Printf("[WARN] statistics file type counts cursor error: %v", err)
		}
	}
	if fileTypeCounts == nil {
		fileTypeCounts = []models.DocumentFileTypeCountItem{}
	}

	var currentASN *int
	if maxASN.Valid {
		v := int(maxASN.Int64)
		currentASN = &v
	}

	resp := models.Statistics{
		DocumentsTotal:         totalDocs,
		DocumentsInbox:         inboxDocsPtr,
		InboxTag:               singleInboxTag,
		InboxTags:              inboxTags,
		DocumentFileTypeCounts: fileTypeCounts,
		CharacterCount:         charCount,
		TagCount:               tagCount,
		CorrespondentCount:     corrCount,
		DocumentTypeCount:      docTypeCount,
		StoragePathCount:       storPathCount,
		CurrentASN:             currentASN,
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(resp)
}

func (h *StatisticsHandler) GetStatus(w http.ResponseWriter, r *http.Request) {
	totalDisk, availDisk := getDiskUsage(".")
	latestMigration := "0009_fts_zstd_trigger_guard"
	_ = h.db.QueryRow("SELECT name FROM schema_migrations ORDER BY version DESC LIMIT 1").Scan(&latestMigration)

	dbStatus := "OK"
	var dbErr interface{}
	if err := h.db.Ping(); err != nil {
		dbStatus = "ERROR"
		dbErr = err.Error()
	}

		var lastDocModified string
		_ = h.db.QueryRow("SELECT COALESCE(MAX(modified), '') FROM documents").Scan(&lastDocModified)
		var lastTaskDone string
		_ = h.db.QueryRow("SELECT COALESCE(MAX(date_done), '') FROM tasks WHERE status = 'SUCCESS'").Scan(&lastTaskDone)
		var failedTasks int
		_ = h.db.QueryRow("SELECT COUNT(*) FROM tasks WHERE status = 'FAILURE'").Scan(&failedTasks)
		workerStatus := "OK"
		var workerErr interface{} = nil
		if failedTasks > 0 {
			workerStatus = "WARNING"
			workerErr = fmt.Sprintf("%d failed task(s) recorded", failedTasks)
		}
		var indexLastMod interface{} = nil
		if lastDocModified != "" {
			indexLastMod = lastDocModified
		}
		var lastTaskRun interface{} = nil
		if lastTaskDone != "" {
			lastTaskRun = lastTaskDone
		}

		resp := map[string]interface{}{
			"pngx_version": "3.3.2",
			"server_os":    runtime.GOOS,
			"install_type": "bare-metal",
			"storage": map[string]interface{}{
				"total":     totalDisk,
				"available": availDisk,
			},
			"database": map[string]interface{}{
				"type":   "sqlite",
				"url":    "paperless.db",
				"status": dbStatus,
				"error":  dbErr,
				"migration_status": map[string]interface{}{
					"latest_migration":     latestMigration,
					"unapplied_migrations": []string{},
				},
			},
			"tasks": map[string]interface{}{
				"redis_url":               "embedded",
				"redis_status":            "OK",
				"redis_error":             nil,
				"celery_status":           workerStatus,
				"celery_url":              "embedded",
				"celery_error":            workerErr,
				"index_status":            dbStatus,
				"index_last_modified":     indexLastMod,
				"index_error":             dbErr,
				"classifier_status":       "NOT_CONFIGURED",
				"classifier_last_trained": nil,
				"classifier_error":        nil,
				"sanity_check_status":     dbStatus,
				"sanity_check_last_run":   lastTaskRun,
				"sanity_check_error":      dbErr,
			},
		}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(resp)
}
