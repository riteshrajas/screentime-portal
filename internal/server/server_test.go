package server

import (
	"bytes"
	"crypto/sha256"
	"encoding/csv"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"screentime-portal/internal/aislist"
	"screentime-portal/internal/config"
	"screentime-portal/internal/model"
	"screentime-portal/internal/network"
	"screentime-portal/internal/rules"
	"screentime-portal/internal/store"
	"screentime-portal/internal/tracker"
	"screentime-portal/internal/updater"
)

func newTestEnv(t *testing.T, allowLAN bool, pin string, demo bool) (*Server, *store.Store, *tracker.Tracker) {
	t.Helper()
	dir := t.TempDir()
	dataDir := filepath.Join(dir, "data")
	cfgDir := filepath.Join(dir, "cfg")
	targetExe := filepath.Join(dir, "ScreenTimePortal.exe")
	_ = os.WriteFile(targetExe, []byte("old"), 0o755)

	st, err := store.New(dataDir, "BROTHER-PC")
	if err != nil {
		t.Fatalf("store.New: %v", err)
	}
	if demo {
		if err := st.SeedDemoData(time.Now(), "BROTHER-PC"); err != nil {
			t.Fatalf("SeedDemoData: %v", err)
		}
	}
	rm, err := rules.NewManager(filepath.Join(dataDir, "rules.json"))
	if err != nil {
		t.Fatalf("rules.NewManager: %v", err)
	}
	aisMgr, err := aislist.NewManager(dataDir)
	if err != nil {
		t.Fatalf("aislist.NewManager: %v", err)
	}
	settings := config.DefaultSettings()
	settings.Port = 8787
	settings.AllowLAN = allowLAN
	upd := updater.New(model.Version, settings, targetExe, nil, nil)

	netInfo := network.TailscaleInfo{
		Online: true,
		IP:     "100.88.14.22",
		DNS:    "brother-pc.tail1234.ts.net",
		PortalURLs: []string{
			"http://100.88.14.22:8787",
			"http://brother-pc.tail1234.ts.net:8787",
			"http://localhost:8787",
		},
	}
	tr := tracker.New(tracker.Config{
		DeviceName:              "BROTHER-PC",
		PollInterval:            time.Second,
		IdleThreshold:           120 * time.Second,
		DemoMode:                demo,
		Port:                    8787,
		AllowLAN:                allowLAN,
		PinProtected:            pin != "",
		InstallDir:              dir,
		InstalledInProgramFiles: false,
		AutoUpdate:              settings.AutoUpdate,
		Rules:                   rm,
	}, st, netInfo)

	webFS := fstest.MapFS{
		"index.html": {Data: []byte("<html><body>Screentime Portal</body></html>")},
		"styles.css": {Data: []byte("body { color: #fff; }")},
		"app.js":     {Data: []byte("console.log('ok');")},
	}

	srv := New(Config{
		Port:                    8787,
		AllowLAN:                allowLAN,
		PIN:                     pin,
		DeviceName:              "BROTHER-PC",
		InstallDir:              dir,
		InstalledInProgramFiles: false,
		ConfigDir:               cfgDir,
		Settings:                settings,
		Rules:                   rm,
		AISList:                 aisMgr,
		Updater:                 upd,
	}, st, tr, webFS)
	return srv, st, tr
}

func doReq(srv *Server, method, target, remoteAddr string, body string, cookies ...*http.Cookie) *httptest.ResponseRecorder {
	var r *http.Request
	if body != "" {
		r = httptest.NewRequest(method, target, strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
	} else {
		r = httptest.NewRequest(method, target, nil)
	}
	r.RemoteAddr = remoteAddr
	for _, c := range cookies {
		r.AddCookie(c)
	}
	rr := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rr, r)
	return rr
}

