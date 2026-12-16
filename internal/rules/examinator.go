package rules

import (
	"crypto/sha256"
	"crypto/subtle"
	"fmt"
	"math"
	"net/url"
	"path/filepath"
	"strings"
	"time"

	"screentime-portal/internal/model"
)

const (
	ExaminatorLockCloseApps  = "close_apps"
	ExaminatorLockScreen     = "lock_screen"
	maxExaminatorPingHistory = 20
	maxExaminatorSessions    = 50
)

var defaultExaminatorExemptApps = []string{
	"Examinator",
	"ScreenTime Portal",
}

var builtinSystemAppNames = map[string]bool{
	"file explorer":    true,
	"task manager":     true,
	"windows search":   true,
	"windows settings": true,
	"lock screen":      true,
	"screentime portal": true,
	"screentimeportal":  true,
}

func defaultExaminatorConfig() model.ExaminatorConfig {
	exempt := make([]string, len(defaultExaminatorExemptApps))
	copy(exempt, defaultExaminatorExemptApps)
	return model.ExaminatorConfig{
		Enabled:                 false,
		MaxQuestionsPerDay:      5,
		MinutesPerQuestion:      60,
		MaxDailyMinutes:         300,
		LockAction:              ExaminatorLockCloseApps,
		ExaminatorURL:           "",
		ExemptApps:              exempt,
		ReminderIntervalMinutes: 30,
	}
}

func defaultExaminatorDayState(today string) model.ExaminatorDayState {
	return model.ExaminatorDayState{
		Date:              today,
		ProcessedSessions: []string{},
		PingHistory:       []model.ExaminatorPingRecord{},
	}
}

func normalizeExaminatorConfig(cfg *model.ExaminatorConfig) {
	if cfg.MaxQuestionsPerDay <= 0 {
		cfg.MaxQuestionsPerDay = 5
	}
	if cfg.MinutesPerQuestion <= 0 {
		cfg.MinutesPerQuestion = 60
	}
	if cfg.MaxDailyMinutes <= 0 {
		cfg.MaxDailyMinutes = 300
	}
	mode := strings.ToLower(strings.TrimSpace(cfg.LockAction))
	if mode != ExaminatorLockScreen {
		mode = ExaminatorLockCloseApps
	}
	cfg.LockAction = mode
	cfg.ExaminatorURL = strings.TrimSpace(cfg.ExaminatorURL)
	if cfg.ReminderIntervalMinutes < 0 {
		cfg.ReminderIntervalMinutes = 30
	}
	if cfg.ExemptApps == nil {
		cfg.ExemptApps = append([]string{}, defaultExaminatorExemptApps...)
	} else {
		cfg.ExemptApps = sanitizeAppNameList(cfg.ExemptApps)
	}
	cfg.WebhookSecret = strings.TrimSpace(cfg.WebhookSecret)
}

func normalizeExaminatorDayState(st *model.ExaminatorDayState) {
	if st.QuestionsEarned < 0 {
		st.QuestionsEarned = 0
	}
	if st.EarnedMinutes < 0 {
		st.EarnedMinutes = 0
	}
	if st.BonusMinutes < 0 {
		st.BonusMinutes = 0
	}
	if st.ProcessedSessions == nil {
		st.ProcessedSessions = []string{}
	}
	if st.PingHistory == nil {
		st.PingHistory = []model.ExaminatorPingRecord{}
	}
}

func sanitizeAppNameList(list []string) []string {
	seen := make(map[string]bool, len(list))
	out := make([]string, 0, len(list))
	for _, raw := range list {
		clean := strings.TrimSpace(raw)
		if clean == "" {
			continue
		}
		key := normalizeAppToken(clean)
		if key == "" || seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, clean)
	}
	return out
}

func normalizeAppToken(name string) string {
	s := strings.ToLower(strings.TrimSpace(filepath.Base(name)))
	s = strings.TrimSuffix(s, ".exe")
	return strings.TrimSpace(s)
}

