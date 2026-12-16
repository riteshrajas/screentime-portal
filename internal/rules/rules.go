package rules

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"screentime-portal/internal/classifier"
	"screentime-portal/internal/model"
	"screentime-portal/internal/network"
)

const (
	WebsiteModeBlocklist = "blocklist"
	WebsiteModeAllowlist = "allowlist"

	BuiltinYouTubeShortsID  = "youtube-shorts"
	BuiltinInstagramReelsID = "instagram-reels"
)

// Manager manages thread-safe app limits, website allow/block rules, and path rules,
// persisting changes atomically to rules.json.
type Manager struct {
	mu       sync.RWMutex
	filePath string
	cfg      model.RulesConfig
}

// NewManager creates or loads a rules Manager backed by filePath (e.g. <dataDir>/rules.json).
func NewManager(filePath string) (*Manager, error) {
	if strings.TrimSpace(filePath) == "" {
		return nil, fmt.Errorf("rules file path must not be empty")
	}
	if err := os.MkdirAll(filepath.Dir(filePath), 0o755); err != nil {
		return nil, fmt.Errorf("create rules dir: %w", err)
	}

	m := &Manager{
		filePath: filePath,
		cfg:      defaultRulesConfig(),
	}
	if err := m.load(); err != nil {
		return nil, err
	}
	return m, nil
}

func defaultRulesConfig() model.RulesConfig {
	return model.RulesConfig{
		EnforcementEnabled:    true,
		WebsiteMode:           WebsiteModeBlocklist,
		BlockedDomains:        []string{},
		AllowedDomains:        []string{},
		BlockYouTubeShorts:    false,
		BlockYouTubeAISlop:    false,
		AISListExemptChannels: []string{},
		URLRules: []model.URLRule{
			{
				ID:         BuiltinYouTubeShortsID,
				Label:      "YouTube Shorts",
				Domain:     "youtube.com",
				PathPrefix: "/shorts",
				Blocked:    false,
				Builtin:    true,
			},
			{
				ID:         BuiltinInstagramReelsID,
				Label:      "Instagram Reels",
				Domain:     "instagram.com",
				PathPrefix: "/reels",
				Blocked:    false,
				Builtin:    true,
			},
		},
		AppLimits:             []model.AppLimitRule{},
		Examinator:            defaultExaminatorConfig(),
		ExaminatorState:       defaultExaminatorDayState(time.Now().Format("2006-01-02")),
		UpdatedAt:             time.Now().UTC(),
	}
}

func (m *Manager) load() error {
	raw, err := os.ReadFile(m.filePath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return fmt.Errorf("read rules: %w", err)
	}
	if len(strings.TrimSpace(string(raw))) == 0 {
		return nil
	}
	var loaded model.RulesConfig
	if err := json.Unmarshal(raw, &loaded); err != nil {
		return fmt.Errorf("parse rules: %w", err)
	}
	normalizeRulesConfig(&loaded)
	m.cfg = loaded
	return nil
}