func TestHealthDaysSummaryAndCSV(t *testing.T) {
	srv, st, tr := newTestEnv(t, false, "", true)
	tr.Step(time.Now())

	// Health check over Tailscale IPv4 & IPv4-mapped IPv6
	for _, ra := range []string{"127.0.0.1:5000", "100.88.14.22:5000", "[::ffff:100.64.1.2]:5000"} {
		rr := doReq(srv, http.MethodGet, "/api/health", ra, "")
		if rr.Code != http.StatusOK {
			t.Fatalf("health from %s = %d, want 200", ra, rr.Code)
		}
		var h model.HealthResponse
		if err := json.Unmarshal(rr.Body.Bytes(), &h); err != nil || !h.OK || h.Version != model.Version {
			t.Fatalf("unexpected health response: %s", rr.Body.String())
		}
	}

	// Status
	rr := doReq(srv, http.MethodGet, "/api/status", "100.88.14.22:5000", "")
	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rr.Code)
	}
	var status model.StatusResponse
	if err := json.Unmarshal(rr.Body.Bytes(), &status); err != nil {
		t.Fatalf("decode status: %v", err)
	}
	if status.Version != model.Version || status.DeviceName != "BROTHER-PC" || !status.TailscaleOnline || len(status.PortalURLs) != 3 {
		t.Fatalf("unexpected status: %+v", status)
	}

	// Days
	rr = doReq(srv, http.MethodGet, "/api/days", "100.88.14.22:5000", "")
	if rr.Code != http.StatusOK {
		t.Fatalf("days = %d, want 200", rr.Code)
	}
	var days model.DaysResponse
	if err := json.Unmarshal(rr.Body.Bytes(), &days); err != nil {
		t.Fatalf("decode days: %v", err)
	}
	today := time.Now().Format("2006-01-02")
	if len(days.Dates) < 2 || days.Dates[0] != today {
		t.Fatalf("days = %v, want today %s first", days.Dates, today)
	}

	// Add an offline site so wifi_only=1 filters it out.
	st.RecordTick(store.TickInput{
		Now:          time.Now(),
		DurationSec:  60,
		ProcessName:  "chrome.exe",
		AppName:      "Google Chrome",
		AppCategory:  "Browser",
		IsBrowser:    true,
		WindowTitle:  "Wikipedia - Google Chrome",
		Domain:       "wikipedia.org",
		SiteName:     "Wikipedia",
		SiteCategory: "Education",
		SiteSource:   "window_title",
		OnWifi:       false,
	})

	// Summary default (all)
	rr = doReq(srv, http.MethodGet, "/api/summary?date="+today+"&wifi_only=0", "100.88.14.22:5000", "")
	if rr.Code != http.StatusOK {
		t.Fatalf("summary = %d, want 200", rr.Code)
	}
	var sumAll model.SummaryResponse
	if err := json.Unmarshal(rr.Body.Bytes(), &sumAll); err != nil {
		t.Fatalf("decode summary: %v", err)
	}
	if len(sumAll.Websites) != 5 {
		t.Fatalf("expected 5 websites when wifi_only=0, got %d", len(sumAll.Websites))
	}

	// Summary wifi_only=1
	rr = doReq(srv, http.MethodGet, "/api/summary?date="+today+"&wifi_only=1", "100.88.14.22:5000", "")
	if rr.Code != http.StatusOK {
		t.Fatalf("summary wifi_only = %d, want 200", rr.Code)
	}
	var sumWifi model.SummaryResponse
	if err := json.Unmarshal(rr.Body.Bytes(), &sumWifi); err != nil {
		t.Fatalf("decode summary wifi: %v", err)
	}
	if !sumWifi.WifiOnly || len(sumWifi.Websites) != 4 {
		t.Fatalf("expected wifi_only=true and 4 wifi websites, got (%v, %d)", sumWifi.WifiOnly, len(sumWifi.Websites))
	}

	// Export CSV
	rr = doReq(srv, http.MethodGet, "/api/export.csv?date="+today, "100.88.14.22:5000", "")
	if rr.Code != http.StatusOK {
		t.Fatalf("export.csv = %d, want 200", rr.Code)
	}
	if ct := rr.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/csv") {
		t.Fatalf("Content-Type = %q, want text/csv", ct)
	}
	if cd := rr.Header().Get("Content-Disposition"); !strings.Contains(cd, "screentime-"+today+".csv") {
		t.Fatalf("Content-Disposition = %q, want screentime-%s.csv", cd, today)
	}
	rows, err := csv.NewReader(bytes.NewReader(rr.Body.Bytes())).ReadAll()
	if err != nil || len(rows) < 5 {
		t.Fatalf("invalid csv output (rows=%d, err=%v)", len(rows), err)
	}
}

func TestRemoteAllowlistAndXFFIgnored(t *testing.T) {
	srvNoLAN, _, _ := newTestEnv(t, false, "", false)

	// LAN IP blocked when allowLAN=false even with spoofed X-Forwarded-For: 127.0.0.1
	r := httptest.NewRequest(http.MethodGet, "/api/health", nil)
	r.RemoteAddr = "192.168.1.40:5555"
	r.Header.Set("X-Forwarded-For", "127.0.0.1")
	rr := httptest.NewRecorder()
	srvNoLAN.Handler().ServeHTTP(rr, r)
	if rr.Code != http.StatusForbidden {
		t.Fatalf("LAN IP with allowLAN=false and XFF = %d, want 403", rr.Code)
	}

	// Public IP always blocked
	rr = doReq(srvNoLAN, http.MethodGet, "/api/health", "8.8.8.8:5555", "")
	if rr.Code != http.StatusForbidden {
		t.Fatalf("public IP = %d, want 403", rr.Code)
	}

	// LAN IP allowed when allowLAN=true, public IP still blocked
	srvLAN, _, _ := newTestEnv(t, true, "", false)
	rr = doReq(srvLAN, http.MethodGet, "/api/health", "192.168.1.40:5555", "")
	if rr.Code != http.StatusOK {
		t.Fatalf("LAN IP with allowLAN=true = %d, want 200", rr.Code)
	}
	rr = doReq(srvLAN, http.MethodGet, "/api/health", "8.8.8.8:5555", "")
	if rr.Code != http.StatusForbidden {
		t.Fatalf("public IP with allowLAN=true = %d, want 403", rr.Code)
	}
}

func TestBrowserHeartbeatLoopbackCORSAndSanitization(t *testing.T) {
	// Even with PIN enabled, loopback browser-heartbeat bypasses PIN.
	srv, _, tr := newTestEnv(t, false, "1234", false)

	// Non-loopback Tailscale IP must be rejected for heartbeat!
	rr := doReq(srv, http.MethodPost, "/api/browser-heartbeat", "100.88.14.22:5000", `{"domain":"youtube.com","focused":true}`)
	if rr.Code != http.StatusForbidden {
		t.Fatalf("non-loopback heartbeat = %d, want 403", rr.Code)
	}

	// CORS OPTIONS preflight from chrome-extension://
	rOpt := httptest.NewRequest(http.MethodOptions, "/api/browser-heartbeat", nil)
	rOpt.RemoteAddr = "127.0.0.1:5000"
	rOpt.Header.Set("Origin", "chrome-extension://abcdefghijklmnop")
	rrOpt := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rrOpt, rOpt)
	if rrOpt.Code != http.StatusNoContent {
		t.Fatalf("OPTIONS = %d, want 204", rrOpt.Code)
	}
	if got := rrOpt.Header().Get("Access-Control-Allow-Origin"); got != "chrome-extension://abcdefghijklmnop" {
		t.Fatalf("CORS Allow-Origin = %q", got)
	}

	// Malicious origin must NOT be echoed
	rEvil := httptest.NewRequest(http.MethodOptions, "/api/browser-heartbeat", nil)
	rEvil.RemoteAddr = "127.0.0.1:5000"
	rEvil.Header.Set("Origin", "http://localhost.evil.com")
	rrEvil := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rrEvil, rEvil)
	if got := rrEvil.Header().Get("Access-Control-Allow-Origin"); got != "" {
		t.Fatalf("evil origin echoed as %q", got)
	}

	// Valid URL sanitization over IPv6 loopback
	rr = doReq(srv, http.MethodPost, "/api/browser-heartbeat", "[::1]:5000",
		`{"domain":"https://WWW.YouTube.com:443/watch?v=123#t=5","title":"Video","browser":"chrome","focused":true}`)
	if rr.Code != http.StatusOK {
		t.Fatalf("heartbeat = %d, want 200", rr.Code)
	}
	var hbResp model.BrowserHeartbeatResponse
	if err := json.Unmarshal(rr.Body.Bytes(), &hbResp); err != nil || !hbResp.OK || hbResp.Domain != "youtube.com" {
		t.Fatalf("unexpected heartbeat response: %s", rr.Body.String())
	}

	status := tr.Status(time.Now())
	if !status.ExtensionActive || status.ExtensionLastAt.IsZero() {
		t.Fatalf("expected ExtensionActive=true after heartbeat")
	}

	// Internal page must be ignored/cleared cleanly
	rr = doReq(srv, http.MethodPost, "/api/browser-heartbeat", "127.0.0.1:5000",
		`{"domain":"chrome://extensions","title":"Extensions","browser":"chrome","focused":true}`)
	if rr.Code != http.StatusOK {
		t.Fatalf("internal heartbeat = %d, want 200", rr.Code)
	}
	if err := json.Unmarshal(rr.Body.Bytes(), &hbResp); err != nil || hbResp.Domain != "" {
		t.Fatalf("expected empty sanitized domain for chrome://extensions, got %s", rr.Body.String())
	}
}

