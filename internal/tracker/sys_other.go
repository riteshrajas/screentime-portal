//go:build !windows

package tracker

import "time"

type demoSample struct {
	processName string
	windowTitle string
}

var demoSamples = []demoSample{
	{processName: "RobloxPlayerBeta.exe", windowTitle: "Roblox"},
	{processName: "chrome.exe", windowTitle: "Blox Fruits - YouTube - Google Chrome"},
	{processName: "chrome.exe", windowTitle: "Roblox - Google Chrome"},
	{processName: "Discord.exe", windowTitle: "#squad-chat - Discord"},
}

// GetActiveWindow returns a cycling live sample in demoMode on non-Windows platforms,
// or empty strings when demoMode is disabled.
func GetActiveWindow(demoMode bool, tick int) (processName, windowTitle string) {
	if !demoMode {
		return "", ""
	}
	idx := (tick / 10) % len(demoSamples)
	if idx < 0 {
		idx = 0
	}
	s := demoSamples[idx]
	return s.processName, s.windowTitle
}

// GetIdleDuration returns 0 on non-Windows stub platforms.
func GetIdleDuration(demoMode bool) time.Duration {
	return 0
}

// GetWifiStatus returns simulated HomeWiFi-5G (88%) in demoMode on non-Windows platforms.
func GetWifiStatus(demoMode bool) (onWifi bool, ssid string, signalPct int) {
	if !demoMode {
		return false, "", 0
	}
	return true, "HomeWiFi-5G", 88
}
