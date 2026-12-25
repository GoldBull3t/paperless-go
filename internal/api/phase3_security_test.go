package api

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestPhase3_MetricsRequiresLoopbackOrToken(t *testing.T) {
	router, _, _, adminToken, _ := setupPhase1TestEnv(t)

	// Non-loopback unauthenticated request must be forbidden
	req := httptest.NewRequest("GET", "/metrics", nil)
	req.RemoteAddr = "203.0.113.55:9999"
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("SEC-023 regression: expected 403 for unauthenticated remote /metrics, got %d", rec.Code)
	}

	// Superuser can access from remote
	req = httptest.NewRequest("GET", "/metrics", nil)
	req.RemoteAddr = "203.0.113.55:9999"
	req.Header.Set("Authorization", "Token "+adminToken)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 for superuser /metrics, got %d", rec.Code)
	}

	// When PAPERLESS_METRICS_TOKEN is set, require matching bearer token
	t.Setenv("PAPERLESS_METRICS_TOKEN", "secret-prom-token")
	req = httptest.NewRequest("GET", "/metrics", nil)
	req.RemoteAddr = "127.0.0.1:9999"
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 when PAPERLESS_METRICS_TOKEN set and missing, got %d", rec.Code)
	}

	req = httptest.NewRequest("GET", "/metrics", nil)
	req.RemoteAddr = "203.0.113.55:9999"
	req.Header.Set("Authorization", "Bearer secret-prom-token")
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 with valid PAPERLESS_METRICS_TOKEN, got %d", rec.Code)
	}
}

func TestPhase3_TrashActionBlocksLockedVault(t *testing.T) {
	router, db, _, adminToken, _ := setupPhase1TestEnv(t)

	// Insert soft-deleted vault document
	res, err := db.Exec(`
		INSERT INTO documents (title, content, original_filename, checksum, mime_type, is_vault, deleted_at)
		VALUES ('TrashedVault', 'secret', 'tv.pdf', 'chk-tv-1', 'application/pdf', 1, CURRENT_TIMESTAMP)
	`)
	if err != nil {
		t.Fatal(err)
	}
	docID, _ := res.LastInsertId()

	// Setup and lock vault
	setupBody, _ := json.Marshal(map[string]interface{}{"master_password": "VaultMasterPassword!", "auto_lock_minutes": 15})
	req := httptest.NewRequest("POST", "/api/vault/setup/", bytes.NewReader(setupBody))
	req.Header.Set("Authorization", "Token "+adminToken)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	req = httptest.NewRequest("POST", "/api/vault/lock/", nil)
	req.Header.Set("Authorization", "Token "+adminToken)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	// Emptying trash must return 423 Locked
	body, _ := json.Marshal(map[string]interface{}{"action": "empty", "documents": []int{int(docID)}})
	req = httptest.NewRequest("POST", "/api/trash/", bytes.NewReader(body))
	req.Header.Set("Authorization", "Token "+adminToken)
	req.Header.Set("Content-Type", "application/json")
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusLocked {
		t.Fatalf("BUG-016 regression: expected 423 Locked purging locked vault doc, got %d (%s)", rec.Code, rec.Body.String())
	}
}

func TestPhase3_UISettingsReflectsRealSMTPAndAIFlags(t *testing.T) {
	router, _, _, adminToken, _ := setupPhase1TestEnv(t)

	req := httptest.NewRequest("GET", "/api/ui_settings/", nil)
	req.Header.Set("Authorization", "Token "+adminToken)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	var resp struct {
		Settings map[string]interface{} `json:"settings"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if resp.Settings["email_enabled"] != false {
		t.Errorf("BUG-012 regression: expected email_enabled=false when SMTP unconfigured, got %v", resp.Settings["email_enabled"])
	}
	if resp.Settings["ai_enabled"] != false {
		t.Errorf("BUG-012 regression: expected ai_enabled=false when AI unconfigured, got %v", resp.Settings["ai_enabled"])
	}
}

func TestPhase3_CheckDuplicatePHashRespectsOwnerAndVault(t *testing.T) {
	router, db, _, adminToken, aliceToken := setupPhase1TestEnv(t)

	var adminID int
	_ = db.QueryRow("SELECT id FROM users WHERE username = 'admin'").Scan(&adminID)
	_, err := db.Exec(`
		INSERT INTO documents (title, content, original_filename, checksum, mime_type, owner_id, phash)
		VALUES ('AdminPrivateScan', 'secret', 'scan.png', 'chk-priv-p', 'image/png', ?, 'abcdef0123456789')
	`, adminID)
	if err != nil {
		t.Fatal(err)
	}

	// Alice must NOT learn about admin's private document via pHash duplicate check
	req := httptest.NewRequest("GET", "/api/documents/check_duplicate/?phash=abcdef0123456789", nil)
	req.Header.Set("Authorization", "Token "+aliceToken)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	var out map[string]interface{}
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	if out["duplicate"] != false {
		t.Fatalf("SEC-016 regression: Alice detected admin's private doc via pHash check: %v", out)
	}

	// Admin still sees own duplicate
	req = httptest.NewRequest("GET", "/api/documents/check_duplicate/?phash=abcdef0123456789", nil)
	req.Header.Set("Authorization", "Token "+adminToken)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	if out["duplicate"] != true {
		t.Fatalf("expected admin to see duplicate=true for own pHash, got %v", out)
	}
}

func TestPhase3_TagsGetMatchesListCount(t *testing.T) {
	router, db, _, adminToken, _ := setupPhase1TestEnv(t)

	rTag, _ := db.Exec(`INSERT INTO tags (name, slug) VALUES ('Bills', 'bills')`)
	tagID, _ := rTag.LastInsertId()
	rLive, _ := db.Exec(`INSERT INTO documents (title, content, original_filename, checksum, mime_type) VALUES ('Live', 'a', 'l.pdf', 'c-l', 'application/pdf')`)
	rDel, _ := db.Exec(`INSERT INTO documents (title, content, original_filename, checksum, mime_type, deleted_at) VALUES ('Deleted', 'b', 'd.pdf', 'c-d', 'application/pdf', CURRENT_TIMESTAMP)`)
	liveID, _ := rLive.LastInsertId()
	delID, _ := rDel.LastInsertId()
	_, _ = db.Exec("INSERT INTO document_tags (document_id, tag_id) VALUES (?, ?), (?, ?)", liveID, tagID, delID, tagID)

	req := httptest.NewRequest("GET", fmt.Sprintf("/api/tags/%d/", tagID), nil)
	req.Header.Set("Authorization", "Token "+adminToken)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	var tagResp struct {
		DocumentCount int `json:"document_count"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &tagResp)
	if tagResp.DocumentCount != 1 {
		t.Fatalf("BUG-013 regression: expected document_count=1 (excluding soft-deleted), got %d", tagResp.DocumentCount)
	}
}