func TestPINAuthFlow(t *testing.T) {
	srv, _, _ := newTestEnv(t, false, "9876", true)

	// Health & auth/check & static / remain accessible without PIN
	if rr := doReq(srv, http.MethodGet, "/api/health", "100.88.14.22:5000", ""); rr.Code != http.StatusOK {
		t.Fatalf("/api/health = %d, want 200", rr.Code)
	}
	if rr := doReq(srv, http.MethodGet, "/", "100.88.14.22:5000", ""); rr.Code != http.StatusOK {
		t.Fatalf("/ = %d, want 200", rr.Code)
	}

	// Loopback GET /api/rules is EXEMPT from PIN (with CORS), while remote Tailscale GET /api/rules requires PIN!
	rRulesOpt := httptest.NewRequest(http.MethodOptions, "/api/rules", nil)
	rRulesOpt.RemoteAddr = "127.0.0.1:5000"
	rRulesOpt.Header.Set("Origin", "chrome-extension://abcdefghijklmnop")
	rrRulesOpt := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rrRulesOpt, rRulesOpt)
	if rrRulesOpt.Code != http.StatusNoContent || rrRulesOpt.Header().Get("Access-Control-Allow-Origin") != "chrome-extension://abcdefghijklmnop" {
		t.Fatalf("loopback OPTIONS /api/rules failed: code=%d origin=%q", rrRulesOpt.Code, rrRulesOpt.Header().Get("Access-Control-Allow-Origin"))
	}
	if rr := doReq(srv, http.MethodGet, "/api/rules", "127.0.0.1:5000", ""); rr.Code != http.StatusOK {
		t.Fatalf("loopback GET /api/rules = %d, want 200", rr.Code)
	}
	if rr := doReq(srv, http.MethodGet, "/api/rules", "100.88.14.22:5000", ""); rr.Code != http.StatusUnauthorized {
		t.Fatalf("remote GET /api/rules without PIN = %d, want 401", rr.Code)
	}
	// POST /api/rules MUST require PIN even on loopback!
	if rr := doReq(srv, http.MethodPost, "/api/rules", "127.0.0.1:5000", `{"block_youtube_shorts":true}`); rr.Code != http.StatusUnauthorized {
		t.Fatalf("loopback POST /api/rules without PIN = %d, want 401", rr.Code)
	}

	rrCheck := doReq(srv, http.MethodGet, "/api/auth/check", "100.88.14.22:5000", "")
	if rrCheck.Code != http.StatusOK {
		t.Fatalf("auth/check = %d", rrCheck.Code)
	}
	var chk model.AuthCheckResponse
	_ = json.Unmarshal(rrCheck.Body.Bytes(), &chk)
	if !chk.PinRequired || chk.Authenticated {
		t.Fatalf("unexpected unauthenticated auth/check: %+v", chk)
	}

	// Protected endpoints return 401 {"error":"PIN required","pin_required":true}
	protectedGets := []string{"/api/status", "/api/days", "/api/summary", "/api/export.csv", "/api/settings"}
	for _, path := range protectedGets {
		rr := doReq(srv, http.MethodGet, path, "100.88.14.22:5000", "")
		if rr.Code != http.StatusUnauthorized {
			t.Fatalf("unauthenticated %s = %d, want 401", path, rr.Code)
		}
		var errResp model.ErrorResponse
		_ = json.Unmarshal(rr.Body.Bytes(), &errResp)
		if !errResp.PinRequired || errResp.Error != "PIN required" {
			t.Fatalf("unexpected 401 body for %s: %s", path, rr.Body.String())
		}
	}
	for _, path := range []string{"/api/settings", "/api/update/check", "/api/update/apply", "/api/rules/app-limit", "/api/rules/website", "/api/rules/url-rule"} {
		rr := doReq(srv, http.MethodPost, path, "100.88.14.22:5000", `{}`)
		if rr.Code != http.StatusUnauthorized {
			t.Fatalf("unauthenticated POST %s = %d, want 401", path, rr.Code)
		}
	}

	// Wrong PIN -> 401
	rrBad := doReq(srv, http.MethodPost, "/api/auth/login", "100.88.14.22:5000", `{"pin":"0000"}`)
	if rrBad.Code != http.StatusUnauthorized {
		t.Fatalf("wrong PIN = %d, want 401", rrBad.Code)
	}

	// Correct PIN -> 200 + st_session HttpOnly cookie
	rrLogin := doReq(srv, http.MethodPost, "/api/auth/login", "100.88.14.22:5000", `{"pin":"9876"}`)
	if rrLogin.Code != http.StatusOK {
		t.Fatalf("valid login = %d, want 200", rrLogin.Code)
	}
	cookies := rrLogin.Result().Cookies()
	var sessionCookie *http.Cookie
	for _, c := range cookies {
		if c.Name == sessionCookieName {
			sessionCookie = c
		}
	}
	if sessionCookie == nil || !sessionCookie.HttpOnly || sessionCookie.SameSite != http.SameSiteLaxMode || sessionCookie.Path != "/" {
		t.Fatalf("missing or insecure session cookie: %+v", sessionCookie)
	}

	// Protected endpoints succeed with cookie
	if rr := doReq(srv, http.MethodGet, "/api/status", "100.88.14.22:5000", "", sessionCookie); rr.Code != http.StatusOK {
		t.Fatalf("authenticated /api/status = %d, want 200", rr.Code)
	}
	if rr := doReq(srv, http.MethodGet, "/api/rules", "100.88.14.22:5000", "", sessionCookie); rr.Code != http.StatusOK {
		t.Fatalf("authenticated remote /api/rules = %d, want 200", rr.Code)
	}
	rrCheck2 := doReq(srv, http.MethodGet, "/api/auth/check", "100.88.14.22:5000", "", sessionCookie)
	_ = json.Unmarshal(rrCheck2.Body.Bytes(), &chk)
	if !chk.PinRequired || !chk.Authenticated {
		t.Fatalf("expected authenticated auth/check, got %+v", chk)
	}

	// Logout clears cookie
	rrLogout := doReq(srv, http.MethodPost, "/api/auth/logout", "100.88.14.22:5000", "", sessionCookie)
	if rrLogout.Code != http.StatusOK {
		t.Fatalf("logout = %d, want 200", rrLogout.Code)
	}
	cleared := false
	for _, c := range rrLogout.Result().Cookies() {
		if c.Name == sessionCookieName && c.MaxAge < 0 {
			cleared = true
		}
	}
	if !cleared {
		t.Fatalf("expected logout to clear session cookie")
	}
}

