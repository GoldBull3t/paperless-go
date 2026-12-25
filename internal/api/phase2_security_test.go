package api

import (
	"archive/zip"
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/go-chi/chi/v5"
	"paperless-go/internal/config"
	"paperless-go/internal/database"
	"paperless-go/internal/models"
	"paperless-go/internal/scanner"
)

func TestPhase2_PreviewForcesAttachmentForActiveContent(t *testing.T) {
	tmpDir := t.TempDir()
	db, err := database.Open(filepath.Join(tmpDir, "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	origDir := filepath.Join(tmpDir, "documents", "originals")
	_ = os.MkdirAll(origDir, 0o755)
	_ = os.WriteFile(filepath.Join(origDir, "0000001.html"), []byte("<script>alert(1)</script>"), 0o600)
	_, _ = db.Exec("INSERT INTO documents (id, title, content, original_filename, checksum, mime_type) VALUES (1, 'XSS', 'x', 'evil.html', 'chk-html', 'text/html')")

	h := NewDocumentsHandler(db, &config.Config{DataDir: tmpDir, MediaDir: tmpDir}, nil, nil, nil)
	req := httptest.NewRequest("GET", "/api/documents/1/preview/", nil)
	rctx := chi.NewRouteContext()
	rctx.URLParams.Add("id", "1")
	req = req.WithContext(context.WithValue(req.Context(), chi.RouteCtxKey, rctx))
	w := httptest.NewRecorder()
	h.Preview(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", w.Code)
	}
	if got := w.Header().Get("Content-Disposition"); got != "attachment" {
		t.Fatalf("expected Content-Disposition=attachment for text/html, got %q", got)
	}
	if got := w.Header().Get("X-Content-Type-Options"); got != "nosniff" {
		t.Fatalf("expected X-Content-Type-Options=nosniff, got %q", got)
	}
	if got := w.Header().Get("Content-Security-Policy"); got != "sandbox" {
		t.Fatalf("expected Content-Security-Policy=sandbox, got %q", got)
	}
}

func TestPhase2_SystemBackupIncludesArchiveThumbnailsAndSecretKey(t *testing.T) {
	tmpDir := t.TempDir()
	db, err := database.Open(filepath.Join(tmpDir, "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	for _, sub := range []string{"originals", "archive", "thumbnails"} {
		d := filepath.Join(tmpDir, "documents", sub)
		_ = os.MkdirAll(d, 0o755)
		_ = os.WriteFile(filepath.Join(d, "0000001.bin"), []byte(sub), 0o600)
	}
	_ = os.WriteFile(filepath.Join(tmpDir, ".secret_key"), []byte("dummy-secret-for-test"), 0o600)

	h := NewDocumentsHandler(db, &config.Config{DataDir: tmpDir, MediaDir: tmpDir}, nil, nil, nil)
	req := httptest.NewRequest("POST", "/api/system/backup/", nil)
	req = req.WithContext(context.WithValue(req.Context(), UserContextKey, &models.User{ID: 1, IsSuperuser: true}))
	w := httptest.NewRecorder()
	h.SystemBackup(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200 OK, got %d: %s", w.Code, w.Body.String())
	}

	zr, err := zip.NewReader(bytes.NewReader(w.Body.Bytes()), int64(w.Body.Len()))
	if err != nil {
		t.Fatalf("invalid backup zip: %v", err)
	}
	entries := map[string]bool{}
	for _, f := range zr.File {
		entries[f.Name] = true
	}
	for _, want := range []string{
		"paperless.db",
		"documents/originals/0000001.bin",
		"documents/archive/0000001.bin",
		"documents/thumbnails/0000001.bin",
		".secret_key",
	} {
		if !entries[want] {
			t.Fatalf("backup zip missing %q; got entries=%v", want, entries)
		}
	}
}

func TestPhase2_UsersAndGroupsRequireSuperuser(t *testing.T) {
	tmpDir := t.TempDir()
	db, err := database.Open(filepath.Join(tmpDir, "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	_, _ = db.Exec("INSERT INTO users (id, username, password_hash, is_superuser, is_active) VALUES (1, 'admin', 'h', 1, 1)")
	_, _ = db.Exec("INSERT INTO users (id, username, password_hash, is_superuser, is_active) VALUES (2, 'bob', 'h', 0, 1)")
	_, _ = db.Exec("INSERT INTO groups (id, name) VALUES (1, 'editors')")

	h := NewUsersHandler(db)
	bob := &models.User{ID: 2, Username: "bob", IsSuperuser: false, IsActive: true}

	// List users -> 403
	req := httptest.NewRequest("GET", "/api/users/", nil).WithContext(context.WithValue(context.Background(), UserContextKey, bob))
	w := httptest.NewRecorder()
	h.List(w, req)
	if w.Code != http.StatusForbidden {
		t.Fatalf("expected 403 on List users for non-superuser, got %d", w.Code)
	}

	// Get other user -> 403
	rctx := chi.NewRouteContext()
	rctx.URLParams.Add("id", "1")
	req = httptest.NewRequest("GET", "/api/users/1/", nil).WithContext(context.WithValue(context.WithValue(context.Background(), chi.RouteCtxKey, rctx), UserContextKey, bob))
	w = httptest.NewRecorder()
	h.Get(w, req)
	if w.Code != http.StatusForbidden {
		t.Fatalf("expected 403 on Get other user, got %d", w.Code)
	}

	// Get self -> 200
	rctxSelf := chi.NewRouteContext()
	rctxSelf.URLParams.Add("id", "2")
	req = httptest.NewRequest("GET", "/api/users/2/", nil).WithContext(context.WithValue(context.WithValue(context.Background(), chi.RouteCtxKey, rctxSelf), UserContextKey, bob))
	w = httptest.NewRecorder()
	h.Get(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200 on Get self, got %d", w.Code)
	}

	// List groups -> 403
	req = httptest.NewRequest("GET", "/api/groups/", nil).WithContext(context.WithValue(context.Background(), UserContextKey, bob))
	w = httptest.NewRecorder()
	h.ListGroups(w, req)
	if w.Code != http.StatusForbidden {
		t.Fatalf("expected 403 on ListGroups for non-superuser, got %d", w.Code)
	}
}

func TestPhase2_MailOwnershipChecks(t *testing.T) {
	tmpDir := t.TempDir()
	db, err := database.Open(filepath.Join(tmpDir, "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	_, _ = db.Exec("INSERT INTO users (id, username, password_hash, is_superuser, is_active) VALUES (1, 'alice', 'h', 0, 1)")
	_, _ = db.Exec("INSERT INTO users (id, username, password_hash, is_superuser, is_active) VALUES (2, 'bob', 'h', 0, 1)")
	_, _ = db.Exec("INSERT INTO mail_accounts (id, name, imap_server, imap_port, imap_security, username, password, owner_id) VALUES (1, 'AliceMail', 'imap.example.com', 993, 3, 'alice', 'enc', 1)")
	_, _ = db.Exec("INSERT INTO mail_rules (id, name, account_id, owner_id) VALUES (1, 'AliceRule', 1, 1)")

	h := NewMailHandler(db, &config.Config{SecretKey: "12345678901234567890123456789012"})
	bob := &models.User{ID: 2, Username: "bob", IsSuperuser: false, IsActive: true}

	rctx := chi.NewRouteContext()
	rctx.URLParams.Add("id", "1")
	req := httptest.NewRequest("GET", "/api/mail_accounts/1/", nil).WithContext(context.WithValue(context.WithValue(context.Background(), chi.RouteCtxKey, rctx), UserContextKey, bob))
	w := httptest.NewRecorder()
	h.GetAccount(w, req)
	if w.Code != http.StatusForbidden {
		t.Fatalf("expected 403 on GetAccount for non-owner, got %d", w.Code)
	}

	req2 := httptest.NewRequest("GET", "/api/mail_rules/1/", nil).WithContext(context.WithValue(context.WithValue(context.Background(), chi.RouteCtxKey, rctx), UserContextKey, bob))
	w2 := httptest.NewRecorder()
	h.GetRule(w2, req2)
	if w2.Code != http.StatusForbidden {
		t.Fatalf("expected 403 on GetRule for non-owner, got %d", w2.Code)
	}
}

func TestPhase2_TasksRunReturns501NotFakeSuccess(t *testing.T) {
	tmpDir := t.TempDir()
	db, err := database.Open(filepath.Join(tmpDir, "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	h := NewTasksHandler(db)
	req := httptest.NewRequest("POST", "/api/tasks/run/", bytes.NewBufferString(`{"task_type":"train_classifier"}`))
	req = req.WithContext(context.WithValue(req.Context(), UserContextKey, &models.User{ID: 1, IsSuperuser: true}))
	w := httptest.NewRecorder()
	h.Run(w, req)
	if w.Code != http.StatusNotImplemented {
		t.Fatalf("expected 501 Not Implemented from Tasks.Run stub, got %d: %s", w.Code, w.Body.String())
	}

	var count int
	_ = db.QueryRow("SELECT COUNT(*) FROM tasks").Scan(&count)
	if count != 0 {
		t.Fatalf("expected 0 fake SUCCESS rows inserted into tasks, got %d", count)
	}
}

func TestPhase2_ScanURLProbeRequiresSuperuserAndBlocksUnsafeIPs(t *testing.T) {
	h := &ScanHandler{client: scanner.NewESCLClient()}
	bob := &models.User{ID: 2, Username: "bob", IsSuperuser: false}
	req := httptest.NewRequest("GET", "/api/scanners/?url=http://169.254.169.254/latest/meta-data/", nil)
	req = req.WithContext(context.WithValue(req.Context(), UserContextKey, bob))
	w := httptest.NewRecorder()
	h.GetScanners(w, req)
	if w.Code != http.StatusForbidden {
		t.Fatalf("expected 403 on scanner URL probe by non-superuser, got %d", w.Code)
	}

	for _, u := range []string{
		"http://169.254.169.254/eSCL",
		"http://169.254.0.1/eSCL",
		"http://0.0.0.0:8000/eSCL",
		"http://metadata.google.internal/eSCL",
	} {
		if _, err := scanner.CleanBaseURL(u); err == nil {
			t.Fatalf("expected CleanBaseURL to block unsafe URL %q", u)
		}
	}
}
