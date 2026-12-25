package backup

import (
	"archive/zip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"

	"paperless-go/internal/config"
	"paperless-go/internal/database"
)

func TestBackupManager_CreateSnapshotAndRotation(t *testing.T) {
	tmpDir := t.TempDir()
	dbPath := filepath.Join(tmpDir, "test.db")
	db, err := database.Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	backupDir := filepath.Join(tmpDir, "backups")
	cfg := &config.Config{
		DatabasePath:        dbPath,
		BackupEnabled:       true,
		BackupDir:           backupDir,
		BackupRetentionDays: 2,
	}

	mgr := NewManager(db, cfg)

	// 1. Create a snapshot
	snapPath, err := mgr.CreateSnapshot()
	if err != nil {
		t.Fatalf("CreateSnapshot failed: %v", err)
	}

	if fi, err := os.Stat(snapPath); err != nil || fi.Size() == 0 {
		t.Fatalf("Expected non-empty backup file at %s", snapPath)
	}

	// 2. Simulate an expired backup file (> 2 days old)
	oldName := filepath.Join(backupDir, "paperless-backup-2020-01-01_00-00-00.db")
	_ = os.WriteFile(oldName, []byte("legacy-backup"), 0644)
	oldTime := time.Now().AddDate(0, 0, -10)
	_ = os.Chtimes(oldName, oldTime, oldTime)

	// Run cleanup
	mgr.cleanupExpiredSnapshots()

	if _, err := os.Stat(oldName); !os.IsNotExist(err) {
		t.Errorf("Expected expired backup to be pruned, but it still exists")
	}

	// 3. Test background scheduler start and graceful stop
	ctx, cancel := context.WithCancel(context.Background())
	mgr.Start(ctx)
	cancel() // should stop gracefully
}


func TestBackupManager_FullZipAndRealRestore(t *testing.T) {
	srcDir := t.TempDir()
	dbPath := filepath.Join(srcDir, "test.db")
	db, err := database.Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	// Seed document and media files + .secret_key
	_, err = db.Exec("INSERT INTO documents (title, content, original_filename, checksum, mime_type) VALUES ('DR Contract', 'confidential text', 'contract.pdf', 'chk-dr', 'application/pdf')")
	if err != nil {
		t.Fatal(err)
	}
	expectedContent := map[string][]byte{
		"documents/originals/0000001.pdf":  []byte("%PDF-1.4 original contract"),
		"documents/archive/0000001.pdf":    []byte("%PDF-1.4 archive contract"),
		"documents/thumbnails/0000001.png": []byte("PNG thumbnail bytes"),
		".secret_key":                      []byte("0123456789abcdef0123456789abcdef"),
	}
	for rel, data := range expectedContent {
		full := filepath.Join(srcDir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, data, 0o600); err != nil {
			t.Fatal(err)
		}
	}

	backupDir := filepath.Join(srcDir, "backups")
	cfg := &config.Config{
		DataDir:             srcDir,
		MediaDir:            srcDir,
		DatabasePath:        dbPath,
		BackupEnabled:       true,
		BackupDir:           backupDir,
		BackupRetentionDays: 7,
	}
	mgr := NewManager(db, cfg)
	zipPath, err := mgr.CreateFullBackupZip()
	if err != nil {
		t.Fatalf("CreateFullBackupZip failed: %v", err)
	}

	// Real restore into a completely clean directory
	restoreDir := t.TempDir()
	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		t.Fatalf("failed opening backup zip: %v", err)
	}
	defer zr.Close()
	for _, f := range zr.File {
		dst := filepath.Join(restoreDir, filepath.FromSlash(f.Name))
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			t.Fatal(err)
		}
		rc, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		out, err := os.Create(dst)
		if err != nil {
			_ = rc.Close()
			t.Fatal(err)
		}
		if _, err := io.Copy(out, rc); err != nil {
			_ = out.Close()
			_ = rc.Close()
			t.Fatal(err)
		}
		_ = out.Close()
		_ = rc.Close()
	}

	// Verify restored SQLite DB integrity and row
	restoredDB, err := database.Open(filepath.Join(restoreDir, "paperless.db"))
	if err != nil {
		t.Fatalf("failed opening restored DB: %v", err)
	}
	defer restoredDB.Close()
	var integrity string
	if err := restoredDB.QueryRow("PRAGMA integrity_check").Scan(&integrity); err != nil || integrity != "ok" {
		t.Fatalf("restored DB integrity check failed: %q err=%v", integrity, err)
	}
	var title string
	if err := restoredDB.QueryRow("SELECT title FROM documents WHERE id = 1").Scan(&title); err != nil || title != "DR Contract" {
		t.Fatalf("restored DB missing document row: title=%q err=%v", title, err)
	}

	// Verify SHA-256 of every restored file (and confirm .secret_key stays separated from backup zip)
	for rel, origData := range expectedContent {
		if rel == ".secret_key" {
			if _, err := os.Stat(filepath.Join(restoreDir, filepath.FromSlash(rel))); !os.IsNotExist(err) {
				t.Fatalf("expected .secret_key to stay excluded from backup archive for key separation")
			}
			continue
		}
		gotData, err := os.ReadFile(filepath.Join(restoreDir, filepath.FromSlash(rel)))
		if err != nil {
			t.Fatalf("missing restored file %s: %v", rel, err)
		}
		origSum := sha256.Sum256(origData)
		gotSum := sha256.Sum256(gotData)
		if hex.EncodeToString(origSum[:]) != hex.EncodeToString(gotSum[:]) {
			t.Fatalf("SHA-256 mismatch on restored file %s", rel)
		}
	}
}
