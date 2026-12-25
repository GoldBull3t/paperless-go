package api

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"paperless-go/internal/config"
	"paperless-go/internal/database"
	"paperless-go/internal/models"
	"paperless-go/internal/vault"
)

func TestPhase1_VaultPerUserIsolationAndKeyHardening(t *testing.T) {
	tmpDir := t.TempDir()
	db, err := database.Open(filepath.Join(tmpDir, "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	cfg := &config.Config{DataDir: tmpDir, MediaDir: tmpDir}
	vm := vault.NewVaultManager(db, tmpDir)
	docsH := NewDocumentsHandler(db, cfg, nil, nil, nil)
	docsH.SetVaultManager(vm)
	vaultH := NewVaultHandler(vm, tmpDir)

	userA := &models.User{ID: 1, Username: "alice", IsSuperuser: true, IsActive: true}
	userB := &models.User{ID: 2, Username: "bob", IsSuperuser: true, IsActive: true}

	// Setup vault as userA
	setupReq := httptest.NewRequest("POST", "/api/vault/setup/", bytes.NewBufferString(`{"master_password":"StrongPassword2026!","auto_lock_minutes":15}`))
	setupReq = setupReq.WithContext(context.WithValue(setupReq.Context(), UserContextKey, userA))
	setupW := httptest.NewRecorder()
	vaultH.Setup(setupW, setupReq)
	if setupW.Code != http.StatusOK {
		t.Fatalf("expected 200 on setup, got %d: %s", setupW.Code, setupW.Body.String())
	}

	// Second setup must be rejected (409 Conflict) to prevent silent overwrite
	setupReq2 := httptest.NewRequest("POST", "/api/vault/setup/", bytes.NewBufferString(`{"master_password":"OverwritePassword!","auto_lock_minutes":15}`))
	setupReq2 = setupReq2.WithContext(context.WithValue(setupReq2.Context(), UserContextKey, userA))
	setupW2 := httptest.NewRecorder()
	vaultH.Setup(setupW2, setupReq2)
	if setupW2.Code != http.StatusConflict {
		t.Fatalf("expected 409 Conflict on duplicate setup, got %d: %s", setupW2.Code, setupW2.Body.String())
	}

	// ChangeMasterPassword must verify old password even while vault is unlocked
	if err := vm.ChangeMasterPassword("WrongOldPassword!", "NewStrongPassword2026!"); err == nil {
		t.Fatalf("expected ChangeMasterPassword to reject wrong old password while unlocked")
	}

	// Create document + thumbnail on disk and move into vault
	origDir := filepath.Join(tmpDir, "documents", "originals")
	thumbDir := filepath.Join(tmpDir, "documents", "thumbnails")
	_ = os.MkdirAll(origDir, 0o755)
	_ = os.MkdirAll(thumbDir, 0o755)

	_, _ = db.Exec("INSERT INTO users (id, username, password_hash, is_superuser, is_active) VALUES (1, 'alice', 'hash', 1, 1)")
	_, _ = db.Exec("INSERT INTO users (id, username, password_hash, is_superuser, is_active) VALUES (2, 'bob', 'hash', 1, 1)")

	res, err := db.Exec("INSERT INTO documents (title, content, original_filename, checksum, mime_type, owner_id, is_vault) VALUES ('Secret', 'top secret', 'secret.pdf', 'chk-sec', 'application/pdf', 1, 0)")
	if err != nil {
		t.Fatal(err)
	}
	docID, _ := res.LastInsertId()
	origFile := filepath.Join(origDir, "0000001.pdf")
	thumbFile := filepath.Join(thumbDir, "0000001.png")
	_ = os.WriteFile(origFile, []byte("%PDF-1.4 secret"), 0o600)
	_ = os.WriteFile(thumbFile, []byte("PNG secret thumbnail"), 0o600)

	isVault, err := vm.ToggleDocument(int(docID), tmpDir)
	if err != nil || !isVault {
		t.Fatalf("expected ToggleDocument to enclose doc into vault, got isVault=%v err=%v", isVault, err)
	}
	if _, err := os.Stat(thumbFile); !os.IsNotExist(err) {
		t.Fatalf("expected plaintext thumbnail %s to be shredded after moving doc to vault", thumbFile)
	}

	// User A (who unlocked) can access document metadata
	getReqA := httptest.NewRequest("GET", "/api/documents/1/", nil)
	rctxA := chi.NewRouteContext()
	rctxA.URLParams.Add("id", "1")
	getReqA = getReqA.WithContext(context.WithValue(context.WithValue(getReqA.Context(), chi.RouteCtxKey, rctxA), UserContextKey, userA))
	getWA := httptest.NewRecorder()
	docsH.Get(getWA, getReqA)
	if getWA.Code != http.StatusOK {
		t.Fatalf("expected userA (unlocker) to access vault doc, got %d: %s", getWA.Code, getWA.Body.String())
	}

	// User B (did NOT unlock) MUST receive 423 Locked
	getReqB := httptest.NewRequest("GET", "/api/documents/1/", nil)
	rctxB := chi.NewRouteContext()
	rctxB.URLParams.Add("id", "1")
	getReqB = getReqB.WithContext(context.WithValue(context.WithValue(getReqB.Context(), chi.RouteCtxKey, rctxB), UserContextKey, userB))
	getWB := httptest.NewRecorder()
	docsH.Get(getWB, getReqB)
	if getWB.Code != http.StatusLocked {
		t.Fatalf("expected userB to get 423 Locked on userA's unlocked vault doc, got %d: %s", getWB.Code, getWB.Body.String())
	}
}

func TestPhase1_BulkDeleteCustomFields(t *testing.T) {
	tmpDir := t.TempDir()
	db, err := database.Open(filepath.Join(tmpDir, "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	_, err = db.Exec("INSERT INTO custom_fields (id, name, data_type) VALUES (1, 'InvoiceNo', 'string')")
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec("INSERT INTO documents (id, title, content, original_filename, checksum, mime_type) VALUES (1, 'Doc1', 'text', 'd.pdf', 'c1', 'application/pdf')")
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec("INSERT INTO document_custom_fields (document_id, field_id, value_text) VALUES (1, 1, '\"INV-1\"')")
	if err != nil {
		t.Fatal(err)
	}

	h := NewBulkObjectsHandler(db)
	body, _ := json.Marshal(map[string]interface{}{
		"objects":     []int{1},
		"object_type": "custom_fields",
		"operation":   "delete",
	})
	req := httptest.NewRequest("POST", "/api/bulk_edit_objects/", bytes.NewReader(body))
	w := httptest.NewRecorder()
	h.BulkEditObjects(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200 OK deleting custom_field, got %d: %s", w.Code, w.Body.String())
	}

	var count int
	_ = db.QueryRow("SELECT COUNT(*) FROM document_custom_fields WHERE field_id = 1").Scan(&count)
	if count != 0 {
		t.Fatalf("expected 0 remaining document_custom_fields rows, got %d", count)
	}
}

func TestPhase1_BulkEditMergeDoesNotDeleteOriginals(t *testing.T) {
	tmpDir := t.TempDir()
	db, err := database.Open(filepath.Join(tmpDir, "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	_, _ = db.Exec("INSERT INTO documents (id, title, content, original_filename, checksum, mime_type) VALUES (1, 'Doc1', 'a', 'a.pdf', 'c1', 'application/pdf')")
	_, _ = db.Exec("INSERT INTO documents (id, title, content, original_filename, checksum, mime_type) VALUES (2, 'Doc2', 'b', 'b.pdf', 'c2', 'application/pdf')")

	h := NewDocumentsHandler(db, &config.Config{DataDir: tmpDir, MediaDir: tmpDir}, nil, nil, nil)
	body := bytes.NewBufferString(`{"documents":[1,2],"method":"merge","parameters":{"delete_originals":true}}`)
	req := httptest.NewRequest("POST", "/api/documents/bulk_edit/", body)
	w := httptest.NewRecorder()
	h.BulkEdit(w, req)

	if w.Code == http.StatusOK {
		t.Fatalf("expected non-200 error for unimplemented bulk_edit merge stub, got 200: %s", w.Body.String())
	}

	var deletedCount int
	_ = db.QueryRow("SELECT COUNT(*) FROM documents WHERE deleted_at IS NOT NULL").Scan(&deletedCount)
	if deletedCount != 0 {
		t.Fatalf("expected 0 soft-deleted documents after failed bulk_edit merge, got %d", deletedCount)
	}
}

func TestPhase1_ScanPageNoStrayJSAndThemeSet(t *testing.T) {
	h := &ScanHandler{}
	req := httptest.NewRequest("GET", "/scan", nil)
	req = req.WithContext(context.WithValue(req.Context(), UserContextKey, &models.User{ID: 1, Username: "alice", IsSuperuser: true, IsActive: true}))
	w := httptest.NewRecorder()
	h.ScanPage(w, req)
	body := w.Body.String()

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200 OK from /scan, got %d", w.Code)
	}
	if strings.Count(body, "</script>") != 2 {
		t.Fatalf("expected exactly 2 closing </script> tags (theme head + main script), got %d", strings.Count(body, "</script>"))
	}
	if strings.Contains(body, "innerHTML = '<div class=\"alert alert-danger p-3\">Failed initiating scan:") {
		t.Fatalf("found unescaped innerHTML error injection in /scan")
	}
	if !strings.Contains(body, "data-bs-theme") {
		t.Fatalf("expected data-bs-theme dark-mode support in /scan")
	}
}
