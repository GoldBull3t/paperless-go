package api

import (
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"paperless-go/internal/auth"
	"paperless-go/internal/vault"
)

func vaultClientIP(r *http.Request) string {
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

type VaultHandler struct {
	vm          *vault.VaultManager
	mediaDir    string
	rateLimiter *auth.RateLimiter
}

func NewVaultHandler(vm *vault.VaultManager, mediaDir ...string) *VaultHandler {
	vh := &VaultHandler{
		vm:          vm,
		rateLimiter: auth.NewRateLimiter(5, 5*time.Minute, 5*time.Minute),
	}
	if len(mediaDir) > 0 {
		vh.mediaDir = mediaDir[0]
	}
	return vh
}

// Setup (/api/vault/setup/) initializes master password and returns emergency recovery key
func (h *VaultHandler) Setup(w http.ResponseWriter, r *http.Request) {
	user := GetUserFromContext(r.Context())
	if user != nil && !user.IsSuperuser {
		http.Error(w, `{"detail": "Only superusers can configure the secure vault"}`, http.StatusForbidden)
		return
	}

	var input struct {
		MasterPassword  string `json:"master_password"`
		AutoLockMinutes int    `json:"auto_lock_minutes"`
	}
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	var recoveryKey string
	var err error
	if user != nil {
		recoveryKey, err = h.vm.SetupForUser(input.MasterPassword, input.AutoLockMinutes, user.ID)
	} else {
		recoveryKey, err = h.vm.Setup(input.MasterPassword, input.AutoLockMinutes)
	}
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"result":       "OK",
		"message":      "Vault successfully configured and unlocked",
		"recovery_key": recoveryKey,
	})
}