func TestTrackerHeartbeatTTLFallbackAndStatusJSONKeys(t *testing.T) {
	srv, st, tr := newTestEnv(t, false, "", true)
	base := time.Date(2026, 12, 7, 15, 0, 0, 0, time.Local)

	for i := 0; i < 10; i++ {
		tr.Step(base.Add(time.Duration(i) * time.Second))
	}

	dom := tr.RecordBrowserHeartbeat(model.BrowserHeartbeatRequest{
		Domain:  "https://poki.com/en/g/subway-surfers",
		Title:   "Subway Surfers",
		Browser: "chrome",
		Focused: true,
	}, base.Add(10*time.Second))
	if dom != "poki.com" {
		t.Fatalf("RecordBrowserHeartbeat = %q, want poki.com", dom)
	}

	tr.Step(base.Add(11 * time.Second))
	stLive := tr.Status(base.Add(11 * time.Second))
	if stLive.CurrentApp != "Google Chrome" || stLive.CurrentDomain != "poki.com" {
		t.Fatalf("expected Google Chrome + poki.com within TTL, got (%q, %q)", stLive.CurrentApp, stLive.CurrentDomain)
	}

	tr.Step(base.Add(50 * time.Second))
	stFallback := tr.Status(base.Add(50 * time.Second))
	if stFallback.CurrentDomain != "youtube.com" {
		t.Fatalf("expected fallback to youtube.com after TTL expiry, got %q", stFallback.CurrentDomain)
	}

	tr.RecordBrowserHeartbeat(model.BrowserHeartbeatRequest{
		Domain:  "poki.com",
		Browser: "chrome",
		Focused: false,
	}, base.Add(51*time.Second))
	tr.Step(base.Add(51 * time.Second))
	if got := tr.Status(base.Add(51 * time.Second)).CurrentDomain; got != "youtube.com" {
		t.Fatalf("expected unfocused heartbeat not to override title fallback, got %q", got)
	}

	sum := st.BuildSummary("2026-12-07", false)
	if sum.TotalSeconds <= 0 {
		t.Fatalf("expected positive TotalSeconds")
	}

	rr := doReq(srv, http.MethodGet, "/api/status", "127.0.0.1:5000", "")
	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d", rr.Code)
	}
	var rawMap map[string]any
	if err := json.Unmarshal(rr.Body.Bytes(), &rawMap); err != nil {
		t.Fatalf("decode status map: %v", err)
	}
	requiredKeys := []string{
		"version", "install_dir", "installed_in_program_files", "auto_update",
		"device_name", "os", "tracking_active", "demo_mode", "is_idle", "idle_seconds",
		"current_app", "current_category", "current_title", "current_domain",
		"on_wifi", "wifi_ssid", "wifi_signal_pct", "extension_active", "extension_last_at",
		"port", "tailscale_online", "tailscale_ip", "tailscale_dns", "portal_urls",
		"allow_lan", "pin_protected", "started_at", "now",
	}
	for _, k := range requiredKeys {
		if _, ok := rawMap[k]; !ok {
			t.Errorf("status JSON missing key %q", k)
		}
	}

	// Invalid date validation on /api/summary and /api/export.csv
	if rrBad := doReq(srv, http.MethodGet, "/api/summary?date=not-a-date", "127.0.0.1:5000", ""); rrBad.Code != http.StatusBadRequest {
		t.Fatalf("invalid summary date = %d, want 400", rrBad.Code)
	}
	if rrBad := doReq(srv, http.MethodGet, "/api/export.csv?date=12-07-2026", "127.0.0.1:5000", ""); rrBad.Code != http.StatusBadRequest {
		t.Fatalf("invalid export date = %d, want 400", rrBad.Code)
	}
	if rrBadMethod := doReq(srv, http.MethodGet, "/api/browser-heartbeat", "127.0.0.1:5000", ""); rrBadMethod.Code != http.StatusMethodNotAllowed {
		t.Fatalf("GET /api/browser-heartbeat = %d, want 405", rrBadMethod.Code)
	}
}

