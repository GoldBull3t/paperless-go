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

// CreateSnapshot creates an immediate zero-downtime DB snapshot (plus a full media+DB zip archive when MediaDir is set)
// and trims expired snapshots.
func (m *Manager) CreateSnapshot() (string, error) {
	if err := os.MkdirAll(m.cfg.BackupDir, 0700); err != nil {
		return "", fmt.Errorf("failed to create backup directory: %w", err)
	}

	timestamp := time.Now().UTC().Format("2006-01-02_15-04-05")
	dstName := fmt.Sprintf("paperless-backup-%s.db", timestamp)
	dstPath := filepath.Join(m.cfg.BackupDir, dstName)

	if err := m.db.BackupTo(dstPath); err != nil {
		return "", fmt.Errorf("VACUUM INTO backup failed: %w", err)
	}

	slog.Info("Automated database backup created successfully", "path", dstPath)

	// Also create a full archive including media documents (originals, archive, thumbnails) when configured
	if strings.TrimSpace(m.cfg.MediaDir) != "" {
		zipPath := filepath.Join(m.cfg.BackupDir, fmt.Sprintf("paperless-full-backup-%s.zip", timestamp))
		if err := m.createFullZipArchive(dstPath, zipPath); err != nil {
			slog.Error("Automated full media+DB backup archive failed", "path", zipPath, "error", err)
		} else {
			slog.Info("Automated full media+DB backup archive created successfully", "path", zipPath)
		}
	}

	// Clean up snapshots older than retention days
	m.cleanupExpiredSnapshots()

	return dstPath, nil
}

// CreateFullBackupZip creates an atomic DB snapshot and bundles it with all media directories into a zip archive.
func (m *Manager) CreateFullBackupZip() (string, error) {
	if err := os.MkdirAll(m.cfg.BackupDir, 0700); err != nil {
		return "", fmt.Errorf("failed to create backup directory: %w", err)
	}
	timestamp := time.Now().UTC().Format("2006-01-02_15-04-05")
	tmpDB := filepath.Join(m.cfg.BackupDir, fmt.Sprintf(".tmp-snapshot-%s.db", timestamp))
	defer os.Remove(tmpDB)

	if err := m.db.BackupTo(tmpDB); err != nil {
		return "", fmt.Errorf("VACUUM INTO backup failed: %w", err)
	}
	zipPath := filepath.Join(m.cfg.BackupDir, fmt.Sprintf("paperless-full-backup-%s.zip", timestamp))
	if err := m.createFullZipArchive(tmpDB, zipPath); err != nil {
		return "", err
	}
	m.cleanupExpiredSnapshots()
	return zipPath, nil
}

func (m *Manager) createFullZipArchive(dbSnapshotPath, zipDstPath string) error {
	tmpZip := zipDstPath + ".tmp"
	zf, err := os.OpenFile(tmpZip, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0600)
	if err != nil {
		return fmt.Errorf("failed creating temp zip: %w", err)
	}
	defer func() {
		if zf != nil {
			_ = zf.Close()
		}
	}()

	zw := zip.NewWriter(zf)

	// 1. Add DB snapshot
	dbFile, err := os.Open(dbSnapshotPath)
	if err != nil {
		_ = zw.Close()
		_ = os.Remove(tmpZip)
		return fmt.Errorf("failed opening db snapshot: %w", err)
	}
	dbEntry, err := zw.Create("paperless.db")
	if err != nil {
		_ = dbFile.Close()
		_ = zw.Close()
		_ = os.Remove(tmpZip)
		return err
	}
	if _, err := io.Copy(dbEntry, dbFile); err != nil {
		_ = dbFile.Close()
		_ = zw.Close()
		_ = os.Remove(tmpZip)
		return err
	}
	_ = dbFile.Close()

	// 2. Add key recovery README
	if rm, err := zw.Create("BACKUP_README.txt"); err == nil {
		_, _ = io.WriteString(rm, "paperless-go Automated Full Backup\n"+
			"Contains: paperless.db, documents/originals/, documents/archive/, documents/thumbnails/.\n"+
			"IMPORTANT: Keep a separate offline backup of data/.secret_key or PAPERLESS_ENCRYPTION_KEY if encryption-at-rest is enabled.\n")
	}

	// 3. Add media document directories
	for _, sub := range []string{"originals", "archive", "thumbnails"} {
		subDir := filepath.Join(m.cfg.MediaDir, "documents", sub)
		if _, statErr := os.Stat(subDir); os.IsNotExist(statErr) {
			continue
		}
		walkErr := filepath.Walk(subDir, func(path string, info os.FileInfo, err error) error {
			if err != nil {
				return err
			}
			if info.IsDir() {
				return nil
			}
			rel, err := filepath.Rel(m.cfg.MediaDir, path)
			if err != nil {
				return err
			}
			entry, err := zw.Create(filepath.ToSlash(rel))
			if err != nil {
				return err
			}
			f, err := os.Open(path)
			if err != nil {
				return err
			}
			defer f.Close()
			_, err = io.Copy(entry, f)
			return err
		})
		if walkErr != nil {
			_ = zw.Close()
			_ = os.Remove(tmpZip)
			return fmt.Errorf("failed archiving %s: %w", subDir, walkErr)
		}
	}

	if err := zw.Close(); err != nil {
		_ = os.Remove(tmpZip)
		return err
	}
	if err := zf.Close(); err != nil {
		zf = nil
		_ = os.Remove(tmpZip)
		return err
	}
	zf = nil
	return os.Rename(tmpZip, zipDstPath)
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
		name := entry.Name()
		isDB := strings.HasPrefix(name, "paperless-backup-") && strings.HasSuffix(name, ".db")
		isZip := strings.HasPrefix(name, "paperless-full-backup-") && strings.HasSuffix(name, ".zip")
		if entry.IsDir() || (!isDB && !isZip) {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			continue
		}
		if info.ModTime().Before(cutoff) {
			targetPath := filepath.Join(m.cfg.BackupDir, name)
			if err := os.Remove(targetPath); err == nil {
				slog.Info("Removed expired backup snapshot", "file", name)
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

