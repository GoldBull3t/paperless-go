package backup

import (
	"archive/zip"
	"context"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"time"

	"paperless-go/internal/config"
	"paperless-go/internal/database"
)

type Manager struct {
	db  *database.DB
	cfg *config.Config
}

func NewManager(db *database.DB, cfg *config.Config) *Manager {
	return &Manager{db: db, cfg: cfg}
}

// CreateSnapshot creates an immediate zero-downtime backup and trims expired snapshots
func (m *Manager) CreateSnapshot() (string, error) {
	if err := os.MkdirAll(m.cfg.BackupDir, 0755); err != nil {
		return "", fmt.Errorf("failed to create backup directory: %w", err)
	}

	timestamp := time.Now().UTC().Format("2006-01-02_15-04-05")
	dstName := fmt.Sprintf("paperless-backup-%s.db", timestamp)
	dstPath := filepath.Join(m.cfg.BackupDir, dstName)

	if err := m.db.BackupTo(dstPath); err != nil {
		return "", fmt.Errorf("VACUUM INTO backup failed: %w", err)
	}

	slog.Info("Automated database backup created successfully", "path", dstPath)

	// Clean up snapshots older than retention days
	m.cleanupExpiredSnapshots()

	return dstPath, nil
}

// CreateFullBackupZip creates a self-contained disaster-recovery archive containing
// the atomic SQLite snapshot, media directories (originals, archive, thumbnails), and .secret_key.
func (m *Manager) CreateFullBackupZip() (string, error) {
	if err := os.MkdirAll(m.cfg.BackupDir, 0755); err != nil {
		return "", fmt.Errorf("failed to create backup directory: %w", err)
	}

	tmpDB, err := os.CreateTemp(m.cfg.BackupDir, "paperless-tmp-*.db")
	if err != nil {
		return "", fmt.Errorf("failed creating temp db snapshot: %w", err)
	}
	tmpDBPath := tmpDB.Name()
	_ = tmpDB.Close()
	defer os.Remove(tmpDBPath)

	if err := m.db.BackupTo(tmpDBPath); err != nil {
		return "", fmt.Errorf("VACUUM INTO backup failed: %w", err)
	}

	timestamp := time.Now().UTC().Format("2006-01-02_15-04-05")
	zipPath := filepath.Join(m.cfg.BackupDir, fmt.Sprintf("paperless-full-backup-%s.zip", timestamp))
	zf, err := os.Create(zipPath)
	if err != nil {
		return "", fmt.Errorf("failed creating backup zip: %w", err)
	}
	zw := zip.NewWriter(zf)

	addFile := func(srcPath, archiveName string) error {
		f, err := os.Open(srcPath)
		if err != nil {
			return err
		}
		defer f.Close()
		w, err := zw.Create(filepath.ToSlash(archiveName))
		if err != nil {
			return err
		}
		_, err = io.Copy(w, f)
		return err
	}

	if err := addFile(tmpDBPath, "paperless.db"); err != nil {
		_ = zw.Close()
		_ = zf.Close()
		_ = os.Remove(zipPath)
		return "", fmt.Errorf("failed adding database to zip: %w", err)
	}

	if m.cfg.MediaDir != "" {
		for _, sub := range []string{"originals", "archive", "thumbnails"} {
			subDir := filepath.Join(m.cfg.MediaDir, "documents", sub)
			_ = filepath.Walk(subDir, func(path string, info os.FileInfo, walkErr error) error {
				if walkErr != nil || info.IsDir() {
					return nil
				}
				rel, err := filepath.Rel(m.cfg.MediaDir, path)
				if err != nil {
					return nil
				}
				return addFile(path, rel)
			})
		}
	}

	if m.cfg.DataDir != "" {
		secretKeyPath := filepath.Join(m.cfg.DataDir, ".secret_key")
		if info, err := os.Stat(secretKeyPath); err == nil && !info.IsDir() {
			if err := addFile(secretKeyPath, ".secret_key"); err != nil {
				_ = zw.Close()
				_ = zf.Close()
				_ = os.Remove(zipPath)
				return "", fmt.Errorf("failed adding .secret_key to zip: %w", err)
			}
		}
	}

	if err := zw.Close(); err != nil {
		_ = zf.Close()
		_ = os.Remove(zipPath)
		return "", err
	}
	if err := zf.Close(); err != nil {
		_ = os.Remove(zipPath)
		return "", err
	}

	m.cleanupExpiredSnapshots()
	return zipPath, nil
}

func (m *Manager) cleanupExpiredSnapshots() {
	if m.cfg.BackupRetentionDays <= 0 {
		return
	}

	cutoff := time.Now().AddDate(0, 0, -m.cfg.BackupRetentionDays)
	entries, err := os.ReadDir(m.cfg.BackupDir)
	if err != nil {
		return
	}

	for _, entry := range entries {
		if entry.IsDir() || !strings.HasPrefix(entry.Name(), "paperless-backup-") || !strings.HasSuffix(entry.Name(), ".db") {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			continue
		}
		if info.ModTime().Before(cutoff) {
			targetPath := filepath.Join(m.cfg.BackupDir, entry.Name())
			if err := os.Remove(targetPath); err == nil {
				slog.Info("Removed expired backup snapshot", "file", entry.Name())
			}
		}
	}
}

// Start launches the scheduled background backup loop
func (m *Manager) Start(ctx context.Context) {
	if !m.cfg.BackupEnabled {
		slog.Info("Automated scheduled backups are disabled")
		return
	}

	intervalHours := m.cfg.BackupIntervalHours
	if intervalHours <= 0 {
		intervalHours = 24
	}

	ticker := time.NewTicker(time.Duration(intervalHours) * time.Hour)

	go func() {
		defer ticker.Stop()
		slog.Info("Automated backup scheduler active",
			"interval_hours", intervalHours,
			"retention_days", m.cfg.BackupRetentionDays,
			"dir", m.cfg.BackupDir,
		)

		for {
			select {
			case <-ticker.C:
				if _, err := m.CreateSnapshot(); err != nil {
					slog.Error("Scheduled automated backup failed", "error", err)
				}
			case <-ctx.Done():
				slog.Info("Automated backup scheduler stopped gracefully")
				return
			}
		}
	}()
}

