package api

import (
	"crypto/subtle"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"
	"paperless-go/internal/auth"
	"paperless-go/internal/database"
	"paperless-go/internal/oidc"
)

type mfaChallenge struct {
	UserID    int
	Username  string
	Remember  bool
	Attempts  int
	ExpiresAt time.Time
}

const maxMFAChallengeAttempts = 5

type AuthHandler struct {
	db             *database.DB
	authSvc        *auth.Service
	rateLimiter    *auth.RateLimiter
	oidcClient     *oidc.Client
	oidcAutoCreate bool
	mu             sync.Mutex
	mfaChallenges  map[string]mfaChallenge
	pendingTOTP    map[int]string
	lastTOTPWindow map[int]int64
}

func NewAuthHandler(db *database.DB, authSvc *auth.Service, oidcClient *oidc.Client) *AuthHandler {
	return &AuthHandler{
		db:             db,
		authSvc:        authSvc,
		rateLimiter:    auth.NewRateLimiter(5, 5*time.Minute, 5*time.Minute),
		oidcClient:     oidcClient,
		oidcAutoCreate: true,
		mfaChallenges:  make(map[string]mfaChallenge),
		pendingTOTP:    make(map[int]string),
		lastTOTPWindow: make(map[int]int64),
	}
}

func (h *AuthHandler) verifyTOTPAntiReplay(userID int, secret, code string) bool {
	valid, step := auth.VerifyCodeStep(secret, code)
	if !valid {
		return false
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.lastTOTPWindow == nil {
		h.lastTOTPWindow = make(map[int]int64)
	}
	if last, exists := h.lastTOTPWindow[userID]; exists && step <= last {
		return false
	}
	h.lastTOTPWindow[userID] = step
	return true
}

func (h *AuthHandler) SetOIDCAutoCreate(allow bool) {
	h.oidcAutoCreate = allow
}

type TokenRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
	Code     string `json:"code"`
	OTP      string `json:"otp"`
}

type TokenResponse struct {
	Token string `json:"token"`
}

func (h *AuthHandler) getClientIP(r *http.Request) string {
	// Only trust proxy forwarding headers when explicitly configured via PAPERLESS_TRUSTED_PROXIES
	if os.Getenv("PAPERLESS_TRUSTED_PROXIES") != "" {
		if forwarded := r.Header.Get("X-Forwarded-For"); forwarded != "" {
			parts := strings.Split(forwarded, ",")
			return strings.TrimSpace(parts[0])
		}
		if realIP := r.Header.Get("X-Real-IP"); realIP != "" {
			return strings.TrimSpace(realIP)
		}
	}
	host, _, err := net.SplitHostPort(strings.TrimSpace(r.RemoteAddr))
	if err == nil && host != "" {
		return host
	}
	return strings.TrimSpace(r.RemoteAddr)
}