func normalizeRulesConfig(cfg *model.RulesConfig) {
	if cfg.WebsiteMode != WebsiteModeAllowlist {
		cfg.WebsiteMode = WebsiteModeBlocklist
	}
	if cfg.BlockedDomains == nil {
		cfg.BlockedDomains = []string{}
	}
	if cfg.AllowedDomains == nil {
		cfg.AllowedDomains = []string{}
	}
	if cfg.AISListExemptChannels == nil {
		cfg.AISListExemptChannels = []string{}
	} else {
		cleaned, err := sanitizeChannelList(cfg.AISListExemptChannels)
		if err == nil {
			cfg.AISListExemptChannels = cleaned
		} else {
			cfg.AISListExemptChannels = []string{}
		}
	}
	if cfg.AppLimits == nil {
		cfg.AppLimits = []model.AppLimitRule{}
	}
	normalizeExaminatorConfig(&cfg.Examinator)
	normalizeExaminatorDayState(&cfg.ExaminatorState)
	normalizeExaminatorScheduled(&cfg.ExaminatorScheduled)

	// Ensure built-in rules always exist and stay properly marked.
	existingByID := make(map[string]model.URLRule, len(cfg.URLRules))
	custom := make([]model.URLRule, 0, len(cfg.URLRules))
	for _, r := range cfg.URLRules {
		r.ID = strings.TrimSpace(r.ID)
		if r.ID == "" {
			continue
		}
		if r.ID == BuiltinYouTubeShortsID || r.ID == BuiltinInstagramReelsID {
			r.Builtin = true
			existingByID[r.ID] = r
			continue
		}
		r.Builtin = false
		if r.PathPrefix != "" && !strings.HasPrefix(r.PathPrefix, "/") {
			r.PathPrefix = "/" + r.PathPrefix
		}
		custom = append(custom, r)
	}

	ytBlocked := cfg.BlockYouTubeShorts
	if r, ok := existingByID[BuiltinYouTubeShortsID]; ok {
		ytBlocked = r.Blocked
	}
	cfg.BlockYouTubeShorts = ytBlocked

	igBlocked := false
	if r, ok := existingByID[BuiltinInstagramReelsID]; ok {
		igBlocked = r.Blocked
	}

	normalizedURLRules := make([]model.URLRule, 0, 2+len(custom))
	normalizedURLRules = append(normalizedURLRules,
		model.URLRule{
			ID:         BuiltinYouTubeShortsID,
			Label:      "YouTube Shorts",
			Domain:     "youtube.com",
			PathPrefix: "/shorts",
			Blocked:    ytBlocked,
			Builtin:    true,
		},
		model.URLRule{
			ID:         BuiltinInstagramReelsID,
			Label:      "Instagram Reels",
			Domain:     "instagram.com",
			PathPrefix: "/reels",
			Blocked:    igBlocked,
			Builtin:    true,
		},
	)
	normalizedURLRules = append(normalizedURLRules, custom...)
	cfg.URLRules = normalizedURLRules
}

func (m *Manager) saveLocked(now time.Time) error {
	if now.IsZero() {
		now = time.Now()
	}
	m.cfg.UpdatedAt = now.UTC()
	normalizeRulesConfig(&m.cfg)

	data, err := json.MarshalIndent(m.cfg, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal rules: %w", err)
	}
	data = append(data, '\n')
	return writeAtomic(m.filePath, data)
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

// SanitizeRuleDomain normalizes a domain string and rejects empty, internal,
// loopback, Tailscale IP, or *.ts.net domains.
func SanitizeRuleDomain(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", fmt.Errorf("domain is required")
	}

	// Explicitly check raw host for IP/Tailscale/loopback to give crisp errors.
	rawCheck := strings.ToLower(trimmed)
	if idx := strings.Index(rawCheck, "://"); idx >= 0 {
		rawCheck = rawCheck[idx+3:]
	}
	if idx := strings.IndexAny(rawCheck, "/?#"); idx >= 0 {
		rawCheck = rawCheck[:idx]
	}
	if idx := strings.LastIndex(rawCheck, "@"); idx >= 0 {
		rawCheck = rawCheck[idx+1:]
	}
	rawCheck = strings.TrimSuffix(strings.TrimSpace(rawCheck), ".")
	if strings.HasPrefix(rawCheck, "[") {
		if idx := strings.LastIndex(rawCheck, "]"); idx > 0 {
			rawCheck = rawCheck[1:idx]
		}
	} else if strings.Count(rawCheck, ":") == 1 {
		rawCheck = rawCheck[:strings.Index(rawCheck, ":")]
	}
	if addr, err := netip.ParseAddr(rawCheck); err == nil {
		addr = addr.Unmap()
		if addr.IsLoopback() || network.IsTailscaleAddr(addr) {
			return "", fmt.Errorf("cannot block loopback or Tailscale address %q", raw)
		}
		return "", fmt.Errorf("raw IP addresses are not allowed (%q)", raw)
	}

	dom, _, _ := classifier.SanitizeDomain(trimmed)
	if dom == "" {
		return "", fmt.Errorf("invalid or protected domain %q", raw)
	}
	if dom == "ts.net" || strings.HasSuffix(dom, ".ts.net") || strings.HasSuffix(dom, ".localhost") {
		return "", fmt.Errorf("cannot block protected domain %q", dom)
	}
	return dom, nil
}