func TestRulesAndSettingsEndpoints(t *testing.T) {
	srv, _, _ := newTestEnv(t, false, "", true)

	// 1. Rules API: GET, non-nil arrays, YouTube Shorts toggle sync, App limits, Website block/allow
	rr := doReq(srv, http.MethodGet, "/api/rules", "127.0.0.1:5000", "")
	if rr.Code != http.StatusOK {
		t.Fatalf("GET /api/rules = %d", rr.Code)
	}
	raw := rr.Body.String()
	for _, needle := range []string{`"blocked_domains":[]`, `"allowed_domains":[]`, `"app_limits":[]`, `"youtube-shorts"`} {
		if !strings.Contains(raw, needle) {
			t.Fatalf("GET /api/rules missing %s in:\n%s", needle, raw)
		}
	}

	// Toggle youtube-shorts ON via /api/rules/url-rule
	rr = doReq(srv, http.MethodPost, "/api/rules/url-rule", "100.88.14.22:5000", `{"action":"toggle","id":"youtube-shorts","blocked":true}`)
	if rr.Code != http.StatusOK {
		t.Fatalf("toggle youtube-shorts = %d: %s", rr.Code, rr.Body.String())
	}
	var rulesResp model.RulesResponse
	_ = json.Unmarshal(rr.Body.Bytes(), &rulesResp)
	if !rulesResp.BlockYouTubeShorts || !rulesResp.URLRules[0].Blocked {
		t.Fatalf("expected block_youtube_shorts synced true: %+v", rulesResp)
	}

	// Reject deleting builtin rule
	rr = doReq(srv, http.MethodPost, "/api/rules/url-rule", "100.88.14.22:5000", `{"action":"delete","id":"youtube-shorts"}`)
	if rr.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 deleting builtin rule, got %d", rr.Code)
	}

	// App limit upsert (Roblox 60m -> exceeded vs demo 118m), bonus +15m, unlock_today
	rr = doReq(srv, http.MethodPost, "/api/rules/app-limit", "100.88.14.22:5000", `{"action":"upsert","app":"Roblox","daily_minutes":60,"enabled":true}`)
	if rr.Code != http.StatusOK {
		t.Fatalf("upsert app limit = %d: %s", rr.Code, rr.Body.String())
	}
	_ = json.Unmarshal(rr.Body.Bytes(), &rulesResp)
	if len(rulesResp.AppLimits) != 1 || !rulesResp.AppLimits[0].Exceeded || rulesResp.AppLimits[0].UsedSeconds != 7080 {
		t.Fatalf("unexpected Roblox limit status: %+v", rulesResp.AppLimits)
	}

	rr = doReq(srv, http.MethodPost, "/api/rules/app-limit", "100.88.14.22:5000", `{"action":"bonus","app":"Roblox","bonus_minutes":15}`)
	if rr.Code != http.StatusOK {
		t.Fatalf("bonus app limit = %d", rr.Code)
	}
	_ = json.Unmarshal(rr.Body.Bytes(), &rulesResp)
	if rulesResp.AppLimits[0].EffectiveLimitMinutes != 75 || rulesResp.AppLimits[0].BonusMinutes != 15 {
		t.Fatalf("unexpected bonus status: %+v", rulesResp.AppLimits[0])
	}

	rr = doReq(srv, http.MethodPost, "/api/rules/app-limit", "100.88.14.22:5000", `{"action":"unlock_today","app":"Roblox"}`)
	if rr.Code != http.StatusOK {
		t.Fatalf("unlock_today = %d", rr.Code)
	}
	_ = json.Unmarshal(rr.Body.Bytes(), &rulesResp)
	if !rulesResp.AppLimits[0].UnlockedToday || rulesResp.AppLimits[0].Exceeded {
		t.Fatalf("unexpected unlock_today status: %+v", rulesResp.AppLimits[0])
	}

	// Website rules: block poki.com, reject 127.0.0.1 and *.ts.net
	rr = doReq(srv, http.MethodPost, "/api/rules/website", "100.88.14.22:5000", `{"action":"block","domain":"https://WWW.Poki.com/games"}`)
	if rr.Code != http.StatusOK {
		t.Fatalf("block poki.com = %d: %s", rr.Code, rr.Body.String())
	}
	_ = json.Unmarshal(rr.Body.Bytes(), &rulesResp)
	if len(rulesResp.BlockedDomains) != 1 || rulesResp.BlockedDomains[0] != "poki.com" {
		t.Fatalf("unexpected blocked_domains: %+v", rulesResp.BlockedDomains)
	}
	for _, bad := range []string{"127.0.0.1", "localhost", "pc.tail123.ts.net"} {
		rrBad := doReq(srv, http.MethodPost, "/api/rules/website", "100.88.14.22:5000", `{"action":"block","domain":"`+bad+`"}`)
		if rrBad.Code != http.StatusBadRequest {
			t.Fatalf("expected 400 for protected domain %q, got %d", bad, rrBad.Code)
		}
	}

	// 2. Settings + Updater endpoints with httptest manifest server
	fakePE := append([]byte("MZ"), make([]byte, 128)...)
	sum := sha256.Sum256(fakePE)
	shaHex := hex.EncodeToString(sum[:])

	var mockURL string
	mock := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/manifest.json":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"version": "9.9.0",
				"url":     mockURL + "/ScreenTimePortal.exe",
				"sha256":  shaHex,
				"notes":   "New release",
			})
		case "/ScreenTimePortal.exe":
			_, _ = w.Write(fakePE)
		}
	}))
	defer mock.Close()
	mockURL = mock.URL

	// Reject insecure public http:// update_url
	rr = doReq(srv, http.MethodPost, "/api/settings", "100.88.14.22:5000", `{"auto_update":true,"update_url":"http://insecure.example.com/u.json"}`)
	if rr.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for public http update_url, got %d", rr.Code)
	}

	// Accept Tailscale http:// update_url
	rr = doReq(srv, http.MethodPost, "/api/settings", "100.88.14.22:5000", `{"auto_update":true,"update_url":"http://100.64.1.2:8080/update.json"}`)
	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200 for tailscale http update_url, got %d: %s", rr.Code, rr.Body.String())
	}

	// Point to local httptest manifest (loopback http allowed), check & apply
	rr = doReq(srv, http.MethodPost, "/api/settings", "100.88.14.22:5000", `{"auto_update":true,"update_url":"`+mockURL+`/manifest.json"}`)
	if rr.Code != http.StatusOK {
		t.Fatalf("set mock update_url = %d: %s", rr.Code, rr.Body.String())
	}
	rr = doReq(srv, http.MethodPost, "/api/update/check", "100.88.14.22:5000", "")
	if rr.Code != http.StatusOK {
		t.Fatalf("update check = %d: %s", rr.Code, rr.Body.String())
	}
	var setResp model.SettingsResponse
	_ = json.Unmarshal(rr.Body.Bytes(), &setResp)
	if !setResp.UpdateState.UpdateAvailable || setResp.UpdateState.LatestVersion != "9.9.0" {
		t.Fatalf("unexpected update check response: %+v", setResp.UpdateState)
	}

	rr = doReq(srv, http.MethodPost, "/api/update/apply", "100.88.14.22:5000", "")
	if rr.Code != http.StatusOK {
		t.Fatalf("update apply = %d: %s", rr.Code, rr.Body.String())
	}
	var actResp model.ActionResponse
	_ = json.Unmarshal(rr.Body.Bytes(), &actResp)
	if !actResp.OK {
		t.Fatalf("expected ok=true on apply: %+v", actResp)
	}

	// Reset update_url to "" and check -> unconfigured
	rr = doReq(srv, http.MethodPost, "/api/settings", "100.88.14.22:5000", `{"auto_update":false,"update_url":""}`)
	if rr.Code != http.StatusOK {
		t.Fatalf("reset settings = %d", rr.Code)
	}
	rr = doReq(srv, http.MethodPost, "/api/update/check", "100.88.14.22:5000", "")
	_ = json.Unmarshal(rr.Body.Bytes(), &setResp)
	if setResp.UpdateState.Status != updater.StatusUnconfigured {
		t.Fatalf("expected unconfigured status, got %+v", setResp.UpdateState)
	}
	// Apply with no update available -> 400
	rr = doReq(srv, http.MethodPost, "/api/update/apply", "100.88.14.22:5000", "")
	if rr.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 applying with no update, got %d", rr.Code)
	}
}