func (h *AuthHandler) GetToken(w http.ResponseWriter, r *http.Request) {
	clientIP := h.getClientIP(r)
	if allowed, remaining := h.rateLimiter.Allow(clientIP); !allowed {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusTooManyRequests)
		_ = json.NewEncoder(w).Encode(map[string]interface{}{
			"non_field_errors": []string{fmt.Sprintf("Too many failed login attempts. Please wait %d seconds.", int(remaining.Seconds()))},
		})
		return
	}

	var req TokenRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]interface{}{
			"non_field_errors": []string{"Unable to log in with provided credentials."},
		})
		return
	}

	var id int
	var hash, token, totpSecret, recoveryJSON string
	var isMfa bool
	err := h.db.QueryRow(`
		SELECT id, password_hash, auth_token, is_mfa_enabled, totp_secret, recovery_codes_json
		FROM users WHERE username = ? AND is_active = 1
	`, req.Username).Scan(&id, &hash, &token, &isMfa, &totpSecret, &recoveryJSON)

	if err != nil || !h.authSvc.CheckPassword(hash, req.Password) {
		if err != nil {
			auth.DummyBcryptCompare(req.Password)
		}
		h.rateLimiter.RecordFailure(clientIP)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]interface{}{
			"non_field_errors": []string{"Unable to log in with provided credentials."},
		})
		return
	}

	// 2FA Enforcement if user has MFA active
	if isMfa {
		code := req.Code
		if code == "" {
			code = req.OTP
		}
		code = strings.TrimSpace(code)

		if code == "" {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusBadRequest)
			_ = json.NewEncoder(w).Encode(map[string]interface{}{
				"mfa_required":     true,
				"non_field_errors": []string{"Two-factor authentication code is required."},
			})
			return
		}

		valid := h.verifyTOTPAntiReplay(id, totpSecret, code)
		if !valid {
			consumed, newJSON := auth.VerifyAndConsumeRecoveryCode(recoveryJSON, code)
			if consumed {
				valid = true
				_, _ = h.db.Exec("UPDATE users SET recovery_codes_json = ? WHERE id = ?", newJSON, id)
			}
		}

		if !valid {
			h.rateLimiter.RecordFailure(clientIP)
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusBadRequest)
			_ = json.NewEncoder(w).Encode(map[string]interface{}{
				"mfa_required":     true,
				"non_field_errors": []string{"Invalid two-factor authentication code."},
			})
			return
		}
	}

	h.rateLimiter.Reset(clientIP)

	if token == "" {
		token = auth.GenerateToken(40)
		_, _ = h.db.Exec("UPDATE users SET auth_token = ? WHERE id = ?", token, id)
	}

	sessionToken := auth.GenerateToken(40)
	_ = h.authSvc.CreateSession(id, sessionToken, r)

	isSecure := isSecureRequest(r)

	// Set isolated per-login sessionid cookie for browser compatibility
	http.SetCookie(w, &http.Cookie{
		Name:     "sessionid",
		Value:    sessionToken,
		Path:     "/",
		HttpOnly: true,
		Secure:   isSecure,
		SameSite: http.SameSiteLaxMode,
	})

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(TokenResponse{Token: token})
}

func cleanNextURL(next string) string {
	if next == "" || !strings.HasPrefix(next, "/") || strings.HasPrefix(next, "//") || strings.Contains(next, "\\") {
		return "/"
	}
	return next
}

func (h *AuthHandler) storeMFAChallengeLocked(token string, ch mfaChallenge) {
	now := time.Now()
	for k, v := range h.mfaChallenges {
		if now.After(v.ExpiresAt) {
			delete(h.mfaChallenges, k)
		}
	}
	if len(h.mfaChallenges) >= 10000 {
		for k := range h.mfaChallenges {
			delete(h.mfaChallenges, k)
			if len(h.mfaChallenges) < 8000 {
				break
			}
		}
	}
	h.mfaChallenges[token] = ch
}

