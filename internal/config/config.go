package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

const (
	ConfigFileName   = "config.json"
	DefaultsFileName = "config.defaults.json"
	AppDirName       = "ScreenTimePortal"
)

// Settings holds persisted application configuration.
type Settings struct {
	AutoUpdate          bool   `json:"auto_update"`
	UpdateURL           string `json:"update_url"`
	UpdateIntervalHours int    `json:"update_interval_hours"`
	Port                int    `json:"port"`
	AllowLAN            bool   `json:"allow_lan"`
}

type settingsOverlay struct {
	AutoUpdate          *bool   `json:"auto_update"`
	UpdateURL           *string `json:"update_url"`
	UpdateIntervalHours *int    `json:"update_interval_hours"`
	Port                *int    `json:"port"`
	AllowLAN            *bool   `json:"allow_lan"`
}

// DefaultSettings returns default v1.1.0 settings.
func DefaultSettings() Settings {
	return Settings{
		AutoUpdate:          false,
		UpdateURL:           "",
		UpdateIntervalHours: 6,
		Port:                8787,
		AllowLAN:            false,
	}
}

// DefaultConfigDir returns the per-user configuration directory:
// %LOCALAPPDATA%\ScreenTimePortal on Windows, or <UserConfigDir>/screentime-portal elsewhere.
func DefaultConfigDir() string {
	if runtime.GOOS == "windows" {
		if localAppData := strings.TrimSpace(os.Getenv("LOCALAPPDATA")); localAppData != "" {
			return filepath.Join(localAppData, AppDirName)
		}
		if cfgDir, err := os.UserConfigDir(); err == nil && strings.TrimSpace(cfgDir) != "" {
			return filepath.Join(cfgDir, AppDirName)
		}
		return "."
	}
	if cfgDir, err := os.UserConfigDir(); err == nil && strings.TrimSpace(cfgDir) != "" {
		return filepath.Join(cfgDir, "screentime-portal")
	}
	return "."
}

// DefaultExeDir returns the directory containing the current executable, falling back to ".".
func DefaultExeDir() string {
	if exe, err := os.Executable(); err == nil && exe != "" {
		return filepath.Dir(exe)
	}
	return "."
}

// ConfigFilePath returns the path to config.json inside configDir.
func ConfigFilePath(configDir string) string {
	return filepath.Join(configDir, ConfigFileName)
}

// DefaultsFilePath returns the path to config.defaults.json inside exeDir.
func DefaultsFilePath(exeDir string) string {
	return filepath.Join(exeDir, DefaultsFileName)
}

// Normalize ensures numeric bounds on Settings remain valid.
func (s Settings) Normalize() Settings {
	if s.UpdateIntervalHours < 1 {
		s.UpdateIntervalHours = 6
	}
	if s.Port < 1 || s.Port > 65535 {
		s.Port = 8787
	}
	s.UpdateURL = strings.TrimSpace(s.UpdateURL)
	return s
}

// Load reads <exeDir>/config.defaults.json (if present) overlaid by <configDir>/config.json (if present).
func Load(exeDir, configDir string) (Settings, error) {
	s := DefaultSettings()

	if exeDir != "" {
		if err := overlayFromFile(&s, DefaultsFilePath(exeDir)); err != nil {
			return s.Normalize(), fmt.Errorf("load defaults: %w", err)
		}
	}
	if configDir != "" {
		if err := overlayFromFile(&s, ConfigFilePath(configDir)); err != nil {
			return s.Normalize(), fmt.Errorf("load config: %w", err)
		}
	}
	return s.Normalize(), nil
}

func overlayFromFile(dst *Settings, path string) error {
	raw, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	if len(strings.TrimSpace(string(raw))) == 0 {
		return nil
	}
	var ov settingsOverlay
	if err := json.Unmarshal(raw, &ov); err != nil {
		return err
	}
	if ov.AutoUpdate != nil {
		dst.AutoUpdate = *ov.AutoUpdate
	}
	if ov.UpdateURL != nil {
		dst.UpdateURL = strings.TrimSpace(*ov.UpdateURL)
	}
	if ov.UpdateIntervalHours != nil && *ov.UpdateIntervalHours > 0 {
		dst.UpdateIntervalHours = *ov.UpdateIntervalHours
	}
	if ov.Port != nil && *ov.Port >= 1 && *ov.Port <= 65535 {
		dst.Port = *ov.Port
	}
	if ov.AllowLAN != nil {
		dst.AllowLAN = *ov.AllowLAN
	}
	return nil
}

// Save atomically writes Settings to <configDir>/config.json.
func Save(configDir string, s Settings) error {
	if strings.TrimSpace(configDir) == "" {
		return fmt.Errorf("configDir must not be empty")
	}
	return writeJSONAtomic(ConfigFilePath(configDir), s.Normalize())
}

// WriteDefaults atomically writes Settings to <exeDir>/config.defaults.json.
func WriteDefaults(exeDir string, s Settings) error {
	if strings.TrimSpace(exeDir) == "" {
		return fmt.Errorf("exeDir must not be empty")
	}
	return writeJSONAtomic(DefaultsFilePath(exeDir), s.Normalize())
}

func writeJSONAtomic(targetPath string, s Settings) error {
	dir := filepath.Dir(targetPath)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("create config dir: %w", err)
	}
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal settings: %w", err)
	}
	data = append(data, '\n')

	base := filepath.Base(targetPath)
	tmp, err := os.CreateTemp(dir, base+".*.tmp")
	if err != nil {
		return fmt.Errorf("create temp file: %w", err)
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()

	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("write temp file: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("sync temp file: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close temp file: %w", err)
	}
	if err := os.Rename(tmpPath, targetPath); err != nil {
		return fmt.Errorf("rename temp file: %w", err)
	}
	cleanup = false
	return nil
}
