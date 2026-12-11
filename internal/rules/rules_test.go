package rules

import (
	"path/filepath"
	"testing"
	"time"

	"screentime-portal/internal/model"
)

func TestDefaultsAndYouTubeShortsPrecedence(t *testing.T) {
	rulesPath := filepath.Join(t.TempDir(), "rules.json")
	mgr, err := NewManager(rulesPath)
	if err != nil {
		t.Fatalf("NewManager: %v", err)
	}

	now := time.Date(2026, 12, 7, 14, 0, 0, 0, time.Local)
	resp := mgr.BuildResponse(nil, now)
	if !resp.EnforcementEnabled || resp.WebsiteMode != WebsiteModeBlocklist || resp.BlockYouTubeShorts {
		t.Fatalf("unexpected defaults: %+v", resp)
	}
	if len(resp.URLRules) != 2 || resp.URLRules[0].ID != BuiltinYouTubeShortsID || resp.URLRules[1].ID != BuiltinInstagramReelsID {
		t.Fatalf("unexpected builtin url_rules: %+v", resp.URLRules)
	}
	if !resp.URLRules[0].Builtin || !resp.URLRules[1].Builtin {
		t.Fatalf("expected builtin=true on default url rules")
	}

	// Enable YouTube Shorts blocking AND allow youtube.com in allowlist mode!
	if err := mgr.ApplyWebsiteAction(model.WebsiteRuleRequest{Action: "set_mode", WebsiteMode: WebsiteModeAllowlist}, now); err != nil {
		t.Fatalf("set_mode allowlist: %v", err)
	}
	if err := mgr.ApplyWebsiteAction(model.WebsiteRuleRequest{Action: "allow", Domain: "https://www.YouTube.com/watch?v=1"}, now); err != nil {
		t.Fatalf("allow youtube.com: %v", err)
	}
	blkTrue := true
	if err := mgr.UpdateRules(model.UpdateRulesRequest{BlockYouTubeShorts: &blkTrue}, now); err != nil {
		t.Fatalf("enable youtube shorts: %v", err)
	}

	cases := []struct {
		url         string
		wantBlocked bool
		wantRuleID  string
	}{
		// Shorts blocked even when youtube.com is allowed in allowlist mode!
		{"https://www.youtube.com/shorts/abc123", true, BuiltinYouTubeShortsID},
		{"https://m.youtube.com/shorts/xyz", true, BuiltinYouTubeShortsID},
		{"https://youtube.com/shorts", true, BuiltinYouTubeShortsID},
		// Regular YouTube stays allowed!
		{"https://www.youtube.com/watch?v=dQw4w9WgXcQ", false, ""},
		{"https://www.youtube.com/", false, ""},
		{"https://www.youtube.com/results?search_query=golang", false, ""},
		{"https://www.youtube.com/shortstory", false, ""},
		// Unlisted site blocked by allowlist
		{"https://reddit.com/r/gaming", true, "allowlist"},
		// Loopback, Tailscale, non-HTTP never blocked
		{"http://127.0.0.1:8787/", false, ""},
		{"http://localhost:8787/shorts", false, ""},
		{"http://100.88.14.22:8787/", false, ""},
		{"http://brother-pc.tail1234.ts.net:8787/", false, ""},
		{"chrome://extensions", false, ""},
	}

	for _, tc := range cases {
		blocked, _, ruleID := mgr.EvaluateURL(tc.url)
		if blocked != tc.wantBlocked || ruleID != tc.wantRuleID {
			t.Errorf("EvaluateURL(%q) = (%v, %q), want (%v, %q)", tc.url, blocked, ruleID, tc.wantBlocked, tc.wantRuleID)
		}
	}

	// Reload from disk and verify block_youtube_shorts <-> youtube-shorts sync and persistence.
	mgr2, err := NewManager(rulesPath)
	if err != nil {
		t.Fatalf("reload NewManager: %v", err)
	}
	resp2 := mgr2.BuildResponse(nil, now)
	if !resp2.BlockYouTubeShorts || resp2.WebsiteMode != WebsiteModeAllowlist || len(resp2.AllowedDomains) != 1 || resp2.AllowedDomains[0] != "youtube.com" {
		t.Fatalf("persisted rules mismatch: %+v", resp2)
	}
	if !resp2.URLRules[0].Blocked {
		t.Fatalf("expected youtube-shorts url_rule to stay synced blocked=true")
	}

	// Toggling youtube-shorts off via URLRuleAction syncs BlockYouTubeShorts=false
	blkFalse := false
	if err := mgr2.ApplyURLRuleAction(model.URLRuleActionRequest{Action: "toggle", ID: BuiltinYouTubeShortsID, Blocked: &blkFalse}, now); err != nil {
		t.Fatalf("toggle off: %v", err)
	}
	if blocked, _, _ := mgr2.EvaluateURL("https://www.youtube.com/shorts/abc123"); blocked {
		t.Fatalf("expected youtube shorts allowed after toggling off")
	}
	if mgr2.BuildResponse(nil, now).BlockYouTubeShorts {
		t.Fatalf("expected BlockYouTubeShorts=false after toggle off")
	}
}

