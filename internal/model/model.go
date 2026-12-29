package model

import "time"

const Version = "1.2.2"

// HealthResponse is returned by GET /api/health.
type HealthResponse struct {
	OK      bool   `json:"ok"`
	Version string `json:"version"`
}

// StatusResponse is returned by GET /api/status.
type StatusResponse struct {
	Version                 string    `json:"version"`
	DeviceName              string    `json:"device_name"`
	OS                      string    `json:"os"`
	TrackingActive          bool      `json:"tracking_active"`
	DemoMode                bool      `json:"demo_mode"`
	IsIdle                  bool      `json:"is_idle"`
	IdleSeconds             int       `json:"idle_seconds"`
	CurrentApp              string    `json:"current_app"`
	CurrentCategory         string    `json:"current_category"`
	CurrentTitle            string    `json:"current_title"`
	CurrentDomain           string    `json:"current_domain"`
	OnWifi                  bool      `json:"on_wifi"`
	WifiSSID                string    `json:"wifi_ssid"`
	WifiSignalPct           int       `json:"wifi_signal_pct"`
	ExtensionActive         bool      `json:"extension_active"`
	ExtensionLastAt         time.Time `json:"extension_last_at"`
	Port                    int       `json:"port"`
	TailscaleOnline         bool      `json:"tailscale_online"`
	TailscaleIP             string    `json:"tailscale_ip"`
	TailscaleDNS            string    `json:"tailscale_dns"`
	PortalURLs              []string  `json:"portal_urls"`
	AllowLAN                bool      `json:"allow_lan"`
	PinProtected            bool      `json:"pin_protected"`
	InstallDir              string    `json:"install_dir"`
	InstalledInProgramFiles bool      `json:"installed_in_program_files"`
	AutoUpdate              bool      `json:"auto_update"`
	StartedAt               time.Time `json:"started_at"`
	Now                     time.Time `json:"now"`
}

// DaysResponse is returned by GET /api/days.
type DaysResponse struct {
	Dates []string `json:"dates"`
}

// AppSummary summarizes daily screen time for one canonical application.
type AppSummary struct {
	Name        string    `json:"name"`
	ProcessName string    `json:"process_name"`
	Category    string    `json:"category"`
	Seconds     int       `json:"seconds"`
	Minutes     float64   `json:"minutes"`
	WifiSeconds int       `json:"wifi_seconds"`
	WifiMinutes float64   `json:"wifi_minutes"`
	SharePct    float64   `json:"share_pct"`
	LastSeen    time.Time `json:"last_seen"`
	LastTitle   string    `json:"last_title"`
}

// SiteSummary summarizes daily screen time for one website domain.
type SiteSummary struct {
	Domain      string    `json:"domain"`
	DisplayName string    `json:"display_name"`
	Category    string    `json:"category"`
	Seconds     int       `json:"seconds"`
	Minutes     float64   `json:"minutes"`
	WifiSeconds int       `json:"wifi_seconds"`
	WifiMinutes float64   `json:"wifi_minutes"`
	Visits      int       `json:"visits"`
	SharePct    float64   `json:"share_pct"`
	LastSeen    time.Time `json:"last_seen"`
	Source      string    `json:"source"`
}

// CategorySummary summarizes daily screen time for one app category.
type CategorySummary struct {
	Category string  `json:"category"`
	Seconds  int     `json:"seconds"`
	Minutes  float64 `json:"minutes"`
	SharePct float64 `json:"share_pct"`
}

// HourlyBucket represents one hour (0..23) of activity.
type HourlyBucket struct {
	Hour        int `json:"hour"`
	ActiveSecs  int `json:"active_secs"`
	WifiSecs    int `json:"wifi_secs"`
	GamingSecs  int `json:"gaming_secs"`
	BrowserSecs int `json:"browser_secs"`
}

// Session represents a continuous usage interval for an app/site.
type Session struct {
	App         string    `json:"app"`
	Category    string    `json:"category"`
	Domain      string    `json:"domain"`
	Start       time.Time `json:"start"`
	End         time.Time `json:"end"`
	DurationSec int       `json:"duration_sec"`
	OnWifi      bool      `json:"on_wifi"`
	WifiSSID    string    `json:"wifi_ssid"`
}

