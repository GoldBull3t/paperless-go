package api

import (
	"bytes"
	"context"
	"encoding/json"
	"mime/multipart"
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
)

func TestThumbCacheControlIsPrivate(t *testing.T) {
	tmpDir := t.TempDir()
	db, err := database.Open(filepath.Join(tmpDir, "thumb_cc.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	thumbDir := filepath.Join(tmpDir, "documents", "thumbnails")
	_ = os.MkdirAll(thumbDir, 0755)
	_ = os.WriteFile(filepath.Join(thumbDir, "0000001.png"), []byte("\x89PNG\r\n\x1a\nfake"), 0644)
	_, _ = db.Exec(`INSERT INTO documents (id, title, original_filename, checksum, mime_type) VALUES (1, 'Secret', 's.pdf', 'c1', 'application/pdf')`)

	cfg := &config.Config{MediaDir: tmpDir, DataDir: tmpDir}
	docsH := NewDocumentsHandler(db, cfg, nil, nil, nil)
	r := chi.NewRouter()
	r.Get("/api/documents/{id}/thumb/", docsH.Thumb)

	req := httptest.NewRequest("GET", "/api/documents/1/thumb/", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	cc := w.Header().Get("Cache-Control")
	if !strings.Contains(cc, "private") {
		t.Fatalf("expected private Cache-Control for thumbnail, got %q", cc)
	}
}

func TestSystemStatusSkipsQuickCheckForNonSuperuser(t *testing.T) {
	tmpDir := t.TempDir()
	db, err := database.Open(filepath.Join(tmpDir, "status_qc.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	sh := NewSystemHandler(db, &config.Config{DataDir: tmpDir, MediaDir: tmpDir})
	req := httptest.NewRequest("GET", "/api/system/status/", nil)
	req = req.WithContext(context.WithValue(req.Context(), UserContextKey, &models.User{ID: 2, Username: "alice", IsSuperuser: false}))
	w := httptest.NewRecorder()
	sh.SystemStatus(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", w.Code)
	}
	var resp map[string]interface{}
	_ = json.Unmarshal(w.Body.Bytes(), &resp)
	dbMap, _ := resp["database"].(map[string]interface{})
	if dbMap["integrity"] != "skipped" {
		t.Fatalf("expected non-superuser system status to skip PRAGMA quick_check, got %v", dbMap["integrity"])
	}
}

func TestPostDocumentRejectsMagicByteMismatch(t *testing.T) {
	tmpDir := t.TempDir()
	db, err := database.Open(filepath.Join(tmpDir, "upload_mb.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	docsH := NewDocumentsHandler(db, &config.Config{MediaDir: tmpDir, DataDir: tmpDir}, nil, nil, nil)

	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	fw, err := mw.CreateFormFile("document", "fake.pdf")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = fw.Write([]byte("MZ-NOT-A-REAL-PDF"))
	_ = mw.Close()

	req := httptest.NewRequest("POST", "/api/documents/post_document/", &body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	w := httptest.NewRecorder()
	docsH.PostDocument(w, req)

	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 rejecting fake.pdf magic bytes, got %d: %s", w.Code, w.Body.String())
	}
}
