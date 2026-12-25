package api

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/crypto/bcrypt"
	"paperless-go/internal/crypto"
)

func TestAuditFixes_NonSuperuserAuthorization(t *testing.T) {
	router, db, _, cleanup := setupSecurityTestEnvironment(t, false)
	defer cleanup()

	// Create a regular non-superuser account
	hash, _ := bcrypt.GenerateFromPassword([]byte("userpass"), bcrypt.MinCost)
	regToken := "regular-user-token-1234567890"
	_, err := db.Exec(`
		INSERT INTO users (username, password_hash, email, is_superuser, is_staff, is_active, auth_token)
		VALUES ('regular', ?, 'regular@test.local', 0, 0, 1, ?)
	`, string(hash), regToken)
	if err != nil {
		t.Fatalf("failed creating regular user: %v", err)
	}

	// Create a document owned by admin (user ID 1)
	_, err = db.Exec(`
		INSERT INTO documents (id, title, content, original_filename, mime_type, checksum, owner_id)
		VALUES (99, 'Admin Secret', 'top secret content', 'secret.pdf', 'application/pdf', 'abc', 1)
	`)
	if err != nil {
		t.Fatalf("failed creating admin document: %v", err)
	}

	checks := []struct {
		method string
		path   string
		body   string
	}{
		{"POST", "/api/users/", `{"username":"hacker","password":"123","is_superuser":true}`},
		{"PATCH", "/api/config/", `{"app_title":"Hacked"}`},
		{"GET", "/api/logs/", ""},
		{"POST", "/api/documents/merge/", `{"documents":[99,99],"delete_originals":true}`},
		{"POST", "/api/documents/edit_pdf/", `{"documents":[99],"operations":[{"delete":true,"page":1}]}`},
		{"POST", "/api/vault/recover/", `{"recovery_key":"AAAA","new_master_password":"newpassword123"}`},
		{"GET", "/api/system/integrity/", ""},
	}

	for _, tc := range checks {
		req := httptest.NewRequest(tc.method, tc.path, bytes.NewBufferString(tc.body))
		req.Header.Set("Authorization", "Token "+regToken)
		req.Header.Set("Content-Type", "application/json")
		rec := router.Do(req)
		if rec.Code != http.StatusForbidden {
			t.Errorf("%s %s by regular user: expected 403 Forbidden, got %d (%s)", tc.method, tc.path, rec.Code, rec.Body.String())
		}
	}
}

func TestAuditFixes_OIDCOpenRedirectAndCSRFExemptions(t *testing.T) {
	if got := cleanNextURL("https://evil.com/phish"); got != "/" {
		t.Errorf("cleanNextURL allowed external URL: %q", got)
	}
	if got := cleanNextURL("//evil.com"); got != "/" {
		t.Errorf("cleanNextURL allowed protocol-relative URL: %q", got)
	}
	if got := cleanNextURL("/en-US/documents"); got != "/en-US/documents" {
		t.Errorf("cleanNextURL rejected valid relative path: %q", got)
	}

	if !isCSRFExemptPath("/en-US/api/token/") {
		t.Errorf("expected /en-US/api/token/ to be CSRF exempt")
	}
	if !isCSRFExemptPath("/pt-PT/share/abc123") {
		t.Errorf("expected /pt-PT/share/abc123 to be CSRF exempt")
	}
}