// SummaryResponse is returned by GET /api/summary.
type SummaryResponse struct {
	Date           string            `json:"date"`
	DeviceName     string            `json:"device_name"`
	WifiOnly       bool              `json:"wifi_only"`
	TotalSeconds   int               `json:"total_seconds"`
	TotalMinutes   float64           `json:"total_minutes"`
	WifiSeconds    int               `json:"wifi_seconds"`
	WifiMinutes    float64           `json:"wifi_minutes"`
	IdleSeconds    int               `json:"idle_seconds"`
	TopApp         *AppSummary       `json:"top_app"`
	TopWebsite     *SiteSummary      `json:"top_website"`
	TopWifiWebsite *SiteSummary      `json:"top_wifi_website"`
	Apps           []AppSummary      `json:"apps"`
	Websites       []SiteSummary     `json:"websites"`
	Categories     []CategorySummary `json:"categories"`
	Hourly         []HourlyBucket    `json:"hourly"`
	RecentSessions []Session         `json:"recent_sessions"`
	UpdatedAt      time.Time         `json:"updated_at"`
}

// BrowserHeartbeatRequest is received by POST /api/browser-heartbeat.
type BrowserHeartbeatRequest struct {
	Domain           string `json:"domain"`
	Title            string `json:"title"`
	Browser          string `json:"browser"`
	Focused          bool   `json:"focused"`
	ExtensionVersion string `json:"extension_version,omitempty"`
}

// BrowserHeartbeatResponse is returned by POST /api/browser-heartbeat.
type BrowserHeartbeatResponse struct {
	OK     bool   `json:"ok"`
	Domain string `json:"domain"`
}

// AuthCheckResponse is returned by GET /api/auth/check.
type AuthCheckResponse struct {
	PinRequired   bool `json:"pin_required"`
	Authenticated bool `json:"authenticated"`
}

// AuthLoginRequest is received by POST /api/auth/login.
type AuthLoginRequest struct {
	Pin string `json:"pin"`
}

// AuthLoginResponse is returned by POST /api/auth/login and POST /api/auth/logout.
type AuthLoginResponse struct {
	OK bool `json:"ok"`
}

// ErrorResponse is returned on API errors.
type ErrorResponse struct {
	Error       string `json:"error"`
	PinRequired bool   `json:"pin_required,omitempty"`
}

// AppRecord is the persisted per-day per-app aggregate.
type AppRecord struct {
	Name        string    `json:"name"`
	ProcessName string    `json:"process_name"`
	Category    string    `json:"category"`
	Seconds     int       `json:"seconds"`
	WifiSeconds int       `json:"wifi_seconds"`
	LastSeen    time.Time `json:"last_seen"`
	LastTitle   string    `json:"last_title"`
}

// SiteRecord is the persisted per-day per-website aggregate.
type SiteRecord struct {
	Domain      string    `json:"domain"`
	DisplayName string    `json:"display_name"`
	Category    string    `json:"category"`
	Seconds     int       `json:"seconds"`
	WifiSeconds int       `json:"wifi_seconds"`
	Visits      int       `json:"visits"`
	LastSeen    time.Time `json:"last_seen"`
	Source      string    `json:"source"`
}

// DayRecord is persisted to YYYY-MM-DD.json in the data directory.
type DayRecord struct {
	Date         string                 `json:"date"`
	DeviceName   string                 `json:"device_name"`
	TotalSeconds int                    `json:"total_seconds"`
	WifiSeconds  int                    `json:"wifi_seconds"`
	IdleSeconds  int                    `json:"idle_seconds"`
	Apps         map[string]*AppRecord  `json:"apps"`
	Websites     map[string]*SiteRecord `json:"websites"`
	Hourly       [24]HourlyBucket       `json:"hourly"`
	Sessions     []Session              `json:"sessions"`
	UpdatedAt    time.Time              `json:"updated_at"`
}

