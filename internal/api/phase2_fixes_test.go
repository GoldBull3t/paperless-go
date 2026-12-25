package api

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"paperless-go/internal/auth"
	"paperless-go/internal/compress"
	"paperless-go/internal/config"
	"paperless-go/internal/database"
	"paperless-go/internal/models"
)

func TestBulkEditObjectsOwnershipAndCustomFields(t *testing.T) {
	tmpDir := t.TempDir()
	db, err := database.Open(filepath.Join(tmpDir, "bulk_obj.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	_, _ = db.Exec(`INSERT INTO users (id, username, password_hash, email, is_superuser, is_staff, is_active) VALUES (1, 'admin', 'x', 'a@l', 1, 1, 1)`)
	_, _ = db.Exec(`INSERT INTO users (id, username, password_hash, email, is_superuser, is_staff, is_active) VALUES (2, 'alice', 'x', 'b@l', 0, 0, 1)`)
	_, _ = db.Exec(`INSERT INTO tags (id, name, slug, owner_id) VALUES (10, 'GlobalTag', 'global', NULL)`)
	_, _ = db.Exec(`INSERT INTO custom_fields (id, name, data_type, extra_data) VALUES (5, 'InvoiceNum', 'string', '{}')`)

	h := NewBulkObjectsHandler(db)
	alice := &models.User{ID: 2, Username: "alice", IsSuperuser: false}
	admin := &models.User{ID: 1, Username: "admin", IsSuperuser: true}

	// 1. Alice cannot reassign global tag (owner_id IS NULL) to herself
	req := httptest.NewRequest("POST", "/api/bulk_edit_objects/", bytes.NewBufferString(`{"object_type":"tags","operation":"set_permissions","objects":[10],"owner":2}`))
	req = req.WithContext(context.WithValue(req.Context(), UserContextKey, alice))
	w := httptest.NewRecorder()
	h.BulkEditObjects(w, req)
	var ownerAfter *int
	_ = db.QueryRow("SELECT owner_id FROM tags WHERE id = 10").Scan(&ownerAfter)
	if ownerAfter != nil {
		t.Fatalf("non-superuser hijacked global tag ownership: got owner_id=%d", *ownerAfter)
	}

	// 2. Alice cannot delete custom_fields
	req2 := httptest.NewRequest("POST", "/api/bulk_edit_objects/", bytes.NewBufferString(`{"object_type":"custom_fields","operation":"delete","objects":[5]}`))
	req2 = req2.WithContext(context.WithValue(req2.Context(), UserContextKey, alice))
	w2 := httptest.NewRecorder()
	h.BulkEditObjects(w2, req2)
	if w2.Code != http.StatusForbidden {
		t.Fatalf("expected 403 when non-superuser deletes custom_fields, got %d", w2.Code)
	}

	// 3. Superuser deleting custom_fields succeeds using field_id column (no SQL error)
	req3 := httptest.NewRequest("POST", "/api/bulk_edit_objects/", bytes.NewBufferString(`{"object_type":"custom_fields","operation":"delete","objects":[5]}`))
	req3 = req3.WithContext(context.WithValue(req3.Context(), UserContextKey, admin))
	w3 := httptest.NewRecorder()
	h.BulkEditObjects(w3, req3)
	if w3.Code != http.StatusOK {
		t.Fatalf("expected 200 when superuser deletes custom_fields, got %d: %s", w3.Code, w3.Body.String())
	}
}

func TestMailCreateRefusesPlaintextWithoutSecretKey(t *testing.T) {
	tmpDir := t.TempDir()
	db, err := database.Open(filepath.Join(tmpDir, "mail_sec.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	cfg := &config.Config{SecretKey: ""}
	mh := NewMailHandler(db, cfg)
	req := httptest.NewRequest("POST", "/api/mail_accounts/", bytes.NewBufferString(`{"name":"Work","imap_server":"imap.example.com","password":"super-secret-imap-pass"}`))
	w := httptest.NewRecorder()
	mh.CreateAccount(w, req)
	if w.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500 refusing plaintext credential storage, got %d: %s", w.Code, w.Body.String())
	}
}

func TestAuthMiddlewareDoesNotLeakAPITokenToCookie(t *testing.T) {
	tmpDir := t.TempDir()
	db, err := database.Open(filepath.Join(tmpDir, "mw_cookie.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	cfg := &config.Config{DataDir: tmpDir, AutoLogin: false}
	authSvc := auth.NewService(db, cfg)
	_, _ = db.Exec(`INSERT INTO users (id, username, password_hash, email, is_superuser, is_staff, is_active, auth_token) VALUES (1, 'admin', 'x', 'a@l', 1, 1, 1, 'permanent-api-token-123')`)

	handler := AuthMiddleware(authSvc)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	req := httptest.NewRequest("GET", "/api/profile/", nil)
	req.Header.Set("Authorization", "Token permanent-api-token-123")
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)

	for _, c := range w.Result().Cookies() {
		if c.Name == "sessionid" && c.Value == "permanent-api-token-123" {
			t.Fatalf("AuthMiddleware leaked permanent API token into sessionid cookie")
		}
	}
}

func TestTrustedProxyGatingForSecureCookies(t *testing.T) {
	t.Setenv("PAPERLESS_TRUSTED_PROXIES", "")
	req := httptest.NewRequest("GET", "http://example.com/", nil)
	req.Header.Set("X-Forwarded-Proto", "https")
	if isSecureRequest(req) {
		t.Fatalf("expected spoofed X-Forwarded-Proto to be ignored when PAPERLESS_TRUSTED_PROXIES is empty")
	}

	t.Setenv("PAPERLESS_TRUSTED_PROXIES", "127.0.0.1")
	if !isSecureRequest(req) {
		t.Fatalf("expected X-Forwarded-Proto=https to be honored when PAPERLESS_TRUSTED_PROXIES is configured")
	}
}

func TestAdminUserDeactivateRevokesSessions(t *testing.T) {
	tmpDir := t.TempDir()
	db, err := database.Open(filepath.Join(tmpDir, "user_revoke.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	_, _ = db.Exec(`INSERT INTO users (id, username, password_hash, email, is_superuser, is_staff, is_active, auth_token) VALUES (1, 'admin', 'x', 'a@l', 1, 1, 1, 'admin-tok')`)
	_, _ = db.Exec(`INSERT INTO users (id, username, password_hash, email, is_superuser, is_staff, is_active, auth_token) VALUES (2, 'bob', 'x', 'b@l', 0, 0, 1, 'old-bob-tok')`)
	_, _ = db.Exec(`INSERT INTO user_sessions (user_id, token_hash, device_name) VALUES (2, 'hash1', 'Browser')`)

	uh := NewUsersHandler(db)
	r := chi.NewRouter()
	r.Patch("/api/users/{id}/", uh.Update)

	admin := &models.User{ID: 1, Username: "admin", IsSuperuser: true}
	req := httptest.NewRequest("PATCH", "/api/users/2/", bytes.NewBufferString(`{"is_active": false}`))
	req = req.WithContext(context.WithValue(req.Context(), UserContextKey, admin))
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200 deactivating user, got %d: %s", w.Code, w.Body.String())
	}

	var sessCount int
	_ = db.QueryRow("SELECT COUNT(*) FROM user_sessions WHERE user_id = 2").Scan(&sessCount)
	if sessCount != 0 {
		t.Fatalf("expected active sessions to be revoked on deactivation, got %d", sessCount)
	}
	var newTok string
	_ = db.QueryRow("SELECT auth_token FROM users WHERE id = 2").Scan(&newTok)
	if newTok == "old-bob-tok" {
		t.Fatalf("expected auth_token to be rotated on deactivation")
	}
}

func TestSearchAutocompleteDecompressesZstdContent(t *testing.T) {
	tmpDir := t.TempDir()
	db, err := database.Open(filepath.Join(tmpDir, "ac_zstd.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	compressed := compress.CompressText("Quarterly confidential hyperionreport summary")
	_, _ = db.Exec(`INSERT INTO documents (id, title, content, original_filename, checksum, mime_type) VALUES (1, 'Doc', ?, 'doc.pdf', 'c1', 'application/pdf')`, compressed)

	sh := NewSearchHandler(db, nil)
	req := httptest.NewRequest("GET", "/api/search/autocomplete/?term=hyperion", nil)
	w := httptest.NewRecorder()
	sh.Autocomplete(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", w.Code)
	}
	var suggestions []string
	_ = json.Unmarshal(w.Body.Bytes(), &suggestions)
	found := false
	for _, s := range suggestions {
		if strings.EqualFold(s, "hyperionreport") {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("expected decompressed term 'hyperionreport' in autocomplete suggestions, got %v", suggestions)
	}
}