// IsYouTubeAISlopEnabled reports whether AiSList YouTube filtering is turned on.
func (m *Manager) IsYouTubeAISlopEnabled() bool {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.cfg.BlockYouTubeAISlop
}

// IsEnforcementEnabled reports whether app time-limit enforcement is turned on.
func (m *Manager) IsEnforcementEnabled() bool {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.cfg.EnforcementEnabled
}

// HasEnabledAppLimits reports whether any app time limit is currently enabled.
func (m *Manager) HasEnabledAppLimits() bool {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if !m.cfg.EnforcementEnabled {
		return false
	}
	for _, lim := range m.cfg.AppLimits {
		if lim.Enabled {
			return true
		}
	}
	return false
}

// CheckAppLimit evaluates the configured limit for appName against usedSeconds at now.
func (m *Manager) CheckAppLimit(appName string, usedSeconds int, now time.Time) (model.AppLimitStatus, bool) {
	if now.IsZero() {
		now = time.Now()
	}
	today := now.Format("2006-01-02")

	m.mu.RLock()
	defer m.mu.RUnlock()

	for _, rule := range m.cfg.AppLimits {
		if strings.EqualFold(rule.App, appName) {
			return computeAppLimitStatus(rule, usedSeconds, today), true
		}
	}
	return model.AppLimitStatus{}, false
}

// BuildResponse constructs a snapshot RulesResponse with live app usage totals.
func (m *Manager) BuildResponse(usedSecondsByApp map[string]int, now time.Time) model.RulesResponse {
	if now.IsZero() {
		now = time.Now()
	}
	today := now.Format("2006-01-02")

	// Build case-insensitive usage lookup.
	lowerUsage := make(map[string]int, len(usedSecondsByApp))
	for k, v := range usedSecondsByApp {
		lowerUsage[strings.ToLower(strings.TrimSpace(k))] = v
	}

	m.mu.RLock()
	defer m.mu.RUnlock()

	blocked := make([]string, len(m.cfg.BlockedDomains))
	copy(blocked, m.cfg.BlockedDomains)

	allowed := make([]string, len(m.cfg.AllowedDomains))
	copy(allowed, m.cfg.AllowedDomains)

	exemptChannels := make([]string, len(m.cfg.AISListExemptChannels))
	copy(exemptChannels, m.cfg.AISListExemptChannels)

	urlRules := make([]model.URLRule, len(m.cfg.URLRules))
	copy(urlRules, m.cfg.URLRules)

	limits := make([]model.AppLimitStatus, 0, len(m.cfg.AppLimits))
	for _, rule := range m.cfg.AppLimits {
		usedSec := lowerUsage[strings.ToLower(strings.TrimSpace(rule.App))]
		limits = append(limits, computeAppLimitStatus(rule, usedSec, today))
	}

	exStatus := m.buildExaminatorStatusLocked(usedSecondsByApp, now)

	return model.RulesResponse{
		EnforcementEnabled:    m.cfg.EnforcementEnabled,
		WebsiteMode:           m.cfg.WebsiteMode,
		BlockedDomains:        blocked,
		AllowedDomains:        allowed,
		BlockYouTubeShorts:    m.cfg.BlockYouTubeShorts,
		BlockYouTubeAISlop:    m.cfg.BlockYouTubeAISlop,
		AISListExemptChannels: exemptChannels,
		URLRules:              urlRules,
		AppLimits:             limits,
		Examinator:            exStatus,
		UpdatedAt:             m.cfg.UpdatedAt,
	}
}