func TestBlocklistAndCustomURLRulesAndValidation(t *testing.T) {
	mgr, err := NewManager(filepath.Join(t.TempDir(), "rules.json"))
	if err != nil {
		t.Fatalf("NewManager: %v", err)
	}
	now := time.Now()

	// Reject protected/invalid domains
	for _, bad := range []string{"", "localhost", "127.0.0.1", "http://100.64.1.2:8787", "brother-pc.tail1234.ts.net"} {
		if err := mgr.ApplyWebsiteAction(model.WebsiteRuleRequest{Action: "block", Domain: bad}, now); err == nil {
			t.Errorf("expected error blocking protected/invalid domain %q", bad)
		}
	}

	// Block poki.com -> blocks poki.com and subdomains
	if err := mgr.ApplyWebsiteAction(model.WebsiteRuleRequest{Action: "block", Domain: "https://www.Poki.com:443/en/g/test"}, now); err != nil {
		t.Fatalf("block poki.com: %v", err)
	}
	if blocked, _, ruleID := mgr.EvaluateURL("https://play.poki.com/game"); !blocked || ruleID != "blocked-domain" {
		t.Fatalf("expected play.poki.com blocked, got (%v, %q)", blocked, ruleID)
	}

	// Add custom URL rule and verify deleting builtin fails
	if err := mgr.ApplyURLRuleAction(model.URLRuleActionRequest{Action: "delete", ID: BuiltinYouTubeShortsID}, now); err == nil {
		t.Fatalf("expected error deleting builtin rule")
	}
	if err := mgr.ApplyURLRuleAction(model.URLRuleActionRequest{
		Action:     "add",
		Label:      "Reddit Gaming",
		Domain:     "www.reddit.com",
		PathPrefix: "r/gaming",
	}, now); err != nil {
		t.Fatalf("add custom rule: %v", err)
	}
	if blocked, _, _ := mgr.EvaluateURL("https://www.reddit.com/r/gaming/top"); !blocked {
		t.Fatalf("expected /r/gaming blocked")
	}
	if blocked, _, _ := mgr.EvaluateURL("https://www.reddit.com/r/golang"); blocked {
		t.Fatalf("expected /r/golang allowed")
	}
}

