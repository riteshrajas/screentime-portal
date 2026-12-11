package store

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"sync"
	"time"

	"screentime-portal/internal/model"
)

const maxSessionsPerDay = 500

var dateFileRe = regexp.MustCompile(`^(\d{4}-\d{2}-\d{2})\.json$`)

// TickInput represents one active or idle sampling interval recorded by the tracker.
type TickInput struct {
	Now          time.Time
	DurationSec  int
	Idle         bool
	ProcessName  string
	AppName      string
	AppCategory  string
	IsBrowser    bool
	WindowTitle  string
	Domain       string
	SiteName     string
	SiteCategory string
	SiteSource   string
	OnWifi       bool
	WifiSSID     string
}

// Store is a thread-safe daily screen-time data store backed by per-day JSON files.
type Store struct {
	mu             sync.RWMutex
	dataDir        string
	deviceName     string
	days           map[string]*model.DayRecord
	dirty          map[string]bool
	lastDate       string
	lastDomain     string
	lastWasBrowser bool
}

// New initializes a Store in dataDir and loads any existing YYYY-MM-DD.json files.
func New(dataDir, deviceName string) (*Store, error) {
	if dataDir == "" {
		return nil, fmt.Errorf("dataDir must not be empty")
	}
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		return nil, fmt.Errorf("create data dir: %w", err)
	}
	if deviceName == "" {
		deviceName = "PC"
	}

	s := &Store{
		dataDir:    dataDir,
		deviceName: deviceName,
		days:       make(map[string]*model.DayRecord),
		dirty:      make(map[string]bool),
	}

	if err := s.loadExisting(); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *Store) loadExisting() error {
	entries, err := os.ReadDir(s.dataDir)
	if err != nil {
		return fmt.Errorf("read data dir: %w", err)
	}
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		m := dateFileRe.FindStringSubmatch(entry.Name())
		if len(m) != 2 {
			continue
		}
		dateStr := m[1]
		raw, err := os.ReadFile(filepath.Join(s.dataDir, entry.Name()))
		if err != nil {
			continue
		}
		var rec model.DayRecord
		if err := json.Unmarshal(raw, &rec); err != nil {
			continue
		}
		normalizeDayRecord(&rec, dateStr, s.deviceName)
		s.days[dateStr] = &rec
	}
	return nil
}

func normalizeDayRecord(rec *model.DayRecord, dateStr, defaultDevice string) {
	if rec.Date == "" {
		rec.Date = dateStr
	}
	if rec.DeviceName == "" {
		rec.DeviceName = defaultDevice
	}
	if rec.Apps == nil {
		rec.Apps = make(map[string]*model.AppRecord)
	}
	if rec.Websites == nil {
		rec.Websites = make(map[string]*model.SiteRecord)
	}
	if rec.Sessions == nil {
		rec.Sessions = make([]model.Session, 0)
	}
	for i := 0; i < 24; i++ {
		rec.Hourly[i].Hour = i
	}
}

func (s *Store) getOrCreateDayLocked(dateStr string) *model.DayRecord {
	if rec, ok := s.days[dateStr]; ok {
		return rec
	}
	rec := &model.DayRecord{
		Date:       dateStr,
		DeviceName: s.deviceName,
		Apps:       make(map[string]*model.AppRecord),
		Websites:   make(map[string]*model.SiteRecord),
		Sessions:   make([]model.Session, 0),
	}
	for i := 0; i < 24; i++ {
		rec.Hourly[i].Hour = i
	}
	s.days[dateStr] = rec
	return rec
}