// UpdateState describes the current state of the auto-updater.
type UpdateState struct {
	CurrentVersion  string    `json:"current_version"`
	AutoUpdate      bool      `json:"auto_update"`
	UpdateURL       string    `json:"update_url"`
	Status          string    `json:"status"`
	Message         string    `json:"message"`
	LatestVersion   string    `json:"latest_version"`
	DownloadURL     string    `json:"download_url"`
	ReleaseNotes    string    `json:"release_notes"`
	UpdateAvailable bool      `json:"update_available"`
	LastCheckedAt   time.Time `json:"last_checked_at"`
}

// SettingsResponse is returned by GET /api/settings, POST /api/settings, and POST /api/update/check.
type SettingsResponse struct {
	Version                 string      `json:"version"`
	InstallDir              string      `json:"install_dir"`
	InstalledInProgramFiles bool        `json:"installed_in_program_files"`
	AutoUpdate              bool        `json:"auto_update"`
	UpdateURL               string      `json:"update_url"`
	UpdateIntervalHours     int         `json:"update_interval_hours"`
	UpdateState             UpdateState `json:"update_state"`
}

// UpdateSettingsRequest is received by POST /api/settings.
type UpdateSettingsRequest struct {
	AutoUpdate bool   `json:"auto_update"`
	UpdateURL  string `json:"update_url"`
}

// ActionResponse is returned by action endpoints such as POST /api/update/apply.
type ActionResponse struct {
	OK      bool   `json:"ok"`
	Message string `json:"message"`
}

// URLRule defines a path-specific restriction on a domain (e.g., YouTube Shorts).
type URLRule struct {
	ID         string `json:"id"`
	Label      string `json:"label"`
	Domain     string `json:"domain"`
	PathPrefix string `json:"path_prefix"`
	Blocked    bool   `json:"blocked"`
	Builtin    bool   `json:"builtin"`
}

// AppLimitRule persists a configured daily time limit and today's bonus/unlock overrides.
type AppLimitRule struct {
	App           string `json:"app"`
	DailyMinutes  int    `json:"daily_minutes"`
	Enabled       bool   `json:"enabled"`
	BonusMinutes  int    `json:"bonus_minutes,omitempty"`
	UnlockedToday bool   `json:"unlocked_today,omitempty"`
	OverrideDate  string `json:"override_date,omitempty"`
}

// AppLimitStatus is the live runtime view of an AppLimitRule returned by GET/POST /api/rules.
type AppLimitStatus struct {
	App                   string  `json:"app"`
	DailyMinutes          int     `json:"daily_minutes"`
	Enabled               bool    `json:"enabled"`
	UsedSeconds           int     `json:"used_seconds"`
	UsedMinutes           float64 `json:"used_minutes"`
	EffectiveLimitMinutes int     `json:"effective_limit_minutes"`
	BonusMinutes          int     `json:"bonus_minutes"`
	RemainingSeconds      int     `json:"remaining_seconds"`
	UnlockedToday         bool    `json:"unlocked_today"`
	Exceeded              bool    `json:"exceeded"`
}

// AiSListStatus summarizes the state and freshness of the YouTube AI-slop channel blocklist.
type AiSListStatus struct {
	Enabled       bool      `json:"enabled"`
	Version       string    `json:"version"`
	ChannelCount  int       `json:"channel_count"`
	Source        string    `json:"source"`
	SourceURL     string    `json:"source_url"`
	LastSyncedAt  time.Time `json:"last_synced_at"`
	LastAttemptAt time.Time `json:"last_attempt_at"`
	Syncing       bool      `json:"syncing"`
	LastError     string    `json:"last_error"`
}

// AiSListPayload is returned by GET /api/aislist for the browser extension.
type AiSListPayload struct {
	Version      string    `json:"version"`
	ChannelCount int       `json:"channel_count"`
	Source       string    `json:"source"`
	UpdatedAt    time.Time `json:"updated_at"`
	EntriesText  string    `json:"entries_text"`
}

