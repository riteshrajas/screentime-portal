package store

import (
	"encoding/csv"
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestStoreRecordTickRolloverMergeAndPersist(t *testing.T) {
	dir := t.TempDir()
	st, err := New(dir, "BROTHER-PC")
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	day1 := time.Date(2026, 12, 6, 23, 59, 55, 0, time.Local)
	// 3 ticks of Roblox on day 1
	for i := 0; i < 3; i++ {
		st.RecordTick(TickInput{
			Now:         day1.Add(time.Duration(i) * time.Second),
			DurationSec: 1,
			ProcessName: "RobloxPlayerBeta.exe",
			AppName:     "Roblox",
			AppCategory: "Gaming",
			WindowTitle: "Roblox",
			OnWifi:      true,
			WifiSSID:    "HomeWiFi-5G",
		})
	}
	// 1 idle tick
	st.RecordTick(TickInput{
		Now:         day1.Add(3 * time.Second),
		DurationSec: 5,
		Idle:        true,
	})

	// Roll over midnight into day 2 with Chrome + youtube.com (wifi) and offline site
	day2 := time.Date(2026, 12, 7, 0, 0, 5, 0, time.Local)
	for i := 0; i < 4; i++ {
		st.RecordTick(TickInput{
			Now:          day2.Add(time.Duration(i) * time.Second),
			DurationSec:  1,
			ProcessName:  "chrome.exe",
			AppName:      "Google Chrome",
			AppCategory:  "Browser",
			IsBrowser:    true,
			WindowTitle:  "YouTube - Google Chrome",
			Domain:       "youtube.com",
			SiteName:     "YouTube",
			SiteCategory: "Video",
			SiteSource:   "extension",
			OnWifi:       true,
			WifiSSID:     "HomeWiFi-5G",
		})
	}
	// Visit another site offline (wired)
	st.RecordTick(TickInput{
		Now:          day2.Add(10 * time.Second),
		DurationSec:  2,
		ProcessName:  "chrome.exe",
		AppName:      "Google Chrome",
		AppCategory:  "Browser",
		IsBrowser:    true,
		WindowTitle:  "GitHub - Google Chrome",
		Domain:       "github.com",
		SiteName:     "GitHub",
		SiteCategory: "Development",
		SiteSource:   "window_title",
		OnWifi:       false,
	})

	if err := st.Flush(); err != nil {
		t.Fatalf("Flush: %v", err)
	}

	// Reload from disk into new Store instance.
	st2, err := New(dir, "BROTHER-PC")
	if err != nil {
		t.Fatalf("New reload: %v", err)
	}

	dates := st2.ListDates(day2)
	if len(dates) < 2 || dates[0] != "2026-12-07" || dates[1] != "2026-12-06" {
		t.Fatalf("ListDates = %v, want 2026-12-07 then 2026-12-06", dates)
	}

	s1 := st2.BuildSummary("2026-12-06", false)
	if s1.TotalSeconds != 3 || s1.IdleSeconds != 5 || len(s1.RecentSessions) != 1 || s1.RecentSessions[0].DurationSec != 3 {
		t.Fatalf("unexpected day1 summary: %+v", s1)
	}

	s2 := st2.BuildSummary("2026-12-07", false)
	if s2.TotalSeconds != 6 || s2.WifiSeconds != 4 {
		t.Fatalf("day2 totals = (%d, %d), want (6, 4)", s2.TotalSeconds, s2.WifiSeconds)
	}
	if len(s2.Websites) != 2 || s2.TopWebsite == nil || s2.TopWebsite.Domain != "youtube.com" {
		t.Fatalf("day2 websites unexpected: %+v", s2.Websites)
	}
	if s2.TopWifiWebsite == nil || s2.TopWifiWebsite.Domain != "youtube.com" {
		t.Fatalf("day2 top_wifi_website unexpected: %+v", s2.TopWifiWebsite)
	}

	s2Wifi := st2.BuildSummary("2026-12-07", true)
	if len(s2Wifi.Websites) != 1 || s2Wifi.Websites[0].Domain != "youtube.com" {
		t.Fatalf("wifi_only websites = %+v, want only youtube.com", s2Wifi.Websites)
	}

	// Verify CSV output.
	csvBytes, err := st2.ExportCSV("2026-12-07")
	if err != nil {
		t.Fatalf("ExportCSV: %v", err)
	}
	rows, err := csv.NewReader(strings.NewReader(string(csvBytes))).ReadAll()
	if err != nil {
		t.Fatalf("parse CSV: %v", err)
	}
	if len(rows) != 4 { // header + 1 app + 2 websites
		t.Fatalf("CSV row count = %d, want 4:\n%s", len(rows), string(csvBytes))
	}
	if rows[0][0] != "type" || rows[0][5] != "source_or_process" {
		t.Fatalf("unexpected CSV header: %v", rows[0])
	}
}

func TestEmptySummaryNonNilSlicesAndSeedDemoData(t *testing.T) {
	dir := t.TempDir()
	st, err := New(dir, "BROTHER-PC")
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	empty := st.BuildSummary("2026-12-01", false)
	raw, err := json.Marshal(empty)
	if err != nil {
		t.Fatalf("Marshal empty: %v", err)
	}
	str := string(raw)
	for _, needle := range []string{`"apps":[]`, `"websites":[]`, `"categories":[]`, `"recent_sessions":[]`, `"top_app":null`, `"top_website":null`, `"top_wifi_website":null`} {
		if !strings.Contains(str, needle) {
			t.Errorf("empty summary JSON missing %s in:\n%s", needle, str)
		}
	}
	if len(empty.Hourly) != 24 {
		t.Fatalf("Hourly len = %d, want 24", len(empty.Hourly))
	}

	now := time.Date(2026, 12, 7, 17, 5, 0, 0, time.Local)
	if err := st.SeedDemoData(now, "BROTHER-PC"); err != nil {
		t.Fatalf("SeedDemoData: %v", err)
	}
	dates := st.ListDates(now)
	if len(dates) != 2 || dates[0] != "2026-12-07" || dates[1] != "2026-12-06" {
		t.Fatalf("demo dates = %v", dates)
	}

	demo := st.BuildSummary("2026-12-07", false)
	if demo.TopApp == nil || demo.TopApp.Name != "Roblox" || demo.TopApp.Minutes != 118.0 {
		t.Fatalf("unexpected demo top_app: %+v", demo.TopApp)
	}
	if demo.TopWebsite == nil || demo.TopWebsite.Domain != "youtube.com" || demo.TopWebsite.Minutes != 48.0 {
		t.Fatalf("unexpected demo top_website: %+v", demo.TopWebsite)
	}
	if len(demo.Websites) != 4 {
		t.Fatalf("demo websites len = %d, want 4", len(demo.Websites))
	}
}

func TestSessionCapAt500(t *testing.T) {
	dir := t.TempDir()
	st, err := New(dir, "PC")
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	base := time.Date(2026, 12, 7, 10, 0, 0, 0, time.Local)
	for i := 0; i < 550; i++ {
		app := "Roblox"
		if i%2 == 1 {
			app = "Discord"
		}
		st.RecordTick(TickInput{
			Now:         base.Add(time.Duration(i*20) * time.Second),
			DurationSec: 1,
			AppName:     app,
			AppCategory: "Gaming",
		})
	}
	sum := st.BuildSummary("2026-12-07", false)
	if len(sum.RecentSessions) != 500 {
		t.Fatalf("RecentSessions len = %d, want 500", len(sum.RecentSessions))
	}
}
