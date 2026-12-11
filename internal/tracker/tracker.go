package tracker

import (
	"context"
	"fmt"
	"math"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"screentime-portal/internal/classifier"
	"screentime-portal/internal/model"
	"screentime-portal/internal/network"
	"screentime-portal/internal/rules"
	"screentime-portal/internal/store"
)

const (
	heartbeatTTL         = 8 * time.Second
	extensionActiveTTL   = 45 * time.Second
	wifiRefreshInterval  = 10 * time.Second
	storeFlushInterval   = 10 * time.Second
	networkCheckInterval = 60 * time.Second
	limitNotifyCooldown  = 30 * time.Second
	enforceCooldown      = 2 * time.Second
)

var protectedProcesses = map[string]bool{
	"explorer.exe":                true,
	"dwm.exe":                     true,
	"csrss.exe":                   true,
	"winlogon.exe":                true,
	"svchost.exe":                 true,
	"lsass.exe":                   true,
	"taskmgr.exe":                 true,
	"services.exe":                true,
	"smss.exe":                    true,
	"wininit.exe":                 true,
	"spoolsv.exe":                 true,
	"sihost.exe":                  true,
	"ctfmon.exe":                  true,
	"conhost.exe":                 true,
	"searchhost.exe":              true,
	"searchapp.exe":               true,
	"shellhost.exe":               true,
	"startmenuexperiencehost.exe": true,
	"screentimeportal.exe":        true,
	"screentime-portal.exe":       true,
	"tailscale.exe":               true,
	"tailscaled.exe":              true,
	"tailscale-ipn.exe":           true,
	"msmpeng.exe":                 true,
	"audiodg.exe":                 true,
	"fontdrvhost.exe":             true,
	"dashost.exe":                 true,
	"runtimebroker.exe":           true,
	"lockapp.exe":                 true,
}

func isProtectedProcess(procName string) bool {
	base := strings.ToLower(strings.TrimSpace(filepath.Base(procName)))
	if base == "" {
		return true
	}
	return protectedProcesses[base]
}

// Config controls tracker polling, metadata, and optional limit enforcement.
type Config struct {
	DeviceName              string
	PollInterval            time.Duration
	IdleThreshold           time.Duration
	DemoMode                bool
	Port                    int
	AllowLAN                bool
	PinProtected            bool
	InstallDir              string
	InstalledInProgramFiles bool
	AutoUpdate              bool
	Rules                   *rules.Manager
	Notifier                func(title, message string)
}

// Tracker polls foreground windows, idle status, Wi-Fi status, and browser
// extension heartbeats, recording ticks into Store and enforcing configured limits.
type Tracker struct {
	cfg       Config
	store     *store.Store
	rules     *rules.Manager
	notifier  func(title, message string)
	startedAt time.Time

	mu                 sync.RWMutex
	autoUpdate         bool
	netInfo            network.TailscaleInfo
	trackingActive     bool
	isIdle             bool
	idleSeconds        int
	currentApp         string
	currentCategory    string
	currentTitle       string
	currentDomain      string
	onWifi             bool
	wifiSSID           string
	wifiSignalPct      int
	lastWifiCheck      time.Time
	lastFlush          time.Time
	lastNetCheck       time.Time
	tickCount          int
	extensionLastAt    time.Time
	heartbeatDomain    string
	heartbeatSiteName  string
	heartbeatCategory  string
	heartbeatBrowser   string
	heartbeatFocused   bool
	heartbeatAt        time.Time
	warnedApps         map[string]string
	lastExceededNotice map[string]time.Time
	lastEnforceAt      map[string]time.Time
}

// New constructs a Tracker with initial network metadata.
func New(cfg Config, st *store.Store, netInfo network.TailscaleInfo) *Tracker {
	if cfg.PollInterval <= 0 {
		cfg.PollInterval = time.Second
	}
	if cfg.IdleThreshold <= 0 {
		cfg.IdleThreshold = 120 * time.Second
	}
	if cfg.DeviceName == "" {
		cfg.DeviceName = "PC"
	}
	if cfg.Port <= 0 {
		cfg.Port = 8787
	}
	if netInfo.PortalURLs == nil {
		netInfo.PortalURLs = []string{}
	}

	now := time.Now()
	return &Tracker{
		cfg:                cfg,
		store:              st,
		rules:              cfg.Rules,
		notifier:           cfg.Notifier,
		startedAt:          now,
		autoUpdate:         cfg.AutoUpdate,
		netInfo:            netInfo,
		warnedApps:         make(map[string]string),
		lastExceededNotice: make(map[string]time.Time),
		lastEnforceAt:      make(map[string]time.Time),
	}
}

// SetAutoUpdate updates the live AutoUpdate status flag reported by Status().
func (t *Tracker) SetAutoUpdate(enabled bool) {
	t.mu.Lock()
	t.autoUpdate = enabled
	t.mu.Unlock()
}