func validateExaminatorURL(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", nil
	}
	u, err := url.Parse(trimmed)
	if err != nil {
		return "", fmt.Errorf("invalid examinator_url %q", raw)
	}
	scheme := strings.ToLower(u.Scheme)
	if (scheme != "http" && scheme != "https") || strings.TrimSpace(u.Hostname()) == "" {
		return "", fmt.Errorf("examinator_url must be a valid http:// or https:// URL")
	}
	return u.String(), nil
}

func (m *Manager) rolloverExaminatorLocked(today string) {
	if m.cfg.ExaminatorState.Date == today {
		return
	}
	m.cfg.ExaminatorState = defaultExaminatorDayState(today)
}

// HasExaminatorWebhookSecret reports whether a shared webhook secret is configured.
func (m *Manager) HasExaminatorWebhookSecret() bool {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return strings.TrimSpace(m.cfg.Examinator.WebhookSecret) != ""
}

// VerifyExaminatorSecret checks provided against the configured Examinator webhook secret.
func (m *Manager) VerifyExaminatorSecret(provided string) bool {
	m.mu.RLock()
	expected := strings.TrimSpace(m.cfg.Examinator.WebhookSecret)
	m.mu.RUnlock()
	if expected == "" {
		return true
	}
	a := sha256.Sum256([]byte(expected))
	b := sha256.Sum256([]byte(strings.TrimSpace(provided)))
	return subtle.ConstantTimeCompare(a[:], b[:]) == 1
}

// IsExaminatorEnabled reports whether Examinator daily allowance is turned on.
func (m *Manager) IsExaminatorEnabled() bool {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.cfg.Examinator.Enabled
}

// IsExaminatorExempt checks whether the current foreground app/window/domain
// should remain open and uncounted against Examinator earned screen time.
func (m *Manager) IsExaminatorExempt(appName, procName, winTitle, domain string, isBrowser, extensionActive bool) bool {
	m.mu.RLock()
	cfg := m.cfg.Examinator
	m.mu.RUnlock()

	if isAppExemptFromExaminator(appName, cfg.ExemptApps) || isAppExemptFromExaminator(procName, cfg.ExemptApps) {
		return true
	}

	lowerTitle := strings.ToLower(strings.TrimSpace(winTitle))
	lowerProc := strings.ToLower(strings.TrimSpace(filepath.Base(procName)))
	if strings.Contains(lowerProc, "examinator") {
		return true
	}
	if !isBrowser && strings.Contains(lowerTitle, "examinator") {
		return true
	}

	if cfg.ExaminatorURL != "" {
		if u, err := url.Parse(cfg.ExaminatorURL); err == nil {
			exHost := strings.TrimPrefix(strings.ToLower(strings.TrimSpace(u.Hostname())), "www.")
			if exHost != "" && domainMatches(domain, exHost) {
				return true
			}
		}
		// When a web Examinator URL is set and the browser extension is active,
		// the extension restricts tabs to Examinator only so the browser stays usable.
		if isBrowser && extensionActive {
			return true
		}
	}

	if isBrowser && strings.Contains(lowerTitle, "examinator") {
		return true
	}

	return false
}

func isAppExemptFromExaminator(name string, exemptApps []string) bool {
	cleanLower := strings.ToLower(strings.TrimSpace(name))
	if cleanLower == "" {
		return false
	}
	if builtinSystemAppNames[cleanLower] {
		return true
	}
	tok := normalizeAppToken(name)
	if tok == "" {
		return false
	}
	if builtinSystemAppNames[tok] {
		return true
	}
	for _, ex := range exemptApps {
		if strings.EqualFold(strings.TrimSpace(ex), strings.TrimSpace(name)) {
			return true
		}
		if normalizeAppToken(ex) == tok {
			return true
		}
	}
	return false
}

// BuildExaminatorStatus computes the live ExaminatorStatus snapshot at now.
func (m *Manager) BuildExaminatorStatus(usedSecondsByApp map[string]int, now time.Time) model.ExaminatorStatus {
	if now.IsZero() {
		now = time.Now()
	}
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.buildExaminatorStatusLocked(usedSecondsByApp, now)
}