func (h *AuthHandler) LoginPage(w http.ResponseWriter, r *http.Request) {
	next := cleanNextURL(r.URL.Query().Get("next"))
	if next == "/" && r.FormValue("next") != "" {
		next = cleanNextURL(r.FormValue("next"))
	}

	// If already authenticated, redirect to next or home
	if user := GetUserFromContext(r.Context()); user != nil {
		http.Redirect(w, r, next, http.StatusFound)
		return
	}

	clientIP := h.getClientIP(r)

	if r.Method == http.MethodPost {
		if allowed, remaining := h.rateLimiter.Allow(clientIP); !allowed {
			h.renderLoginFormWithReq(w, r, fmt.Sprintf("Too many failed login attempts. Please wait %d seconds.", int(remaining.Seconds())), next, false, "", "", false)
			return
		}

		_ = r.ParseForm()
		username := strings.TrimSpace(r.FormValue("login"))
		if username == "" {
			username = strings.TrimSpace(r.FormValue("username"))
		}
		password := r.FormValue("password")
		code := strings.TrimSpace(r.FormValue("code"))
		mfaToken := strings.TrimSpace(r.FormValue("mfa_token"))
		remember := r.FormValue("remember") == "true" || r.FormValue("remember") == "on" || r.FormValue("remember") == "1"

		var id int
		var hash, token, totpSecret, recoveryJSON string
		var isMfa bool

		if mfaToken != "" {
			h.mu.Lock()
			ch, ok := h.mfaChallenges[mfaToken]
			if ok && time.Now().After(ch.ExpiresAt) {
				delete(h.mfaChallenges, mfaToken)
				ok = false
			}
			h.mu.Unlock()
			if !ok {
				h.renderLoginFormWithReq(w, r, "Two-factor challenge expired. Please sign in again.", next, false, "", "", false)
				return
			}
			err := h.db.QueryRow(`
				SELECT id, password_hash, auth_token, is_mfa_enabled, totp_secret, recovery_codes_json
				FROM users WHERE id = ? AND is_active = 1
			`, ch.UserID).Scan(&id, &hash, &token, &isMfa, &totpSecret, &recoveryJSON)
			if err != nil {
				h.renderLoginFormWithReq(w, r, "Account unavailable.", next, false, "", "", false)
				return
			}
			username = ch.Username
			remember = ch.Remember
		} else {
			err := h.db.QueryRow(`
				SELECT id, password_hash, auth_token, is_mfa_enabled, totp_secret, recovery_codes_json
				FROM users WHERE username = ? AND is_active = 1
			`, username).Scan(&id, &hash, &token, &isMfa, &totpSecret, &recoveryJSON)

			if err != nil || !h.authSvc.CheckPassword(hash, password) {
				if err != nil {
					auth.DummyBcryptCompare(password)
				}
				h.rateLimiter.RecordFailure(clientIP)
				h.renderLoginFormWithReq(w, r, "The username and/or password you specified are not correct.", next, false, "", "", false)
				return
			}
		}

		// 2FA Verification
		if isMfa {
			if code == "" {
				// Password verified, issue short-lived server-side MFA challenge token (never embed password in HTML)
				challengeToken := auth.GenerateToken(32)
				h.mu.Lock()
				h.storeMFAChallengeLocked(challengeToken, mfaChallenge{
					UserID:    id,
					Username:  username,
					Remember:  remember,
					ExpiresAt: time.Now().Add(5 * time.Minute),
				})
				h.mu.Unlock()
				h.renderLoginFormWithReq(w, r, "", next, true, username, challengeToken, remember)
				return
			}

			valid := h.verifyTOTPAntiReplay(id, totpSecret, code)
			if !valid {
				consumed, newJSON := auth.VerifyAndConsumeRecoveryCode(recoveryJSON, code)
				if consumed {
					valid = true
					_, _ = h.db.Exec("UPDATE users SET recovery_codes_json = ? WHERE id = ?", newJSON, id)
				}
			}

			if !valid {
				h.rateLimiter.RecordFailure(clientIP)
				if mfaToken != "" {
					h.mu.Lock()
					if ch, ok := h.mfaChallenges[mfaToken]; ok {
						ch.Attempts++
						if ch.Attempts >= maxMFAChallengeAttempts {
							delete(h.mfaChallenges, mfaToken)
							h.mu.Unlock()
							h.renderLoginFormWithReq(w, r, "Too many invalid two-factor attempts. Please sign in again.", next, false, "", "", false)
							return
						}
						h.mfaChallenges[mfaToken] = ch
					}
					h.mu.Unlock()
				} else {
					mfaToken = auth.GenerateToken(32)
					h.mu.Lock()
					h.storeMFAChallengeLocked(mfaToken, mfaChallenge{
						UserID:    id,
						Username:  username,
						Remember:  remember,
						Attempts:  1,
						ExpiresAt: time.Now().Add(5 * time.Minute),
					})
					h.mu.Unlock()
				}
				h.renderLoginFormWithReq(w, r, "Invalid two-factor authentication code. Please try again.", next, true, username, mfaToken, remember)
				return
			}
			if mfaToken != "" {
				h.mu.Lock()
				delete(h.mfaChallenges, mfaToken)
				h.mu.Unlock()
			}
		}

		// Success!
		h.rateLimiter.Reset(clientIP)

		if token == "" {
			token = auth.GenerateToken(40)
			_, _ = h.db.Exec("UPDATE users SET auth_token = ? WHERE id = ?", token, id)
		}

		// Create an isolated per-login session token so individual sessions can be revoked
		sessionToken := auth.GenerateToken(40)
		_ = h.authSvc.CreateSession(id, sessionToken, r)

		maxAge := 0
		if remember {
			maxAge = 30 * 24 * 3600 // 30 days
		}

		isSecure := isSecureRequest(r)

		http.SetCookie(w, &http.Cookie{
			Name:     "sessionid",
			Value:    sessionToken,
			Path:     "/",
			MaxAge:   maxAge,
			HttpOnly: true,
			Secure:   isSecure,
			SameSite: http.SameSiteLaxMode,
		})
		http.SetCookie(w, &http.Cookie{
			Name:     "csrftoken",
			Value:    auth.GenerateToken(32),
			Path:     "/",
			MaxAge:   maxAge,
			HttpOnly: false,
			Secure:   isSecure,
			SameSite: http.SameSiteLaxMode,
		})

		http.Redirect(w, r, next, http.StatusFound)
		return
	}

	h.renderLoginFormWithReq(w, r, "", next, false, "", "", true)
}