// Start runs the tracker polling loop until ctx is canceled, flushing on exit.
func (t *Tracker) Start(ctx context.Context) {
	t.mu.Lock()
	t.trackingActive = true
	t.mu.Unlock()

	t.Step(time.Now())

	ticker := time.NewTicker(t.cfg.PollInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			t.mu.Lock()
			t.trackingActive = false
			t.mu.Unlock()
			_ = t.store.Flush()
			return
		case now := <-ticker.C:
			t.Step(now)
		}
	}
}

// Step executes one sampling cycle using the provided timestamp.
func (t *Tracker) Step(now time.Time) {
	if now.IsZero() {
		now = time.Now()
	}

	t.mu.RLock()
	needWifi := t.lastWifiCheck.IsZero() || now.Sub(t.lastWifiCheck) >= wifiRefreshInterval
	needNet := !t.lastNetCheck.IsZero() && now.Sub(t.lastNetCheck) >= networkCheckInterval
	if t.lastNetCheck.IsZero() {
		needNet = false
	}
	tickIdx := t.tickCount
	t.mu.RUnlock()

	if needWifi {
		onWifi, ssid, sig := GetWifiStatus(t.cfg.DemoMode)
		t.mu.Lock()
		t.onWifi = onWifi
		t.wifiSSID = ssid
		t.wifiSignalPct = sig
		t.lastWifiCheck = now
		t.mu.Unlock()
	}

	if needNet {
		ni := network.DetectTailscale(t.cfg.Port)
		t.mu.Lock()
		t.netInfo = ni
		t.lastNetCheck = now
		t.mu.Unlock()
	}

	idleDur := GetIdleDuration(t.cfg.DemoMode)
	isIdle := idleDur >= t.cfg.IdleThreshold
	procName, winTitle := GetActiveWindow(t.cfg.DemoMode, tickIdx)

	t.mu.Lock()
	if t.lastNetCheck.IsZero() {
		t.lastNetCheck = now
	}
	t.tickCount++
	onWifi := t.onWifi
	wifiSSID := t.wifiSSID

	var appName, appCat string
	var isBrowser bool
	var domain, siteName, siteCat, siteSource string

	if procName != "" {
		appName, appCat, isBrowser = classifier.NormalizeApp(procName, winTitle)
		if isBrowser {
			if !t.heartbeatAt.IsZero() && now.Sub(t.heartbeatAt) <= heartbeatTTL && t.heartbeatFocused && t.heartbeatDomain != "" {
				domain = t.heartbeatDomain
				siteName = t.heartbeatSiteName
				siteCat = t.heartbeatCategory
				siteSource = "extension"
			} else {
				domain, siteName, siteCat = classifier.ExtractDomainFromTitle(winTitle)
				if domain != "" {
					siteSource = "window_title"
				}
			}
		}
	}

	t.isIdle = isIdle
	t.idleSeconds = int(idleDur.Seconds())
	t.currentApp = appName
	t.currentCategory = appCat
	t.currentTitle = winTitle
	t.currentDomain = domain

	shouldFlush := !t.lastFlush.IsZero() && now.Sub(t.lastFlush) >= storeFlushInterval
	if t.lastFlush.IsZero() {
		t.lastFlush = now
	}
	t.mu.Unlock()

	durSec := int(math.Round(t.cfg.PollInterval.Seconds()))
	if durSec < 1 {
		durSec = 1
	}

	if isIdle || procName != "" {
		t.store.RecordTick(store.TickInput{
			Now:          now,
			DurationSec:  durSec,
			Idle:         isIdle,
			ProcessName:  procName,
			AppName:      appName,
			AppCategory:  appCat,
			IsBrowser:    isBrowser,
			WindowTitle:  winTitle,
			Domain:       domain,
			SiteName:     siteName,
			SiteCategory: siteCat,
			SiteSource:   siteSource,
			OnWifi:       onWifi,
			WifiSSID:     wifiSSID,
		})
	}

	if !isIdle && procName != "" && appName != "" {
		t.enforceAppLimitIfNeeded(now, procName, appName)
	}

	if shouldFlush {
		if err := t.store.Flush(); err == nil {
			t.mu.Lock()
			t.lastFlush = now
			t.mu.Unlock()
		}
	}
}

