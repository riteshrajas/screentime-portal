//go:build !windows

package updater

import (
	"errors"
	"fmt"
	"os"
)

func applyBinary(targetExe, newExe string, onRestart func()) error {
	if targetExe == "" {
		return fmt.Errorf("target executable path is empty")
	}
	oldExe := targetExe + ".old"
	_ = os.Remove(oldExe)

	renamed := false
	if _, err := os.Stat(targetExe); err == nil {
		if err := os.Rename(targetExe, oldExe); err != nil {
			return fmt.Errorf("rename current executable: %w", err)
		}
		renamed = true
	}

	if err := copyFile(newExe, targetExe, 0o755); err != nil {
		if renamed {
			_ = os.Rename(oldExe, targetExe)
		}
		return fmt.Errorf("install updated binary: %w", err)
	}

	if onRestart != nil {
		onRestart()
	}
	return nil
}

// ApplyUpdateFromHelper replaces targetExe with downloadedExe on non-Windows hosts.
func ApplyUpdateFromHelper(downloadedExe, targetExe string) error {
	if targetExe == "" || downloadedExe == "" {
		return fmt.Errorf("downloadedExe and targetExe are required")
	}
	oldExe := targetExe + ".old"
	_ = os.Remove(oldExe)
	if _, err := os.Stat(targetExe); err == nil {
		if err := os.Rename(targetExe, oldExe); err != nil {
			return err
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return copyFile(downloadedExe, targetExe, 0o755)
}