func computeAppLimitStatus(rule model.AppLimitRule, usedSeconds int, today string) model.AppLimitStatus {
	if usedSeconds < 0 {
		usedSeconds = 0
	}
	bonus := rule.BonusMinutes
	unlocked := rule.UnlockedToday
	if rule.OverrideDate != today {
		bonus = 0
		unlocked = false
	}

	effectiveMin := rule.DailyMinutes + bonus
	if effectiveMin < 0 {
		effectiveMin = 0
	}
	effectiveSec := effectiveMin * 60
	remSec := effectiveSec - usedSeconds
	if remSec < 0 {
		remSec = 0
	}
	exceeded := rule.Enabled && !unlocked && usedSeconds >= effectiveSec

	return model.AppLimitStatus{
		App:                   rule.App,
		DailyMinutes:          rule.DailyMinutes,
		Enabled:               rule.Enabled,
		UsedSeconds:           usedSeconds,
		UsedMinutes:           math.Round(float64(usedSeconds)/60.0*10) / 10,
		EffectiveLimitMinutes: effectiveMin,
		BonusMinutes:          bonus,
		RemainingSeconds:      remSec,
		UnlockedToday:         unlocked,
		Exceeded:              exceeded,
	}
}

// UpdateRules handles bulk updates from POST /api/rules.
func (m *Manager) UpdateRules(req model.UpdateRulesRequest, now time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if req.WebsiteMode != nil {
		mode := strings.ToLower(strings.TrimSpace(*req.WebsiteMode))
		if mode != WebsiteModeBlocklist && mode != WebsiteModeAllowlist {
			return fmt.Errorf("invalid website_mode %q (must be blocklist or allowlist)", *req.WebsiteMode)
		}
		m.cfg.WebsiteMode = mode
	}

	if req.BlockedDomains != nil {
		cleaned, err := sanitizeDomainList(*req.BlockedDomains)
		if err != nil {
			return err
		}
		m.cfg.BlockedDomains = cleaned
	}
	if req.AllowedDomains != nil {
		cleaned, err := sanitizeDomainList(*req.AllowedDomains)
		if err != nil {
			return err
		}
		m.cfg.AllowedDomains = cleaned
	}
	if req.EnforcementEnabled != nil {
		m.cfg.EnforcementEnabled = *req.EnforcementEnabled
	}
	if req.BlockYouTubeShorts != nil {
		m.cfg.BlockYouTubeShorts = *req.BlockYouTubeShorts
		for i := range m.cfg.URLRules {
			if m.cfg.URLRules[i].ID == BuiltinYouTubeShortsID {
				m.cfg.URLRules[i].Blocked = *req.BlockYouTubeShorts
			}
		}
	}
	if req.BlockYouTubeAISlop != nil {
		m.cfg.BlockYouTubeAISlop = *req.BlockYouTubeAISlop
	}
	if req.AISListExemptChannels != nil {
		cleaned, err := sanitizeChannelList(*req.AISListExemptChannels)
		if err != nil {
			return err
		}
		m.cfg.AISListExemptChannels = cleaned
	}

	return m.saveLocked(now)
}

func sanitizeDomainList(list []string) ([]string, error) {
	seen := make(map[string]bool, len(list))
	out := make([]string, 0, len(list))
	for _, raw := range list {
		dom, err := SanitizeRuleDomain(raw)
		if err != nil {
			return nil, err
		}
		if !seen[dom] {
			seen[dom] = true
			out = append(out, dom)
		}
	}
	sort.Strings(out)
	return out, nil
}