func TestAISListEndpointsAndExemptions(t *testing.T) {
	mock := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("! Mock AiSList\n@SlopChan\n@RayWilliamJohnson\n"))
	}))
	defer mock.Close()

	dir := t.TempDir()
	dataDir := filepath.Join(dir, "data")
	st, err := store.New(dataDir, "BROTHER-PC")
	if err != nil {
		t.Fatalf("store.New: %v", err)
	}
	rm, err := rules.NewManager(filepath.Join(dataDir, "rules.json"))
	if err != nil {
		t.Fatalf("rules.NewManager: %v", err)
	}
	aisMgr, err := aislist.NewManager(dataDir, aislist.Options{SourceURL: mock.URL})
	if err != nil {
		t.Fatalf("aislist.NewManager: %v", err)
	}
	tr := tracker.New(tracker.Config{DeviceName: "BROTHER-PC", Rules: rm}, st, network.TailscaleInfo{})
	srv := New(Config{
		Port:    8787,
		PIN:     "1234",
		Rules:   rm,
		AISList: aisMgr,
	}, st, tr, nil)

	// Loopback extension can read /api/aislist without PIN
	rr := doReq(srv, http.MethodGet, "/api/aislist", "127.0.0.1:50000", "")
	if rr.Code != http.StatusOK {
		t.Fatalf("loopback GET /api/aislist = %d: %s", rr.Code, rr.Body.String())
	}
	var payload model.AiSListPayload
	if err := json.Unmarshal(rr.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode aislist payload: %v", err)
	}
	if payload.Version == "" || payload.ChannelCount < 80000 {
		t.Fatalf("unexpected initial aislist payload: version=%q count=%d", payload.Version, payload.ChannelCount)
	}

	// If-None-Match returns 304 Not Modified
	req304 := httptest.NewRequest(http.MethodGet, "/api/aislist", nil)
	req304.RemoteAddr = "127.0.0.1:50001"
	req304.Header.Set("If-None-Match", `"`+payload.Version+`"`)
	rr304 := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rr304, req304)
	if rr304.Code != http.StatusNotModified {
		t.Fatalf("expected 304 on matching ETag, got %d", rr304.Code)
	}

	// Non-loopback caller requires PIN on /api/aislist and /api/aislist/refresh
	rr = doReq(srv, http.MethodGet, "/api/aislist", "100.88.14.22:5000", "")
	if rr.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 on remote GET /api/aislist without PIN, got %d", rr.Code)
	}
	rr = doReq(srv, http.MethodPost, "/api/aislist/refresh", "100.88.14.22:5000", "")
	if rr.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 on POST /api/aislist/refresh without PIN, got %d", rr.Code)
	}

	// Login with PIN
	loginRR := doReq(srv, http.MethodPost, "/api/auth/login", "100.88.14.22:5000", `{"pin":"1234"}`)
	if loginRR.Code != http.StatusOK {
		t.Fatalf("login failed: %d", loginRR.Code)
	}
	cookies := loginRR.Result().Cookies()

	// Refresh from mock GitHub endpoint
	rr = doReq(srv, http.MethodPost, "/api/aislist/refresh", "100.88.14.22:5000", "", cookies...)
	if rr.Code != http.StatusOK {
		t.Fatalf("refresh = %d: %s", rr.Code, rr.Body.String())
	}
	var rulesResp model.RulesResponse
	_ = json.Unmarshal(rr.Body.Bytes(), &rulesResp)
	if rulesResp.AiSListStatus == nil || rulesResp.AiSListStatus.Source != "github" || rulesResp.AiSListStatus.ChannelCount != 2 {
		t.Fatalf("unexpected aislist_status after refresh: %+v", rulesResp.AiSListStatus)
	}

	// Enable block_youtube_aislop and exempt @RayWilliamJohnson
	rr = doReq(srv, http.MethodPost, "/api/rules", "100.88.14.22:5000", `{"block_youtube_aislop":true}`, cookies...)
	if rr.Code != http.StatusOK {
		t.Fatalf("enable block_youtube_aislop = %d: %s", rr.Code, rr.Body.String())
	}
	rr = doReq(srv, http.MethodPost, "/api/aislist/exempt", "100.88.14.22:5000", `{"action":"add","channel":"@RayWilliamJohnson"}`, cookies...)
	if rr.Code != http.StatusOK {
		t.Fatalf("exempt add = %d: %s", rr.Code, rr.Body.String())
	}
	_ = json.Unmarshal(rr.Body.Bytes(), &rulesResp)
	if !rulesResp.BlockYouTubeAISlop || len(rulesResp.AISListExemptChannels) != 1 || rulesResp.AISListExemptChannels[0] != "@raywilliamjohnson" {
		t.Fatalf("unexpected rules response after exempt: %+v", rulesResp)
	}
}