func (m *Manager) buildExaminatorStatusLocked(usedSecondsByApp map[string]int, now time.Time) model.ExaminatorStatus {
	today := now.Format("2006-01-02")
	cfg := m.cfg.Examinator
	normalizeExaminatorConfig(&cfg)

	st := m.cfg.ExaminatorState
	if st.Date != today {
		st = defaultExaminatorDayState(today)
	}
	normalizeExaminatorDayState(&st)

	usedSec := 0
	for appName, secs := range usedSecondsByApp {
		if secs <= 0 || isAppExemptFromExaminator(appName, cfg.ExemptApps) {
			continue
		}
		usedSec += secs
	}

	effectiveMin := st.EarnedMinutes + st.BonusMinutes
	if effectiveMin < 0 {
		effectiveMin = 0
	}
	effectiveSec := effectiveMin * 60
	remSec := effectiveSec - usedSec
	if remSec < 0 {
		remSec = 0
	}

	enforcementActive := m.cfg.EnforcementEnabled && cfg.Enabled
	locked := enforcementActive && !st.UnlockedToday && remSec <= 0

	exemptCopy := make([]string, len(cfg.ExemptApps))
	copy(exemptCopy, cfg.ExemptApps)

	historyCopy := make([]model.ExaminatorPingRecord, len(st.PingHistory))
	copy(historyCopy, st.PingHistory)

	return model.ExaminatorStatus{
		Enabled:                 cfg.Enabled,
		EnforcementActive:       enforcementActive,
		Locked:                  locked,
		Date:                    today,
		QuestionsEarned:         st.QuestionsEarned,
		MaxQuestionsPerDay:      cfg.MaxQuestionsPerDay,
		MinutesPerQuestion:      cfg.MinutesPerQuestion,
		MaxDailyMinutes:         cfg.MaxDailyMinutes,
		EarnedMinutes:           st.EarnedMinutes,
		BonusMinutes:            st.BonusMinutes,
		EffectiveLimitMinutes:   effectiveMin,
		UsedSeconds:             usedSec,
		UsedMinutes:             math.Round(float64(usedSec)/60.0*10) / 10,
		RemainingSeconds:        remSec,
		UnlockedToday:           st.UnlockedToday,
		LockAction:              cfg.LockAction,
		ExaminatorURL:           cfg.ExaminatorURL,
		ExemptApps:              exemptCopy,
		ReminderIntervalMinutes: cfg.ReminderIntervalMinutes,
		HasWebhookSecret:        cfg.WebhookSecret != "",
		LastPingAt:              st.LastPingAt,
		LastEvent:               st.LastEvent,
		LastMessage:             st.LastMessage,
		PingHistory:             historyCopy,
		UpdatedAt:               m.cfg.UpdatedAt,
	}
}