func TestAuditFixes_EncryptedBulkDownloadAndShareLink(t *testing.T) {
	router, db, cfg, cleanup := setupSecurityTestEnvironment(t, false)
	defer cleanup()

	var adminToken string
	_ = db.QueryRow("SELECT auth_token FROM users WHERE id = 1").Scan(&adminToken)

	// Write plaintext temp file and encrypt it into originals
	plainContent := []byte("%PDF-1.4 decrypted test payload")
	tmpPlain := filepath.Join(cfg.DataDir, "plain.pdf")
	if err := os.WriteFile(tmpPlain, plainContent, 0644); err != nil {
		t.Fatal(err)
	}
	origPath := filepath.Join(cfg.MediaDir, "documents", "originals", "0000010.pdf")
	if err := crypto.EncryptFile(tmpPlain, origPath, cfg.EncryptionKey); err != nil {
		t.Fatalf("EncryptFile failed: %v", err)
	}

	_, err := db.Exec(`
		INSERT INTO documents (id, title, content, original_filename, mime_type, checksum, owner_id, is_vault)
		VALUES (10, 'Encrypted Doc', 'hello', 'doc10.pdf', 'application/pdf', 'chk10', 1, 0)
	`)
	if err != nil {
		t.Fatal(err)
	}

	// 1. Test BulkDownload returns decrypted bytes inside ZIP
	req := httptest.NewRequest("POST", "/api/documents/bulk_download/", bytes.NewBufferString(`{"documents":[10],"content":"originals"}`))
	req.Header.Set("Authorization", "Token "+adminToken)
	req.Header.Set("Content-Type", "application/json")
	rec := router.Do(req)
	if rec.Code != http.StatusOK {
		t.Fatalf("BulkDownload expected 200, got %d", rec.Code)
	}

	zr, err := zip.NewReader(bytes.NewReader(rec.Body.Bytes()), int64(rec.Body.Len()))
	if err != nil {
		t.Fatalf("BulkDownload returned invalid zip: %v", err)
	}
	if len(zr.File) != 1 {
		t.Fatalf("Expected 1 file in zip, got %d", len(zr.File))
	}
	rc, _ := zr.File[0].Open()
	var buf bytes.Buffer
	_, _ = buf.ReadFrom(rc)
	_ = rc.Close()
	if !bytes.Equal(buf.Bytes(), plainContent) {
		t.Errorf("BulkDownload did not decrypt file: got %q, want %q", buf.String(), string(plainContent))
	}

	// 2. Test PublicAccess share link returns decrypted bytes
	_, err = db.Exec(`INSERT INTO share_links (document_id, slug, file_format) VALUES (10, 'slug-enc-10', 'original')`)
	if err != nil {
		t.Fatal(err)
	}
	reqShare := httptest.NewRequest("GET", "/share/slug-enc-10?raw=1", nil)
	recShare := router.Do(reqShare)
	if recShare.Code != http.StatusOK {
		t.Fatalf("Share link expected 200, got %d", recShare.Code)
	}
	if !bytes.Equal(recShare.Body.Bytes(), plainContent) {
		t.Errorf("Share link did not decrypt file: got %q, want %q", recShare.Body.String(), string(plainContent))
	}
}

func TestAuditFixes_ScanAndVaultPortalsCSRFAndEmptyScanners(t *testing.T) {
	router, _, _, cleanup := setupSecurityTestEnvironment(t, true)
	defer cleanup()

	// 1. /api/scanners/ returns [] (not null) when empty
	req := httptest.NewRequest("GET", "/api/scanners/", nil)
	rec := router.Do(req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /api/scanners/ expected 200, got %d", rec.Code)
	}
	if strings.TrimSpace(rec.Body.String()) != "[]" {
		t.Errorf("Expected [] for empty scanners, got %s", rec.Body.String())
	}

	// 2. /scan and /vault HTML include X-CSRFToken helper
	for _, p := range []string{"/scan", "/vault"} {
		rPage := httptest.NewRequest("GET", p, nil)
		recPage := router.Do(rPage)
		if recPage.Code != http.StatusOK {
			t.Fatalf("GET %s expected 200, got %d", p, recPage.Code)
		}
		if !strings.Contains(recPage.Body.String(), "X-CSRFToken") && !strings.Contains(recPage.Body.String(), "PaperlessPortal.postHeaders") {
			t.Errorf("Expected %s page JS to send X-CSRFToken header via PaperlessPortal.postHeaders", p)
		}
	}

	// 3. /api/tasks/?task_id= filters properly
	rTasks := httptest.NewRequest("GET", "/api/tasks/?task_id=non-existent-id", nil)
	recTasks := router.Do(rTasks)
	if recTasks.Code != http.StatusOK {
		t.Fatalf("GET /api/tasks/ expected 200, got %d", recTasks.Code)
	}
	var taskResp struct {
		Count int `json:"count"`
	}
	_ = json.Unmarshal(recTasks.Body.Bytes(), &taskResp)
	if taskResp.Count != 0 {
		t.Errorf("Expected 0 tasks for non-existent task_id filter, got %d", taskResp.Count)
	}
}

