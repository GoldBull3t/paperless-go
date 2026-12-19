package config

import (
	"path/filepath"
	"testing"
)

func setTempConfigDirs(t *testing.T) {
	t.Helper()
	tmp := t.TempDir()
	t.Setenv("PAPERLESS_DATA_DIR", filepath.Join(tmp, "data"))
	t.Setenv("PAPERLESS_MEDIA_DIR", filepath.Join(tmp, "media"))
	t.Setenv("PAPERLESS_CONSUME_DIR", filepath.Join(tmp, "consume"))
}

func TestConfig_LoadDefaults(t *testing.T) {
	setTempConfigDirs(t)
	cfg := Load()
	if cfg == nil {
		t.Fatal("expected non-nil config")
	}
	if cfg.Port != 8000 {
		t.Errorf("expected default port 8000, got %d", cfg.Port)
	}
	if cfg.Host != "0.0.0.0" {
		t.Errorf("expected default host 0.0.0.0, got %s", cfg.Host)
	}
	if cfg.LogLevel != "info" {
		t.Errorf("expected default log level info, got %s", cfg.LogLevel)
	}
}

func TestConfig_LoadCustomEnvs(t *testing.T) {
	setTempConfigDirs(t)
	t.Setenv("PAPERLESS_PORT", "9999")
	t.Setenv("PAPERLESS_LOG_LEVEL", "debug")
	t.Setenv("PAPERLESS_LOG_FORMAT", "json")
	t.Setenv("PAPERLESS_ADMIN_USER", "custom_adm")
	t.Setenv("PAPERLESS_ADMIN_PASSWORD", "secretpass123")

	cfg := Load()
	if cfg.Port != 9999 {
		t.Errorf("expected port 9999, got %d", cfg.Port)
	}
	if cfg.LogLevel != "debug" {
		t.Errorf("expected log level debug, got %s", cfg.LogLevel)
	}
	if cfg.LogFormat != "json" {
		t.Errorf("expected log format json, got %s", cfg.LogFormat)
	}
	if cfg.AdminUser != "custom_adm" {
		t.Errorf("expected admin user custom_adm, got %s", cfg.AdminUser)
	}
	if cfg.AdminPassword != "secretpass123" {
		t.Errorf("expected admin password secretpass123, got %s", cfg.AdminPassword)
	}
}