func TestExaminatorEndpoints(t *testing.T) {
	srv, _, _ := newTestEnv(t, false, "1234", false)

	// 1. Loopback GET /api/examinator works without PIN; remote requires PIN.
	rr := doReq(srv, http.MethodGet, "/api/examinator", "127.0.0.1:50000", "")
	if rr.Code != http.StatusOK {
		t.Fatalf("loopback GET /api/examinator = %d: %s", rr.Code, rr.Body.String())
	}
	rrRemote := doReq(srv, http.MethodGet, "/api/examinator", "100.88.14.22:5000", "")
	if rrRemote.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 on remote GET /api/examinator without PIN, got %d", rrRemote.Code)
	}

	// 2. CORS preflight on /api/examinator/ping from localhost web app
	preReq := httptest.NewRequest(http.MethodOptions, "/api/examinator/ping", nil)
	preReq.RemoteAddr = "127.0.0.1:50001"
	preReq.Header.Set("Origin", "http://localhost:3000")
	preRR := httptest.NewRecorder()
	srv.Handler().ServeHTTP(preRR, preReq)
	if preRR.Code != http.StatusNoContent || preRR.Header().Get("Access-Control-Allow-Origin") != "http://localhost:3000" {
		t.Fatalf("unexpected preflight response: code=%d allow-origin=%q", preRR.Code, preRR.Header().Get("Access-Control-Allow-Origin"))
	}

	// 3. Loopback POST /api/examinator/ping works without PIN when no webhook secret is set
	rrPing := doReq(srv, http.MethodPost, "/api/examinator/ping", "127.0.0.1:50002", `{"event":"quiz_completed","questions_correct":3,"total_questions":5,"session_id":"quiz-1","enable":true}`)
	if rrPing.Code != http.StatusOK {
		t.Fatalf("POST /api/examinator/ping = %d: %s", rrPing.Code, rrPing.Body.String())
	}
	var pingResp model.ExaminatorPingResponse
	if err := json.Unmarshal(rrPing.Body.Bytes(), &pingResp); err != nil {
		t.Fatalf("decode ping response: %v", err)
	}
	if !pingResp.OK || pingResp.QuestionsAdded != 3 || pingResp.MinutesAdded != 180 || !pingResp.Examinator.Enabled {
		t.Fatalf("unexpected ping response: %+v", pingResp)
	}

	// 4. Duplicate session_id returns duplicate=true without adding more time
	rrDup := doReq(srv, http.MethodPost, "/api/examinator/ping", "127.0.0.1:50002", `{"questions_correct":3,"session_id":"quiz-1"}`)
	if rrDup.Code != http.StatusOK {
		t.Fatalf("dup ping = %d", rrDup.Code)
	}
	var dupResp model.ExaminatorPingResponse
	_ = json.Unmarshal(rrDup.Body.Bytes(), &dupResp)
	if !dupResp.Duplicate || dupResp.Examinator.EarnedMinutes != 180 {
		t.Fatalf("expected duplicate=true and 180m unchanged, got %+v", dupResp)
	}

	// 5. Configure webhook secret via PIN-protected POST /api/rules/examinator
	rrUnauth := doReq(srv, http.MethodPost, "/api/rules/examinator", "100.88.14.22:5000", `{"action":"configure","webhook_secret":"my-secret"}`)
	if rrUnauth.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 on POST /api/rules/examinator without PIN, got %d", rrUnauth.Code)
	}
	loginRR := doReq(srv, http.MethodPost, "/api/auth/login", "100.88.14.22:5000", `{"pin":"1234"}`)
	cookies := loginRR.Result().Cookies()

	rrCfg := doReq(srv, http.MethodPost, "/api/rules/examinator", "100.88.14.22:5000", `{"action":"configure","webhook_secret":"my-secret"}`, cookies...)
	if rrCfg.Code != http.StatusOK {
		t.Fatalf("configure secret = %d: %s", rrCfg.Code, rrCfg.Body.String())
	}
	var rulesResp model.RulesResponse
	_ = json.Unmarshal(rrCfg.Body.Bytes(), &rulesResp)
	if !rulesResp.Examinator.HasWebhookSecret {
		t.Fatalf("expected has_webhook_secret=true")
	}

	// 6. Webhook secret enforced on /api/examinator/ping (even from Tailscale without PIN!)
	rrBadSecret := doReq(srv, http.MethodPost, "/api/examinator/ping", "100.88.14.22:5000", `{"questions_correct":1,"session_id":"quiz-2"}`)
	if rrBadSecret.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 without webhook secret, got %d", rrBadSecret.Code)
	}

	secReq := httptest.NewRequest(http.MethodPost, "/api/examinator/ping", strings.NewReader(`{"questions_correct":2,"session_id":"quiz-2"}`))
	secReq.RemoteAddr = "100.88.14.22:5000"
	secReq.Header.Set("Content-Type", "application/json")
	secReq.Header.Set("X-Examinator-Secret", "my-secret")
	secRR := httptest.NewRecorder()
	srv.Handler().ServeHTTP(secRR, secReq)
	if secRR.Code != http.StatusOK {
		t.Fatalf("expected 200 with valid X-Examinator-Secret, got %d: %s", secRR.Code, secRR.Body.String())
	}
	var ping2 model.ExaminatorPingResponse
	_ = json.Unmarshal(secRR.Body.Bytes(), &ping2)
	if ping2.Examinator.QuestionsEarned != 5 || ping2.Examinator.EarnedMinutes != 300 {
		t.Fatalf("expected 5q / 300m total after second quiz, got %+v", ping2.Examinator)
	}

	// 7. Next-day target_date banking + test_ping via HTTP endpoint
	tomorrow := time.Now().AddDate(0, 0, 1).Format("2006-01-02")
	testReq := httptest.NewRequest(http.MethodPost, "/api/examinator/ping", strings.NewReader(`{"event":"test_ping","questions_correct":0,"total_questions":0,"session_id":"test-1","message":"Connection test"}`))
	testReq.RemoteAddr = "100.88.14.22:5000"
	testReq.Header.Set("Content-Type", "application/json")
	testReq.Header.Set("X-Examinator-Secret", "my-secret")
	testRR := httptest.NewRecorder()
	srv.Handler().ServeHTTP(testRR, testReq)
	if testRR.Code != http.StatusOK {
		t.Fatalf("test_ping = %d: %s", testRR.Code, testRR.Body.String())
	}

	tomReq := httptest.NewRequest(http.MethodPost, "/api/examinator/ping", strings.NewReader(`{"event":"quiz_completed","target_date":"`+tomorrow+`","questions_correct":4,"total_questions":5,"mode":"add","session_id":"tom-1","message":"Passed 4/5"}`))
	tomReq.RemoteAddr = "100.88.14.22:5000"
	tomReq.Header.Set("Content-Type", "application/json")
	tomReq.Header.Set("X-Examinator-Secret", "my-secret")
	tomRR := httptest.NewRecorder()
	srv.Handler().ServeHTTP(tomRR, tomReq)
	if tomRR.Code != http.StatusOK {
		t.Fatalf("tomorrow ping = %d: %s", tomRR.Code, tomRR.Body.String())
	}
	var tomResp model.ExaminatorPingResponse
	_ = json.Unmarshal(tomRR.Body.Bytes(), &tomResp)
	if tomResp.TargetDate != tomorrow || tomResp.Examinator.Tomorrow.QuestionsEarned != 4 || tomResp.Examinator.Tomorrow.EarnedMinutes != 240 {
		t.Fatalf("unexpected tomorrow ping response: %+v", tomResp)
	}
}

