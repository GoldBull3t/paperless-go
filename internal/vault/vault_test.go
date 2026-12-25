package vault

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"paperless-go/internal/crypto"
	"paperless-go/internal/database"
)

func TestVaultManager_FullLifecycleAndEnvelopeEncryption(t *testing.T) {
	tmpDir, err := os.MkdirTemp("", "vault_test_*")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(tmpDir)

	dbPath := filepath.Join(tmpDir, "test.db")
	db, err := database.Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	mediaDir := filepath.Join(tmpDir, "media")
	originalsDir := filepath.Join(mediaDir, "documents", "originals")
	thumbnailsDir := filepath.Join(mediaDir, "documents", "thumbnails")
	_ = os.MkdirAll(originalsDir, 0755)
	_ = os.MkdirAll(thumbnailsDir, 0755)

	vm := NewVaultManager(db, mediaDir)

	// 1. Initial status: not enabled, locked
	enabled, unlocked, _, _, err := vm.Status()
	if err != nil {
		t.Fatalf("Status failed: %v", err)
	}
	if enabled || unlocked {
		t.Errorf("Expected vault disabled and locked initially, got enabled=%v, unlocked=%v", enabled, unlocked)
	}

	// 2. Setup master password & get emergency recovery key
	masterPass := "SuperSecretMasterKey2026!"
	recoveryKey, err := vm.Setup(masterPass, 30)
	if err != nil {
		t.Fatalf("Setup failed: %v", err)
	}
	if len(recoveryKey) == 0 || !strings.Contains(recoveryKey, "-") {
		t.Fatalf("Expected formatted recovery key, got: %q", recoveryKey)
	}

	// Setup automatically unlocks
	if !vm.IsUnlocked() {
		t.Errorf("Expected vault to be unlocked immediately after setup")
	}

	// 3. Test Physical Document Encryption on Disk when Toggled to Vault
	res, err := db.Exec("INSERT INTO documents (title, original_filename, checksum, mime_type) VALUES ('Passport', 'pass.pdf', 'chk1', 'application/pdf')")
	if err != nil {
		t.Fatalf("Failed to insert document: %v", err)
	}
	docID64, _ := res.LastInsertId()
	docID := int(docID64)

	docFilePath := filepath.Join(originalsDir, fmt.Sprintf("%07d.pdf", docID))
	plainContent := "CONFIDENTIAL IDENTITY PASSPORT DATA #998877"
	if err := os.WriteFile(docFilePath, []byte(plainContent), 0644); err != nil {
		t.Fatalf("Failed writing test doc: %v", err)
	}

	isVault, err := vm.ToggleDocument(docID)
	if err != nil {
		t.Fatalf("ToggleDocument failed: %v", err)
	}
	if !isVault {
		t.Errorf("Expected document to be marked as vault-protected, got false")
	}

	// Verify file on disk is physically encrypted with Vault Magic Header
	isEncrypted, err := crypto.IsVaultEncryptedFile(docFilePath)
	if err != nil || !isEncrypted {
		t.Fatalf("Expected file on disk to be vault-encrypted with PPLX:VAULT:1 header, isEncrypted=%v, err=%v", isEncrypted, err)
	}

	rawDiskData, _ := os.ReadFile(docFilePath)
	if strings.Contains(string(rawDiskData), plainContent) {
		t.Errorf("Security flaw: Plaintext leaked inside vault-encrypted file on disk!")
	}

	// 4. Test Stream Decryption when Unlocked
	stream, err := vm.OpenDecryptedStream(docFilePath)
	if err != nil {
		t.Fatalf("OpenDecryptedStream failed: %v", err)
	}
	decryptedBytes, _ := io.ReadAll(stream)
	stream.Close()
	if string(decryptedBytes) != plainContent {
		t.Errorf("Decrypted content mismatch: expected %q, got %q", plainContent, string(decryptedBytes))
	}

	// 5. Test Lock and Security Denials
	vm.Lock()
	if vm.IsUnlocked() {
		t.Errorf("Expected vault to be locked after calling Lock()")
	}

	_, err = vm.OpenDecryptedStream(docFilePath)
	if err != ErrVaultLocked {
		t.Errorf("Expected ErrVaultLocked when opening stream on locked vault, got %v", err)
	}

	// 6. Test Unlock with bad password
	ok, _, err := vm.Unlock("wrongpassword")
	if ok || err == nil {
		t.Errorf("Expected Unlock to fail with wrong password, got ok=%v, err=%v", ok, err)
	}

	// 7. Test Unlock with correct password
	ok, remSec, err := vm.Unlock(masterPass)
	if !ok || err != nil {
		t.Fatalf("Unlock with valid password failed: %v", err)
	}
	if remSec <= 0 {
		t.Errorf("Expected remaining seconds > 0, got %d", remSec)
	}
	if !vm.IsUnlocked() {
		t.Errorf("Expected vault to be unlocked after valid Unlock")
	}

	// 8. Test Master Password Change (Re-wrapping VMEK)
	newPass := "EvenMoreSecretPassphrase2027#!"
	if err := vm.ChangeMasterPassword(masterPass, newPass); err != nil {
		t.Fatalf("ChangeMasterPassword failed: %v", err)
	}

	vm.Lock()
	// Old password must fail
	ok, _, _ = vm.Unlock(masterPass)
	if ok {
		t.Errorf("Old master password should no longer work after change")
	}
	// New password must succeed
	ok, _, err = vm.Unlock(newPass)
	if !ok || err != nil {
		t.Fatalf("Unlock with new master password failed: %v", err)
	}

	// Stream decryption still works with re-wrapped key
	s2, err := vm.OpenDecryptedStream(docFilePath)
	if err != nil {
		t.Fatalf("Decryption after password change failed: %v", err)
	}
	dBytes2, _ := io.ReadAll(s2)
	s2.Close()
	if string(dBytes2) != plainContent {
		t.Errorf("Content mismatch after password change: %q", string(dBytes2))
	}

	// 9. Test Emergency Recovery Key
	vm.Lock()
	recoveredPass := "RecoveredPasswordAfterLostPass2028!"
	if err := vm.Recover(recoveryKey, recoveredPass); err != nil {
		t.Fatalf("Recover failed: %v", err)
	}
	if !vm.IsUnlocked() {
		t.Errorf("Expected vault to be unlocked after successful recovery")
	}

	// 10. Test Key Rotation (Re-encrypting all vault documents on physical disk)
	reencryptedCount, err := vm.RotateVaultKey(recoveredPass, mediaDir)
	if err != nil {
		t.Fatalf("RotateVaultKey failed: %v", err)
	}
	if reencryptedCount != 1 {
		t.Errorf("Expected 1 document re-encrypted, got %d", reencryptedCount)
	}

	// Verify document is still completely intact after VMEK rotation
	s3, err := vm.OpenDecryptedStream(docFilePath)
	if err != nil {
		t.Fatalf("OpenDecryptedStream failed after key rotation: %v", err)
	}
	dBytes3, _ := io.ReadAll(s3)
	s3.Close()
	if string(dBytes3) != plainContent {
		t.Errorf("Content corrupted after key rotation: %q", string(dBytes3))
	}

	// 11. Test Untoggle from Vault (decrypts physical file back to standard)
	isVault2, err := vm.ToggleDocument(docID)
	if err != nil {
		t.Fatalf("ToggleDocument back failed: %v", err)
	}
	if isVault2 {
		t.Errorf("Expected document to be unmarked from vault, got true")
	}

	// Physical file on disk is back to plaintext
	isStillEnc, _ := crypto.IsVaultEncryptedFile(docFilePath)
	if isStillEnc {
		t.Errorf("Expected file to be decrypted on untoggle, but still has vault magic header")
	}
	finalBytes, _ := os.ReadFile(docFilePath)
	if string(finalBytes) != plainContent {
		t.Errorf("Expected plaintext content on untoggled disk file: got %q", string(finalBytes))
	}
}

