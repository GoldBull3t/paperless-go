package api

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"paperless-go/internal/auth"
	"paperless-go/internal/config"
	"paperless-go/internal/database"
	"paperless-go/internal/models"
)

func TestTOTP_HashedRecoveryCodesAndAntiReplayAndChallengeLockout(t *testing.T) {
	tmpDir := t.TempDir()
	db, err := database.Open(filepath.Join(tmpDir, "2fa_hard.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	cfg := &config.Config{DataDir: tmpDir}
	authSvc := auth.NewService(db, cfg)
	if err := authSvc.CreateSuperuser("admin", "AdminPass123!", "admin@local"); err != nil {
		t.Fatal(err)
	}
	h := NewAuthHandler(db, authSvc, nil)
	admin := &models.User{ID: 1, Username: "admin", IsSuperuser: true}

	// 1. Setup & activate TOTP -> verify DB stores hashed recovery codes, NOT plaintext
	reqGet := httptest.NewRequest("GET", "/api/profile/totp/", nil)
	reqGet = reqGet.WithContext(context.WithValue(reqGet.Context(), UserContextKey, admin))
	wGet := httptest.NewRecorder()
	h.GetTotpSettings(wGet, reqGet)
	var setupResp struct {
		Secret string `json:"secret"`
	}
	_ = json.Unmarshal(wGet.Body.Bytes(), &setupResp)
	validCode, err := auth.CalculateTOTP(setupResp.Secret, time.Now())
	if err != nil {
		t.Fatal(err)
	}

	actBody, _ := json.Marshal(map[string]string{"secret": setupResp.Secret, "code": validCode})
	reqAct := httptest.NewRequest("POST", "/api/profile/totp/", bytes.NewReader(actBody))
	reqAct = reqAct.WithContext(context.WithValue(reqAct.Context(), UserContextKey, admin))
	wAct := httptest.NewRecorder()
	h.ActivateTotp(wAct, reqAct)
	if wAct.Code != http.StatusOK {
		t.Fatalf("ActivateTotp failed: %d %s", wAct.Code, wAct.Body.String())
	}
	var actResp struct {
		RecoveryCodes []string `json:"recovery_codes"`
	}
	_ = json.Unmarshal(wAct.Body.Bytes(), &actResp)
	if len(actResp.RecoveryCodes) == 0 {
		t.Fatal("expected recovery codes returned once on activation")
	}

	var storedJSON string
	_ = db.QueryRow("SELECT recovery_codes_json FROM users WHERE id = 1").Scan(&storedJSON)
	if strings.Contains(storedJSON, actResp.RecoveryCodes[0]) {
		t.Fatalf("recovery code leaked in plaintext in database")
	}
	if !strings.Contains(storedJSON, "sha256:") {
		t.Fatalf("expected hashed recovery codes prefixed with sha256:, got %s", storedJSON)
	}

	// Recovery code should verify & consume exactly once
	ok, nextJSON := auth.VerifyAndConsumeRecoveryCode(storedJSON, actResp.RecoveryCodes[0])
	if !ok {
		t.Fatal("expected hashed recovery code to verify")
	}
	if okAgain, _ := auth.VerifyAndConsumeRecoveryCode(nextJSON, actResp.RecoveryCodes[0]); okAgain {
		t.Fatal("expected consumed recovery code to be rejected on reuse")
	}

	// 2. Anti-replay: same TOTP code cannot be accepted twice in the same 30s window
	if !h.verifyTOTPAntiReplay(1, setupResp.Secret, validCode) {
		t.Fatal("expected first TOTP verification to succeed")
	}
	if h.verifyTOTPAntiReplay(1, setupResp.Secret, validCode) {
		t.Fatal("expected replayed TOTP code in same 30s window to be rejected")
	}

	// 3. Per-challenge mfa_token lockout after 5 invalid attempts
	h.mu.Lock()
	h.storeMFAChallengeLocked("chal-123", mfaChallenge{
		UserID:    1,
		Username:  "admin",
		ExpiresAt: time.Now().Add(5 * time.Minute),
	})
	h.mu.Unlock()

	for i := 0; i < 5; i++ {
		form := url.Values{
			"mfa_token": {"chal-123"},
			"code":      {"000000"},
		}
		req := httptest.NewRequest("POST", "/accounts/login/", strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.RemoteAddr = "10.0.0." + string(rune('1'+i)) + ":1234"
		w := httptest.NewRecorder()
		h.LoginPage(w, req)
	}

	h.mu.Lock()
	_, stillExists := h.mfaChallenges["chal-123"]
	h.mu.Unlock()
	if stillExists {
		t.Fatal("expected mfa_token to be invalidated after 5 failed attempts")
	}
}

func TestPortalsHaveUnifiedCrossNavigation(t *testing.T) {
	vh := NewVaultHandler(nil)
	reqV := httptest.NewRequest("GET", "/vault", nil)
	wV := httptest.NewRecorder()
	vh.VaultPage(wV, reqV)
	if !strings.Contains(wV.Body.String(), `href="/scan"`) {
		t.Fatal("expected /vault portal to include link to /scan")
	}

	sh := NewScanHandler(nil, &config.Config{}, nil, nil)
	reqS := httptest.NewRequest("GET", "/scan", nil)
	reqS = reqS.WithContext(context.WithValue(reqS.Context(), UserContextKey, &models.User{ID: 1, Username: "admin"}))
	wS := httptest.NewRecorder()
	sh.ScanPage(wS, reqS)
	if !strings.Contains(wS.Body.String(), `href="/vault"`) {
		t.Fatal("expected /scan portal to include link to /vault")
	}
}