func TestAppLimitsBonusUnlockAndMidnightRollover(t *testing.T) {
	rulesPath := filepath.Join(t.TempDir(), "rules.json")
	mgr, err := NewManager(rulesPath)
	if err != nil {
		t.Fatalf("NewManager: %v", err)
	}

	day1 := time.Date(2026, 12, 7, 15, 0, 0, 0, time.Local)
	enabled := true
	if err := mgr.ApplyAppLimitAction(model.AppLimitActionRequest{
		Action:       "upsert",
		App:          "Roblox",
		DailyMinutes: 60,
		Enabled:      &enabled,
	}, day1); err != nil {
		t.Fatalf("upsert Roblox: %v", err)
	}

	usage := map[string]int{"Roblox": 118 * 60}
	resp := mgr.BuildResponse(usage, day1)
	if len(resp.AppLimits) != 1 || !resp.AppLimits[0].Exceeded || resp.AppLimits[0].EffectiveLimitMinutes != 60 {
		t.Fatalf("unexpected initial limit status: %+v", resp.AppLimits)
	}

	// Bonus +15m
	if err := mgr.ApplyAppLimitAction(model.AppLimitActionRequest{
		Action:       "bonus",
		App:          "roblox", // case-insensitive lookup
		BonusMinutes: 15,
	}, day1); err != nil {
		t.Fatalf("bonus: %v", err)
	}
	st, ok := mgr.CheckAppLimit("Roblox", 70*60, day1)
	if !ok || st.EffectiveLimitMinutes != 75 || st.BonusMinutes != 15 || st.Exceeded {
		t.Fatalf("expected 70m < 75m not exceeded, got %+v", st)
	}

	// Unlock today clears exceeded even when used >= effective
	if err := mgr.ApplyAppLimitAction(model.AppLimitActionRequest{Action: "unlock_today", App: "Roblox"}, day1); err != nil {
		t.Fatalf("unlock_today: %v", err)
	}
	stUnlocked, _ := mgr.CheckAppLimit("Roblox", 118*60, day1)
	if !stUnlocked.UnlockedToday || stUnlocked.Exceeded {
		t.Fatalf("expected unlocked_today=true and exceeded=false, got %+v", stUnlocked)
	}

	// Midnight rollover resets bonus and unlock overrides!
	day2 := time.Date(2026, 12, 8, 8, 0, 0, 0, time.Local)
	stNextDay, _ := mgr.CheckAppLimit("Roblox", 65*60, day2)
	if stNextDay.BonusMinutes != 0 || stNextDay.UnlockedToday || stNextDay.EffectiveLimitMinutes != 60 || !stNextDay.Exceeded {
		t.Fatalf("expected midnight rollover to reset overrides, got %+v", stNextDay)
	}

	// Relock on day1
	if err := mgr.ApplyAppLimitAction(model.AppLimitActionRequest{Action: "relock_today", App: "Roblox"}, day1); err != nil {
		t.Fatalf("relock_today: %v", err)
	}
	stRelocked, _ := mgr.CheckAppLimit("Roblox", 118*60, day1)
	if stRelocked.UnlockedToday || !stRelocked.Exceeded {
		t.Fatalf("expected relock to re-enable exceeded, got %+v", stRelocked)
	}
}

func TestYouTubeAISlopAndExemptChannels(t *testing.T) {
	rulesPath := filepath.Join(t.TempDir(), "rules.json")
	mgr, err := NewManager(rulesPath)
	if err != nil {
		t.Fatalf("NewManager: %v", err)
	}
	now := time.Now()

	resp := mgr.BuildResponse(nil, now)
	if resp.BlockYouTubeAISlop || len(resp.AISListExemptChannels) != 0 {
		t.Fatalf("expected default BlockYouTubeAISlop=false and empty exemptions, got %+v", resp)
	}

	aislopOn := true
	if err := mgr.UpdateRules(model.UpdateRulesRequest{BlockYouTubeAISlop: &aislopOn}, now); err != nil {
		t.Fatalf("enable BlockYouTubeAISlop: %v", err)
	}
	if !mgr.IsYouTubeAISlopEnabled() {
		t.Fatalf("expected IsYouTubeAISlopEnabled=true")
	}

	if err := mgr.ApplyAISListExemptAction(model.AISListChannelRequest{
		Action:  "add",
		Channel: "https://www.youtube.com/@RayWilliamJohnson/videos",
	}, now); err != nil {
		t.Fatalf("exempt RayWilliamJohnson: %v", err)
	}
	if err := mgr.ApplyAISListExemptAction(model.AISListChannelRequest{
		Action:  "add",
		Channel: "UC1234567890123456789012",
	}, now); err != nil {
		t.Fatalf("exempt channel ID: %v", err)
	}
	if err := mgr.ApplyAISListExemptAction(model.AISListChannelRequest{
		Action:  "add",
		Channel: "bad channel with spaces",
	}, now); err == nil {
		t.Fatalf("expected error on invalid channel")
	}

	mgr2, err := NewManager(rulesPath)
	if err != nil {
		t.Fatalf("reload NewManager: %v", err)
	}
	resp2 := mgr2.BuildResponse(nil, now)
	if !resp2.BlockYouTubeAISlop || len(resp2.AISListExemptChannels) != 2 {
		t.Fatalf("unexpected persisted AiSList rules: %+v", resp2)
	}
	if resp2.AISListExemptChannels[0] != "@raywilliamjohnson" {
		t.Fatalf("expected normalized @raywilliamjohnson, got %+v", resp2.AISListExemptChannels)
	}

	if err := mgr2.ApplyAISListExemptAction(model.AISListChannelRequest{
		Action:  "remove",
		Channel: "@RayWilliamJohnson",
	}, now); err != nil {
		t.Fatalf("remove exemption: %v", err)
	}
	if got := mgr2.BuildResponse(nil, now).AISListExemptChannels; len(got) != 1 {
		t.Fatalf("expected 1 exemption remaining, got %+v", got)
	}
}