func TestVault_AutoLockExpiration(t *testing.T) {
	tmpDir := t.TempDir()
	db, err := database.Open(filepath.Join(tmpDir, "test_autolock.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	vm := NewVaultManager(db)
	_, err = vm.Setup("MasterKey2026!", 1)
	if err != nil {
		t.Fatal(err)
	}

	if !vm.IsUnlocked() {
		t.Errorf("Expected vault unlocked after setup")
	}

	// Artificially expire the unlock duration
	vm.mu.Lock()
	vm.unlockedUntil = time.Now().Add(-1 * time.Second)
	vm.mu.Unlock()

	// Calling IsUnlocked should detect expiration, zeroize and lock
	if vm.IsUnlocked() {
		t.Errorf("Expected vault to auto-lock after expiration time")
	}
}

func TestVault_RotateKeyRotatesRecoveryAndShredsThumb(t *testing.T) {
	tmpDir := t.TempDir()
	db, err := database.Open(filepath.Join(tmpDir, "rotate_rec.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	mediaDir := filepath.Join(tmpDir, "media")
	origDir := filepath.Join(mediaDir, "documents", "originals")
	thumbDir := filepath.Join(mediaDir, "documents", "thumbnails")
	_ = os.MkdirAll(origDir, 0755)
	_ = os.MkdirAll(thumbDir, 0755)

	vm := NewVaultManager(db, mediaDir)
	oldRecKey, err := vm.SetupForUser("InitialMaster2026!", 15, 42)
	if err != nil {
		t.Fatal(err)
	}
	if !vm.IsUnlockedForUser(42) || vm.IsUnlockedForUser(99) {
		t.Fatalf("SetupForUser did not enforce per-user vault isolation")
	}

	res, err := db.Exec("INSERT INTO documents (title, original_filename, checksum, mime_type) VALUES ('Secret', 'sec.pdf', 'chk-r', 'application/pdf')")
	if err != nil {
		t.Fatal(err)
	}
	docID64, _ := res.LastInsertId()
	docID := int(docID64)

	origPath := filepath.Join(origDir, fmt.Sprintf("%07d.pdf", docID))
	thumbPath := filepath.Join(thumbDir, fmt.Sprintf("%07d.png", docID))
	plain := "TOP SECRET ROTATION TEST"
	_ = os.WriteFile(origPath, []byte(plain), 0644)
	_ = os.WriteFile(thumbPath, []byte("plaintext-thumb-bytes"), 0644)

	if _, err := vm.ToggleDocument(docID); err != nil {
		t.Fatalf("ToggleDocument failed: %v", err)
	}
	if _, err := os.Stat(thumbPath); !os.IsNotExist(err) {
		t.Fatalf("Expected plaintext thumbnail to be shredded on vault lock-in")
	}

	count, newRecKey, err := vm.RotateVaultKeyWithRecovery("InitialMaster2026!", mediaDir)
	if err != nil || count != 1 || newRecKey == "" || newRecKey == oldRecKey {
		t.Fatalf("RotateVaultKeyWithRecovery failed: count=%d newRecKey=%q err=%v", count, newRecKey, err)
	}

	vm.Lock()
	if err := vm.RecoverForUser(oldRecKey, "NewPass123!", 42); err == nil {
		t.Fatalf("Expected old recovery key to be rejected after VMEK rotation")
	}
	if err := vm.RecoverForUser(newRecKey, "NewPass123!", 42); err != nil {
		t.Fatalf("Expected new recovery key to succeed after VMEK rotation: %v", err)
	}
	s, err := vm.OpenDecryptedStream(origPath)
	if err != nil {
		t.Fatalf("OpenDecryptedStream failed after recovery: %v", err)
	}
	got, _ := io.ReadAll(s)
	_ = s.Close()
	if string(got) != plain {
		t.Fatalf("Decrypted content mismatch: got %q want %q", string(got), plain)
	}
}

func TestVault_ChangePasswordRequiresOldWhileUnlocked(t *testing.T) {
	tmpDir := t.TempDir()
	db, err := database.Open(filepath.Join(tmpDir, "chpwd.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	vm := NewVaultManager(db, tmpDir)
	if _, err := vm.Setup("CorrectOldPass123!", 15); err != nil {
		t.Fatal(err)
	}
	if !vm.IsUnlocked() {
		t.Fatal("expected vault to be unlocked after Setup")
	}

	// Must reject empty or wrong old password even while unlocked (MASTER-01)
	if err := vm.ChangeMasterPassword("", "AttackerPass123!"); err == nil {
		t.Fatal("expected error when oldPassword is empty while unlocked")
	}
	if err := vm.ChangeMasterPassword("WrongOldPass123!", "AttackerPass123!"); err == nil {
		t.Fatal("expected error when oldPassword is wrong while unlocked")
	}

	// Original password must still unlock
	vm.Lock()
	if ok, _, err := vm.Unlock("CorrectOldPass123!"); !ok || err != nil {
		t.Fatalf("original password should still work after rejected change: ok=%v err=%v", ok, err)
	}
}

func TestVault_RotateKeyAtomicOnMidLoopFailure(t *testing.T) {
	tmpDir := t.TempDir()
	db, err := database.Open(filepath.Join(tmpDir, "atomic_rot.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	mediaDir := filepath.Join(tmpDir, "media")
	origDir := filepath.Join(mediaDir, "documents", "originals")
	_ = os.MkdirAll(origDir, 0755)

	vm := NewVaultManager(db, mediaDir)
	if _, err := vm.Setup("AtomicPass2026!", 15); err != nil {
		t.Fatal(err)
	}

	res1, err := db.Exec("INSERT INTO documents (title, original_filename, checksum, mime_type) VALUES ('Doc1', 'doc1.pdf', 'c1', 'application/pdf')")
	if err != nil {
		t.Fatal(err)
	}
	id1, _ := res1.LastInsertId()
	path1 := filepath.Join(origDir, fmt.Sprintf("%07d.pdf", id1))
	plain1 := "DOC1_SECRET_BYTES"
	_ = os.WriteFile(path1, []byte(plain1), 0644)
	if _, err := vm.ToggleDocument(int(id1)); err != nil {
		t.Fatal(err)
	}

	res2, err := db.Exec("INSERT INTO documents (title, original_filename, checksum, mime_type, is_vault) VALUES ('Doc2', 'doc2.pdf', 'c2', 'application/pdf', 1)")
	if err != nil {
		t.Fatal(err)
	}
	id2, _ := res2.LastInsertId()
	path2 := filepath.Join(origDir, fmt.Sprintf("%07d.pdf", id2))
	// Corrupt doc2 ciphertext so phase 1 decryption fails mid-loop
	corruptPayload := append(append([]byte{}, crypto.VaultMagicHeader...), []byte("corrupted-payload-bytes")...)
	_ = os.WriteFile(path2, corruptPayload, 0644)

	if _, _, err := vm.RotateVaultKeyWithRecovery("AtomicPass2026!", mediaDir); err == nil {
		t.Fatal("expected rotation to fail when doc2 is corrupted")
	}

	// Doc1 MUST still be decryptable with the unchanged old VMEK (MASTER-02)
	s, err := vm.OpenDecryptedStream(path1)
	if err != nil {
		t.Fatalf("doc1 became undecryptable after failed mid-loop rotation: %v", err)
	}
	got, _ := io.ReadAll(s)
	_ = s.Close()
	if string(got) != plain1 {
		t.Fatalf("doc1 content mismatch after failed rotation: got %q want %q", string(got), plain1)
	}
	// Ensure no leftover staged files remain
	if _, err := os.Stat(path1 + ".rot_v2.tmp"); !os.IsNotExist(err) {
		t.Fatalf("expected staged temp file to be cleaned up on rollback")
	}
}