func (t *Tracker) enforceAppLimitIfNeeded(now time.Time, procName, appName string) {
	if t.rules == nil || t.cfg.DemoMode || !t.rules.HasEnabledAppLimits() {
		return
	}

	today := now.Format("2006-01-02")
	sum := t.store.BuildSummary(today, false)
	usedSec := 0
	for _, a := range sum.Apps {
		if strings.EqualFold(a.Name, appName) || (procName != "" && strings.EqualFold(a.ProcessName, procName)) {
			usedSec = a.Seconds
			break
		}
	}

	lim, ok := t.rules.CheckAppLimit(appName, usedSec, now)
	if !ok || !lim.Enabled || lim.UnlockedToday {
		return
	}

	appKey := strings.ToLower(strings.TrimSpace(lim.App))
	if !lim.Exceeded && lim.RemainingSeconds > 0 && lim.RemainingSeconds <= 300 {
		t.mu.Lock()
		alreadyWarned := t.warnedApps[appKey] == today
		if !alreadyWarned {
			t.warnedApps[appKey] = today
		}
		t.mu.Unlock()
		if !alreadyWarned {
			minsLeft := (lim.RemainingSeconds + 59) / 60
			t.notify("ScreenTime Portal", fmt.Sprintf("%s has %d min remaining today.", lim.App, minsLeft))
		}
		return
	}

	if !lim.Exceeded || isProtectedProcess(procName) {
		return
	}

	t.mu.Lock()
	lastNotice := t.lastExceededNotice[appKey]
	shouldNotify := lastNotice.IsZero() || now.Sub(lastNotice) >= limitNotifyCooldown
	if shouldNotify {
		t.lastExceededNotice[appKey] = now
	}
	lastEnf := t.lastEnforceAt[appKey]
	shouldEnforce := lastEnf.IsZero() || now.Sub(lastEnf) >= enforceCooldown
	if shouldEnforce {
		t.lastEnforceAt[appKey] = now
	}
	t.mu.Unlock()

	if shouldNotify {
		t.notify("Time Limit Reached", fmt.Sprintf("%s reached its daily limit (%d min).", lim.App, lim.EffectiveLimitMinutes))
	}
	if shouldEnforce {
		go enforceCloseForegroundApp(procName)
	}
}

func (t *Tracker) notify(title, message string) {
	if t.notifier != nil {
		t.notifier(title, message)
	}
}

// RecordBrowserHeartbeat records a browser extension heartbeat, sanitizing the
// domain and rejecting internal browser/loopback pages cleanly.
func (t *Tracker) RecordBrowserHeartbeat(req model.BrowserHeartbeatRequest, now time.Time) string {
	if now.IsZero() {
		now = time.Now()
	}
	dom, siteName, siteCat := classifier.SanitizeDomain(req.Domain)

	t.mu.Lock()
	defer t.mu.Unlock()

	t.extensionLastAt = now
	t.heartbeatAt = now
	t.heartbeatBrowser = req.Browser
	t.heartbeatFocused = req.Focused

	if dom == "" || !req.Focused {
		t.heartbeatDomain = ""
		t.heartbeatSiteName = ""
		t.heartbeatCategory = ""
		return dom
	}

	t.heartbeatDomain = dom
	t.heartbeatSiteName = siteName
	t.heartbeatCategory = siteCat
	return dom
}

// Status returns the current live status snapshot for GET /api/status.
func (t *Tracker) Status(now time.Time) model.StatusResponse {
	if now.IsZero() {
		now = time.Now()
	}

	t.mu.RLock()
	defer t.mu.RUnlock()

	extActive := !t.extensionLastAt.IsZero() && now.Sub(t.extensionLastAt) <= extensionActiveTTL
	extLastAt := time.Time{}
	if !t.extensionLastAt.IsZero() {
		extLastAt = t.extensionLastAt.UTC()
	}

	portalURLs := make([]string, len(t.netInfo.PortalURLs))
	copy(portalURLs, t.netInfo.PortalURLs)

	return model.StatusResponse{
		Version:                 model.Version,
		DeviceName:              t.cfg.DeviceName,
		OS:                      runtime.GOOS,
		TrackingActive:          t.trackingActive,
		DemoMode:                t.cfg.DemoMode,
		IsIdle:                  t.isIdle,
		IdleSeconds:             t.idleSeconds,
		CurrentApp:              t.currentApp,
		CurrentCategory:         t.currentCategory,
		CurrentTitle:            t.currentTitle,
		CurrentDomain:           t.currentDomain,
		OnWifi:                  t.onWifi,
		WifiSSID:                t.wifiSSID,
		WifiSignalPct:           t.wifiSignalPct,
		ExtensionActive:         extActive,
		ExtensionLastAt:         extLastAt,
		Port:                    t.cfg.Port,
		TailscaleOnline:         t.netInfo.Online,
		TailscaleIP:             t.netInfo.IP,
		TailscaleDNS:            t.netInfo.DNS,
		PortalURLs:              portalURLs,
		AllowLAN:                t.cfg.AllowLAN,
		PinProtected:            t.cfg.PinProtected,
		InstallDir:              t.cfg.InstallDir,
		InstalledInProgramFiles: t.cfg.InstalledInProgramFiles,
		AutoUpdate:              t.autoUpdate,
		StartedAt:               t.startedAt.UTC(),
		Now:                     now.UTC(),
	}
}