func (h *AuthHandler) renderLoginForm(w http.ResponseWriter, errorMsg, next string, is2FA bool, username, mfaToken string, remember bool) {
	h.renderLoginFormWithReq(w, nil, errorMsg, next, is2FA, username, mfaToken, remember)
}

func (h *AuthHandler) renderLoginFormWithReq(w http.ResponseWriter, r *http.Request, errorMsg, next string, is2FA bool, username, mfaToken string, remember bool) {
	ps := getPortalStrings(r)
	oidcEnabled := h.oidcClient != nil && h.oidcClient.IsEnabled()
	oidcProvider := ""
	if oidcEnabled {
		oidcProvider = h.oidcClient.ProviderName()
	}
	renderPortalTemplate(w, http.StatusOK, "login.html", struct {
		S            PortalStrings
		ErrorMsg     string
		Next         string
		Is2FA        bool
		Username     string
		MFAToken     string
		Remember     bool
		OIDCEnabled  bool
		OIDCProvider string
	}{
		S:            ps,
		ErrorMsg:     errorMsg,
		Next:         next,
		Is2FA:        is2FA,
		Username:     username,
		MFAToken:     mfaToken,
		Remember:     remember,
		OIDCEnabled:  oidcEnabled,
		OIDCProvider: oidcProvider,
	})
}

func (h *AuthHandler) Logout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie("sessionid"); err == nil && c.Value != "" {
		_, _ = h.db.Exec("DELETE FROM user_sessions WHERE token_hash = ?", auth.HashToken(c.Value))
	}
	isSecure := isSecureRequest(r)
	http.SetCookie(w, &http.Cookie{
		Name:     "sessionid",
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   isSecure,
		SameSite: http.SameSiteLaxMode,
	})
	http.Redirect(w, r, "/accounts/login/", http.StatusFound)
}