// ApplyAppLimitAction handles POST /api/rules/app-limit actions:
// "upsert", "delete", "bonus", "unlock_today", "relock_today".
func (m *Manager) ApplyAppLimitAction(req model.AppLimitActionRequest, now time.Time) error {
	if now.IsZero() {
		now = time.Now()
	}
	today := now.Format("2006-01-02")
	action := strings.ToLower(strings.TrimSpace(req.Action))
	appName := strings.TrimSpace(req.App)
	if appName == "" {
		return fmt.Errorf("app is required")
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	idx := -1
	for i := range m.cfg.AppLimits {
		if strings.EqualFold(m.cfg.AppLimits[i].App, appName) {
			idx = i
			break
		}
	}

	switch action {
	case "upsert":
		if req.DailyMinutes < 1 || req.DailyMinutes > 1440 {
			return fmt.Errorf("daily_minutes must be between 1 and 1440")
		}
		enabled := true
		if req.Enabled != nil {
			enabled = *req.Enabled
		}
		if idx >= 0 {
			m.cfg.AppLimits[idx].App = appName
			m.cfg.AppLimits[idx].DailyMinutes = req.DailyMinutes
			m.cfg.AppLimits[idx].Enabled = enabled
		} else {
			m.cfg.AppLimits = append(m.cfg.AppLimits, model.AppLimitRule{
				App:          appName,
				DailyMinutes: req.DailyMinutes,
				Enabled:      enabled,
			})
		}
	case "delete":
		if idx < 0 {
			return fmt.Errorf("app limit for %q not found", appName)
		}
		m.cfg.AppLimits = append(m.cfg.AppLimits[:idx], m.cfg.AppLimits[idx+1:]...)
	case "bonus":
		if idx < 0 {
			return fmt.Errorf("app limit for %q not found", appName)
		}
		if req.BonusMinutes < 1 || req.BonusMinutes > 1440 {
			return fmt.Errorf("bonus_minutes must be between 1 and 1440")
		}
		if m.cfg.AppLimits[idx].OverrideDate != today {
			m.cfg.AppLimits[idx].BonusMinutes = 0
			m.cfg.AppLimits[idx].UnlockedToday = false
			m.cfg.AppLimits[idx].OverrideDate = today
		}
		m.cfg.AppLimits[idx].BonusMinutes += req.BonusMinutes
	case "unlock_today":
		if idx < 0 {
			return fmt.Errorf("app limit for %q not found", appName)
		}
		if m.cfg.AppLimits[idx].OverrideDate != today {
			m.cfg.AppLimits[idx].BonusMinutes = 0
			m.cfg.AppLimits[idx].OverrideDate = today
		}
		m.cfg.AppLimits[idx].UnlockedToday = true
	case "relock_today":
		if idx < 0 {
			return fmt.Errorf("app limit for %q not found", appName)
		}
		if m.cfg.AppLimits[idx].OverrideDate != today {
			m.cfg.AppLimits[idx].BonusMinutes = 0
			m.cfg.AppLimits[idx].OverrideDate = today
		}
		m.cfg.AppLimits[idx].UnlockedToday = false
	default:
		return fmt.Errorf("invalid action %q", req.Action)
	}

	return m.saveLocked(now)
}

// ApplyWebsiteAction handles POST /api/rules/website actions:
// "block", "allow", "remove", "set_mode".
func (m *Manager) ApplyWebsiteAction(req model.WebsiteRuleRequest, now time.Time) error {
	action := strings.ToLower(strings.TrimSpace(req.Action))

	m.mu.Lock()
	defer m.mu.Unlock()

	switch action {
	case "set_mode":
		mode := strings.ToLower(strings.TrimSpace(req.WebsiteMode))
		if mode != WebsiteModeBlocklist && mode != WebsiteModeAllowlist {
			return fmt.Errorf("invalid website_mode %q (must be blocklist or allowlist)", req.WebsiteMode)
		}
		m.cfg.WebsiteMode = mode
	case "block":
		dom, err := SanitizeRuleDomain(req.Domain)
		if err != nil {
			return err
		}
		m.cfg.BlockedDomains = addSortedUnique(m.cfg.BlockedDomains, dom)
		m.cfg.AllowedDomains = removeString(m.cfg.AllowedDomains, dom)
	case "allow":
		dom, err := SanitizeRuleDomain(req.Domain)
		if err != nil {
			return err
		}
		m.cfg.AllowedDomains = addSortedUnique(m.cfg.AllowedDomains, dom)
		m.cfg.BlockedDomains = removeString(m.cfg.BlockedDomains, dom)
	case "remove":
		dom, err := SanitizeRuleDomain(req.Domain)
		if err != nil {
			return err
		}
		m.cfg.BlockedDomains = removeString(m.cfg.BlockedDomains, dom)
		m.cfg.AllowedDomains = removeString(m.cfg.AllowedDomains, dom)
	default:
		return fmt.Errorf("invalid action %q", req.Action)
	}

	return m.saveLocked(now)
}

// SanitizeYouTubeChannel normalizes a YouTube @handle, UC... channel ID, or YouTube channel URL.
func SanitizeYouTubeChannel(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", fmt.Errorf("channel handle or ID is required")
	}
	lower := strings.ToLower(s)
	if strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://") {
		u, err := url.Parse(s)
		if err != nil {
			return "", fmt.Errorf("invalid channel URL %q", raw)
		}
		host := strings.TrimPrefix(strings.ToLower(u.Hostname()), "www.")
		if host != "youtube.com" && host != "m.youtube.com" {
			return "", fmt.Errorf("expected a youtube.com channel URL (%q)", raw)
		}
		p := strings.Trim(u.Path, "/")
		if strings.HasPrefix(p, "@") {
			s = strings.SplitN(p, "/", 2)[0]
		} else if strings.HasPrefix(strings.ToLower(p), "channel/") {
			rest := strings.TrimPrefix(p[len("channel/"):], "/")
			s = strings.SplitN(rest, "/", 2)[0]
		} else {
			return "", fmt.Errorf("could not extract @handle or channel ID from %q", raw)
		}
		lower = strings.ToLower(strings.TrimSpace(s))
	}

	lower = strings.TrimPrefix(lower, "/")
	if strings.HasPrefix(lower, "channel/") {
		lower = strings.TrimPrefix(lower, "channel/")
	}
	if strings.ContainsAny(lower, " \t\r\n/?#\\") {
		return "", fmt.Errorf("invalid YouTube channel %q", raw)
	}
	if strings.HasPrefix(lower, "uc") && len(lower) >= 20 {
		return lower, nil
	}
	if !strings.HasPrefix(lower, "@") {
		lower = "@" + lower
	}
	if len(lower) < 2 {
		return "", fmt.Errorf("invalid YouTube channel handle %q", raw)
	}
	return lower, nil
}

