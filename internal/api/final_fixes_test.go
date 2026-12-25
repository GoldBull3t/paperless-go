package api

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"paperless-go/internal/crypto"
)

func TestFinalFixes_UserAndGroupEnumerationRestricted(t *testing.T) {
	router, db, _, adminToken, aliceToken := setupPhase1TestEnv(t)

	var adminID, aliceID int
	_ = db.QueryRow("SELECT id FROM users WHERE username = 'admin'").Scan(&adminID)
	_ = db.QueryRow("SELECT id FROM users WHERE username = 'alice'").Scan(&aliceID)

	// Alice listing /api/users/ should only see herself
	req := httptest.NewRequest("GET", "/api/users/", nil)
	req.Header.Set("Authorization", "Token "+aliceToken)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	var listResp struct {
		Count   int                      `json:"count"`
		Results []map[string]interface{} `json:"results"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &listResp); err != nil {
		t.Fatal(err)
	}
	if listResp.Count != 1 || int(listResp.Results[0]["id"].(float64)) != aliceID {
		t.Fatalf("SEC-015 regression: Alice enumerated other users: %+v", listResp)
	}

	// Alice cannot GET admin user details
	req = httptest.NewRequest("GET", fmt.Sprintf("/api/users/%d/", adminID), nil)
	req.Header.Set("Authorization", "Token "+aliceToken)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("SEC-015 regression: expected 403 when Alice GETs admin user, got %d", rec.Code)
	}

	// Alice cannot list groups
	req = httptest.NewRequest("GET", "/api/groups/", nil)
	req.Header.Set("Authorization", "Token "+aliceToken)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("SEC-015 regression: expected 403 when Alice lists groups, got %d", rec.Code)
	}

	// Admin sees all users
	req = httptest.NewRequest("GET", "/api/users/", nil)
	req.Header.Set("Authorization", "Token "+adminToken)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	_ = json.Unmarshal(rec.Body.Bytes(), &listResp)
	if listResp.Count < 2 {
		t.Fatalf("expected admin to see at least 2 users, got %d", listResp.Count)
	}
}

func TestFinalFixes_RotateAtRestEncryptedPDFStaysEncryptedAndValid(t *testing.T) {
	router, db, cfg, adminToken, _ := setupPhase1TestEnv(t)
	cfg.EncryptionAtRest = true
	cfg.EncryptionKey = "test-at-rest-key-0123456789abcdef"

	validPDF := []byte("%PDF-1.4\n1 0 obj<</Type/Catalog/Pages 2 0 R>>endobj\n2 0 obj<</Type/Pages/Count 1/Kids[3 0 R]>>endobj\n3 0 obj<</Type/Page/MediaBox[0 0 612 792]/Parent 2 0 R>>endobj\nxref\n0 4\n0000000000 65535 f \n0000000009 00000 n \n0000000052 00000 n \n0000000101 00000 n \ntrailer<</Size 4/Root 1 0 R>>\nstartxref\n169\n%%EOF\n")
	plainTmp := filepath.Join(t.TempDir(), "plain.pdf")
	if err := os.WriteFile(plainTmp, validPDF, 0600); err != nil {
		t.Fatal(err)
	}

	res, err := db.Exec(`
		INSERT INTO documents (title, content, original_filename, checksum, mime_type)
		VALUES ('EncryptedDoc', 'text', 'enc.pdf', 'chk-enc-1', 'application/pdf')
	`)
	if err != nil {
		t.Fatal(err)
	}
	docID, _ := res.LastInsertId()
	destPath := filepath.Join(cfg.MediaDir, "documents", "originals", fmt.Sprintf("%07d.pdf", docID))
	if err := crypto.EncryptFileStream(plainTmp, destPath, cfg.EncryptionKey); err != nil {
		t.Fatal(err)
	}

	body, _ := json.Marshal(map[string]interface{}{
		"documents": []int{int(docID)},
		"degrees":   90,
	})
	req := httptest.NewRequest("POST", "/api/documents/rotate/", bytes.NewReader(body))
	req.Header.Set("Authorization", "Token "+adminToken)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 rotating encrypted PDF, got %d: %s", rec.Code, rec.Body.String())
	}

	// File on disk must STILL be encrypted at rest
	isEnc, err := crypto.IsEncryptedFile(destPath)
	if err != nil || !isEnc {
		t.Fatalf("BUG-007 regression: file on disk is no longer encrypted after Rotate! isEnc=%v err=%v", isEnc, err)
	}
}
