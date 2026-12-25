package api

import (
	"bytes"
	"encoding/json"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"paperless-go/internal/auth"
)

func TestPhase2_MailIDORBlocked(t *testing.T) {
	router, db, _, adminToken, aliceToken := setupPhase1TestEnv(t)

	var adminID int
	_ = db.QueryRow("SELECT id FROM users WHERE username = 'admin'").Scan(&adminID)

	resA, err := db.Exec(`
		INSERT INTO mail_accounts (name, imap_server, imap_port, imap_security, username, password, owner_id)
		VALUES ('AdminMail', 'imap.example.com', 993, 2, 'admin@example.com', 'secret', ?)
	`, adminID)
	if err != nil {
		t.Fatal(err)
	}
	acctID, _ := resA.LastInsertId()

	resR, err := db.Exec(`
		INSERT INTO mail_rules (name, account_id, owner_id)
		VALUES ('AdminRule', ?, ?)
	`, acctID, adminID)
	if err != nil {
		t.Fatal(err)
	}
	ruleID, _ := resR.LastInsertId()

	// Alice cannot GET admin mail account or GET/PATCH/DELETE admin mail rule
	for _, tc := range []struct {
		method, path, body string
	}{
		{"GET", fmt.Sprintf("/api/mail_accounts/%d/", acctID), ""},
		{"GET", fmt.Sprintf("/api/mail_rules/%d/", ruleID), ""},
		{"PATCH", fmt.Sprintf("/api/mail_rules/%d/", ruleID), `{"name":"Hijacked"}`},
		{"DELETE", fmt.Sprintf("/api/mail_rules/%d/", ruleID), ""},
	} {
		req := httptest.NewRequest(tc.method, tc.path, strings.NewReader(tc.body))
		req.Header.Set("Authorization", "Token "+aliceToken)
		if tc.body != "" {
			req.Header.Set("Content-Type", "application/json")
		}
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Errorf("SEC-006 regression: %s %s expected 403 for Alice, got %d (%s)", tc.method, tc.path, rec.Code, rec.Body.String())
		}
	}

	// Admin can still access
	req := httptest.NewRequest("GET", fmt.Sprintf("/api/mail_rules/%d/", ruleID), nil)
	req.Header.Set("Authorization", "Token "+adminToken)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("Admin expected 200 on own mail rule, got %d", rec.Code)
	}
}

func TestPhase2_CORSPrefixBypassRejected(t *testing.T) {
	router, _, _, adminToken, _ := setupPhase1TestEnv(t)

	req := httptest.NewRequest("GET", "/api/tags/", nil)
	req.Header.Set("Authorization", "Token "+adminToken)
	req.Header.Set("Origin", "http://localhost.evil.com")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if acao := rec.Header().Get("Access-Control-Allow-Origin"); acao != "" {
		t.Fatalf("SEC-008 regression: spoofed origin allowed via prefix bypass: ACAO=%q", acao)
	}
}

func TestPhase2_UploadRejectsHTMLAndSVG(t *testing.T) {
	router, _, _, adminToken, _ := setupPhase1TestEnv(t)

	for _, fname := range []string{"evil.html", "evil.svg", "invoice.pdf.exe"} {
		var buf bytes.Buffer
		mw := multipart.NewWriter(&buf)
		fw, _ := mw.CreateFormFile("document", fname)
		_, _ = fw.Write([]byte("<script>alert(1)</script>"))
		_ = mw.Close()

		req := httptest.NewRequest("POST", "/api/documents/post_document/", &buf)
		req.Header.Set("Authorization", "Token "+adminToken)
		req.Header.Set("Content-Type", mw.FormDataContentType())
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)

		if rec.Code != http.StatusBadRequest {
			t.Errorf("SEC-007 regression: expected 400 for disallowed upload %q, got %d (%s)", fname, rec.Code, rec.Body.String())
		}
	}
}

func TestPhase2_ScanPageNoStrayJSOrInnerHTMLXSS(t *testing.T) {
	router, _, _, adminToken, _ := setupPhase1TestEnv(t)

	req := httptest.NewRequest("GET", "/scan", nil)
	req.Header.Set("Authorization", "Token "+adminToken)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("GET /scan expected 200, got %d", rec.Code)
	}
	body := rec.Body.String()
	if strings.Count(body, "</script>") != 2 || strings.Count(body, "<script") != 2 {
		t.Fatalf("BUG-002 regression: expected balanced 2 <script> tags (portals.js + inline) on /scan, got %d open / %d close", strings.Count(body, "<script"), strings.Count(body, "</script>"))
	}
	if strings.Contains(body, "resultContainer.innerHTML") {
		t.Fatalf("SEC-009 regression: found unsafe resultContainer.innerHTML on /scan")
	}
}

