//go:build !windows

package installer

import (
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

// AutoInstallFlags records CLI flags that suppress interactive auto-install.
type AutoInstallFlags struct {
	Portable    bool
	Demo        bool
	NoInstall   bool
	Install     bool
	Uninstall   bool
	ApplyUpdate bool
}

// InstallOptions configures RunInteractiveInstall.
type InstallOptions struct {
	InstallFlag   bool
	AutoUpdateSet bool
	AutoUpdate    bool
	Port          int
	UserConfigDir string
	AllowLAN      bool
}

// InstallDir returns the directory containing the running executable on non-Windows hosts.
func InstallDir() string {
	if exe, err := os.Executable(); err == nil && exe != "" {
		return filepath.Dir(exe)
	}
	return "."
}

// InstalledExePath returns the current executable path on non-Windows hosts.
func InstalledExePath() string {
	if exe, err := os.Executable(); err == nil && exe != "" {
		return exe
	}
	return "./screentime-portal"
}

// IsInstalledInProgramFiles checks whether exePath is under Windows Program Files\ScreenTimePortal.
func IsInstalledInProgramFiles(exePath string) bool {
	return isPathInProgramFiles(exePath, "")
}

// ShouldAutoInstall always returns false on non-Windows hosts.
func ShouldAutoInstall(exePath string, flags AutoInstallFlags) bool {
	return shouldAutoInstallForOS(runtime.GOOS, exePath, flags)
}

func isPathInProgramFiles(exePath, installDir string) bool {
	normExe := normalizeWindowsPath(exePath)
	if normExe == "" {
		return false
	}
	lastSlash := strings.LastIndexByte(normExe, '/')
	if lastSlash <= 0 {
		return false
	}
	exeDir := normExe[:lastSlash]

	candidates := []string{
		"c:/program files/screentimeportal",
		"c:/program files (x86)/screentimeportal",
	}
	if normInstall := normalizeWindowsPath(installDir); normInstall != "" {
		candidates = append(candidates, normInstall)
	}
	for _, cand := range candidates {
		if exeDir == cand || strings.HasPrefix(exeDir, cand+"/") {
			return true
		}
	}
	return false
}

func shouldAutoInstallForOS(goos, exePath string, flags AutoInstallFlags) bool {
	if goos != "windows" {
		return false
	}
	if flags.Portable || flags.Demo || flags.NoInstall || flags.Install || flags.Uninstall || flags.ApplyUpdate {
		return false
	}
	if isPathInProgramFiles(exePath, "") {
		return false
	}
	return true
}

func normalizeWindowsPath(p string) string {
	s := strings.TrimSpace(p)
	if s == "" {
		return ""
	}
	s = strings.ReplaceAll(s, `\`, `/`)
	for strings.Contains(s, "//") {
		s = strings.ReplaceAll(s, "//", "/")
	}
	s = strings.TrimSuffix(s, "/")
	return strings.ToLower(s)
}

// AcquireSingleInstanceMutex is a no-op on non-Windows hosts.
func AcquireSingleInstanceMutex() (release func(), alreadyRunning bool, err error) {
	return func() {}, false, nil
}

// OpenBrowser attempts to open url via the platform launcher on non-Windows hosts.
func OpenBrowser(url string) error {
	var cmd *exec.Cmd
	if runtime.GOOS == "darwin" {
		cmd = exec.Command("open", url)
	} else {
		cmd = exec.Command("xdg-open", url)
	}
	return cmd.Start()
}

// CopyToClipboard is a no-op on non-Windows hosts.
func CopyToClipboard(text string) error {
	return nil
}

// RunInteractiveInstall is only supported on Windows.
func RunInteractiveInstall(opts InstallOptions, extFS fs.FS) error {
	return fmt.Errorf("interactive installer is only supported on Windows")
}

// RunUninstall is only supported on Windows.
func RunUninstall() error {
	return fmt.Errorf("uninstaller is only supported on Windows")
}

// ExtractExtensionFS is a no-op on non-Windows hosts unless needed.
func ExtractExtensionFS(extFS fs.FS, destDir string) error {
	return nil
}