// RulesConfig is persisted to rules.json.
type RulesConfig struct {
	EnforcementEnabled    bool                `json:"enforcement_enabled"`
	WebsiteMode           string              `json:"website_mode"`
	BlockedDomains        []string            `json:"blocked_domains"`
	AllowedDomains        []string            `json:"allowed_domains"`
	BlockYouTubeShorts    bool                `json:"block_youtube_shorts"`
	BlockYouTubeAISlop    bool                `json:"block_youtube_aislop"`
	AISListExemptChannels []string            `json:"aislist_exempt_channels"`
	URLRules              []URLRule           `json:"url_rules"`
	AppLimits             []AppLimitRule      `json:"app_limits"`
	Examinator            ExaminatorConfig              `json:"examinator"`
	ExaminatorState       ExaminatorDayState            `json:"examinator_state"`
	ExaminatorScheduled   map[string]ExaminatorDayState `json:"examinator_scheduled,omitempty"`
	UpdatedAt             time.Time                     `json:"updated_at"`
}

// RulesResponse is returned by GET /api/rules and POST /api/rules*.
type RulesResponse struct {
	EnforcementEnabled    bool             `json:"enforcement_enabled"`
	WebsiteMode           string           `json:"website_mode"`
	BlockedDomains        []string         `json:"blocked_domains"`
	AllowedDomains        []string         `json:"allowed_domains"`
	BlockYouTubeShorts    bool             `json:"block_youtube_shorts"`
	BlockYouTubeAISlop    bool             `json:"block_youtube_aislop"`
	AISListExemptChannels []string         `json:"aislist_exempt_channels"`
	AiSListStatus         *AiSListStatus   `json:"aislist_status,omitempty"`
	URLRules              []URLRule        `json:"url_rules"`
	AppLimits             []AppLimitStatus `json:"app_limits"`
	Examinator            ExaminatorStatus `json:"examinator"`
	UpdatedAt             time.Time        `json:"updated_at"`
}

// ExaminatorConfig configures the daily Examinator quiz-to-screen-time allowance rule.
type ExaminatorConfig struct {
	Enabled                 bool     `json:"enabled"`
	MaxQuestionsPerDay      int      `json:"max_questions_per_day"`
	MinutesPerQuestion      int      `json:"minutes_per_question"`
	MaxDailyMinutes         int      `json:"max_daily_minutes"`
	LockAction              string   `json:"lock_action"`
	ExaminatorURL           string   `json:"examinator_url,omitempty"`
	ExemptApps              []string `json:"exempt_apps"`
	ReminderIntervalMinutes int      `json:"reminder_interval_minutes"`
	WebhookSecret           string   `json:"webhook_secret,omitempty"`
}

// ExaminatorPingRecord stores one incoming Examinator submission or manual grant.
type ExaminatorPingRecord struct {
	At             time.Time `json:"at"`
	Event          string    `json:"event"`
	TargetDate     string    `json:"target_date,omitempty"`
	QuestionsAdded int       `json:"questions_added"`
	MinutesAdded   int       `json:"minutes_added"`
	QuestionsTotal int       `json:"questions_total"`
	EarnedMinutes  int       `json:"earned_minutes"`
	SessionID      string    `json:"session_id,omitempty"`
	Message        string    `json:"message,omitempty"`
}

// ExaminatorFutureAllowance summarizes earned/banked allowance for a future date (e.g. tomorrow).
type ExaminatorFutureAllowance struct {
	Date            string    `json:"date"`
	QuestionsEarned int       `json:"questions_earned"`
	EarnedMinutes   int       `json:"earned_minutes"`
	BonusMinutes    int       `json:"bonus_minutes,omitempty"`
	UnlockedToday   bool      `json:"unlocked_today,omitempty"`
	LastPingAt      time.Time `json:"last_ping_at,omitempty"`
	LastEvent       string    `json:"last_event,omitempty"`
	LastMessage     string    `json:"last_message,omitempty"`
}

