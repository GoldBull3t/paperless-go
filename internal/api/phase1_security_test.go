package api

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"paperless-go/internal/auth"
	"paperless-go/internal/config"
	"paperless-go/internal/consumer"
	"paperless-go/internal/database"
	"paperless-go/internal/queue"
	"paperless-go/internal/vault"
)

func setupPhase1TestEnv(t *testing.T) (http.Handler, *database.DB, *config.Config, string, string) {
	t.Helper()
	tmpDir := t.TempDir()
	dbPath := filepath.Join(tmpDir, "phase1.db")
	db, err := database.Open(dbPath)
	if err != nil {
		t.Fatalf("failed opening DB: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })

	mediaDir := filepath.Join(tmpDir, "media")
	_ = os.MkdirAll(filepath.Join(mediaDir, "documents", "originals"), 0755)
	_ = os.MkdirAll(filepath.Join(mediaDir, "documents", "archive"), 0755)
	_ = os.MkdirAll(filepath.Join(mediaDir, "documents", "thumbnails"), 0755)

	cfg := &config.Config{
		DataDir:      tmpDir,
		MediaDir:     mediaDir,
		ConsumeDir:   tmpDir,
		StaticDir:    tmpDir,
		DatabasePath: dbPath,
		SecretKey:    "phase1-test-secret-key-0123456789abcdef",
	}

	authSvc := auth.NewService(db, cfg)
	if err := authSvc.CreateSuperuser("admin", "AdminPass123!", "admin@local"); err != nil {
		t.Fatalf("failed creating admin: %v", err)
	}
	hash, _ := authSvc.HashPassword("UserPass123!")
	if _, err := db.Exec(`
		INSERT INTO users (username, password_hash, email, is_superuser, is_staff, is_active, auth_token)
		VALUES ('alice', ?, 'alice@local', 0, 0, 1, 'alice-token-1234567890')
	`, hash); err != nil {
		t.Fatalf("failed creating alice: %v", err)
	}

	var adminToken string
	_ = db.QueryRow("SELECT auth_token FROM users WHERE username = 'admin'").Scan(&adminToken)

	q := queue.NewQueue(db, 1)
	t.Cleanup(func() { q.Close() })
	c := consumer.NewConsumer(db, cfg)
	ws := NewWebSocketHub()
	t.Cleanup(func() { ws.Close() })
	router := NewRouter(cfg, db, authSvc, q, c, ws)

	return router, db, cfg, adminToken, "alice-token-1234567890"
}

func TestPhase1_SearchAndAutocompleteHideLockedVault(t *testing.T) {
	router, db, _, adminToken, _ := setupPhase1TestEnv(t)

	// Insert a vault-protected document and a normal document
	_, err := db.Exec(`
		INSERT INTO documents (title, content, original_filename, checksum, mime_type, is_vault)
		VALUES ('TopSecretMerger', 'ConfidentialProjectFalcon acquisition terms', 'falcon.pdf', 'chk-vault-1', 'application/pdf', 1)
	`)
	if err != nil {
		t.Fatalf("insert vault doc failed: %v", err)
	}
	_, err = db.Exec(`
		INSERT INTO documents (title, content, original_filename, checksum, mime_type, is_vault)
		VALUES ('PublicReceipt', 'Coffee shop receipt', 'coffee.pdf', 'chk-pub-1', 'application/pdf', 0)
	`)
	if err != nil {
		t.Fatalf("insert public doc failed: %v", err)
	}

	// Setup vault, then lock it
	setupBody, _ := json.Marshal(map[string]interface{}{"master_password": "VaultMasterPassword!", "auto_lock_minutes": 15})
	req := httptest.NewRequest("POST", "/api/vault/setup/", bytes.NewReader(setupBody))
	req.Header.Set("Authorization", "Token "+adminToken)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("vault setup failed: %d %s", rec.Code, rec.Body.String())
	}

	req = httptest.NewRequest("POST", "/api/vault/lock/", nil)
	req.Header.Set("Authorization", "Token "+adminToken)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("vault lock failed: %d %s", rec.Code, rec.Body.String())
	}

	// 1. Global search must NOT return the locked vault doc
	req = httptest.NewRequest("GET", "/api/search/?query=TopSecretMerger", nil)
	req.Header.Set("Authorization", "Token "+adminToken)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("search failed: %d %s", rec.Code, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "TopSecretMerger") || strings.Contains(rec.Body.String(), "ProjectFalcon") {
		t.Fatalf("SEC-002 regression: locked vault doc leaked in /api/search/: %s", rec.Body.String())
	}

	// 2. Autocomplete must NOT leak locked vault title/content
	req = httptest.NewRequest("GET", "/api/search/autocomplete/?term=TopSecret", nil)
	req.Header.Set("Authorization", "Token "+adminToken)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("autocomplete failed: %d %s", rec.Code, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "TopSecretMerger") {
		t.Fatalf("SEC-002 regression: locked vault title leaked in autocomplete: %s", rec.Body.String())
	}
}