func sanitizeChannelList(list []string) ([]string, error) {
	seen := make(map[string]bool, len(list))
	out := make([]string, 0, len(list))
	for _, raw := range list {
		ch, err := SanitizeYouTubeChannel(raw)
		if err != nil {
			return nil, err
		}
		if !seen[ch] {
			seen[ch] = true
			out = append(out, ch)
		}
	}
	sort.Strings(out)
	return out, nil
}

// ApplyAISListExemptAction handles POST /api/aislist/exempt actions: "add" or "remove".
func (m *Manager) ApplyAISListExemptAction(req model.AISListChannelRequest, now time.Time) error {
	action := strings.ToLower(strings.TrimSpace(req.Action))
	ch, err := SanitizeYouTubeChannel(req.Channel)
	if err != nil {
		return err
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	switch action {
	case "add":
		m.cfg.AISListExemptChannels = addSortedUnique(m.cfg.AISListExemptChannels, ch)
	case "remove":
		m.cfg.AISListExemptChannels = removeString(m.cfg.AISListExemptChannels, ch)
	default:
		return fmt.Errorf("invalid action %q", req.Action)
	}
	return m.saveLocked(now)
}

// ApplyURLRuleAction handles POST /api/rules/url-rule actions:
// "toggle", "add", "delete".
func (m *Manager) ApplyURLRuleAction(req model.URLRuleActionRequest, now time.Time) error {
	action := strings.ToLower(strings.TrimSpace(req.Action))

	m.mu.Lock()
	defer m.mu.Unlock()

	switch action {
	case "toggle":
		id := strings.TrimSpace(req.ID)
		if id == "" {
			return fmt.Errorf("id is required")
		}
		idx := -1
		for i := range m.cfg.URLRules {
			if m.cfg.URLRules[i].ID == id {
				idx = i
				break
			}
		}
		if idx < 0 {
			return fmt.Errorf("url rule %q not found", id)
		}
		nextBlocked := !m.cfg.URLRules[idx].Blocked
		if req.Blocked != nil {
			nextBlocked = *req.Blocked
		}
		m.cfg.URLRules[idx].Blocked = nextBlocked
		if id == BuiltinYouTubeShortsID {
			m.cfg.BlockYouTubeShorts = nextBlocked
		}
	case "add":
		dom, err := SanitizeRuleDomain(req.Domain)
		if err != nil {
			return err
		}
		pathPrefix := strings.TrimSpace(req.PathPrefix)
		if pathPrefix != "" && !strings.HasPrefix(pathPrefix, "/") {
			pathPrefix = "/" + pathPrefix
		}
		label := strings.TrimSpace(req.Label)
		if label == "" {
			label = dom + pathPrefix
		}
		blocked := true
		if req.Blocked != nil {
			blocked = *req.Blocked
		}
		id := makeUniqueRuleID(m.cfg.URLRules, dom, pathPrefix)
		m.cfg.URLRules = append(m.cfg.URLRules, model.URLRule{
			ID:         id,
			Label:      label,
			Domain:     dom,
			PathPrefix: pathPrefix,
			Blocked:    blocked,
			Builtin:    false,
		})
	case "delete":
		id := strings.TrimSpace(req.ID)
		if id == "" {
			return fmt.Errorf("id is required")
		}
		idx := -1
		for i := range m.cfg.URLRules {
			if m.cfg.URLRules[i].ID == id {
				idx = i
				break
			}
		}
		if idx < 0 {
			return fmt.Errorf("url rule %q not found", id)
		}
		if m.cfg.URLRules[idx].Builtin {
			return fmt.Errorf("cannot delete built-in rule %q", id)
		}
		m.cfg.URLRules = append(m.cfg.URLRules[:idx], m.cfg.URLRules[idx+1:]...)
	default:
		return fmt.Errorf("invalid action %q", req.Action)
	}

	return m.saveLocked(now)
}

func makeUniqueRuleID(existing []model.URLRule, dom, pathPrefix string) string {
	used := make(map[string]bool, len(existing))
	for _, r := range existing {
		used[r.ID] = true
	}
	base := slugify(dom + "-" + pathPrefix)
	if base == "" {
		base = "rule"
	}
	candidate := "custom-" + base
	if !used[candidate] {
		return candidate
	}
	for i := 2; ; i++ {
		c := fmt.Sprintf("%s-%d", candidate, i)
		if !used[c] {
			return c
		}
	}
}

func slugify(s string) string {
	var b strings.Builder
	prevDash := false
	for _, r := range strings.ToLower(s) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
			prevDash = false
		} else if !prevDash && b.Len() > 0 {
			b.WriteByte('-')
			prevDash = true
		}
	}
	return strings.Trim(b.String(), "-")
}