func TestExaminatorPinUnlockEndpoint(t *testing.T) {
	// Without a configured PIN, pin-unlock must fail closed (400).
	srvNoPin, _, _ := newTestEnv(t, false, "", false)
	rrNoPin := doReq(srvNoPin, http.MethodPost, "/api/examinator/pin-unlock", "127.0.0.1:5000", `{"pin":"1234","minutes":30}`)
	if rrNoPin.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 when no PIN configured, got %d: %s", rrNoPin.Code, rrNoPin.Body.String())
	}

	// With a configured PIN, wrong PIN -> 401, right PIN -> 200 and unlocks for 30 min.
	srv, _, _ := newTestEnv(t, false, "4321", false)
	enableTrue := true
	if err := srv.rules.ApplyExaminatorAction(model.ExaminatorActionRequest{
		Action:  "configure",
		Enabled: &enableTrue,
	}, time.Now()); err != nil {
		t.Fatalf("enable examinator: %v", err)
	}

	rrBad := doReq(srv, http.MethodPost, "/api/examinator/pin-unlock", "127.0.0.1:5000", `{"pin":"0000","minutes":30}`)
	if rrBad.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 for wrong PIN, got %d: %s", rrBad.Code, rrBad.Body.String())
	}

	req := httptest.NewRequest(http.MethodPost, "/api/examinator/pin-unlock", strings.NewReader(`{"pin":"4321","minutes":30}`))
	req.RemoteAddr = "127.0.0.1:5000"
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", "chrome-extension://abcdefghijklmnop")
	rrOK := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rrOK, req)
	if rrOK.Code != http.StatusOK {
		t.Fatalf("expected 200 for valid PIN unlock, got %d: %s", rrOK.Code, rrOK.Body.String())
	}
	if rrOK.Header().Get("Access-Control-Allow-Origin") != "chrome-extension://abcdefghijklmnop" {
		t.Fatalf("expected extension CORS header, got %q", rrOK.Header().Get("Access-Control-Allow-Origin"))
	}
	var resp model.ExaminatorPinUnlockResponse
	if err := json.Unmarshal(rrOK.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if !resp.OK || resp.Minutes != 30 || resp.Examinator.Locked || resp.Examinator.TempUnlockRemainingSeconds <= 0 {
		t.Fatalf("unexpected pin-unlock response: %+v", resp)
	}
}