// ExaminatorDayState persists today's earned allowance and idempotency history.
type ExaminatorDayState struct {
	Date              string                 `json:"date"`
	QuestionsEarned   int                    `json:"questions_earned"`
	EarnedMinutes     int                    `json:"earned_minutes"`
	BonusMinutes      int                    `json:"bonus_minutes,omitempty"`
	UnlockedToday     bool                   `json:"unlocked_today,omitempty"`
	TempUnlockUntil   time.Time              `json:"temp_unlock_until,omitempty"`
	LastPingAt        time.Time              `json:"last_ping_at,omitempty"`
	LastEvent         string                 `json:"last_event,omitempty"`
	LastMessage       string                 `json:"last_message,omitempty"`
	ProcessedSessions []string               `json:"processed_sessions,omitempty"`
	PingHistory       []ExaminatorPingRecord `json:"ping_history,omitempty"`
}

// ExaminatorStatus is the live runtime view returned by GET /api/examinator and /api/rules.
type ExaminatorStatus struct {
	Enabled                 bool                   `json:"enabled"`
	EnforcementActive       bool                   `json:"enforcement_active"`
	Locked                  bool                   `json:"locked"`
	Date                    string                      `json:"date"`
	TargetDate              string                      `json:"target_date"`
	QuestionsEarned         int                         `json:"questions_earned"`
	MaxQuestionsPerDay      int                         `json:"max_questions_per_day"`
	MinutesPerQuestion      int                         `json:"minutes_per_question"`
	MaxDailyMinutes         int                         `json:"max_daily_minutes"`
	EarnedMinutes           int                         `json:"earned_minutes"`
	BonusMinutes            int                         `json:"bonus_minutes"`
	EffectiveLimitMinutes   int                         `json:"effective_limit_minutes"`
	UsedSeconds             int                         `json:"used_seconds"`
	UsedMinutes             float64                     `json:"used_minutes"`
	RemainingSeconds        int                         `json:"remaining_seconds"`
	UnlockedToday              bool                        `json:"unlocked_today"`
	TempUnlockUntil            time.Time                   `json:"temp_unlock_until,omitempty"`
	TempUnlockRemainingSeconds int                         `json:"temp_unlock_remaining_seconds,omitempty"`
	Tomorrow                   ExaminatorFutureAllowance   `json:"tomorrow"`
	Upcoming                []ExaminatorFutureAllowance `json:"upcoming,omitempty"`
	LockAction              string                      `json:"lock_action"`
	ExaminatorURL           string                 `json:"examinator_url"`
	ExemptApps              []string               `json:"exempt_apps"`
	ReminderIntervalMinutes int                    `json:"reminder_interval_minutes"`
	HasWebhookSecret        bool                   `json:"has_webhook_secret"`
	LastPingAt              time.Time              `json:"last_ping_at,omitempty"`
	LastEvent               string                 `json:"last_event,omitempty"`
	LastMessage             string                 `json:"last_message,omitempty"`
	PingHistory             []ExaminatorPingRecord `json:"ping_history"`
	UpdatedAt               time.Time              `json:"updated_at"`
}

// ExaminatorPingRequest is received by POST /api/examinator/ping.
type ExaminatorPingRequest struct {
	Event            string   `json:"event"`
	TargetDate       string   `json:"target_date,omitempty"`
	QuestionsCorrect *int     `json:"questions_correct,omitempty"`
	Correct          *int     `json:"correct,omitempty"`
	Score            *int     `json:"score,omitempty"`
	TotalQuestions   int      `json:"total_questions,omitempty"`
	MinutesEarned    *int     `json:"minutes_earned,omitempty"`
	HoursEarned      *float64 `json:"hours_earned,omitempty"`
	Mode             string   `json:"mode,omitempty"`
	SessionID        string   `json:"session_id,omitempty"`
	Message          string   `json:"message,omitempty"`
	Enable           *bool    `json:"enable,omitempty"`
	Secret           string   `json:"secret,omitempty"`
}

