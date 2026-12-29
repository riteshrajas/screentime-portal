package server

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"strconv"
	"strings"
	"sync"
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

const sessionCookieName = "st_session"

// Config configures the portal HTTP server.
type Config struct {
	Port                    int
	AllowLAN                bool
	PIN                     string
	DeviceName              string
	InstallDir              string
	InstalledInProgramFiles bool
	ConfigDir               string
	Settings                config.Settings
	Rules                   *rules.Manager
	AISList                 *aislist.Manager
	Updater                 *updater.Updater
}

// Server serves the Screentime Portal REST API and embedded frontend UI.
type Server struct {
	cfg        Config
	store      *store.Store
	tracker    *tracker.Tracker
	rules      *rules.Manager
	aislist    *aislist.Manager
	updater    *updater.Updater
	webFS      fs.FS
	hmacSecret []byte
	handler    http.Handler

	mu       sync.RWMutex
	settings config.Settings
}

// New constructs a Server with access-control, optional PIN auth, API routes,
// and embedded static file serving.
func New(cfg Config, st *store.Store, tr *tracker.Tracker, webFS fs.FS) *Server {
	secret := make([]byte, 32)
	if _, err := rand.Read(secret); err != nil {
		// Deterministic fallback only if CSPRNG fails unexpectedly.
		sum := sha256.Sum256([]byte(fmt.Sprintf("%d-%s-%d", time.Now().UnixNano(), cfg.DeviceName, cfg.Port)))
		secret = sum[:]
	}

	settings := cfg.Settings.Normalize()
	if cfg.Port > 0 {
		settings.Port = cfg.Port
	}
	settings.AllowLAN = cfg.AllowLAN

	upd := cfg.Updater
	if upd == nil {
		upd = updater.New(model.Version, settings, "", nil, nil)
	}

	s := &Server{
		cfg:        cfg,
		store:      st,
		tracker:    tr,
		rules:      cfg.Rules,
		aislist:    cfg.AISList,
		updater:    upd,
		webFS:      webFS,
		hmacSecret: secret,
		settings:   settings,
	}
	s.handler = s.buildHandler()
	return s
}

// Handler returns the root http.Handler for serving or testing.
func (s *Server) Handler() http.Handler {
	return s.handler
}

func (s *Server) buildHandler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/health", s.handleHealth)
	mux.HandleFunc("/api/auth/check", s.handleAuthCheck)
	mux.HandleFunc("/api/auth/login", s.handleAuthLogin)
	mux.HandleFunc("/api/auth/logout", s.handleAuthLogout)
	mux.HandleFunc("/api/browser-heartbeat", s.handleBrowserHeartbeat)
	mux.HandleFunc("/api/status", s.requirePIN(s.handleStatus))
	mux.HandleFunc("/api/days", s.requirePIN(s.handleDays))
	mux.HandleFunc("/api/summary", s.requirePIN(s.handleSummary))
	mux.HandleFunc("/api/export.csv", s.requirePIN(s.handleExportCSV))
	mux.HandleFunc("/api/settings", s.requirePIN(s.handleSettings))
	mux.HandleFunc("/api/update/check", s.requirePIN(s.handleUpdateCheck))
	mux.HandleFunc("/api/update/apply", s.requirePIN(s.handleUpdateApply))
	mux.HandleFunc("/api/rules", s.handleRules)
	mux.HandleFunc("/api/rules/app-limit", s.requirePIN(s.handleRuleAppLimit))
	mux.HandleFunc("/api/rules/website", s.requirePIN(s.handleRuleWebsite))
	mux.HandleFunc("/api/rules/url-rule", s.requirePIN(s.handleRuleURLRule))
	mux.HandleFunc("/api/rules/examinator", s.requirePIN(s.handleRuleExaminator))
	mux.HandleFunc("/api/examinator", s.handleExaminatorStatus)
	mux.HandleFunc("/api/examinator/ping", s.handleExaminatorPing)
	mux.HandleFunc("/api/examinator/pin-unlock", s.handleExaminatorPinUnlock)
	mux.HandleFunc("/api/aislist", s.handleAISList)
	mux.HandleFunc("/api/aislist/refresh", s.requirePIN(s.handleAISListRefresh))
	mux.HandleFunc("/api/aislist/exempt", s.requirePIN(s.handleAISListExempt))
	mux.HandleFunc("/api/", s.handleAPINotFound)

	var staticHandler http.Handler
	if s.webFS != nil {
		staticHandler = http.FileServer(http.FS(s.webFS))
	} else {
		staticHandler = http.NotFoundHandler()
	}
	mux.Handle("/", staticHandler)

	return s.remoteAllowlistMiddleware(mux)
}