// Unlock (/api/vault/unlock/) unlocks the vault for user session
func (h *VaultHandler) Unlock(w http.ResponseWriter, r *http.Request) {
	ip := vaultClientIP(r)
	if h.rateLimiter != nil {
		if allowed, remaining := h.rateLimiter.Allow(ip); !allowed {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusTooManyRequests)
			_ = json.NewEncoder(w).Encode(map[string]string{
				"detail": fmt.Sprintf("Too many unlock attempts. Please wait %d seconds.", int(remaining.Seconds())),
			})
			return
		}
	}

	var input struct {
		MasterPassword string `json:"master_password"`
	}
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	var ok bool
	var remainingSec int
	var err error
	if user := GetUserFromContext(r.Context()); user != nil {
		ok, remainingSec, err = h.vm.UnlockForUser(input.MasterPassword, user.ID)
	} else {
		ok, remainingSec, err = h.vm.Unlock(input.MasterPassword)
	}
	if !ok || err != nil {
		if h.rateLimiter != nil {
			h.rateLimiter.RecordFailure(ip)
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"detail": "Invalid master password"}`))
		return
	}
	if h.rateLimiter != nil {
		h.rateLimiter.Reset(ip)
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"unlocked":           true,
		"expires_in_seconds": remainingSec,
	})
}

// Lock (/api/vault/lock/) locks the vault immediately and zeroes out memory keys
func (h *VaultHandler) Lock(w http.ResponseWriter, r *http.Request) {
	if user := GetUserFromContext(r.Context()); user != nil && !user.IsSuperuser && !h.vm.IsUnlockedForUser(user.ID) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`{"detail": "You do not have permission to lock this vault session."}`))
		return
	}
	h.vm.Lock()
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write([]byte(`{"unlocked": false, "message": "Vault locked"}`))
}

// Status (/api/vault/status/) reports vault configuration and lock state
func (h *VaultHandler) Status(w http.ResponseWriter, r *http.Request) {
	enabled, unlocked, remSec, docCount, err := h.vm.Status()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if user := GetUserFromContext(r.Context()); user != nil && unlocked && !h.vm.IsUnlockedForUser(user.ID) {
		unlocked = false
		remSec = 0
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"enabled":               enabled,
		"unlocked":              unlocked,
		"expires_in_seconds":    remSec,
		"vault_documents_count": docCount,
	})
}

// ChangePassword (/api/vault/change_password/) rotates master password and re-wraps VMEK
func (h *VaultHandler) ChangePassword(w http.ResponseWriter, r *http.Request) {
	user := GetUserFromContext(r.Context())
	if user != nil && !user.IsSuperuser {
		http.Error(w, `{"detail": "Only superusers can change vault master password"}`, http.StatusForbidden)
		return
	}

	ip := vaultClientIP(r)
	if h.rateLimiter != nil {
		if allowed, remaining := h.rateLimiter.Allow("chpwd:" + ip); !allowed {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusTooManyRequests)
			_ = json.NewEncoder(w).Encode(map[string]string{
				"detail": fmt.Sprintf("Too many attempts. Please wait %d seconds.", int(remaining.Seconds())),
			})
			return
		}
	}

	var input struct {
		OldMasterPassword string `json:"old_master_password"`
		NewMasterPassword string `json:"new_master_password"`
	}
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	if err := h.vm.ChangeMasterPassword(input.OldMasterPassword, input.NewMasterPassword); err != nil {
		if h.rateLimiter != nil {
			h.rateLimiter.RecordFailure("chpwd:" + ip)
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]string{"detail": err.Error()})
		return
	}
	if h.rateLimiter != nil {
		h.rateLimiter.Reset("chpwd:" + ip)
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]string{
		"result":  "OK",
		"message": "Master password changed and keys re-wrapped successfully",
	})
}

// Recover (/api/vault/recover/) recovers vault access with Emergency Recovery Key
func (h *VaultHandler) Recover(w http.ResponseWriter, r *http.Request) {
	if !requireSuperuser(w, r) {
		return
	}
	ip := vaultClientIP(r)
	if h.rateLimiter != nil {
		if allowed, remaining := h.rateLimiter.Allow("recover:" + ip); !allowed {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusTooManyRequests)
			_ = json.NewEncoder(w).Encode(map[string]string{
				"detail": fmt.Sprintf("Too many recovery attempts. Please wait %d seconds.", int(remaining.Seconds())),
			})
			return
		}
	}

	var input struct {
		RecoveryKey       string `json:"recovery_key"`
		NewMasterPassword string `json:"new_master_password"`
	}
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	var recErr error
	if user := GetUserFromContext(r.Context()); user != nil {
		recErr = h.vm.RecoverForUser(input.RecoveryKey, input.NewMasterPassword, user.ID)
	} else {
		recErr = h.vm.Recover(input.RecoveryKey, input.NewMasterPassword)
	}
	if recErr != nil {
		if h.rateLimiter != nil {
			h.rateLimiter.RecordFailure("recover:" + ip)
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusUnauthorized)
		_ = json.NewEncoder(w).Encode(map[string]string{"detail": recErr.Error()})
		return
	}
	if h.rateLimiter != nil {
		h.rateLimiter.Reset("recover:" + ip)
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]string{
		"result":  "OK",
		"message": "Vault successfully recovered and unlocked with new master password",
	})
}

// RotateKey (/api/vault/rotate_key/) rotates VMEK and re-encrypts all vault documents on physical disk
func (h *VaultHandler) RotateKey(w http.ResponseWriter, r *http.Request) {
	user := GetUserFromContext(r.Context())
	if user != nil && !user.IsSuperuser {
		http.Error(w, `{"detail": "Only superusers can rotate the vault encryption key"}`, http.StatusForbidden)
		return
	}
	ip := vaultClientIP(r)
	if h.rateLimiter != nil {
		if allowed, remaining := h.rateLimiter.Allow("rotate:" + ip); !allowed {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusTooManyRequests)
			_ = json.NewEncoder(w).Encode(map[string]string{
				"detail": fmt.Sprintf("Too many attempts. Please wait %d seconds.", int(remaining.Seconds())),
			})
			return
		}
	}

	var input struct {
		MasterPassword string `json:"master_password"`
	}
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	count, newRecoveryKey, err := h.vm.RotateVaultKeyWithRecovery(input.MasterPassword, h.mediaDir)
	if err != nil {
		if h.rateLimiter != nil {
			h.rateLimiter.RecordFailure("rotate:" + ip)
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]string{"detail": err.Error()})
		return
	}
	if h.rateLimiter != nil {
		h.rateLimiter.Reset("rotate:" + ip)
	}
	if user != nil {
		h.vm.SetUnlockedUserID(user.ID)
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"result":                "OK",
		"reencrypted_documents": count,
		"recovery_key":          newRecoveryKey,
		"message":               "Vault master encryption key rotated and documents re-encrypted. Save the new recovery key securely.",
	})
}

// ToggleDocumentVault (/api/documents/{id}/vault/) marks or unmarks document as vault protected
func (h *VaultHandler) ToggleDocumentVault(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.Atoi(chi.URLParam(r, "id"))
	user := GetUserFromContext(r.Context())
	if user != nil {
		exists, allowed := h.vm.CanAccessDocument(id, user.ID, user.IsSuperuser)
		if !exists {
			http.NotFound(w, r)
			return
		}
		if !allowed {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusForbidden)
			_, _ = w.Write([]byte(`{"detail": "You do not have permission to perform this action."}`))
			return
		}
	}
	isUnlocked := h.vm.IsUnlocked()
	if user != nil {
		isUnlocked = h.vm.IsUnlockedForUser(user.ID)
	}
	if !isUnlocked {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusLocked)
		_, _ = w.Write([]byte(`{"detail": "Vault is locked. Unlock vault to modify protected documents."}`))
		return
	}

	isVault, err := h.vm.ToggleDocument(id, h.mediaDir)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"document_id": id,
		"is_vault":    isVault,
		"message":     "Document vault status updated",
	})
}

// VaultPage serves the dedicated, modern web portal for secure vault management
func (h *VaultHandler) VaultPage(w http.ResponseWriter, r *http.Request) {
	renderPortalTemplate(w, http.StatusOK, "vault.html", struct{ S PortalStrings }{S: getPortalStrings(r)})
}