// ExaminatorPingResponse is returned by POST /api/examinator/ping.
type ExaminatorPingResponse struct {
	OK             bool             `json:"ok"`
	Duplicate      bool             `json:"duplicate,omitempty"`
	TargetDate     string           `json:"target_date"`
	QuestionsAdded int              `json:"questions_added"`
	MinutesAdded   int              `json:"minutes_added"`
	Message        string           `json:"message"`
	Examinator     ExaminatorStatus `json:"examinator"`
}

// ExaminatorActionRequest is received by POST /api/rules/examinator.
type ExaminatorActionRequest struct {
	Action                  string    `json:"action"`
	TargetDate              string    `json:"target_date,omitempty"`
	Enabled                 *bool     `json:"enabled,omitempty"`
	MaxQuestionsPerDay      *int      `json:"max_questions_per_day,omitempty"`
	MinutesPerQuestion      *int      `json:"minutes_per_question,omitempty"`
	MaxDailyMinutes         *int      `json:"max_daily_minutes,omitempty"`
	LockAction              *string   `json:"lock_action,omitempty"`
	ExaminatorURL           *string   `json:"examinator_url,omitempty"`
	ExemptApps              *[]string `json:"exempt_apps,omitempty"`
	ReminderIntervalMinutes *int      `json:"reminder_interval_minutes,omitempty"`
	WebhookSecret           *string   `json:"webhook_secret,omitempty"`
	ClearWebhookSecret      bool      `json:"clear_webhook_secret,omitempty"`
	Questions               *int      `json:"questions,omitempty"`
	BonusMinutes            *int      `json:"bonus_minutes,omitempty"`
	TempUnlockMinutes       *int      `json:"temp_unlock_minutes,omitempty"`
	Message                 string    `json:"message,omitempty"`
}

// ExaminatorPinUnlockRequest is received by POST /api/examinator/pin-unlock.
type ExaminatorPinUnlockRequest struct {
	Pin     string `json:"pin"`
	Minutes int    `json:"minutes,omitempty"`
}

// ExaminatorPinUnlockResponse is returned by POST /api/examinator/pin-unlock.
type ExaminatorPinUnlockResponse struct {
	OK              bool             `json:"ok"`
	Minutes         int              `json:"minutes"`
	TempUnlockUntil time.Time        `json:"temp_unlock_until"`
	Message         string           `json:"message"`
	Examinator      ExaminatorStatus `json:"examinator"`
}

// UpdateRulesRequest is received by POST /api/rules.
type UpdateRulesRequest struct {
	EnforcementEnabled    *bool     `json:"enforcement_enabled,omitempty"`
	WebsiteMode           *string   `json:"website_mode,omitempty"`
	BlockedDomains        *[]string `json:"blocked_domains,omitempty"`
	AllowedDomains        *[]string `json:"allowed_domains,omitempty"`
	BlockYouTubeShorts    *bool     `json:"block_youtube_shorts,omitempty"`
	BlockYouTubeAISlop    *bool     `json:"block_youtube_aislop,omitempty"`
	AISListExemptChannels *[]string `json:"aislist_exempt_channels,omitempty"`
}

// AISListChannelRequest is received by POST /api/aislist/exempt.
type AISListChannelRequest struct {
	Action  string `json:"action"`
	Channel string `json:"channel"`
}

// AppLimitActionRequest is received by POST /api/rules/app-limit.
type AppLimitActionRequest struct {
	Action       string `json:"action"`
	App          string `json:"app"`
	DailyMinutes int    `json:"daily_minutes"`
	Enabled      *bool  `json:"enabled,omitempty"`
	BonusMinutes int    `json:"bonus_minutes"`
}

// WebsiteRuleRequest is received by POST /api/rules/website.
type WebsiteRuleRequest struct {
	Action      string `json:"action"`
	Domain      string `json:"domain"`
	WebsiteMode string `json:"website_mode"`
}

// URLRuleActionRequest is received by POST /api/rules/url-rule.
type URLRuleActionRequest struct {
	Action     string `json:"action"`
	ID         string `json:"id"`
	Label      string `json:"label"`
	Domain     string `json:"domain"`
	PathPrefix string `json:"path_prefix"`
	Blocked    *bool  `json:"blocked,omitempty"`
}