// RecordTick records one polling interval into the appropriate local date bucket.
func (s *Store) RecordTick(tick TickInput) {
	dur := tick.DurationSec
	if dur <= 0 {
		dur = 1
	}
	if tick.Now.IsZero() {
		tick.Now = time.Now()
	}

	dateStr := tick.Now.Format("2006-01-02")
	hour := tick.Now.Hour()
	nowUTC := tick.Now.UTC()

	s.mu.Lock()
	defer s.mu.Unlock()

	day := s.getOrCreateDayLocked(dateStr)
	if s.lastDate != "" && s.lastDate != dateStr {
		s.lastDomain = ""
		s.lastWasBrowser = false
	}
	s.lastDate = dateStr

	if tick.Idle {
		day.IdleSeconds += dur
		day.UpdatedAt = nowUTC
		s.dirty[dateStr] = true
		s.lastDomain = ""
		s.lastWasBrowser = false
		return
	}

	day.TotalSeconds += dur
	if tick.OnWifi {
		day.WifiSeconds += dur
	}

	appName := tick.AppName
	if appName == "" {
		appName = "Unknown"
	}
	appCat := tick.AppCategory
	if appCat == "" {
		appCat = "Other"
	}

	appRec, ok := day.Apps[appName]
	if !ok {
		appRec = &model.AppRecord{
			Name:        appName,
			ProcessName: tick.ProcessName,
			Category:    appCat,
		}
		day.Apps[appName] = appRec
	}
	appRec.Seconds += dur
	if tick.OnWifi {
		appRec.WifiSeconds += dur
	}
	appRec.LastSeen = nowUTC
	if tick.WindowTitle != "" {
		appRec.LastTitle = tick.WindowTitle
	}
	if tick.ProcessName != "" {
		appRec.ProcessName = tick.ProcessName
	}
	appRec.Category = appCat

	activeDomain := ""
	if tick.IsBrowser && tick.Domain != "" {
		activeDomain = tick.Domain
		siteRec, ok := day.Websites[tick.Domain]
		if !ok {
			siteName := tick.SiteName
			if siteName == "" {
				siteName = tick.Domain
			}
			siteCat := tick.SiteCategory
			if siteCat == "" {
				siteCat = "Other"
			}
			siteRec = &model.SiteRecord{
				Domain:      tick.Domain,
				DisplayName: siteName,
				Category:    siteCat,
				Source:      tick.SiteSource,
			}
			day.Websites[tick.Domain] = siteRec
		}
		siteRec.Seconds += dur
		if tick.OnWifi {
			siteRec.WifiSeconds += dur
		}
		siteRec.LastSeen = nowUTC
		if tick.SiteName != "" {
			siteRec.DisplayName = tick.SiteName
		}
		if tick.SiteCategory != "" {
			siteRec.Category = tick.SiteCategory
		}
		if tick.SiteSource == "extension" || siteRec.Source == "" {
			siteRec.Source = tick.SiteSource
		}
		if !s.lastWasBrowser || s.lastDomain != tick.Domain || siteRec.Visits == 0 {
			siteRec.Visits++
		}
		s.lastDomain = tick.Domain
		s.lastWasBrowser = true
	} else {
		s.lastDomain = ""
		s.lastWasBrowser = tick.IsBrowser
	}

	day.Hourly[hour].Hour = hour
	day.Hourly[hour].ActiveSecs += dur
	if tick.OnWifi {
		day.Hourly[hour].WifiSecs += dur
	}
	if appCat == "Gaming" {
		day.Hourly[hour].GamingSecs += dur
	}
	if tick.IsBrowser {
		day.Hourly[hour].BrowserSecs += dur
	}

	merged := false
	if n := len(day.Sessions); n > 0 {
		last := &day.Sessions[n-1]
		gap := nowUTC.Sub(last.End)
		if last.App == appName && last.Domain == activeDomain && last.OnWifi == tick.OnWifi && gap >= 0 && gap <= 15*time.Second {
			last.End = nowUTC
			last.DurationSec += dur
			if tick.WifiSSID != "" {
				last.WifiSSID = tick.WifiSSID
			}
			merged = true
		}
	}
	if !merged {
		sess := model.Session{
			App:         appName,
			Category:    appCat,
			Domain:      activeDomain,
			Start:       nowUTC.Add(-time.Duration(dur) * time.Second),
			End:         nowUTC,
			DurationSec: dur,
			OnWifi:      tick.OnWifi,
			WifiSSID:    tick.WifiSSID,
		}
		if len(day.Sessions) >= maxSessionsPerDay {
			copy(day.Sessions, day.Sessions[1:])
			day.Sessions[len(day.Sessions)-1] = sess
		} else {
			day.Sessions = append(day.Sessions, sess)
		}
	}

	day.UpdatedAt = nowUTC
	s.dirty[dateStr] = true
}