func TestAuditFixes_StatusRealDiskAndMailIsolationAndVaultPerUser(t *testing.T) {
	router, db, _, cleanup := setupSecurityTestEnvironment(t, false)
	defer cleanup()

	var adminToken string
	_ = db.QueryRow("SELECT auth_token FROM users WHERE id = 1").Scan(&adminToken)

	// Create regular user (ID 2)
	hash, _ := bcrypt.GenerateFromPassword([]byte("userpass"), bcrypt.MinCost)
	regToken := "regular-isolation-token-987654"
	_, err := db.Exec(`
		INSERT INTO users (id, username, password_hash, email, is_superuser, is_staff, is_active, auth_token)
		VALUES (2, 'reg2', ?, 'reg2@test.local', 0, 0, 1, ?)
	`, string(hash), regToken)
	if err != nil {
		t.Fatal(err)
	}

	// 1. /api/status/ returns real disk & latest migration (not hardcoded paperless_mail.0025)
	reqStatus := httptest.NewRequest("GET", "/api/status/", nil)
	reqStatus.Header.Set("Authorization", "Token "+adminToken)
	recStatus := router.Do(reqStatus)
	if recStatus.Code != http.StatusOK {
		t.Fatalf("GET /api/status/ expected 200, got %d", recStatus.Code)
	}
	if strings.Contains(recStatus.Body.String(), "paperless_mail.0025") {
		t.Errorf("expected real migration name in /api/status/, got hardcoded paperless_mail.0025")
	}

	// 2. Mail accounts list isolation: admin's private account not visible to regular user
	_, _ = db.Exec(`
		INSERT INTO mail_accounts (name, imap_server, imap_port, imap_security, username, password, owner_id)
		VALUES ('AdminMail', 'imap.example.com', 993, 2, 'admin', 'secret', 1)
	`)
	reqMail := httptest.NewRequest("GET", "/api/mail_accounts/", nil)
	reqMail.Header.Set("Authorization", "Token "+regToken)
	recMail := router.Do(reqMail)
	if recMail.Code != http.StatusOK {
		t.Fatalf("GET /api/mail_accounts/ expected 200, got %d", recMail.Code)
	}
	if strings.Contains(recMail.Body.String(), "AdminMail") {
		t.Errorf("expected regular user not to see admin's private mail account")
	}

	// 3. Vault per-user unlock isolation: admin unlocks, regular user still sees unlocked=false
	reqSetup := httptest.NewRequest("POST", "/api/vault/setup/", bytes.NewBufferString(`{"master_password":"SuperVaultPassword123!","auto_lock_minutes":15}`))
	reqSetup.Header.Set("Authorization", "Token "+adminToken)
	reqSetup.Header.Set("Content-Type", "application/json")
	recSetup := router.Do(reqSetup)
	if recSetup.Code != http.StatusOK {
		t.Fatalf("vault setup expected 200, got %d: %s", recSetup.Code, recSetup.Body.String())
	}

	reqUnlock := httptest.NewRequest("POST", "/api/vault/unlock/", bytes.NewBufferString(`{"master_password":"SuperVaultPassword123!"}`))
	reqUnlock.Header.Set("Authorization", "Token "+adminToken)
	reqUnlock.Header.Set("Content-Type", "application/json")
	recUnlock := router.Do(reqUnlock)
	if recUnlock.Code != http.StatusOK {
		t.Fatalf("vault unlock expected 200, got %d", recUnlock.Code)
	}

	reqVStatus := httptest.NewRequest("GET", "/api/vault/status/", nil)
	reqVStatus.Header.Set("Authorization", "Token "+regToken)
	recVStatus := router.Do(reqVStatus)
	if recVStatus.Code != http.StatusOK {
		t.Fatalf("vault status expected 200, got %d", recVStatus.Code)
	}
	var vst map[string]interface{}
	_ = json.Unmarshal(recVStatus.Body.Bytes(), &vst)
	if vst["unlocked"] != false {
		t.Errorf("expected vault unlocked=false for different user, got %v", vst["unlocked"])
	}

	// 4. Session revocation invalidates sessionid cookie immediately (no auth_token fallback)
	reqLogin := httptest.NewRequest("POST", "/api/token/", bytes.NewBufferString(`{"username":"reg2","password":"userpass"}`))
	reqLogin.Header.Set("Content-Type", "application/json")
	recLogin := router.Do(reqLogin)
	if recLogin.Code != http.StatusOK {
		t.Fatalf("login failed: %d", recLogin.Code)
	}
	var sessCookie string
	for _, c := range recLogin.Result().Cookies() {
		if c.Name == "sessionid" {
			sessCookie = c.Value
		}
	}
	if sessCookie == "" {
		t.Fatalf("expected sessionid cookie on login")
	}

	// Revoke all sessions for user 2
	_, _ = db.Exec("DELETE FROM user_sessions WHERE user_id = 2")
	reqAfterRevoke := httptest.NewRequest("GET", "/api/documents/", nil)
	reqAfterRevoke.AddCookie(&http.Cookie{Name: "sessionid", Value: sessCookie})
	recAfterRevoke := router.Do(reqAfterRevoke)
	if recAfterRevoke.Code != http.StatusUnauthorized {
		t.Errorf("expected 401 Unauthorized after session revocation, got %d", recAfterRevoke.Code)
	}

	// 5. eSCL scanner SSRF metadata host is blocked
	reqSSRF := httptest.NewRequest("POST", "/api/scanners/", bytes.NewBufferString(`{"name":"Evil","url":"http://169.254.169.254/latest/meta-data/"}`))
	reqSSRF.Header.Set("Authorization", "Token "+adminToken)
	reqSSRF.Header.Set("Content-Type", "application/json")
	recSSRF := router.Do(reqSSRF)
	if recSSRF.Code != http.StatusBadRequest {
		t.Errorf("expected 400 Bad Request for metadata SSRF scanner URL, got %d", recSSRF.Code)
	}

	// 6. TOTP setup & activation flow via server-side pending secret
	reqTotpGet := httptest.NewRequest("GET", "/api/profile/totp/", nil)
	reqTotpGet.Header.Set("Authorization", "Token "+regToken)
	recTotpGet := router.Do(reqTotpGet)
	if recTotpGet.Code != http.StatusOK {
		t.Fatalf("GET /api/profile/totp/ expected 200, got %d", recTotpGet.Code)
	}
	var totpResp map[string]string
	_ = json.Unmarshal(recTotpGet.Body.Bytes(), &totpResp)
	if totpResp["secret"] == "" {
		t.Fatalf("expected non-empty TOTP secret")
	}
	// Mismatched secret must be rejected
	reqTotpBad := httptest.NewRequest("POST", "/api/profile/totp/", bytes.NewBufferString(`{"secret":"JBSWY3DPEHPK3PXP","code":"123456"}`))
	reqTotpBad.Header.Set("Authorization", "Token "+regToken)
	reqTotpBad.Header.Set("Content-Type", "application/json")
	recTotpBad := router.Do(reqTotpBad)
	if recTotpBad.Code != http.StatusBadRequest {
		t.Errorf("expected 400 for mismatched TOTP secret, got %d", recTotpBad.Code)
	}
}