func (h *AuthHandler) GetProfile(w http.ResponseWriter, r *http.Request) {
	user := GetUserFromContext(r.Context())
	if user == nil {
		http.Error(w, `{"detail": "Unauthorized"}`, http.StatusUnauthorized)
		return
	}

	var token string
	var isMfa bool
	_ = h.db.QueryRow("SELECT auth_token, is_mfa_enabled FROM users WHERE id = ?", user.ID).Scan(&token, &isMfa)

	resp := map[string]interface{}{
		"id":                  user.ID,
		"username":            user.Username,
		"email":               user.Email,
		"first_name":          user.FirstName,
		"last_name":           user.LastName,
		"has_usable_password": true,
		"is_mfa_enabled":      isMfa,
		"auth_token":          token,
		"social_accounts":     []interface{}{},
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(resp)
}

func (h *AuthHandler) UpdateProfile(w http.ResponseWriter, r *http.Request) {
	user := GetUserFromContext(r.Context())
	if user == nil {
		http.Error(w, `{"detail": "Unauthorized"}`, http.StatusUnauthorized)
		return
	}

	var payload struct {
		Email     *string `json:"email"`
		FirstName *string `json:"first_name"`
		LastName  *string `json:"last_name"`
		Password  *string `json:"password"`
	}
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	if payload.Email != nil {
		_, _ = h.db.Exec("UPDATE users SET email = ? WHERE id = ?", *payload.Email, user.ID)
	}
	if payload.FirstName != nil {
		_, _ = h.db.Exec("UPDATE users SET first_name = ? WHERE id = ?", *payload.FirstName, user.ID)
	}
	if payload.LastName != nil {
		_, _ = h.db.Exec("UPDATE users SET last_name = ? WHERE id = ?", *payload.LastName, user.ID)
	}
	if payload.Password != nil && *payload.Password != "" {
		if len(*payload.Password) < 8 {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"detail": "Password must be at least 8 characters long."}`))
			return
		}
		hash, err := h.authSvc.HashPassword(*payload.Password)
		if err == nil {
			_, _ = h.db.Exec("UPDATE users SET password_hash = ? WHERE id = ?", hash, user.ID)
			// Revoke other active sessions after password change
			_ = h.authSvc.RevokeOtherSessions(user.ID, extractTokenFromRequest(r))
		}
	}

	h.GetProfile(w, r)
}

// GetTotpSettings returns secret and QR SVG for enabling TOTP (Feature #15)
func (h *AuthHandler) GetTotpSettings(w http.ResponseWriter, r *http.Request) {
	user := GetUserFromContext(r.Context())
	if user == nil {
		http.Error(w, `{"detail": "Unauthorized"}`, http.StatusUnauthorized)
		return
	}
	username := user.Username

	secret, err := auth.GenerateSecret()
	if err != nil {
		http.Error(w, "Failed to generate TOTP secret", http.StatusInternalServerError)
		return
	}

	h.mu.Lock()
	h.pendingTOTP[user.ID] = secret
	h.mu.Unlock()

	qrSVG, err := auth.GenerateQRCodeSVG(secret, username, "Paperless-ngx")
	if err != nil {
		http.Error(w, "Failed to generate QR code SVG", http.StatusInternalServerError)
		return
	}

	resp := map[string]string{
		"secret": secret,
		"qr_svg": qrSVG,
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(resp)
}

// ActivateTotp verifies code and enables TOTP (Feature #15)
func (h *AuthHandler) ActivateTotp(w http.ResponseWriter, r *http.Request) {
	user := GetUserFromContext(r.Context())
	if user == nil {
		http.Error(w, `{"detail": "Unauthorized"}`, http.StatusUnauthorized)
		return
	}
	userID := user.ID

	var payload struct {
		Secret string `json:"secret"`
		Code   string `json:"code"`
	}
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	h.mu.Lock()
	expectedSecret, hasPending := h.pendingTOTP[userID]
	h.mu.Unlock()
	if !hasPending {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"detail": "No pending TOTP setup found. Please request GET /api/profile/totp/ first."}`))
		return
	}
	if payload.Secret != "" && payload.Secret != expectedSecret {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"detail": "TOTP secret mismatch. Please reload TOTP setup."}`))
		return
	}
	payload.Secret = expectedSecret

	clientIP := h.getClientIP(r)
	totpKey := "totp:" + clientIP
	if allowed, remaining := h.rateLimiter.Allow(totpKey); !allowed {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusTooManyRequests)
		_ = json.NewEncoder(w).Encode(map[string]interface{}{
			"success": false,
			"detail":  fmt.Sprintf("Too many verification attempts. Please wait %d seconds.", int(remaining.Seconds())),
		})
		return
	}

	if !auth.VerifyCode(payload.Secret, payload.Code) {
		h.rateLimiter.RecordFailure(totpKey)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]interface{}{
			"success": false,
			"detail":  "Invalid TOTP verification code. Please check your authenticator app time.",
		})
		return
	}
	h.rateLimiter.Reset(totpKey)
	if hasPending {
		h.mu.Lock()
		delete(h.pendingTOTP, userID)
		h.mu.Unlock()
	}

	recoveryCodes := auth.GenerateRecoveryCodes()
	recJSON, _ := json.Marshal(auth.HashRecoveryCodes(recoveryCodes))

	_, err := h.db.Exec(`
		UPDATE users
		SET totp_secret = ?, is_mfa_enabled = 1, recovery_codes_json = ?
		WHERE id = ?
	`, payload.Secret, string(recJSON), userID)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	resp := map[string]interface{}{
		"success":        true,
		"recovery_codes": recoveryCodes,
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(resp)
}

// DeactivateTotp disables TOTP for the current user (requires password or valid TOTP code confirmation).
func (h *AuthHandler) DeactivateTotp(w http.ResponseWriter, r *http.Request) {
	user := GetUserFromContext(r.Context())
	if user == nil {
		http.Error(w, `{"detail": "Unauthorized"}`, http.StatusUnauthorized)
		return
	}
	userID := user.ID

	var payload struct {
		Password string `json:"password"`
		Code     string `json:"code"`
	}
	if r.Body != nil {
		_ = json.NewDecoder(r.Body).Decode(&payload)
	}

	var passwordHash, totpSecret string
	var isMFAEnabled int
	if err := h.db.QueryRow("SELECT password_hash, COALESCE(totp_secret, ''), COALESCE(is_mfa_enabled, 0) FROM users WHERE id = ?", userID).Scan(&passwordHash, &totpSecret, &isMFAEnabled); err != nil {
		http.Error(w, `{"detail": "User not found"}`, http.StatusNotFound)
		return
	}
	if isMFAEnabled == 1 {
		verified := false
		if payload.Password != "" && h.authSvc.CheckPassword(passwordHash, payload.Password) {
			verified = true
		}
		if !verified && payload.Code != "" && totpSecret != "" && auth.VerifyCode(totpSecret, payload.Code) {
			verified = true
		}
		if !verified {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusForbidden)
			_, _ = w.Write([]byte(`{"detail": "Password or valid TOTP code is required to disable 2FA."}`))
			return
		}
	}

	_, _ = h.db.Exec("UPDATE users SET is_mfa_enabled = 0, totp_secret = '', recovery_codes_json = '[]' WHERE id = ?", userID)

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(true)
}

func (h *AuthHandler) GenerateAuthToken(w http.ResponseWriter, r *http.Request) {
	user := GetUserFromContext(r.Context())
	if user == nil {
		http.Error(w, `{"detail": "Unauthorized"}`, http.StatusUnauthorized)
		return
	}
	token := auth.GenerateToken(40)
	_, _ = h.db.Exec("UPDATE users SET auth_token = ? WHERE id = ?", token, user.ID)

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]string{"auth_token": token})
}

func (h *AuthHandler) ListSessions(w http.ResponseWriter, r *http.Request) {
	user := GetUserFromContext(r.Context())
	if user == nil {
		http.Error(w, `{"detail": "Unauthorized"}`, http.StatusUnauthorized)
		return
	}
	currentToken := extractTokenFromRequest(r)
	sessions, err := h.authSvc.ListUserSessions(user.ID, currentToken)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(sessions)
}

func (h *AuthHandler) RevokeSession(w http.ResponseWriter, r *http.Request) {
	user := GetUserFromContext(r.Context())
	if user == nil {
		http.Error(w, `{"detail": "Unauthorized"}`, http.StatusUnauthorized)
		return
	}
	sessionID, _ := strconv.Atoi(chi.URLParam(r, "id"))
	if sessionID <= 0 {
		http.Error(w, `{"detail": "Invalid session ID"}`, http.StatusBadRequest)
		return
	}
	if err := h.authSvc.RevokeSession(user.ID, sessionID); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *AuthHandler) RevokeOtherSessions(w http.ResponseWriter, r *http.Request) {
	user := GetUserFromContext(r.Context())
	if user == nil {
		http.Error(w, `{"detail": "Unauthorized"}`, http.StatusUnauthorized)
		return
	}
	currentToken := extractTokenFromRequest(r)
	if err := h.authSvc.RevokeOtherSessions(user.ID, currentToken); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func extractTokenFromRequest(r *http.Request) string {
	authHeader := r.Header.Get("Authorization")
	if authHeader != "" {
		parts := strings.SplitN(authHeader, " ", 2)
		if len(parts) == 2 {
			return parts[1]
		}
	}
	if c, err := r.Cookie("sessionid"); err == nil {
		return c.Value
	}
	return ""
}

func (h *AuthHandler) DisconnectSocialAccount(w http.ResponseWriter, r *http.Request) {
	var input struct {
		ID int `json:"id"`
	}
	_ = json.NewDecoder(r.Body).Decode(&input)
	w.Header().Set("Content-Type", "application/json")
	if input.ID > 0 {
		_ = json.NewEncoder(w).Encode(input.ID)
	} else {
		_ = json.NewEncoder(w).Encode(true)
	}
}

func (h *AuthHandler) GetSocialAccountProviders(w http.ResponseWriter, r *http.Request) {
	providers := []map[string]interface{}{}
	if h.oidcClient != nil && h.oidcClient.IsEnabled() {
		providers = append(providers, map[string]interface{}{
			"id":        "oidc",
			"name":      h.oidcClient.ProviderName(),
			"login_url": "/accounts/oidc/login/?process=connect",
		})
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(providers)
}

func (h *AuthHandler) Headless(w http.ResponseWriter, r *http.Request) {
	user := GetUserFromContext(r.Context())
	w.Header().Set("Content-Type", "application/json")
	var userData interface{}
	status := 200
	if user != nil {
		userData = map[string]interface{}{
			"id":         user.ID,
			"username":   user.Username,
			"email":      user.Email,
			"first_name": user.FirstName,
			"last_name":  user.LastName,
		}
	}
	resp := map[string]interface{}{
		"status": status,
		"data": map[string]interface{}{
			"user":    userData,
			"methods": []string{"password", "token"},
			"flows":   []map[string]interface{}{{"id": "login", "is_pending": false}},
		},
	}
	_ = json.NewEncoder(w).Encode(resp)
}

func (h *AuthHandler) OIDCLogin(w http.ResponseWriter, r *http.Request) {
	if h.oidcClient == nil || !h.oidcClient.IsEnabled() {
		http.Error(w, "OIDC / SSO is not configured on this server.", http.StatusServiceUnavailable)
		return
	}

	state := oidc.GenerateRandomState()
	nonce := oidc.GenerateRandomState()
	pkceVerifier, pkceChallenge := oidc.GeneratePKCEPair()
	next := cleanNextURL(r.URL.Query().Get("next"))

	stateValue := fmt.Sprintf("%s:%s", state, next)
	isSecure := isSecureRequest(r)

	http.SetCookie(w, &http.Cookie{
		Name:     "oidc_state",
		Value:    stateValue,
		Path:     "/",
		MaxAge:   300, // 5 minutes
		HttpOnly: true,
		Secure:   isSecure,
		SameSite: http.SameSiteLaxMode,
	})
	http.SetCookie(w, &http.Cookie{
		Name:     "oidc_pkce",
		Value:    pkceVerifier,
		Path:     "/",
		MaxAge:   300,
		HttpOnly: true,
		Secure:   isSecure,
		SameSite: http.SameSiteLaxMode,
	})

	authURL, err := h.oidcClient.GetAuthURLWithPKCE(r.Context(), state, "", pkceChallenge, nonce)
	if err != nil {
		http.Error(w, "Failed to initiate OIDC login: "+err.Error(), http.StatusInternalServerError)
		return
	}

	http.Redirect(w, r, authURL, http.StatusFound)
}

func (h *AuthHandler) OIDCCallback(w http.ResponseWriter, r *http.Request) {
	if h.oidcClient == nil || !h.oidcClient.IsEnabled() {
		http.Error(w, "OIDC / SSO is not configured", http.StatusServiceUnavailable)
		return
	}

	stateCookie, err := r.Cookie("oidc_state")
	if err != nil || stateCookie.Value == "" {
		http.Error(w, "Missing or expired OIDC state parameter", http.StatusBadRequest)
		return
	}

	parts := strings.SplitN(stateCookie.Value, ":", 2)
	expectedState := parts[0]
	next := "/"
	if len(parts) > 1 && parts[1] != "" {
		next = cleanNextURL(parts[1])
	}

	incomingState := r.URL.Query().Get("state")
	if subtle.ConstantTimeCompare([]byte(incomingState), []byte(expectedState)) != 1 {
		http.Error(w, "Invalid OIDC state parameter (CSRF protection)", http.StatusBadRequest)
		return
	}

	code := r.URL.Query().Get("code")
	if code == "" {
		http.Error(w, "Missing authorization code from OIDC provider", http.StatusBadRequest)
		return
	}

	isSecure := isSecureRequest(r)
	http.SetCookie(w, &http.Cookie{
		Name:     "oidc_state",
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   isSecure,
		SameSite: http.SameSiteLaxMode,
	})

	codeVerifier := ""
	if pkceCookie, err := r.Cookie("oidc_pkce"); err == nil {
		codeVerifier = pkceCookie.Value
	}
	http.SetCookie(w, &http.Cookie{
		Name:     "oidc_pkce",
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   isSecure,
		SameSite: http.SameSiteLaxMode,
	})

	tokenResp, err := h.oidcClient.ExchangeCodeWithPKCE(r.Context(), code, "", codeVerifier)
	if err != nil {
		http.Error(w, "Failed to exchange authorization code: "+err.Error(), http.StatusInternalServerError)
		return
	}

	userInfo, err := h.oidcClient.GetUserInfo(r.Context(), tokenResp.AccessToken)
	if err != nil {
		http.Error(w, "Failed to fetch userinfo from OIDC provider: "+err.Error(), http.StatusInternalServerError)
		return
	}

	var userID int
	var authToken string
	var isActive bool
	// Strictly match existing accounts by immutable OIDC subject identifier (never link by unverified email/username).
	err = h.db.QueryRow(`
		SELECT id, auth_token, is_active FROM users
		WHERE oidc_sub = ?
	`, userInfo.Sub).Scan(&userID, &authToken, &isActive)

	if err != nil {
		if !h.oidcAutoCreate {
			http.Error(w, "User auto-provisioning via OIDC is disabled.", http.StatusForbidden)
			return
		}
		username := userInfo.PreferredUsername
		if username == "" && userInfo.Email != "" {
			username = strings.Split(userInfo.Email, "@")[0]
		}
		if username == "" {
			username = "oidc_" + userInfo.Sub
		}

		// Prevent username collision with existing local accounts
		var existingID int
		if qErr := h.db.QueryRow("SELECT id FROM users WHERE username = ?", username).Scan(&existingID); qErr == nil {
			subSuffix := userInfo.Sub
			if len(subSuffix) > 8 {
				subSuffix = subSuffix[:8]
			}
			username = fmt.Sprintf("%s_oidc_%s", username, subSuffix)
		}

		newToken := auth.GenerateToken(40)
		res, err := h.db.Exec(`
			INSERT INTO users (username, email, first_name, last_name, oidc_sub, is_active, password_hash, auth_token)
			VALUES (?, ?, ?, ?, ?, 1, ?, ?)
		`, username, userInfo.Email, userInfo.GivenName, userInfo.FamilyName, userInfo.Sub, "oidc_auth_no_password", newToken)
		if err != nil {
			http.Error(w, "Failed to auto-provision user: "+err.Error(), http.StatusInternalServerError)
			return
		}
		id64, _ := res.LastInsertId()
		userID = int(id64)
		authToken = newToken
	} else if !isActive {
		http.Error(w, "Your user account is disabled", http.StatusForbidden)
		return
	} else {
		if authToken == "" {
			authToken = auth.GenerateToken(40)
			_, _ = h.db.Exec("UPDATE users SET auth_token = ? WHERE id = ?", authToken, userID)
		}
	}

	sessionToken := auth.GenerateToken(40)
	_ = h.authSvc.CreateSession(userID, sessionToken, r)

	maxAge := 30 * 24 * 3600 // 30 days
	http.SetCookie(w, &http.Cookie{
		Name:     "sessionid",
		Value:    sessionToken,
		Path:     "/",
		MaxAge:   maxAge,
		HttpOnly: true,
		Secure:   isSecure,
		SameSite: http.SameSiteLaxMode,
	})
	http.SetCookie(w, &http.Cookie{
		Name:     "csrftoken",
		Value:    auth.GenerateToken(32),
		Path:     "/",
		MaxAge:   maxAge,
		HttpOnly: false,
		Secure:   isSecure,
		SameSite: http.SameSiteLaxMode,
	})

	http.Redirect(w, r, next, http.StatusFound)
}