func TestPhase2_BulkEditSetPermissionsRestrictedAndStubs501(t *testing.T) {
	router, db, _, adminToken, aliceToken := setupPhase1TestEnv(t)

	var aliceID int
	_ = db.QueryRow("SELECT id FROM users WHERE username = 'alice'").Scan(&aliceID)
	r, _ := db.Exec(`INSERT INTO documents (title, content, original_filename, checksum, mime_type, owner_id) VALUES ('AliceDoc', 'x', 'a.pdf', 'chk-a1', 'application/pdf', ?)`, aliceID)
	docID, _ := r.LastInsertId()

	// Alice cannot reassign ownership to NULL
	body, _ := json.Marshal(map[string]interface{}{
		"documents":  []int{int(docID)},
		"method":     "set_permissions",
		"parameters": map[string]interface{}{"owner": nil},
	})
	req := httptest.NewRequest("POST", "/api/documents/bulk_edit/", bytes.NewReader(body))
	req.Header.Set("Authorization", "Token "+aliceToken)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("SEC-010 regression: expected 403 when Alice clears owner via bulk_edit, got %d (%s)", rec.Code, rec.Body.String())
	}

	// Stubbed methods must return 501 Not Implemented instead of fake 200 OK
	for _, stub := range []string{"delete_pages", "edit_pdf", "remove_password"} {
		sb, _ := json.Marshal(map[string]interface{}{
			"documents": []int{int(docID)},
			"method":    stub,
		})
		req = httptest.NewRequest("POST", "/api/documents/bulk_edit/", bytes.NewReader(sb))
		req.Header.Set("Authorization", "Token "+adminToken)
		req.Header.Set("Content-Type", "application/json")
		rec = httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != http.StatusNotImplemented {
			t.Errorf("BUG-005 regression: expected 501 for bulk stub %q, got %d", stub, rec.Code)
		}
	}
}

func TestPhase2_ActivateTotpRequiresPendingSetup(t *testing.T) {
	router, _, _, adminToken, _ := setupPhase1TestEnv(t)

	// Calling POST /api/profile/totp/ directly without GET setup must fail
	req := httptest.NewRequest("POST", "/api/profile/totp/", strings.NewReader(`{"secret":"JBSWY3DPEHPK3PXP","code":"123456"}`))
	req.Header.Set("Authorization", "Token "+adminToken)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("SEC-014 regression: expected 400 when activating TOTP without pending GET setup, got %d (%s)", rec.Code, rec.Body.String())
	}
}

func TestPhase2_ExpiredSessionRejectedAndBadAuthHeaderNoCookieFallback(t *testing.T) {
	router, db, _, _, aliceToken := setupPhase1TestEnv(t)

	var aliceID int
	_ = db.QueryRow("SELECT id FROM users WHERE username = 'alice'").Scan(&aliceID)

	// Insert an expired session
	expiredToken := "expired-session-token-1234567890"
	if _, err := db.Exec(`
		INSERT INTO user_sessions (user_id, token_hash, device_name, ip_address, expires_at)
		VALUES (?, ?, 'OldBrowser', '127.0.0.1', datetime('now', '-1 hour'))
	`, aliceID, auth.HashToken(expiredToken)); err != nil {
		t.Fatal(err)
	}

	req := httptest.NewRequest("GET", "/api/tags/", nil)
	req.AddCookie(&http.Cookie{Name: "sessionid", Value: expiredToken})
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("SEC-011 regression: expected 401 for expired session, got %d", rec.Code)
	}

	// Valid session cookie + invalid Authorization header must NOT fall back to cookie
	validSession := "valid-session-token-1234567890"
	if _, err := db.Exec(`
		INSERT INTO user_sessions (user_id, token_hash, device_name, ip_address, expires_at)
		VALUES (?, ?, 'GoodBrowser', '127.0.0.1', datetime('now', '+1 hour'))
	`, aliceID, auth.HashToken(validSession)); err != nil {
		t.Fatal(err)
	}
	req = httptest.NewRequest("GET", "/api/tags/", nil)
	req.Header.Set("Authorization", "Token invalid-token")
	req.AddCookie(&http.Cookie{Name: "sessionid", Value: validSession})
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("SEC-020 regression: expected 401 when invalid Authorization header accompanies valid cookie, got %d", rec.Code)
	}
	_ = aliceToken
}