// EvaluateURL determines whether rawURL should be blocked and why.
// Precedence:
//  1. Bypass non-http(s), loopback, Tailscale IPs, and *.ts.net.
//  2. Check BlockYouTubeShorts & blocked URLRules FIRST (so youtube.com/shorts is
//     blocked even when youtube.com is in AllowedDomains).
//  3. Check AllowedDomains (exact or subdomain) -> allow.
//  4. If WebsiteMode == "allowlist" -> block unlisted; else if in BlockedDomains -> block.
func (m *Manager) EvaluateURL(rawURL string) (blocked bool, reason, ruleID string) {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil {
		return false, "", ""
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "http" && scheme != "https" {
		return false, "", ""
	}

	host := strings.ToLower(strings.TrimSuffix(strings.TrimSpace(u.Hostname()), "."))
	if host == "" {
		return false, "", ""
	}
	if host == "localhost" || host == "localhost.localdomain" || strings.HasSuffix(host, ".localhost") ||
		host == "ts.net" || strings.HasSuffix(host, ".ts.net") {
		return false, "", ""
	}
	if addr, err := netip.ParseAddr(host); err == nil {
		addr = addr.Unmap()
		if addr.IsLoopback() || network.IsTailscaleAddr(addr) {
			return false, "", ""
		}
	}

	domain := strings.TrimPrefix(host, "www.")

	m.mu.RLock()
	defer m.mu.RUnlock()

	// Step 2: Granular URL path rules & YouTube Shorts FIRST.
	for _, r := range m.cfg.URLRules {
		isBlocked := r.Blocked
		if r.ID == BuiltinYouTubeShortsID && m.cfg.BlockYouTubeShorts {
			isBlocked = true
		}
		if !isBlocked {
			continue
		}
		if domainMatches(domain, r.Domain) && pathMatches(u, r.PathPrefix) {
			return true, fmt.Sprintf("Blocked by rule: %s", r.Label), r.ID
		}
	}
	if m.cfg.BlockYouTubeShorts && domainMatches(domain, "youtube.com") && pathMatches(u, "/shorts") {
		return true, "Blocked by rule: YouTube Shorts", BuiltinYouTubeShortsID
	}

	// Step 3: AllowedDomains (exact or subdomain).
	for _, allowed := range m.cfg.AllowedDomains {
		if domainMatches(domain, allowed) {
			return false, "", ""
		}
	}

	// Step 4: Allowlist vs Blocklist.
	if m.cfg.WebsiteMode == WebsiteModeAllowlist {
		return true, fmt.Sprintf("Blocked: %s is not on the allowlist", domain), "allowlist"
	}
	for _, blockedDom := range m.cfg.BlockedDomains {
		if domainMatches(domain, blockedDom) {
			return true, fmt.Sprintf("Blocked website: %s", blockedDom), "blocked-domain"
		}
	}
	return false, "", ""
}

func domainMatches(host, ruleDomain string) bool {
	h := strings.TrimPrefix(strings.ToLower(strings.TrimSpace(host)), "www.")
	d := strings.TrimPrefix(strings.ToLower(strings.TrimSpace(ruleDomain)), "www.")
	if h == "" || d == "" {
		return false
	}
	return h == d || strings.HasSuffix(h, "."+d)
}

func pathMatches(u *url.URL, prefix string) bool {
	p := strings.ToLower(strings.TrimSpace(prefix))
	if p == "" || p == "/" {
		return true
	}
	if !strings.HasPrefix(p, "/") {
		p = "/" + p
	}
	if strings.Contains(p, "?") {
		full := strings.ToLower(u.Path)
		if u.RawQuery != "" {
			full += "?" + strings.ToLower(u.RawQuery)
		}
		return strings.HasPrefix(full, p)
	}
	urlPath := strings.ToLower(u.Path)
	if strings.HasSuffix(p, "/") {
		trimmed := strings.TrimSuffix(p, "/")
		return urlPath == trimmed || strings.HasPrefix(urlPath, p)
	}
	return urlPath == p || strings.HasPrefix(urlPath, p+"/")
}

func addSortedUnique(slice []string, item string) []string {
	for _, existing := range slice {
		if existing == item {
			return slice
		}
	}
	out := append(slice, item)
	sort.Strings(out)
	return out
}

func removeString(slice []string, item string) []string {
	out := make([]string, 0, len(slice))
	for _, existing := range slice {
		if existing != item {
			out = append(out, existing)
		}
	}
	return out
}