func TestPhase1_VaultRateLimitIgnoresPort(t *testing.T) {
	router, _, _, adminToken, _ := setupPhase1TestEnv(t)

	setupBody, _ := json.Marshal(map[string]interface{}{"master_password": "VaultMasterPassword!", "auto_lock_minutes": 15})
	req := httptest.NewRequest("POST", "/api/vault/setup/", bytes.NewReader(setupBody))
	req.Header.Set("Authorization", "Token "+adminToken)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	// Send 6 bad unlock attempts from the same IP with different ephemeral ports
	var lastCode int
	for i := 1; i <= 6; i++ {
		badBody, _ := json.Marshal(map[string]string{"master_password": "wrong"})
		req = httptest.NewRequest("POST", "/api/vault/unlock/", bytes.NewReader(badBody))
		req.RemoteAddr = fmt.Sprintf("203.0.113.10:%d", 40000+i)
		req.Header.Set("Authorization", "Token "+adminToken)
		req.Header.Set("Content-Type", "application/json")
		rec = httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		lastCode = rec.Code
	}
	if lastCode != http.StatusTooManyRequests {
		t.Fatalf("SEC-004 regression: expected 429 on 6th attempt from same IP across ports, got %d", lastCode)
	}
}

func TestPhase1_VaultPerUserIsolationAndLockGuard(t *testing.T) {
	router, db, _, adminToken, aliceToken := setupPhase1TestEnv(t)

	res, _ := db.Exec(`
		INSERT INTO documents (title, content, original_filename, checksum, mime_type, is_vault, owner_id)
		VALUES ('SharedVaultDoc', 'Secret text', 's.pdf', 'chk-shared-vault', 'application/pdf', 1, NULL)
	`)
	docID, _ := res.LastInsertId()

	// Admin sets up vault (which unlocks it scoped to admin ONLY)
	setupBody, _ := json.Marshal(map[string]interface{}{"master_password": "VaultMasterPassword!", "auto_lock_minutes": 15})
	req := httptest.NewRequest("POST", "/api/vault/setup/", bytes.NewReader(setupBody))
	req.Header.Set("Authorization", "Token "+adminToken)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("setup failed: %d", rec.Code)
	}

	// Alice must receive 423 Locked when trying to view the unowned vault doc
	req = httptest.NewRequest("GET", fmt.Sprintf("/api/documents/%d/", docID), nil)
	req.Header.Set("Authorization", "Token "+aliceToken)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusLocked {
		t.Fatalf("SEC-003 regression: expected 423 Locked for Alice, got %d: %s", rec.Code, rec.Body.String())
	}

	// Alice must NOT be allowed to lock admin's vault session
	req = httptest.NewRequest("POST", "/api/vault/lock/", nil)
	req.Header.Set("Authorization", "Token "+aliceToken)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("SEC-024 regression: expected 403 Forbidden when Alice attempts to lock vault, got %d", rec.Code)
	}
}

func TestPhase1_BulkEditMergePreservesOriginalsOnFailure(t *testing.T) {
	router, db, _, adminToken, _ := setupPhase1TestEnv(t)

	// Insert two non-PDF documents so real PDF merge cannot succeed
	r1, _ := db.Exec(`INSERT INTO documents (title, content, original_filename, checksum, mime_type) VALUES ('Doc1', 'Text1', 'a.txt', 'c1', 'text/plain')`)
	r2, _ := db.Exec(`INSERT INTO documents (title, content, original_filename, checksum, mime_type) VALUES ('Doc2', 'Text2', 'b.txt', 'c2', 'text/plain')`)
	id1, _ := r1.LastInsertId()
	id2, _ := r2.LastInsertId()

	body, _ := json.Marshal(map[string]interface{}{
		"documents":  []int{int(id1), int(id2)},
		"method":     "merge",
		"parameters": map[string]interface{}{"delete_originals": true},
	})
	req := httptest.NewRequest("POST", "/api/documents/bulk_edit/", bytes.NewReader(body))
	req.Header.Set("Authorization", "Token "+adminToken)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code == http.StatusOK {
		t.Fatalf("BUG-001 regression: bulk merge returned 200 OK on unmergeable documents")
	}

	// Secondary document must NOT be soft-deleted
	var deletedAt *string
	_ = db.QueryRow("SELECT deleted_at FROM documents WHERE id = ?", id2).Scan(&deletedAt)
	if deletedAt != nil {
		t.Fatalf("BUG-001 regression: secondary document %d was silently soft-deleted on failed merge!", id2)
	}
}

func TestPhase1_SystemBackupIncludesFullMediaTree(t *testing.T) {
	router, _, cfg, adminToken, _ := setupPhase1TestEnv(t)

	_ = os.WriteFile(filepath.Join(cfg.MediaDir, "documents", "originals", "0000001.pdf"), []byte("%PDF-orig"), 0644)
	_ = os.WriteFile(filepath.Join(cfg.MediaDir, "documents", "archive", "0000001.pdf"), []byte("%PDF-arch"), 0644)
	_ = os.WriteFile(filepath.Join(cfg.MediaDir, "documents", "thumbnails", "0000001.png"), []byte("png-thumb"), 0644)

	req := httptest.NewRequest("GET", "/api/system/backup/", nil)
	req.Header.Set("Authorization", "Token "+adminToken)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("SystemBackup failed: %d %s", rec.Code, rec.Body.String())
	}

	zr, err := zip.NewReader(bytes.NewReader(rec.Body.Bytes()), int64(rec.Body.Len()))
	if err != nil {
		t.Fatalf("invalid backup zip: %v", err)
	}

	found := make(map[string]bool)
	for _, f := range zr.File {
		found[f.Name] = true
	}

	for _, want := range []string{
		"paperless.db",
		"BACKUP_README.txt",
		"documents/originals/0000001.pdf",
		"documents/archive/0000001.pdf",
		"documents/thumbnails/0000001.png",
	} {
		if !found[want] {
			t.Errorf("BUG-017 regression: missing %q in backup zip (got %v)", want, found)
		}
	}
}

var _ = vault.ErrVaultLocked
