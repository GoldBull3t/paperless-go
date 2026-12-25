package api

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
	"paperless-go/internal/config"
	"paperless-go/internal/consumer"
	"paperless-go/internal/crypto"
	"paperless-go/internal/database"
	"paperless-go/internal/models"
	"paperless-go/internal/queue"
	"paperless-go/internal/vault"
)

func TestScanEndpointsRequireSuperuser(t *testing.T) {
	tmpDir := t.TempDir()
	db, err := database.Open(filepath.Join(tmpDir, "scan_rbac.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	cfg := &config.Config{MediaDir: tmpDir, DataDir: tmpDir}
	scanH := NewScanHandler(db, cfg, consumer.NewConsumer(db, cfg), queue.NewQueue(db, 1))

	r := chi.NewRouter()
	r.Post("/api/scanners/", scanH.AddScanner)
	r.Delete("/api/scanners/{id}/", scanH.DeleteScanner)
	r.Post("/api/scanners/test/", scanH.TestScanner)
	r.Post("/api/scan/", scanH.TriggerScan)

	regularUser := &models.User{ID: 2, Username: "alice", IsSuperuser: false}
	cases := []struct {
		method string
		path   string
		body   string
	}{
		{"POST", "/api/scanners/", `{"url":"http://192.168.1.50/eSCL"}`},
		{"DELETE", "/api/scanners/1/", ""},
		{"POST", "/api/scanners/test/", `{"scanner_url":"http://192.168.1.50/eSCL"}`},
		{"POST", "/api/scan/", `{"scanner_url":"http://192.168.1.50/eSCL"}`},
	}

	for _, tc := range cases {
		req := httptest.NewRequest(tc.method, tc.path, bytes.NewBufferString(tc.body))
		req = req.WithContext(context.WithValue(req.Context(), UserContextKey, regularUser))
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if w.Code != http.StatusForbidden {
			t.Errorf("%s %s expected 403 for non-superuser, got %d: %s", tc.method, tc.path, w.Code, w.Body.String())
		}
	}
}

func writeMinimalValidPDF(t *testing.T, path string) {
	t.Helper()
	pdf := "%PDF-1.4\n" +
		"1 0 obj<< /Type /Catalog /Pages 2 0 R >>endobj\n" +
		"2 0 obj<< /Type /Pages /Kids [3 0 R] /Count 1 >>endobj\n" +
		"3 0 obj<< /Type /Page /Parent 2 0 R /MediaBox [0 0 200 200] >>endobj\n" +
		"xref\n0 4\n0000000000 65535 f \n0000000009 00000 n \n0000000058 00000 n \n0000000115 00000 n \n" +
		"trailer<< /Size 4 /Root 1 0 R >>\nstartxref\n190\n%%EOF\n"
	if err := os.WriteFile(path, []byte(pdf), 0644); err != nil {
		t.Fatal(err)
	}
}

func TestBulkEditVaultDocsLockedReturns423AndMergeMultipleVaultPDFs(t *testing.T) {
	tmpDir := t.TempDir()
	db, err := database.Open(filepath.Join(tmpDir, "vault_bulk.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	origDir := filepath.Join(tmpDir, "documents", "originals")
	thumbDir := filepath.Join(tmpDir, "documents", "thumbnails")
	_ = os.MkdirAll(origDir, 0755)
	_ = os.MkdirAll(thumbDir, 0755)

	cfg := &config.Config{MediaDir: tmpDir, DataDir: tmpDir, EncryptionKey: "test-key-32-bytes-long-012345678"}
	c := consumer.NewConsumer(db, cfg)
	docsH := NewDocumentsHandler(db, cfg, c, nil, nil)
	vm := vault.NewVaultManager(db, tmpDir)
	docsH.SetVaultManager(vm)

	admin := &models.User{ID: 1, Username: "admin", IsSuperuser: true}
	if _, err := db.Exec(`INSERT INTO users (id, username, password_hash, email, is_superuser, is_staff, is_active) VALUES (1, 'admin', 'x', 'admin@local', 1, 1, 1)`); err != nil {
		t.Fatal(err)
	}
	if _, err := vm.SetupForUser("VaultMaster2026!", 15, admin.ID); err != nil {
		t.Fatal(err)
	}

	// Create 2 valid PDFs and move both into the vault
	var ids []int
	for i := 1; i <= 2; i++ {
		res, err := db.Exec(`INSERT INTO documents (title, content, original_filename, checksum, mime_type, owner_id) VALUES (?, ?, ?, ?, 'application/pdf', ?)`,
			fmt.Sprintf("VaultPDF%d", i), fmt.Sprintf("text-%d", i), fmt.Sprintf("v%d.pdf", i), fmt.Sprintf("chk%d", i), admin.ID)
		if err != nil {
			t.Fatal(err)
		}
		id64, _ := res.LastInsertId()
		id := int(id64)
		ids = append(ids, id)
		writeMinimalValidPDF(t, filepath.Join(origDir, fmt.Sprintf("%07d.pdf", id)))
		if _, err := vm.ToggleDocument(id); err != nil {
			t.Fatal(err)
		}
	}

	// 1. Lock vault -> BulkEdit rotate/merge/reprocess MUST return 423 Locked
	vm.Lock()
	for _, method := range []string{"rotate", "merge", "reprocess"} {
		body, _ := json.Marshal(map[string]interface{}{
			"documents": ids,
			"method":    method,
		})
		req := httptest.NewRequest("POST", "/api/documents/bulk_edit/", bytes.NewReader(body))
		req = req.WithContext(context.WithValue(req.Context(), UserContextKey, admin))
		w := httptest.NewRecorder()
		docsH.BulkEdit(w, req)
		if w.Code != http.StatusLocked {
			t.Errorf("BulkEdit %q on locked vault expected 423, got %d: %s", method, w.Code, w.Body.String())
		}
	}

	// 2. Unlock vault -> Merge two vault-encrypted PDFs MUST succeed (both target & source decrypted)
	if ok, _, err := vm.UnlockForUser("VaultMaster2026!", admin.ID); !ok || err != nil {
		t.Fatalf("unlock failed: ok=%v err=%v", ok, err)
	}
	mergeBody, _ := json.Marshal(map[string]interface{}{
		"documents":        ids,
		"delete_originals": false,
	})
	req := httptest.NewRequest("POST", "/api/documents/merge/", bytes.NewReader(mergeBody))
	req = req.WithContext(context.WithValue(req.Context(), UserContextKey, admin))
	w := httptest.NewRecorder()
	docsH.Merge(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("Merge on two unlocked vault PDFs failed: %d: %s", w.Code, w.Body.String())
	}

	// Verify merged file is still vault-encrypted and decrypts to a 2-page PDF
	mergedPath := filepath.Join(origDir, fmt.Sprintf("%07d.pdf", ids[0]))
	if enc, err := crypto.IsVaultEncryptedFile(mergedPath); err != nil || !enc {
		t.Fatalf("expected merged file to remain vault-encrypted: enc=%v err=%v", enc, err)
	}
	stream, err := vm.OpenDecryptedStream(mergedPath)
	if err != nil {
		t.Fatal(err)
	}
	plainBytes, _ := io.ReadAll(stream)
	_ = stream.Close()
	tmpCheck := filepath.Join(tmpDir, "check.pdf")
	_ = os.WriteFile(tmpCheck, plainBytes, 0600)
	conf := model.NewDefaultConfiguration()
	conf.ValidationMode = model.ValidationRelaxed
	pc, err := api.PageCountFile(tmpCheck)
	if err != nil || pc != 2 {
		t.Fatalf("expected merged decrypted PDF to have 2 pages, got pc=%d err=%v", pc, err)
	}
}