// Flush atomically writes any dirty daily records to YYYY-MM-DD.json files.
func (s *Store) Flush() error {
	type pendingWrite struct {
		date string
		data []byte
	}

	s.mu.Lock()
	if len(s.dirty) == 0 {
		s.mu.Unlock()
		return nil
	}
	pending := make([]pendingWrite, 0, len(s.dirty))
	for dateStr := range s.dirty {
		rec, ok := s.days[dateStr]
		if !ok {
			continue
		}
		encoded, err := json.MarshalIndent(rec, "", "  ")
		if err != nil {
			s.mu.Unlock()
			return fmt.Errorf("marshal %s: %w", dateStr, err)
		}
		pending = append(pending, pendingWrite{date: dateStr, data: encoded})
	}
	s.dirty = make(map[string]bool)
	s.mu.Unlock()

	var firstErr error
	for _, p := range pending {
		if err := writeAtomic(filepath.Join(s.dataDir, p.date+".json"), p.data); err != nil {
			s.mu.Lock()
			s.dirty[p.date] = true
			s.mu.Unlock()
			if firstErr == nil {
				firstErr = err
			}
		}
	}
	return firstErr
}

func writeAtomic(targetPath string, data []byte) error {
	dir := filepath.Dir(targetPath)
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

// ListDates returns all available YYYY-MM-DD dates sorted newest first,
// always including today's local date.
func (s *Store) ListDates(now time.Time) []string {
	if now.IsZero() {
		now = time.Now()
	}
	today := now.Format("2006-01-02")

	dateSet := map[string]bool{
		today: true,
	}

	s.mu.RLock()
	for d := range s.days {
		dateSet[d] = true
	}
	s.mu.RUnlock()

	if entries, err := os.ReadDir(s.dataDir); err == nil {
		for _, entry := range entries {
			if entry.IsDir() {
				continue
			}
			if m := dateFileRe.FindStringSubmatch(entry.Name()); len(m) == 2 {
				dateSet[m[1]] = true
			}
		}
	}

	dates := make([]string, 0, len(dateSet))
	for d := range dateSet {
		dates = append(dates, d)
	}
	sort.Sort(sort.Reverse(sort.StringSlice(dates)))
	return dates
}

// BuildSummary builds a SummaryResponse for the given date and wifiOnly flag.
func (s *Store) BuildSummary(dateStr string, wifiOnly bool) model.SummaryResponse {
	if dateStr == "" {
		dateStr = time.Now().Format("2006-01-02")
	}

	s.mu.RLock()
	rec, ok := s.days[dateStr]
	deviceName := s.deviceName
	if !ok {
		s.mu.RUnlock()
		return emptySummary(dateStr, deviceName, wifiOnly)
	}
	if rec.DeviceName != "" {
		deviceName = rec.DeviceName
	}

	totalSecs := rec.TotalSeconds
	wifiSecs := rec.WifiSeconds
	idleSecs := rec.IdleSeconds
	updatedAt := rec.UpdatedAt

	appList := make([]model.AppRecord, 0, len(rec.Apps))
	totalAppSecs := 0
	for _, a := range rec.Apps {
		appList = append(appList, *a)
		totalAppSecs += a.Seconds
	}

	siteList := make([]model.SiteRecord, 0, len(rec.Websites))
	for _, w := range rec.Websites {
		siteList = append(siteList, *w)
	}

	hourly := make([]model.HourlyBucket, 24)
	for i := 0; i < 24; i++ {
		hourly[i] = rec.Hourly[i]
		hourly[i].Hour = i
	}

	sessions := make([]model.Session, len(rec.Sessions))
	for i := range rec.Sessions {
		sessions[i] = rec.Sessions[len(rec.Sessions)-1-i]
	}
	s.mu.RUnlock()

	appDenom := totalSecs
	if appDenom <= 0 {
		appDenom = totalAppSecs
	}

	// Build Apps sorted descending by seconds.
	apps := make([]model.AppSummary, 0, len(appList))
	catTotals := make(map[string]int)
	for _, a := range appList {
		share := 0.0
		if appDenom > 0 {
			share = round1(float64(a.Seconds) * 100.0 / float64(appDenom))
		}
		apps = append(apps, model.AppSummary{
			Name:        a.Name,
			ProcessName: a.ProcessName,
			Category:    a.Category,
			Seconds:     a.Seconds,
			Minutes:     round1(float64(a.Seconds) / 60.0),
			WifiSeconds: a.WifiSeconds,
			WifiMinutes: round1(float64(a.WifiSeconds) / 60.0),
			SharePct:    share,
			LastSeen:    a.LastSeen,
			LastTitle:   a.LastTitle,
		})
		cat := a.Category
		if cat == "" {
			cat = "Other"
		}
		catTotals[cat] += a.Seconds
	}
	sort.Slice(apps, func(i, j int) bool {
		if apps[i].Seconds != apps[j].Seconds {
			return apps[i].Seconds > apps[j].Seconds
		}
		if apps[i].WifiSeconds != apps[j].WifiSeconds {
			return apps[i].WifiSeconds > apps[j].WifiSeconds
		}
		return apps[i].Name < apps[j].Name
	})

	var topApp *model.AppSummary
	if len(apps) > 0 {
		cp := apps[0]
		topApp = &cp
	}

	// Build Websites.
	totalSiteSecs := 0
	totalSiteWifiSecs := 0
	for _, w := range siteList {
		totalSiteSecs += w.Seconds
		totalSiteWifiSecs += w.WifiSeconds
	}

	allSites := make([]model.SiteSummary, 0, len(siteList))
	for _, w := range siteList {
		denom := totalSiteSecs
		num := w.Seconds
		if wifiOnly {
			if w.WifiSeconds <= 0 {
				continue
			}
			denom = totalSiteWifiSecs
			num = w.WifiSeconds
		}
		share := 0.0
		if denom > 0 {
			share = round1(float64(num) * 100.0 / float64(denom))
		}
		allSites = append(allSites, model.SiteSummary{
			Domain:      w.Domain,
			DisplayName: w.DisplayName,
			Category:    w.Category,
			Seconds:     w.Seconds,
			Minutes:     round1(float64(w.Seconds) / 60.0),
			WifiSeconds: w.WifiSeconds,
			WifiMinutes: round1(float64(w.WifiSeconds) / 60.0),
			Visits:      w.Visits,
			SharePct:    share,
			LastSeen:    w.LastSeen,
			Source:      w.Source,
		})
	}

	if wifiOnly {
		sort.Slice(allSites, func(i, j int) bool {
			if allSites[i].WifiSeconds != allSites[j].WifiSeconds {
				return allSites[i].WifiSeconds > allSites[j].WifiSeconds
			}
			if allSites[i].Seconds != allSites[j].Seconds {
				return allSites[i].Seconds > allSites[j].Seconds
			}
			return allSites[i].Domain < allSites[j].Domain
		})
	} else {
		sort.Slice(allSites, func(i, j int) bool {
			if allSites[i].Seconds != allSites[j].Seconds {
				return allSites[i].Seconds > allSites[j].Seconds
			}
			if allSites[i].WifiSeconds != allSites[j].WifiSeconds {
				return allSites[i].WifiSeconds > allSites[j].WifiSeconds
			}
			return allSites[i].Domain < allSites[j].Domain
		})
	}

	var topWebsite *model.SiteSummary
	if len(allSites) > 0 {
		cp := allSites[0]
		topWebsite = &cp
	}

	var topWifiWebsite *model.SiteSummary
	for _, w := range siteList {
		if w.WifiSeconds <= 0 {
			continue
		}
		if topWifiWebsite == nil ||
			w.WifiSeconds > topWifiWebsite.WifiSeconds ||
			(w.WifiSeconds == topWifiWebsite.WifiSeconds && (w.Seconds > topWifiWebsite.Seconds || (w.Seconds == topWifiWebsite.Seconds && w.Domain < topWifiWebsite.Domain))) {
			denom := totalSiteSecs
			num := w.Seconds
			if wifiOnly || denom <= 0 {
				denom = totalSiteWifiSecs
				num = w.WifiSeconds
			}
			share := 0.0
			if denom > 0 {
				share = round1(float64(num) * 100.0 / float64(denom))
			}
			topWifiWebsite = &model.SiteSummary{
				Domain:      w.Domain,
				DisplayName: w.DisplayName,
				Category:    w.Category,
				Seconds:     w.Seconds,
				Minutes:     round1(float64(w.Seconds) / 60.0),
				WifiSeconds: w.WifiSeconds,
				WifiMinutes: round1(float64(w.WifiSeconds) / 60.0),
				Visits:      w.Visits,
				SharePct:    share,
				LastSeen:    w.LastSeen,
				Source:      w.Source,
			}
		}
	}

	// Build Categories sorted descending by seconds.
	categories := make([]model.CategorySummary, 0, len(catTotals))
	for cat, secs := range catTotals {
		share := 0.0
		if totalAppSecs > 0 {
			share = round1(float64(secs) * 100.0 / float64(totalAppSecs))
		}
		categories = append(categories, model.CategorySummary{
			Category: cat,
			Seconds:  secs,
			Minutes:  round1(float64(secs) / 60.0),
			SharePct: share,
		})
	}
	sort.Slice(categories, func(i, j int) bool {
		if categories[i].Seconds != categories[j].Seconds {
			return categories[i].Seconds > categories[j].Seconds
		}
		return categories[i].Category < categories[j].Category
	})

	return model.SummaryResponse{
		Date:           dateStr,
		DeviceName:     deviceName,
		WifiOnly:       wifiOnly,
		TotalSeconds:   totalSecs,
		TotalMinutes:   round1(float64(totalSecs) / 60.0),
		WifiSeconds:    wifiSecs,
		WifiMinutes:    round1(float64(wifiSecs) / 60.0),
		IdleSeconds:    idleSecs,
		TopApp:         topApp,
		TopWebsite:     topWebsite,
		TopWifiWebsite: topWifiWebsite,
		Apps:           apps,
		Websites:       allSites,
		Categories:     categories,
		Hourly:         hourly,
		RecentSessions: sessions,
		UpdatedAt:      updatedAt,
	}
}

func emptySummary(dateStr, deviceName string, wifiOnly bool) model.SummaryResponse {
	hourly := make([]model.HourlyBucket, 24)
	for i := 0; i < 24; i++ {
		hourly[i] = model.HourlyBucket{Hour: i}
	}
	return model.SummaryResponse{
		Date:           dateStr,
		DeviceName:     deviceName,
		WifiOnly:       wifiOnly,
		Apps:           []model.AppSummary{},
		Websites:       []model.SiteSummary{},
		Categories:     []model.CategorySummary{},
		Hourly:         hourly,
		RecentSessions: []model.Session{},
	}
}

// ExportCSV renders daily Apps and Websites as CSV bytes.
func (s *Store) ExportCSV(dateStr string) ([]byte, error) {
	summary := s.BuildSummary(dateStr, false)

	var buf bytes.Buffer
	w := csv.NewWriter(&buf)
	if err := w.Write([]string{"type", "name", "category", "total_minutes", "wifi_minutes", "source_or_process"}); err != nil {
		return nil, err
	}
	for _, app := range summary.Apps {
		if err := w.Write([]string{
			"app",
			app.Name,
			app.Category,
			fmt.Sprintf("%.1f", app.Minutes),
			fmt.Sprintf("%.1f", app.WifiMinutes),
			app.ProcessName,
		}); err != nil {
			return nil, err
		}
	}
	for _, site := range summary.Websites {
		if err := w.Write([]string{
			"website",
			site.Domain,
			site.Category,
			fmt.Sprintf("%.1f", site.Minutes),
			fmt.Sprintf("%.1f", site.WifiMinutes),
			site.Source,
		}); err != nil {
			return nil, err
		}
	}
	w.Flush()
	if err := w.Error(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// SeedDemoData populates realistic screen-time data for today and yesterday
// when demo mode is enabled and those days have no recorded usage yet.
func (s *Store) SeedDemoData(now time.Time, deviceName string) error {
	if now.IsZero() {
		now = time.Now()
	}
	if deviceName == "" {
		deviceName = s.deviceName
	}
	todayStr := now.Format("2006-01-02")
	yesterdayTime := now.AddDate(0, 0, -1)
	yesterdayStr := yesterdayTime.Format("2006-01-02")

	s.mu.Lock()
	if existing, ok := s.days[todayStr]; !ok || existing.TotalSeconds == 0 {
		s.days[todayStr] = buildDemoToday(now, todayStr, deviceName)
		s.dirty[todayStr] = true
	}
	if existing, ok := s.days[yesterdayStr]; !ok || existing.TotalSeconds == 0 {
		s.days[yesterdayStr] = buildDemoYesterday(yesterdayTime, yesterdayStr, deviceName)
		s.dirty[yesterdayStr] = true
	}
	s.mu.Unlock()

	return s.Flush()
}

func buildDemoToday(now time.Time, dateStr, deviceName string) *model.DayRecord {
	nowUTC := now.UTC()
	rec := &model.DayRecord{
		Date:         dateStr,
		DeviceName:   deviceName,
		TotalSeconds: 17400, // 290m
		WifiSeconds:  16920, // 282m
		IdleSeconds:  1800,  // 30m
		Apps: map[string]*model.AppRecord{
			"Roblox": {
				Name:        "Roblox",
				ProcessName: "RobloxPlayerBeta.exe",
				Category:    "Gaming",
				Seconds:     7080, // 118m
				WifiSeconds: 7080,
				LastSeen:    nowUTC.Add(-4 * time.Minute),
				LastTitle:   "Roblox",
			},
			"Google Chrome": {
				Name:        "Google Chrome",
				ProcessName: "chrome.exe",
				Category:    "Browser",
				Seconds:     5520, // 92m
				WifiSeconds: 5520,
				LastSeen:    nowUTC.Add(-1 * time.Minute),
				LastTitle:   "Blox Fruits - YouTube - Google Chrome",
			},
			"Discord": {
				Name:        "Discord",
				ProcessName: "Discord.exe",
				Category:    "Communication",
				Seconds:     2100, // 35m
				WifiSeconds: 2100,
				LastSeen:    nowUTC.Add(-12 * time.Minute),
				LastTitle:   "#squad-chat - Discord",
			},
			"Minecraft": {
				Name:        "Minecraft",
				ProcessName: "Minecraft.exe",
				Category:    "Gaming",
				Seconds:     1620, // 27m
				WifiSeconds: 1320,
				LastSeen:    nowUTC.Add(-95 * time.Minute),
				LastTitle:   "Minecraft 1.21.4",
			},
			"Spotify": {
				Name:        "Spotify",
				ProcessName: "Spotify.exe",
				Category:    "Media",
				Seconds:     1080, // 18m
				WifiSeconds: 900,
				LastSeen:    nowUTC.Add(-40 * time.Minute),
				LastTitle:   "Spotify Free",
			},
		},
		Websites: map[string]*model.SiteRecord{
			"youtube.com": {
				Domain:      "youtube.com",
				DisplayName: "YouTube",
				Category:    "Video",
				Seconds:     2880, // 48m
				WifiSeconds: 2880,
				Visits:      9,
				LastSeen:    nowUTC.Add(-1 * time.Minute),
				Source:      "extension",
			},
			"roblox.com": {
				Domain:      "roblox.com",
				DisplayName: "Roblox",
				Category:    "Gaming",
				Seconds:     1320, // 22m
				WifiSeconds: 1320,
				Visits:      5,
				LastSeen:    nowUTC.Add(-20 * time.Minute),
				Source:      "extension",
			},
			"poki.com": {
				Domain:      "poki.com",
				DisplayName: "Poki",
				Category:    "Gaming",
				Seconds:     840, // 14m
				WifiSeconds: 840,
				Visits:      4,
				LastSeen:    nowUTC.Add(-65 * time.Minute),
				Source:      "extension",
			},
			"scratch.mit.edu": {
				Domain:      "scratch.mit.edu",
				DisplayName: "Scratch",
				Category:    "Education",
				Seconds:     480, // 8m
				WifiSeconds: 480,
				Visits:      3,
				LastSeen:    nowUTC.Add(-140 * time.Minute),
				Source:      "window_title",
			},
		},
		Sessions: []model.Session{
			{
				App: "Google Chrome", Category: "Browser", Domain: "scratch.mit.edu",
				Start: nowUTC.Add(-310 * time.Minute), End: nowUTC.Add(-302 * time.Minute),
				DurationSec: 480, OnWifi: true, WifiSSID: "HomeWiFi-5G",
			},
			{
				App: "Minecraft", Category: "Gaming", Domain: "",
				Start: nowUTC.Add(-290 * time.Minute), End: nowUTC.Add(-263 * time.Minute),
				DurationSec: 1620, OnWifi: true, WifiSSID: "HomeWiFi-5G",
			},
			{
				App: "Google Chrome", Category: "Browser", Domain: "poki.com",
				Start: nowUTC.Add(-240 * time.Minute), End: nowUTC.Add(-226 * time.Minute),
				DurationSec: 840, OnWifi: true, WifiSSID: "HomeWiFi-5G",
			},
			{
				App: "Spotify", Category: "Media", Domain: "",
				Start: nowUTC.Add(-210 * time.Minute), End: nowUTC.Add(-192 * time.Minute),
				DurationSec: 1080, OnWifi: true, WifiSSID: "HomeWiFi-5G",
			},
			{
				App: "Roblox", Category: "Gaming", Domain: "",
				Start: nowUTC.Add(-185 * time.Minute), End: nowUTC.Add(-110 * time.Minute),
				DurationSec: 4500, OnWifi: true, WifiSSID: "HomeWiFi-5G",
			},
			{
				App: "Discord", Category: "Communication", Domain: "",
				Start: nowUTC.Add(-108 * time.Minute), End: nowUTC.Add(-73 * time.Minute),
				DurationSec: 2100, OnWifi: true, WifiSSID: "HomeWiFi-5G",
			},
			{
				App: "Google Chrome", Category: "Browser", Domain: "roblox.com",
				Start: nowUTC.Add(-70 * time.Minute), End: nowUTC.Add(-48 * time.Minute),
				DurationSec: 1320, OnWifi: true, WifiSSID: "HomeWiFi-5G",
			},
			{
				App: "Roblox", Category: "Gaming", Domain: "",
				Start: nowUTC.Add(-47 * time.Minute), End: nowUTC.Add(-4 * time.Minute),
				DurationSec: 2580, OnWifi: true, WifiSSID: "HomeWiFi-5G",
			},
			{
				App: "Google Chrome", Category: "Browser", Domain: "youtube.com",
				Start: nowUTC.Add(-49 * time.Minute), End: nowUTC.Add(-1 * time.Minute),
				DurationSec: 2880, OnWifi: true, WifiSSID: "HomeWiFi-5G",
			},
		},
		UpdatedAt: nowUTC,
	}

	for i := 0; i < 24; i++ {
		rec.Hourly[i].Hour = i
	}
	// Realistic afternoon/daytime hourly curve summing to 17400 active, 16920 wifi, 8700 gaming, 5520 browser.
	curve := map[int]model.HourlyBucket{
		9:  {Hour: 9, ActiveSecs: 900, WifiSecs: 900, GamingSecs: 420, BrowserSecs: 480},
		10: {Hour: 10, ActiveSecs: 1620, WifiSecs: 1320, GamingSecs: 1620, BrowserSecs: 0},
		11: {Hour: 11, ActiveSecs: 1440, WifiSecs: 1260, GamingSecs: 0, BrowserSecs: 840},
		13: {Hour: 13, ActiveSecs: 2700, WifiSecs: 2700, GamingSecs: 2100, BrowserSecs: 600},
		14: {Hour: 14, ActiveSecs: 3180, WifiSecs: 3180, GamingSecs: 2400, BrowserSecs: 480},
		15: {Hour: 15, ActiveSecs: 2880, WifiSecs: 2880, GamingSecs: 900, BrowserSecs: 1200},
		16: {Hour: 16, ActiveSecs: 3120, WifiSecs: 3120, GamingSecs: 1260, BrowserSecs: 1080},
		17: {Hour: 17, ActiveSecs: 1560, WifiSecs: 1560, GamingSecs: 0, BrowserSecs: 840},
	}
	for h, b := range curve {
		rec.Hourly[h] = b
	}
	return rec
}

func buildDemoYesterday(yest time.Time, dateStr, deviceName string) *model.DayRecord {
	yUTC := time.Date(yest.Year(), yest.Month(), yest.Day(), 20, 30, 0, 0, yest.Location()).UTC()
	rec := &model.DayRecord{
		Date:         dateStr,
		DeviceName:   deviceName,
		TotalSeconds: 13800, // 230m
		WifiSeconds:  13200, // 220m
		IdleSeconds:  1200,
		Apps: map[string]*model.AppRecord{
			"Roblox": {
				Name:        "Roblox",
				ProcessName: "RobloxPlayerBeta.exe",
				Category:    "Gaming",
				Seconds:     5700, // 95m
				WifiSeconds: 5700,
				LastSeen:    yUTC,
				LastTitle:   "Roblox",
			},
			"Google Chrome": {
				Name:        "Google Chrome",
				ProcessName: "chrome.exe",
				Category:    "Browser",
				Seconds:     4560, // 76m
				WifiSeconds: 4560,
				LastSeen:    yUTC.Add(-25 * time.Minute),
				LastTitle:   "Khan Academy - Google Chrome",
			},
			"Discord": {
				Name:        "Discord",
				ProcessName: "Discord.exe",
				Category:    "Communication",
				Seconds:     1800, // 30m
				WifiSeconds: 1500,
				LastSeen:    yUTC.Add(-40 * time.Minute),
				LastTitle:   "Discord",
			},
			"Minecraft": {
				Name:        "Minecraft",
				ProcessName: "Minecraft.exe",
				Category:    "Gaming",
				Seconds:     1740, // 29m
				WifiSeconds: 1440,
				LastSeen:    yUTC.Add(-120 * time.Minute),
				LastTitle:   "Minecraft 1.21.4",
			},
		},
		Websites: map[string]*model.SiteRecord{
			"youtube.com": {
				Domain:      "youtube.com",
				DisplayName: "YouTube",
				Category:    "Video",
				Seconds:     2400, // 40m
				WifiSeconds: 2400,
				Visits:      7,
				LastSeen:    yUTC.Add(-30 * time.Minute),
				Source:      "extension",
			},
			"coolmathgames.com": {
				Domain:      "coolmathgames.com",
				DisplayName: "Coolmath Games",
				Category:    "Gaming",
				Seconds:     1200, // 20m
				WifiSeconds: 1200,
				Visits:      4,
				LastSeen:    yUTC.Add(-80 * time.Minute),
				Source:      "extension",
			},
			"khanacademy.org": {
				Domain:      "khanacademy.org",
				DisplayName: "Khan Academy",
				Category:    "Education",
				Seconds:     960, // 16m
				WifiSeconds: 960,
				Visits:      3,
				LastSeen:    yUTC.Add(-25 * time.Minute),
				Source:      "window_title",
			},
		},
		Sessions: []model.Session{
			{
				App: "Google Chrome", Category: "Browser", Domain: "khanacademy.org",
				Start: yUTC.Add(-240 * time.Minute), End: yUTC.Add(-224 * time.Minute),
				DurationSec: 960, OnWifi: true, WifiSSID: "HomeWiFi-5G",
			},
			{
				App: "Minecraft", Category: "Gaming", Domain: "",
				Start: yUTC.Add(-200 * time.Minute), End: yUTC.Add(-171 * time.Minute),
				DurationSec: 1740, OnWifi: true, WifiSSID: "HomeWiFi-5G",
			},
			{
				App: "Google Chrome", Category: "Browser", Domain: "youtube.com",
				Start: yUTC.Add(-150 * time.Minute), End: yUTC.Add(-110 * time.Minute),
				DurationSec: 2400, OnWifi: true, WifiSSID: "HomeWiFi-5G",
			},
			{
				App: "Roblox", Category: "Gaming", Domain: "",
				Start: yUTC.Add(-95 * time.Minute), End: yUTC,
				DurationSec: 5700, OnWifi: true, WifiSSID: "HomeWiFi-5G",
			},
		},
		UpdatedAt: yUTC,
	}

	for i := 0; i < 24; i++ {
		rec.Hourly[i].Hour = i
	}
	curve := map[int]model.HourlyBucket{
		14: {Hour: 14, ActiveSecs: 2100, WifiSecs: 2100, GamingSecs: 1140, BrowserSecs: 960},
		15: {Hour: 15, ActiveSecs: 2940, WifiSecs: 2640, GamingSecs: 1740, BrowserSecs: 1200},
		16: {Hour: 16, ActiveSecs: 3600, WifiSecs: 3600, GamingSecs: 2100, BrowserSecs: 1200},
		17: {Hour: 17, ActiveSecs: 3060, WifiSecs: 2760, GamingSecs: 1500, BrowserSecs: 1200},
		18: {Hour: 18, ActiveSecs: 2100, WifiSecs: 2100, GamingSecs: 960, BrowserSecs: 0},
	}
	for h, b := range curve {
		rec.Hourly[h] = b
	}
	return rec
}

func round1(v float64) float64 {
	return math.Round(v*10) / 10
}