// ApplyExaminatorPing records an incoming webhook ping from Examinator.
func (m *Manager) ApplyExaminatorPing(req model.ExaminatorPingRequest, usedSecondsByApp map[string]int, now time.Time) (model.ExaminatorPingResponse, error) {
	if now.IsZero() {
		now = time.Now()
	}
	today := now.Format("2006-01-02")

	m.mu.Lock()
	defer m.mu.Unlock()

	normalizeExaminatorConfig(&m.cfg.Examinator)
	m.rolloverExaminatorLocked(today)

	sessionID := strings.TrimSpace(req.SessionID)
	if sessionID != "" {
		for _, prev := range m.cfg.ExaminatorState.ProcessedSessions {
			if prev == sessionID {
				st := m.buildExaminatorStatusLocked(usedSecondsByApp, now)
				return model.ExaminatorPingResponse{
					OK:         true,
					Duplicate:  true,
					Message:    fmt.Sprintf("Duplicate session_id %q ignored (already recorded today).", sessionID),
					Examinator: st,
				}, nil
			}
		}
	}

	event := strings.ToLower(strings.TrimSpace(req.Event))
	if event == "" {
		event = "quiz_completed"
	}

	if req.Enable != nil {
		m.cfg.Examinator.Enabled = *req.Enable
	}

	cfg := m.cfg.Examinator
	st := &m.cfg.ExaminatorState

	if event == "reset" {
		st.QuestionsEarned = 0
		st.EarnedMinutes = 0
		st.BonusMinutes = 0
		st.UnlockedToday = false
		st.ProcessedSessions = []string{}
		st.LastPingAt = now.UTC()
		st.LastEvent = event
		st.LastMessage = strings.TrimSpace(req.Message)
		appendExaminatorHistory(st, model.ExaminatorPingRecord{
			At:        now.UTC(),
			Event:     event,
			SessionID: sessionID,
			Message:   st.LastMessage,
		})
		if err := m.saveLocked(now); err != nil {
			return model.ExaminatorPingResponse{}, err
		}
		status := m.buildExaminatorStatusLocked(usedSecondsByApp, now)
		return model.ExaminatorPingResponse{
			OK:         true,
			Message:    "Examinator daily earned time reset to 0m.",
			Examinator: status,
		}, nil
	}

	var qInput *int
	switch {
	case req.QuestionsCorrect != nil:
		qInput = req.QuestionsCorrect
	case req.Correct != nil:
		qInput = req.Correct
	case req.Score != nil:
		qInput = req.Score
	}

	var incomingQ int
	var incomingMin int

	switch {
	case req.MinutesEarned != nil:
		if *req.MinutesEarned < 0 || *req.MinutesEarned > 1440 {
			return model.ExaminatorPingResponse{}, fmt.Errorf("minutes_earned must be between 0 and 1440")
		}
		incomingMin = *req.MinutesEarned
		if qInput != nil {
			if *qInput < 0 {
				return model.ExaminatorPingResponse{}, fmt.Errorf("questions_correct must be >= 0")
			}
			incomingQ = *qInput
		} else if cfg.MinutesPerQuestion > 0 {
			incomingQ = int(math.Round(float64(incomingMin) / float64(cfg.MinutesPerQuestion)))
		}
	case req.HoursEarned != nil:
		if *req.HoursEarned < 0 || *req.HoursEarned > 24 {
			return model.ExaminatorPingResponse{}, fmt.Errorf("hours_earned must be between 0 and 24")
		}
		incomingMin = int(math.Round(*req.HoursEarned * 60))
		if qInput != nil {
			if *qInput < 0 {
				return model.ExaminatorPingResponse{}, fmt.Errorf("questions_correct must be >= 0")
			}
			incomingQ = *qInput
		} else if cfg.MinutesPerQuestion > 0 {
			incomingQ = int(math.Round(float64(incomingMin) / float64(cfg.MinutesPerQuestion)))
		}
	case qInput != nil:
		if *qInput < 0 {
			return model.ExaminatorPingResponse{}, fmt.Errorf("questions_correct must be >= 0")
		}
		incomingQ = *qInput
		incomingMin = incomingQ * cfg.MinutesPerQuestion
	case event == "question_passed":
		incomingQ = 1
		incomingMin = cfg.MinutesPerQuestion
	default:
		return model.ExaminatorPingResponse{}, fmt.Errorf("questions_correct, minutes_earned, or hours_earned is required")
	}

	mode := strings.ToLower(strings.TrimSpace(req.Mode))
	if mode == "" {
		mode = "add"
	}

	prevQ := st.QuestionsEarned
	prevMin := st.EarnedMinutes
	var nextQ, nextMin int

	switch mode {
	case "add":
		nextQ = prevQ + incomingQ
		nextMin = prevMin + incomingMin
	case "set":
		nextQ = incomingQ
		nextMin = incomingMin
	case "max":
		nextQ = prevQ
		if incomingQ > nextQ {
			nextQ = incomingQ
		}
		nextMin = prevMin
		if incomingMin > nextMin {
			nextMin = incomingMin
		}
	default:
		return model.ExaminatorPingResponse{}, fmt.Errorf("invalid mode %q (must be add, set, or max)", req.Mode)
	}

	if nextQ > cfg.MaxQuestionsPerDay {
		nextQ = cfg.MaxQuestionsPerDay
	}
	if nextMin > cfg.MaxDailyMinutes {
		nextMin = cfg.MaxDailyMinutes
	}
	if nextQ < 0 {
		nextQ = 0
	}
	if nextMin < 0 {
		nextMin = 0
	}

	qAdded := nextQ - prevQ
	if qAdded < 0 {
		qAdded = 0
	}
	minAdded := nextMin - prevMin
	if minAdded < 0 {
		minAdded = 0
	}

	st.QuestionsEarned = nextQ
	st.EarnedMinutes = nextMin
	st.LastPingAt = now.UTC()
	st.LastEvent = event
	st.LastMessage = strings.TrimSpace(req.Message)

	if sessionID != "" {
		st.ProcessedSessions = append(st.ProcessedSessions, sessionID)
		if len(st.ProcessedSessions) > maxExaminatorSessions {
			st.ProcessedSessions = st.ProcessedSessions[len(st.ProcessedSessions)-maxExaminatorSessions:]
		}
	}

	appendExaminatorHistory(st, model.ExaminatorPingRecord{
		At:             now.UTC(),
		Event:          event,
		QuestionsAdded: qAdded,
		MinutesAdded:   minAdded,
		QuestionsTotal: nextQ,
		EarnedMinutes:  nextMin,
		SessionID:      sessionID,
		Message:        st.LastMessage,
	})

	if err := m.saveLocked(now); err != nil {
		return model.ExaminatorPingResponse{}, err
	}

	status := m.buildExaminatorStatusLocked(usedSecondsByApp, now)
	respMsg := fmt.Sprintf("Recorded %d/%d questions (%d min earned today).", nextQ, cfg.MaxQuestionsPerDay, nextMin)
	if minAdded > 0 {
		respMsg = fmt.Sprintf("Added +%d min from Examinator (%d/%d questions, %d min total today).", minAdded, nextQ, cfg.MaxQuestionsPerDay, nextMin)
	}

	return model.ExaminatorPingResponse{
		OK:             true,
		QuestionsAdded: qAdded,
		MinutesAdded:   minAdded,
		Message:        respMsg,
		Examinator:     status,
	}, nil
}