func (s *Server) remoteAllowlistMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Never trust X-Forwarded-For or X-Real-IP; use TCP RemoteAddr exclusively.
		if !network.IsAllowedRemoteAddr(r.RemoteAddr, s.cfg.AllowLAN) {
			writeJSON(w, http.StatusForbidden, model.ErrorResponse{
				Error: "Access denied: Tailscale or loopback connection required",
			})
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) requirePIN(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if s.cfg.PIN != "" && !s.isAuthenticated(r) {
			writeJSON(w, http.StatusUnauthorized, model.ErrorResponse{
				Error:       "PIN required",
				PinRequired: true,
			})
			return
		}
		next(w, r)
	}
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, model.ErrorResponse{Error: "Method not allowed"})
		return
	}
	writeJSON(w, http.StatusOK, model.HealthResponse{
		OK:      true,
		Version: model.Version,
	})
}

func (s *Server) handleStatus(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, model.ErrorResponse{Error: "Method not allowed"})
		return
	}
	writeJSON(w, http.StatusOK, s.tracker.Status(time.Now()))
}

func (s *Server) handleDays(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, model.ErrorResponse{Error: "Method not allowed"})
		return
	}
	dates := s.store.ListDates(time.Now())
	if dates == nil {
		dates = []string{}
	}
	writeJSON(w, http.StatusOK, model.DaysResponse{Dates: dates})
}

func (s *Server) handleSummary(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, model.ErrorResponse{Error: "Method not allowed"})
		return
	}
	dateStr := strings.TrimSpace(r.URL.Query().Get("date"))
	if dateStr == "" {
		dateStr = time.Now().Format("2006-01-02")
	} else if _, err := time.Parse("2006-01-02", dateStr); err != nil {
		writeJSON(w, http.StatusBadRequest, model.ErrorResponse{Error: "Invalid date format, expected YYYY-MM-DD"})
		return
	}

	wifiParam := strings.TrimSpace(r.URL.Query().Get("wifi_only"))
	wifiOnly := wifiParam == "1" || strings.EqualFold(wifiParam, "true")

	summary := s.store.BuildSummary(dateStr, wifiOnly)
	writeJSON(w, http.StatusOK, summary)
}

