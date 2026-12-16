//go:build windows

package tracker

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

const (
	wmClose            = 0x0010
	processSynchronize = 0x00100000
	processTerminate   = 0x0001
	waitTimeout        = 0x00000102
)

var (
	procPostMessageW        = user32.NewProc("PostMessageW")
	procLockWorkStation     = user32.NewProc("LockWorkStation")
	procTerminateProcess    = kernel32.NewProc("TerminateProcess")
	procWaitForSingleObject = kernel32.NewProc("WaitForSingleObject")
)

// enforceLockWorkStation locks the Windows interactive session.
func enforceLockWorkStation() {
	procLockWorkStation.Call()
}

// enforceCloseForegroundApp double-checks that the current foreground window belongs to
// expectedProcName (and is not a protected system process or self), posts WM_CLOSE,
// and falls back to TerminateProcess if the process does not exit within 1.5 seconds.
func enforceCloseForegroundApp(expectedProcName string) {
	if expectedProcName == "" || isProtectedProcess(expectedProcName) {
		return
	}

	hwnd, _, _ := procGetForegroundWindow.Call()
	if hwnd == 0 {
		return
	}

	var pid uint32
	procGetWindowThreadProcessId.Call(hwnd, uintptr(unsafe.Pointer(&pid)))
	if pid == 0 || int(pid) == os.Getpid() {
		return
	}

	actualBase := queryProcessBaseName(pid)
	if actualBase == "" || !strings.EqualFold(actualBase, filepath.Base(expectedProcName)) {
		return
	}
	if isProtectedProcess(actualBase) {
		return
	}

	procPostMessageW.Call(hwnd, wmClose, 0, 0)

	// ApplicationFrameHost hosts UWP apps; WM_CLOSE closes the foreground app window cleanly without killing the host.
	if strings.EqualFold(actualBase, "applicationframehost.exe") {
		return
	}

	time.Sleep(1500 * time.Millisecond)

	// Re-verify process identity before TerminateProcess fallback.
	if nameNow := queryProcessBaseName(pid); nameNow == "" || !strings.EqualFold(nameNow, actualBase) {
		return
	}

	h, _, _ := procOpenProcess.Call(uintptr(processSynchronize|processTerminate), 0, uintptr(pid))
	if h == 0 {
		return
	}
	defer syscall.CloseHandle(syscall.Handle(h))

	waitRes, _, _ := procWaitForSingleObject.Call(h, 0)
	if waitRes == waitTimeout {
		procTerminateProcess.Call(h, 1)
	}
}

func queryProcessBaseName(pid uint32) string {
	h, _, _ := procOpenProcess.Call(uintptr(processQueryLimitedInformation), 0, uintptr(pid))
	if h == 0 {
		return ""
	}
	defer syscall.CloseHandle(syscall.Handle(h))

	buf := make([]uint16, 1024)
	size := uint32(len(buf))
	ret, _, _ := procQueryFullProcessImageW.Call(
		h,
		0,
		uintptr(unsafe.Pointer(&buf[0])),
		uintptr(unsafe.Pointer(&size)),
	)
	if ret == 0 || size == 0 || int(size) > len(buf) {
		return ""
	}
	return filepath.Base(syscall.UTF16ToString(buf[:size]))
}
