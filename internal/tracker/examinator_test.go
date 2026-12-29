package tracker

import (
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"screentime-portal/internal/model"
	"screentime-portal/internal/network"
	"screentime-portal/internal/rules"
	"screentime-portal/internal/store"
)

func TestExaminatorRemindersAndEnforcement(t *testing.T) {
	dir := t.TempDir()
	st, err := store.New(dir, "BROTHER-PC")
	if err != nil {
		t.Fatalf("store.New: %v", err)
	}
	rm, err := rules.NewManager(filepath.Join(dir, "rules.json"))
	if err != nil {
		t.Fatalf("rules.NewManager: %v", err)
	}

	now := time.Date(2026, 12, 15, 14, 0, 0, 0, time.Local)
	enableTrue := true
	remInterval := 30
	if err := rm.ApplyExaminatorAction(model.ExaminatorActionRequest{
		Action:                  "configure",
		Enabled:                 &enableTrue,
		ReminderIntervalMinutes: &remInterval,
	}, now); err != nil {
		t.Fatalf("configure examinator: %v", err)
	}

	var mu sync.Mutex
	var notices []string
	var closedApps []string
	var lockedCount int

	tr := New(Config{
		DeviceName: "BROTHER-PC",
		Rules:      rm,
		Notifier: func(title, message string) {
			mu.Lock()
			notices = append(notices, title+": "+message)
			mu.Unlock()
		},
	}, st, network.TailscaleInfo{})
	tr.closeAppFn = func(proc string) {
		mu.Lock()
		closedApps = append(closedApps, proc)
		mu.Unlock()
	}
	tr.lockScreenFn = func() {
		mu.Lock()
		lockedCount++
		mu.Unlock()
	}

	// 1. Exempt app (Examinator.exe) is NOT closed when 0 earned
	tr.enforceExaminatorIfNeeded(now, "Examinator.exe", "Examinator", "Examinator Quiz", "", false)
	mu.Lock()
	if len(closedApps) != 0 || len(notices) != 0 {
		mu.Unlock()
		t.Fatalf("expected Examinator.exe to stay open without notices, got closed=%v notices=%v", closedApps, notices)
	}
	mu.Unlock()

	// 2. Non-exempt app (RobloxPlayerBeta.exe) triggers reminder & closeAppFn
	tr.enforceExaminatorIfNeeded(now, "RobloxPlayerBeta.exe", "Roblox", "Roblox", "", false)
	time.Sleep(30 * time.Millisecond)
	mu.Lock()
	if len(closedApps) != 1 || closedApps[0] != "RobloxPlayerBeta.exe" {
		mu.Unlock()
		t.Fatalf("expected RobloxPlayerBeta.exe closed, got %v", closedApps)
	}
	if len(notices) != 1 || !strings.Contains(notices[0], "Screen Time Locked") {
		mu.Unlock()
		t.Fatalf("expected locked reminder notice, got %v", notices)
	}
	notices = nil
	mu.Unlock()

	// 3. Grant 1 question (60 min), use 55 min -> 5m milestone warning fires once
	q1 := 1
	pingResp, err := rm.ApplyExaminatorPing(model.ExaminatorPingRequest{
		QuestionsCorrect: &q1,
		SessionID:        "q1",
	}, nil, now)
	if err != nil {
		t.Fatalf("ping q1: %v", err)
	}
	tr.NotifyExaminatorPing(pingResp)

	st.RecordTick(store.TickInput{
		Now:         now,
		DurationSec: 55 * 60,
		ProcessName: "RobloxPlayerBeta.exe",
		AppName:     "Roblox",
		AppCategory: "Gaming",
	})

	tr.enforceExaminatorIfNeeded(now.Add(1*time.Minute), "RobloxPlayerBeta.exe", "Roblox", "Roblox", "", false)
	tr.enforceExaminatorIfNeeded(now.Add(2*time.Minute), "RobloxPlayerBeta.exe", "Roblox", "Roblox", "", false)

	mu.Lock()
	if len(notices) != 2 || !strings.Contains(notices[0], "Examinator Time Earned!") || !strings.Contains(notices[1], "5 min") {
		mu.Unlock()
		t.Fatalf("expected ping notice + single 5m warning, got %v", notices)
	}
	notices = nil
	mu.Unlock()

	// 4. Switch to lock_screen mode, exhaust remaining 5 min -> lockScreenFn triggers
	lockScreenMode := rules.ExaminatorLockScreen
	if err := rm.ApplyExaminatorAction(model.ExaminatorActionRequest{
		Action:     "configure",
		LockAction: &lockScreenMode,
	}, now); err != nil {
		t.Fatalf("switch lock_screen: %v", err)
	}
	st.RecordTick(store.TickInput{
		Now:         now,
		DurationSec: 5 * 60,
		ProcessName: "RobloxPlayerBeta.exe",
		AppName:     "Roblox",
		AppCategory: "Gaming",
	})
	tr.enforceExaminatorIfNeeded(now.Add(3*time.Minute), "RobloxPlayerBeta.exe", "Roblox", "Roblox", "", false)
	time.Sleep(30 * time.Millisecond)

	mu.Lock()
	if lockedCount != 1 {
		mu.Unlock()
		t.Fatalf("expected lockScreenFn called once, got %d", lockedCount)
	}
	notices = nil
	mu.Unlock()

	// 5. Future target_date and test_ping produce distinct notifications without claiming today's time changed.
	q4 := 4
	tomorrowStr := now.AddDate(0, 0, 1).Format("2006-01-02")
	tomResp, err := rm.ApplyExaminatorPing(model.ExaminatorPingRequest{
		Event:            "quiz_completed",
		TargetDate:       tomorrowStr,
		QuestionsCorrect: &q4,
		SessionID:        "tom-notif-1",
	}, nil, now)
	if err != nil {
		t.Fatalf("tomorrow ping: %v", err)
	}
	tr.NotifyExaminatorPing(tomResp)

	testResp, err := rm.ApplyExaminatorPing(model.ExaminatorPingRequest{
		Event:     "test_ping",
		SessionID: "test-notif-1",
		Message:   "Connection test OK",
	}, nil, now)
	if err != nil {
		t.Fatalf("test_ping: %v", err)
	}
	tr.NotifyExaminatorPing(testResp)

	mu.Lock()
	if len(notices) != 2 || !strings.Contains(notices[0], "Banked") || !strings.Contains(notices[0], tomorrowStr) || !strings.Contains(notices[1], "Examinator Connected") {
		mu.Unlock()
		t.Fatalf("unexpected future/test notifications: %v", notices)
	}
	mu.Unlock()

	// 6. Active outdated extension must NOT prevent locking Comet on chess.com when ExaminatorURL is set.
	exURL := "https://apex-core.tailbb544f.ts.net:10000/learner"
	if err := rm.ApplyExaminatorAction(model.ExaminatorActionRequest{
		Action:        "configure",
		ExaminatorURL: &exURL,
	}, now); err != nil {
		t.Fatalf("set examinator_url: %v", err)
	}
	tr.RecordBrowserHeartbeat(model.BrowserHeartbeatRequest{
		Domain:           "chess.com",
		Title:            "Chess.com",
		Browser:          "comet",
		Focused:          true,
		ExtensionVersion: "1.1.1",
	}, now.Add(10*time.Minute))
	lockedBefore := 0
	mu.Lock()
	lockedBefore = lockedCount
	mu.Unlock()
	tr.enforceExaminatorIfNeeded(now.Add(10*time.Minute), "comet.exe", "Comet", "Chess.com", "chess.com", true)
	time.Sleep(30 * time.Millisecond)
	mu.Lock()
	if lockedCount != lockedBefore+1 {
		mu.Unlock()
		t.Fatalf("expected lockScreenFn called for Comet (chess.com), got before=%d after=%d", lockedBefore, lockedCount)
	}
	mu.Unlock()
}
