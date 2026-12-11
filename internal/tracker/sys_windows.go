//go:build windows

package tracker

import (
	"context"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"screentime-portal/internal/network"
)

const processQueryLimitedInformation = 0x1000

var (
	user32                       = syscall.NewLazyDLL("user32.dll")
	kernel32                     = syscall.NewLazyDLL("kernel32.dll")
	procGetForegroundWindow      = user32.NewProc("GetForegroundWindow")
	procGetWindowTextW           = user32.NewProc("GetWindowTextW")
	procGetWindowThreadProcessId = user32.NewProc("GetWindowThreadProcessId")
	procGetLastInputInfo         = user32.NewProc("GetLastInputInfo")
	procGetTickCount             = kernel32.NewProc("GetTickCount")
	procOpenProcess              = kernel32.NewProc("OpenProcess")
	procQueryFullProcessImageW   = kernel32.NewProc("QueryFullProcessImageNameW")
)

type lastInputInfo struct {
	cbSize uint32
	dwTime uint32
}

// GetActiveWindow returns the foreground executable base name and window title on Windows.
func GetActiveWindow(demoMode bool, tick int) (processName, windowTitle string) {
	hwnd, _, _ := procGetForegroundWindow.Call()
	if hwnd == 0 {
		return "", ""
	}

	titleBuf := make([]uint16, 512)
	titleLen, _, _ := procGetWindowTextW.Call(
		hwnd,
		uintptr(unsafe.Pointer(&titleBuf[0])),
		uintptr(len(titleBuf)),
	)
	if titleLen > 0 && int(titleLen) <= len(titleBuf) {
		windowTitle = syscall.UTF16ToString(titleBuf[:titleLen])
	}

	var pid uint32
	procGetWindowThreadProcessId.Call(hwnd, uintptr(unsafe.Pointer(&pid)))
	if pid == 0 {
		return "", windowTitle
	}

	handle, _, _ := procOpenProcess.Call(
		uintptr(processQueryLimitedInformation),
		0,
		uintptr(pid),
	)
	if handle == 0 {
		return "", windowTitle
	}
	defer syscall.CloseHandle(syscall.Handle(handle))

	pathBuf := make([]uint16, 1024)
	size := uint32(len(pathBuf))
	ret, _, _ := procQueryFullProcessImageW.Call(
		handle,
		0,
		uintptr(unsafe.Pointer(&pathBuf[0])),
		uintptr(unsafe.Pointer(&size)),
	)
	if ret != 0 && size > 0 && int(size) <= len(pathBuf) {
		fullPath := syscall.UTF16ToString(pathBuf[:size])
		processName = filepath.Base(fullPath)
	}
	return processName, windowTitle
}

// GetIdleDuration returns the elapsed time since the last keyboard/mouse input.
func GetIdleDuration(demoMode bool) time.Duration {
	info := lastInputInfo{
		cbSize: uint32(unsafe.Sizeof(lastInputInfo{})),
	}
	ret, _, _ := procGetLastInputInfo.Call(uintptr(unsafe.Pointer(&info)))
	if ret == 0 {
		return 0
	}
	nowTick, _, _ := procGetTickCount.Call()
	elapsedMs := uint32(nowTick) - info.dwTime
	return time.Duration(elapsedMs) * time.Millisecond
}

// GetWifiStatus queries Windows WLAN state via `netsh wlan show interfaces`.
func GetWifiStatus(demoMode bool) (onWifi bool, ssid string, signalPct int) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	cmd := exec.CommandContext(ctx, "netsh", "wlan", "show", "interfaces")
	network.HideWindow(cmd)
	out, err := cmd.Output()
	if err != nil {
		return false, "", 0
	}
	return parseNetshWlanOutput(string(out))
}

func parseNetshWlanOutput(raw string) (onWifi bool, ssid string, signalPct int) {
	var curConnected bool
	var curSSID string
	var curSignal int

	flushBlock := func() bool {
		if curConnected && curSSID != "" {
			onWifi = true
			ssid = curSSID
			signalPct = curSignal
			return true
		}
		curConnected = false
		curSSID = ""
		curSignal = 0
		return false
	}

	for _, line := range strings.Split(raw, "\n") {
		line = strings.TrimSpace(strings.TrimSuffix(line, "\r"))
		if line == "" {
			if flushBlock() {
				return onWifi, ssid, signalPct
			}
			continue
		}
		idx := strings.IndexByte(line, ':')
		if idx < 0 {
			continue
		}
		key := strings.ToLower(strings.TrimSpace(line[:idx]))
		val := strings.TrimSpace(line[idx+1:])

		switch key {
		case "name":
			if flushBlock() {
				return onWifi, ssid, signalPct
			}
		case "state":
			curConnected = strings.EqualFold(val, "connected")
		case "ssid":
			curSSID = val
		case "signal":
			val = strings.TrimSpace(strings.TrimSuffix(val, "%"))
			if pct, err := strconv.Atoi(val); err == nil {
				curSignal = pct
			}
		}
	}
	flushBlock()
	return onWifi, ssid, signalPct
}