// ApplyExaminatorAction handles dashboard/remote controls from POST /api/rules/examinator:
// "configure", "grant", "unlock_today", "relock_today", "reset_today".
func (m *Manager) ApplyExaminatorAction(req model.ExaminatorActionRequest, now time.Time) error {
	if now.IsZero() {
		now = time.Now()
	}
	today := now.Format("2006-01-02")
	action := strings.ToLower(strings.TrimSpace(req.Action))

	m.mu.Lock()
	defer m.mu.Unlock()

	normalizeExaminatorConfig(&m.cfg.Examinator)
	m.rolloverExaminatorLocked(today)

	switch action {
	case "configure":
		if req.Enabled != nil {
			m.cfg.Examinator.Enabled = *req.Enabled
		}
		if req.MaxQuestionsPerDay != nil {
			if *req.MaxQuestionsPerDay < 1 || *req.MaxQuestionsPerDay > 100 {
				return fmt.Errorf("max_questions_per_day must be between 1 and 100")
			}
			m.cfg.Examinator.MaxQuestionsPerDay = *req.MaxQuestionsPerDay
		}
		if req.MinutesPerQuestion != nil {
			if *req.MinutesPerQuestion < 1 || *req.MinutesPerQuestion > 1440 {
				return fmt.Errorf("minutes_per_question must be between 1 and 1440")
			}
			m.cfg.Examinator.MinutesPerQuestion = *req.MinutesPerQuestion
		}
		if req.MaxDailyMinutes != nil {
			if *req.MaxDailyMinutes < 1 || *req.MaxDailyMinutes > 1440 {
				return fmt.Errorf("max_daily_minutes must be between 1 and 1440")
			}
			m.cfg.Examinator.MaxDailyMinutes = *req.MaxDailyMinutes
		}
		if req.LockAction != nil {
			mode := strings.ToLower(strings.TrimSpace(*req.LockAction))
			if mode != ExaminatorLockCloseApps && mode != ExaminatorLockScreen {
				return fmt.Errorf("lock_action must be %q or %q", ExaminatorLockCloseApps, ExaminatorLockScreen)
			}
			m.cfg.Examinator.LockAction = mode
		}
		if req.ExaminatorURL != nil {
			cleanURL, err := validateExaminatorURL(*req.ExaminatorURL)
			if err != nil {
				return err
			}
			m.cfg.Examinator.ExaminatorURL = cleanURL
		}
		if req.ExemptApps != nil {
			m.cfg.Examinator.ExemptApps = sanitizeAppNameList(*req.ExemptApps)
		}
		if req.ReminderIntervalMinutes != nil {
			if *req.ReminderIntervalMinutes < 0 || *req.ReminderIntervalMinutes > 240 {
				return fmt.Errorf("reminder_interval_minutes must be between 0 and 240")
			}
			m.cfg.Examinator.ReminderIntervalMinutes = *req.ReminderIntervalMinutes
		}
		if req.ClearWebhookSecret {
			m.cfg.Examinator.WebhookSecret = ""
		} else if req.WebhookSecret != nil {
			trimmed := strings.TrimSpace(*req.WebhookSecret)
			if trimmed != "" {
				m.cfg.Examinator.WebhookSecret = trimmed
			}
		}

	case "grant":
		cfg := m.cfg.Examinator
		st := &m.cfg.ExaminatorState
		qAdded := 0
		mAdded := 0
		if req.Questions != nil && *req.Questions > 0 {
			nextQ := st.QuestionsEarned + *req.Questions
			if nextQ > cfg.MaxQuestionsPerDay {
				nextQ = cfg.MaxQuestionsPerDay
			}
			qAdded = nextQ - st.QuestionsEarned
			nextMin := st.EarnedMinutes + (*req.Questions * cfg.MinutesPerQuestion)
			if nextMin > cfg.MaxDailyMinutes {
				nextMin = cfg.MaxDailyMinutes
			}
			mAdded = nextMin - st.EarnedMinutes
			st.QuestionsEarned = nextQ
			st.EarnedMinutes = nextMin
		}
		if req.BonusMinutes != nil && *req.BonusMinutes > 0 {
			if *req.BonusMinutes > 1440 {
				return fmt.Errorf("bonus_minutes must be <= 1440")
			}
			st.BonusMinutes += *req.BonusMinutes
			mAdded += *req.BonusMinutes
		}
		if qAdded == 0 && mAdded == 0 {
			return fmt.Errorf("questions or bonus_minutes > 0 is required")
		}
		st.LastPingAt = now.UTC()
		st.LastEvent = "manual_grant"
		st.LastMessage = strings.TrimSpace(req.Message)
		appendExaminatorHistory(st, model.ExaminatorPingRecord{
			At:             now.UTC(),
			Event:          "manual_grant",
			QuestionsAdded: qAdded,
			MinutesAdded:   mAdded,
			QuestionsTotal: st.QuestionsEarned,
			EarnedMinutes:  st.EarnedMinutes + st.BonusMinutes,
			Message:        st.LastMessage,
		})

	case "unlock_today":
		m.cfg.ExaminatorState.UnlockedToday = true
	case "relock_today":
		m.cfg.ExaminatorState.UnlockedToday = false
	case "reset_today":
		m.cfg.ExaminatorState = defaultExaminatorDayState(today)
	default:
		return fmt.Errorf("invalid examinator action %q", req.Action)
	}

	return m.saveLocked(now)
}

func appendExaminatorHistory(st *model.ExaminatorDayState, rec model.ExaminatorPingRecord) {
	st.PingHistory = append([]model.ExaminatorPingRecord{rec}, st.PingHistory...)
	if len(st.PingHistory) > maxExaminatorPingHistory {
		st.PingHistory = st.PingHistory[:maxExaminatorPingHistory]
	}
}
