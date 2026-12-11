package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDefaultsOverlayAndAtomicSave(t *testing.T) {
	exeDir := t.TempDir()
	cfgDir := t.TempDir()

	// No files yet -> defaults
	s, err := Load(exeDir, cfgDir)
	if err != nil {
		t.Fatalf("Load empty: %v", err)
	}
	if s.AutoUpdate || s.Port != 8787 || s.UpdateIntervalHours != 6 || s.AllowLAN {
		t.Fatalf("unexpected defaults: %+v", s)
	}

	// Write defaults with AutoUpdate=true and Port=9000
	defs := DefaultSettings()
	defs.AutoUpdate = true
	defs.Port = 9000
	defs.UpdateURL = "https://example.com/update.json"
	if err := WriteDefaults(exeDir, defs); err != nil {
		t.Fatalf("WriteDefaults: %v", err)
	}

	s2, err := Load(exeDir, cfgDir)
	if err != nil {
		t.Fatalf("Load defaults only: %v", err)
	}
	if !s2.AutoUpdate || s2.Port != 9000 || s2.UpdateURL != "https://example.com/update.json" {
		t.Fatalf("defaults overlay mismatch: %+v", s2)
	}

	// User overrides AutoUpdate back to false and sets AllowLAN=true in config.json
	user := s2
	user.AutoUpdate = false
	user.AllowLAN = true
	user.UpdateURL = "http://100.64.1.2:8080/u.json"
	if err := Save(cfgDir, user); err != nil {
		t.Fatalf("Save user config: %v", err)
	}

	s3, err := Load(exeDir, cfgDir)
	if err != nil {
		t.Fatalf("Load overlaid: %v", err)
	}
	if s3.AutoUpdate {
		t.Fatalf("expected user config.json AutoUpdate=false to override defaults AutoUpdate=true")
	}
	if !s3.AllowLAN || s3.Port != 9000 || s3.UpdateURL != "http://100.64.1.2:8080/u.json" {
		t.Fatalf("unexpected overlaid settings: %+v", s3)
	}

	// No leftover .tmp files
	entries, err := os.ReadDir(cfgDir)
	if err != nil {
		t.Fatalf("ReadDir: %v", err)
	}
	for _, e := range entries {
		if filepath.Ext(e.Name()) == ".tmp" {
			t.Fatalf("unexpected leftover temp file: %s", e.Name())
		}
	}
}

func TestPartialOverlayAndInvalidJSON(t *testing.T) {
	exeDir := t.TempDir()
	cfgDir := t.TempDir()

	if err := os.WriteFile(DefaultsFilePath(exeDir), []byte(`{"auto_update": true}`), 0o644); err != nil {
		t.Fatalf("write defaults: %v", err)
	}
	if err := os.WriteFile(ConfigFilePath(cfgDir), []byte(`{"port": 8888}`), 0o644); err != nil {
		t.Fatalf("write config: %v", err)
	}

	s, err := Load(exeDir, cfgDir)
	if err != nil {
		t.Fatalf("Load partial: %v", err)
	}
	if !s.AutoUpdate || s.Port != 8888 || s.UpdateIntervalHours != 6 {
		t.Fatalf("unexpected partial overlay: %+v", s)
	}

	if err := os.WriteFile(ConfigFilePath(cfgDir), []byte(`{invalid`), 0o644); err != nil {
		t.Fatalf("write invalid: %v", err)
	}
	sErr, err := Load(exeDir, cfgDir)
	if err == nil {
		t.Fatalf("expected error on invalid JSON")
	}
	if !sErr.AutoUpdate || sErr.Port != 8787 {
		t.Fatalf("expected defaults preserved on invalid config error: %+v", sErr)
	}
}
