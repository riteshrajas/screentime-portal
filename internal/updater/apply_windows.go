//go:build windows

package updater

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"syscall"
	"time"
	"unsafe"
)

const (
	swHide                = 0
	wmClose               = 0x0010
	createNewProcessGroup = 0x00000200
	detachedProcess       = 0x00000008
)

var (
	shell32           = syscall.NewLazyDLL("shell32.dll")
	user32            = syscall.NewLazyDLL("user32.dll")
	procShellExecuteW = shell32.NewProc("ShellExecuteW")
	procFindWindowW   = user32.NewProc("FindWindowW")
	procPostMessageW  = user32.NewProc("PostMessageW")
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
			if errors.Is(err, os.ErrPermission) {
				// Copy downloaded binary to a persistent temp path for elevated helper before triggering UAC.
				helperExe := newExe + ".helper.exe"
				if copyErr := copyFile(newExe, helperExe, 0o755); copyErr != nil {
					return fmt.Errorf("prepare elevated update helper: %w", copyErr)
				}
				if uacErr := runElevatedApplyHelper(helperExe, targetExe); uacErr != nil {
					_ = os.Remove(helperExe)
					return uacErr
				}
				if onRestart != nil {
					onRestart()
				}
				return nil
			}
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

	if err := launchDetached(targetExe, relaunchArgsFromOS()); err != nil {
		return fmt.Errorf("relaunch updated binary: %w", err)
	}
	if onRestart != nil {
		onRestart()
	}
	return nil
}

// ApplyUpdateFromHelper runs inside an elevated --apply-update "<targetExe>" invocation
// to close the tray process, swap targetExe, and relaunch it detached.
func ApplyUpdateFromHelper(downloadedExe, targetExe string) error {
	if targetExe == "" || downloadedExe == "" {
		return fmt.Errorf("downloadedExe and targetExe are required")
	}

	// Ask existing tray window to close gracefully so locks release quickly.
	classPtr, _ := syscall.UTF16PtrFromString("ScreenTimePortalTrayWnd")
	hwnd, _, _ := procFindWindowW.Call(uintptr(unsafe.Pointer(classPtr)), 0)
	if hwnd != 0 {
		procPostMessageW.Call(hwnd, wmClose, 0, 0)
	}

	oldExe := targetExe + ".old"
	_ = os.Remove(oldExe)

	deadline := time.Now().Add(4 * time.Second)
	var renameErr error
	for {
		if _, statErr := os.Stat(targetExe); errors.Is(statErr, os.ErrNotExist) {
			renameErr = nil
			break
		}
		renameErr = os.Rename(targetExe, oldExe)
		if renameErr == nil {
			break
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("timeout waiting to replace %s: %w", targetExe, renameErr)
		}
		time.Sleep(200 * time.Millisecond)
	}

	if err := copyFile(downloadedExe, targetExe, 0o755); err != nil {
		_ = os.Rename(oldExe, targetExe)
		return fmt.Errorf("copy updated binary: %w", err)
	}

	return launchDetached(targetExe, nil)
}

func runElevatedApplyHelper(helperExe, targetExe string) error {
	verbPtr, _ := syscall.UTF16PtrFromString("runas")
	filePtr, _ := syscall.UTF16PtrFromString(helperExe)
	argsPtr, _ := syscall.UTF16PtrFromString(fmt.Sprintf(`--apply-update "%s"`, targetExe))
	ret, _, callErr := procShellExecuteW.Call(
		0,
		uintptr(unsafe.Pointer(verbPtr)),
		uintptr(unsafe.Pointer(filePtr)),
		uintptr(unsafe.Pointer(argsPtr)),
		0,
		uintptr(swHide),
	)
	if ret <= 32 {
		return fmt.Errorf("elevation cancelled or failed (code %d: %v)", ret, callErr)
	}
	return nil
}

func launchDetached(exePath string, args []string) error {
	cmd := exec.Command(exePath, args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{
		HideWindow:    true,
		CreationFlags: createNewProcessGroup | detachedProcess,
	}
	return cmd.Start()
}