func (s *Server) handleExportCSV(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, model.ErrorResponse{Error: "Method not allowed"})
		return
	}
	dateStr := strings.TrimSpace(r.URL.Query().Get("date"))
	if dateStr == "" {
		dateStr = time.Now().Format("2006-01-02")
	} else if _, err := time.Parse("2006-01-02", dateStr); err != nil {
		writeJSON(w, http.StatusBadRequest, model.ErrorResponse{Error: "Invalid date format, expected YYYY-MM-DD"})
		return
	}

	csvData, err := s.store.ExportCSV(dateStr)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, model.ErrorResponse{Error: "Failed to generate CSV"})
		return
	}

	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="screentime-%s.csv"`, dateStr))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(csvData)
}

func (s *Server) handleBrowserHeartbeat(w http.ResponseWriter, r *http.Request) {
	if !network.IsLoopbackRemoteAddr(r.RemoteAddr) {
		writeJSON(w, http.StatusForbidden, model.ErrorResponse{
			Error: "Loopback access required for browser heartbeat",
		})
		return
	}

	origin := r.Header.Get("Origin")
	if isAllowedHeartbeatOrigin(origin) {
		w.Header().Set("Access-Control-Allow-Origin", origin)
		w.Header().Add("Vary", "Origin")
		w.Header().Set("Access-Control-Allow-Methods", "POST, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
	}

	if r.Method == http.MethodOptions {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, model.ErrorResponse{Error: "Method not allowed"})
		return
	}

	var req model.BrowserHeartbeatRequest
	dec := json.NewDecoder(io.LimitReader(r.Body, 16*1024))
	if err := dec.Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, model.ErrorResponse{Error: "Invalid JSON payload"})
		return
	}

	domain := s.tracker.RecordBrowserHeartbeat(req, time.Now())
	writeJSON(w, http.StatusOK, model.BrowserHeartbeatResponse{
		OK:     true,
		Domain: domain,
	})
}

func (s *Server) handleSettings(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		writeJSON(w, http.StatusOK, s.buildSettingsResponse())
	case http.MethodPost:
		var req model.UpdateSettingsRequest
		dec := json.NewDecoder(io.LimitReader(r.Body, 16*1024))
		if err := dec.Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, model.ErrorResponse{Error: "Invalid JSON payload"})
			return
		}
		if err := s.updater.UpdateSettings(req.AutoUpdate, req.UpdateURL); err != nil {
			writeJSON(w, http.StatusBadRequest, model.ErrorResponse{Error: err.Error()})
			return
		}

		s.mu.Lock()
		s.settings.AutoUpdate = req.AutoUpdate
		s.settings.UpdateURL = strings.TrimSpace(req.UpdateURL)
		toSave := s.settings
		s.mu.Unlock()

		if s.cfg.ConfigDir != "" {
			if err := config.Save(s.cfg.ConfigDir, toSave); err != nil {
				writeJSON(w, http.StatusInternalServerError, model.ErrorResponse{Error: fmt.Sprintf("Failed to save config: %v", err)})
				return
			}
		}
		if s.tracker != nil {
			s.tracker.SetAutoUpdate(req.AutoUpdate)
		}
		writeJSON(w, http.StatusOK, s.buildSettingsResponse())
	default:
		writeJSON(w, http.StatusMethodNotAllowed, model.ErrorResponse{Error: "Method not allowed"})
	}
}

func (s *Server) handleUpdateCheck(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, model.ErrorResponse{Error: "Method not allowed"})
		return
	}
	_ = s.updater.CheckNow(r.Context())
	writeJSON(w, http.StatusOK, s.buildSettingsResponse())
}

func (s *Server) handleUpdateApply(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, model.ErrorResponse{Error: "Method not allowed"})
		return
	}
	msg, err := s.updater.ApplyAvailable(r.Context())
	if err != nil {
		status := http.StatusInternalServerError
		if errors.Is(err, updater.ErrNoUpdateAvailable) || errors.Is(err, updater.ErrInvalidUpdateURL) {
			status = http.StatusBadRequest
		}
		writeJSON(w, status, model.ErrorResponse{Error: err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, model.ActionResponse{
		OK:      true,
		Message: msg,
	})
}

func (s *Server) buildSettingsResponse() model.SettingsResponse {
	st := s.updater.State()
	s.mu.RLock()
	interval := s.settings.UpdateIntervalHours
	s.mu.RUnlock()
	if interval < 1 {
		interval = 6
	}
	return model.SettingsResponse{
		Version:                 model.Version,
		InstallDir:              s.cfg.InstallDir,
		InstalledInProgramFiles: s.cfg.InstalledInProgramFiles,
		AutoUpdate:              st.AutoUpdate,
		UpdateURL:               st.UpdateURL,
		UpdateIntervalHours:     interval,
		UpdateState:             st,
	}
}

func (s *Server) handleRules(w http.ResponseWriter, r *http.Request) {
	isLoopback := network.IsLoopbackRemoteAddr(r.RemoteAddr)
	if isLoopback {
		origin := r.Header.Get("Origin")
		if isAllowedHeartbeatOrigin(origin) {
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Add("Vary", "Origin")
			w.Header().Set("Access-Control-Allow-Methods", "GET, OPTIONS")
			w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
		}
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
	}

	switch r.Method {
	case http.MethodGet:
		// EXEMPT from PIN ONLY for loopback; remote callers require PIN when enabled.
		if !isLoopback && s.cfg.PIN != "" && !s.isAuthenticated(r) {
			writeJSON(w, http.StatusUnauthorized, model.ErrorResponse{
				Error:       "PIN required",
				PinRequired: true,
			})
			return
		}
		writeJSON(w, http.StatusOK, s.buildRulesResponse(time.Now()))

	case http.MethodPost:
		if s.cfg.PIN != "" && !s.isAuthenticated(r) {
			writeJSON(w, http.StatusUnauthorized, model.ErrorResponse{
				Error:       "PIN required",
				PinRequired: true,
			})
			return
		}
		if s.rules == nil {
			writeJSON(w, http.StatusInternalServerError, model.ErrorResponse{Error: "Rules manager unavailable"})
			return
		}
		var req model.UpdateRulesRequest
		dec := json.NewDecoder(io.LimitReader(r.Body, 32*1024))
		if err := dec.Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, model.ErrorResponse{Error: "Invalid JSON payload"})
			return
		}
		if err := s.rules.UpdateRules(req, time.Now()); err != nil {
			writeJSON(w, http.StatusBadRequest, model.ErrorResponse{Error: err.Error()})
			return
		}
		if req.BlockYouTubeAISlop != nil && *req.BlockYouTubeAISlop && s.aislist != nil {
			s.aislist.TriggerBackgroundRefreshIfStale(context.Background())
		}
		writeJSON(w, http.StatusOK, s.buildRulesResponse(time.Now()))

	default:
		writeJSON(w, http.StatusMethodNotAllowed, model.ErrorResponse{Error: "Method not allowed"})
	}
}

func (s *Server) handleRuleAppLimit(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, model.ErrorResponse{Error: "Method not allowed"})
		return
	}
	if s.rules == nil {
		writeJSON(w, http.StatusInternalServerError, model.ErrorResponse{Error: "Rules manager unavailable"})
		return
	}
	var req model.AppLimitActionRequest
	dec := json.NewDecoder(io.LimitReader(r.Body, 16*1024))
	if err := dec.Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, model.ErrorResponse{Error: "Invalid JSON payload"})
		return
	}
	now := time.Now()
	if err := s.rules.ApplyAppLimitAction(req, now); err != nil {
		writeJSON(w, http.StatusBadRequest, model.ErrorResponse{Error: err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, s.buildRulesResponse(now))
}

func (s *Server) handleRuleWebsite(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, model.ErrorResponse{Error: "Method not allowed"})
		return
	}
	if s.rules == nil {
		writeJSON(w, http.StatusInternalServerError, model.ErrorResponse{Error: "Rules manager unavailable"})
		return
	}
	var req model.WebsiteRuleRequest
	dec := json.NewDecoder(io.LimitReader(r.Body, 16*1024))
	if err := dec.Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, model.ErrorResponse{Error: "Invalid JSON payload"})
		return
	}
	now := time.Now()
	if err := s.rules.ApplyWebsiteAction(req, now); err != nil {
		writeJSON(w, http.StatusBadRequest, model.ErrorResponse{Error: err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, s.buildRulesResponse(now))
}

func (s *Server) handleRuleURLRule(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, model.ErrorResponse{Error: "Method not allowed"})
		return
	}
	if s.rules == nil {
		writeJSON(w, http.StatusInternalServerError, model.ErrorResponse{Error: "Rules manager unavailable"})
		return
	}
	var req model.URLRuleActionRequest
	dec := json.NewDecoder(io.LimitReader(r.Body, 16*1024))
	if err := dec.Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, model.ErrorResponse{Error: "Invalid JSON payload"})
		return
	}
	now := time.Now()
	if err := s.rules.ApplyURLRuleAction(req, now); err != nil {
		writeJSON(w, http.StatusBadRequest, model.ErrorResponse{Error: err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, s.buildRulesResponse(now))
}

func (s *Server) handleRuleExaminator(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, model.ErrorResponse{Error: "Method not allowed"})
		return
	}
	if s.rules == nil {
		writeJSON(w, http.StatusInternalServerError, model.ErrorResponse{Error: "Rules manager unavailable"})
		return
	}
	var req model.ExaminatorActionRequest
	dec := json.NewDecoder(io.LimitReader(r.Body, 32*1024))
	if err := dec.Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, model.ErrorResponse{Error: "Invalid JSON payload"})
		return
	}
	now := time.Now()
	if err := s.rules.ApplyExaminatorAction(req, now); err != nil {
		writeJSON(w, http.StatusBadRequest, model.ErrorResponse{Error: err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, s.buildRulesResponse(now))
}

func (s *Server) handleExaminatorStatus(w http.ResponseWriter, r *http.Request) {
	isLoopback := network.IsLoopbackRemoteAddr(r.RemoteAddr)
	if isLoopback {
		origin := r.Header.Get("Origin")
		if isAllowedHeartbeatOrigin(origin) {
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Add("Vary", "Origin")
			w.Header().Set("Access-Control-Allow-Methods", "GET, OPTIONS")
			w.Header().Set("Access-Control-Allow-Headers", "Content-Type, X-Examinator-Secret, Authorization")
		}
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
	}
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, model.ErrorResponse{Error: "Method not allowed"})
		return
	}
	if !isLoopback && s.cfg.PIN != "" && !s.isAuthenticated(r) {
		writeJSON(w, http.StatusUnauthorized, model.ErrorResponse{
			Error:       "PIN required",
			PinRequired: true,
		})
		return
	}
	if s.rules == nil {
		writeJSON(w, http.StatusInternalServerError, model.ErrorResponse{Error: "Rules manager unavailable"})
		return
	}
	now := time.Now()
	writeJSON(w, http.StatusOK, s.rules.BuildExaminatorStatus(s.todayUsedSecondsMap(now), now))
}

func (s *Server) handleExaminatorPing(w http.ResponseWriter, r *http.Request) {
	isLoopback := network.IsLoopbackRemoteAddr(r.RemoteAddr)
	if isLoopback {
		origin := r.Header.Get("Origin")
		if isAllowedHeartbeatOrigin(origin) {
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Add("Vary", "Origin")
			w.Header().Set("Access-Control-Allow-Methods", "POST, OPTIONS")
			w.Header().Set("Access-Control-Allow-Headers", "Content-Type, X-Examinator-Secret, Authorization")
		}
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
	}
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, model.ErrorResponse{Error: "Method not allowed"})
		return
	}
	if s.rules == nil {
		writeJSON(w, http.StatusInternalServerError, model.ErrorResponse{Error: "Rules manager unavailable"})
		return
	}

	var req model.ExaminatorPingRequest
	dec := json.NewDecoder(io.LimitReader(r.Body, 32*1024))
	if err := dec.Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, model.ErrorResponse{Error: "Invalid JSON payload"})
		return
	}

	providedSecret := extractExaminatorSecret(r, req.Secret)
	if s.rules.HasExaminatorWebhookSecret() {
		if !s.rules.VerifyExaminatorSecret(providedSecret) {
			writeJSON(w, http.StatusUnauthorized, model.ErrorResponse{
				Error: "Invalid or missing Examinator webhook secret",
			})
			return
		}
	} else if !isLoopback && s.cfg.PIN != "" && !s.isAuthenticated(r) {
		writeJSON(w, http.StatusUnauthorized, model.ErrorResponse{
			Error:       "PIN required",
			PinRequired: true,
		})
		return
	}

	now := time.Now()
	resp, err := s.rules.ApplyExaminatorPing(req, s.todayUsedSecondsMap(now), now)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, model.ErrorResponse{Error: err.Error()})
		return
	}
	if s.tracker != nil {
		s.tracker.NotifyExaminatorPing(resp)
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) handleExaminatorPinUnlock(w http.ResponseWriter, r *http.Request) {
	isLoopback := network.IsLoopbackRemoteAddr(r.RemoteAddr)
	if isLoopback {
		origin := r.Header.Get("Origin")
		if isAllowedHeartbeatOrigin(origin) {
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Add("Vary", "Origin")
			w.Header().Set("Access-Control-Allow-Methods", "POST, OPTIONS")
			w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
		}
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
	}
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, model.ErrorResponse{Error: "Method not allowed"})
		return
	}
	if s.rules == nil {
		writeJSON(w, http.StatusInternalServerError, model.ErrorResponse{Error: "Rules manager unavailable"})
		return
	}
	if s.cfg.PIN == "" {
		writeJSON(w, http.StatusBadRequest, model.ErrorResponse{
			Error: "Set a ScreenTime Portal PIN first before using PIN unlock",
		})
		return
	}

	var req model.ExaminatorPinUnlockRequest
	dec := json.NewDecoder(io.LimitReader(r.Body, 4*1024))
	if err := dec.Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, model.ErrorResponse{Error: "Invalid JSON payload"})
		return
	}

	expectedHash := sha256.Sum256([]byte(s.cfg.PIN))
	submittedHash := sha256.Sum256([]byte(req.Pin))
	if subtle.ConstantTimeCompare(expectedHash[:], submittedHash[:]) != 1 {
		writeJSON(w, http.StatusUnauthorized, model.ErrorResponse{Error: "Invalid PIN", PinRequired: true})
		return
	}

	mins := req.Minutes
	if mins <= 0 {
		mins = 30
	}
	if mins > 180 {
		mins = 180
	}
	now := time.Now()
	if err := s.rules.ApplyExaminatorAction(model.ExaminatorActionRequest{
		Action:            "unlock_temp",
		TempUnlockMinutes: &mins,
	}, now); err != nil {
		writeJSON(w, http.StatusBadRequest, model.ErrorResponse{Error: err.Error()})
		return
	}

	st := s.rules.BuildExaminatorStatus(s.todayUsedSecondsMap(now), now)
	writeJSON(w, http.StatusOK, model.ExaminatorPinUnlockResponse{
		OK:              true,
		Minutes:         mins,
		TempUnlockUntil: st.TempUnlockUntil,
		Message:         fmt.Sprintf("Unlocked for %d minutes.", mins),
		Examinator:      st,
	})
}

func extractExaminatorSecret(r *http.Request, bodySecret string) string {
	if h := strings.TrimSpace(r.Header.Get("X-Examinator-Secret")); h != "" {
		return h
	}
	auth := strings.TrimSpace(r.Header.Get("Authorization"))
	if len(auth) > 7 && strings.EqualFold(auth[:7], "Bearer ") {
		return strings.TrimSpace(auth[7:])
	}
	return strings.TrimSpace(bodySecret)
}

func (s *Server) handleAISList(w http.ResponseWriter, r *http.Request) {
	isLoopback := network.IsLoopbackRemoteAddr(r.RemoteAddr)
	if isLoopback {
		origin := r.Header.Get("Origin")
		if isAllowedHeartbeatOrigin(origin) {
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Add("Vary", "Origin")
			w.Header().Set("Access-Control-Allow-Methods", "GET, OPTIONS")
			w.Header().Set("Access-Control-Allow-Headers", "Content-Type, If-None-Match")
		}
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
	}
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, model.ErrorResponse{Error: "Method not allowed"})
		return
	}
	if !isLoopback && s.cfg.PIN != "" && !s.isAuthenticated(r) {
		writeJSON(w, http.StatusUnauthorized, model.ErrorResponse{
			Error:       "PIN required",
			PinRequired: true,
		})
		return
	}
	if s.aislist == nil {
		writeJSON(w, http.StatusServiceUnavailable, model.ErrorResponse{Error: "AiSList manager unavailable"})
		return
	}

	payload := s.aislist.Payload()
	etag := `"` + payload.Version + `"`
	if payload.Version != "" && strings.TrimSpace(r.Header.Get("If-None-Match")) == etag {
		w.Header().Set("ETag", etag)
		w.WriteHeader(http.StatusNotModified)
		return
	}
	w.Header().Set("ETag", etag)
	writeJSON(w, http.StatusOK, payload)
}

func (s *Server) handleAISListRefresh(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, model.ErrorResponse{Error: "Method not allowed"})
		return
	}
	if s.aislist == nil {
		writeJSON(w, http.StatusServiceUnavailable, model.ErrorResponse{Error: "AiSList manager unavailable"})
		return
	}
	if _, err := s.aislist.Refresh(r.Context()); err != nil {
		writeJSON(w, http.StatusBadGateway, model.ErrorResponse{Error: err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, s.buildRulesResponse(time.Now()))
}

func (s *Server) handleAISListExempt(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, model.ErrorResponse{Error: "Method not allowed"})
		return
	}
	if s.rules == nil {
		writeJSON(w, http.StatusInternalServerError, model.ErrorResponse{Error: "Rules manager unavailable"})
		return
	}
	var req model.AISListChannelRequest
	dec := json.NewDecoder(io.LimitReader(r.Body, 16*1024))
	if err := dec.Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, model.ErrorResponse{Error: "Invalid JSON payload"})
		return
	}
	now := time.Now()
	if err := s.rules.ApplyAISListExemptAction(req, now); err != nil {
		writeJSON(w, http.StatusBadRequest, model.ErrorResponse{Error: err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, s.buildRulesResponse(now))
}

func (s *Server) todayUsedSecondsMap(now time.Time) map[string]int {
	usedMap := make(map[string]int)
	if s.store != nil {
		sum := s.store.BuildSummary(now.Format("2006-01-02"), false)
		for _, a := range sum.Apps {
			usedMap[a.Name] = a.Seconds
		}
	}
	return usedMap
}

func (s *Server) buildRulesResponse(now time.Time) model.RulesResponse {
	if s.rules == nil {
		resp := model.RulesResponse{
			EnforcementEnabled:    true,
			WebsiteMode:           rules.WebsiteModeBlocklist,
			BlockedDomains:        []string{},
			AllowedDomains:        []string{},
			AISListExemptChannels: []string{},
			URLRules:              []model.URLRule{},
			AppLimits:             []model.AppLimitStatus{},
			UpdatedAt:             now.UTC(),
		}
		if s.aislist != nil {
			st := s.aislist.Status(false)
			resp.AiSListStatus = &st
		}
		return resp
	}
	usedMap := s.todayUsedSecondsMap(now)
	resp := s.rules.BuildResponse(usedMap, now)
	if s.aislist != nil {
		st := s.aislist.Status(resp.BlockYouTubeAISlop)
		resp.AiSListStatus = &st
	}
	return resp
}

func isAllowedHeartbeatOrigin(origin string) bool {
	if origin == "" {
		return false
	}
	return strings.HasPrefix(origin, "chrome-extension://") ||
		strings.HasPrefix(origin, "moz-extension://") ||
		origin == "http://localhost" ||
		strings.HasPrefix(origin, "http://localhost:") ||
		origin == "http://127.0.0.1" ||
		strings.HasPrefix(origin, "http://127.0.0.1:")
}

func (s *Server) handleAuthCheck(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, model.ErrorResponse{Error: "Method not allowed"})
		return
	}
	pinRequired := s.cfg.PIN != ""
	authenticated := !pinRequired || s.isAuthenticated(r)
	writeJSON(w, http.StatusOK, model.AuthCheckResponse{
		PinRequired:   pinRequired,
		Authenticated: authenticated,
	})
}

func (s *Server) handleAuthLogin(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, model.ErrorResponse{Error: "Method not allowed"})
		return
	}
	if s.cfg.PIN == "" {
		writeJSON(w, http.StatusOK, model.AuthLoginResponse{OK: true})
		return
	}

	var req model.AuthLoginRequest
	dec := json.NewDecoder(io.LimitReader(r.Body, 4*1024))
	if err := dec.Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, model.ErrorResponse{Error: "Invalid JSON payload"})
		return
	}

	// Hash both PINs so subtle.ConstantTimeCompare always operates on equal-length 32-byte digests.
	expectedHash := sha256.Sum256([]byte(s.cfg.PIN))
	submittedHash := sha256.Sum256([]byte(req.Pin))
	if subtle.ConstantTimeCompare(expectedHash[:], submittedHash[:]) != 1 {
		writeJSON(w, http.StatusUnauthorized, model.ErrorResponse{Error: "Invalid PIN"})
		return
	}

	token := s.signSessionToken(time.Now().Add(7 * 24 * time.Hour))
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    token,
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   7 * 86400,
	})
	writeJSON(w, http.StatusOK, model.AuthLoginResponse{OK: true})
}

func (s *Server) handleAuthLogout(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, model.ErrorResponse{Error: "Method not allowed"})
		return
	}
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   -1,
		Expires:  time.Unix(0, 0),
	})
	writeJSON(w, http.StatusOK, model.AuthLoginResponse{OK: true})
}

func (s *Server) handleAPINotFound(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusNotFound, model.ErrorResponse{Error: "Not found"})
}

func (s *Server) signSessionToken(expiresAt time.Time) string {
	expStr := strconv.FormatInt(expiresAt.Unix(), 10)
	mac := hmac.New(sha256.New, s.hmacSecret)
	_, _ = mac.Write([]byte(expStr))
	sig := hex.EncodeToString(mac.Sum(nil))
	return expStr + "." + sig
}

func (s *Server) isAuthenticated(r *http.Request) bool {
	c, err := r.Cookie(sessionCookieName)
	if err != nil || c.Value == "" {
		return false
	}
	parts := strings.SplitN(c.Value, ".", 2)
	if len(parts) != 2 {
		return false
	}
	expUnix, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil || time.Now().Unix() > expUnix {
		return false
	}
	gotSig, err := hex.DecodeString(parts[1])
	if err != nil {
		return false
	}
	mac := hmac.New(sha256.New, s.hmacSecret)
	_, _ = mac.Write([]byte(parts[0]))
	wantSig := mac.Sum(nil)
	return hmac.Equal(gotSig, wantSig)
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}
