package rules

import (
	"path/filepath"
	"testing"
	"time"

	"screentime-portal/internal/model"
)

func TestExaminatorPingCapRolloverAndIdempotency(t *testing.T) {
	rulesPath := filepath.Join(t.TempDir(), "rules.json")
	mgr, err := NewManager(rulesPath)
	if err != nil {
		t.Fatalf("NewManager: %v", err)
	}

	day1 := time.Date(2026, 12, 15, 10, 0, 0, 0, time.Local)
	enableTrue := true
	if err := mgr.ApplyExaminatorAction(model.ExaminatorActionRequest{
		Action:  "configure",
		Enabled: &enableTrue,
	}, day1); err != nil {
		t.Fatalf("configure enable: %v", err)
	}

	// Initially locked with 0 questions / 0 earned minutes.
	st0 := mgr.BuildExaminatorStatus(map[string]int{"Roblox": 60, "Examinator": 300}, day1)
	if !st0.Enabled || !st0.Locked || st0.EarnedMinutes != 0 || st0.UsedSeconds != 60 {
		t.Fatalf("unexpected initial examinator status: %+v", st0)
	}

	// Ping 1: 3 correct questions -> 180 minutes (3 hours)
	q3 := 3
	resp1, err := mgr.ApplyExaminatorPing(model.ExaminatorPingRequest{
		Event:            "quiz_completed",
		QuestionsCorrect: &q3,
		TotalQuestions:   5,
		SessionID:        "sess-1",
		Message:          "Round 1 complete",
	}, map[string]int{"Roblox": 60 * 60, "Examinator": 600}, day1)
	if err != nil {
		t.Fatalf("ping 1: %v", err)
	}
	if resp1.Duplicate || resp1.QuestionsAdded != 3 || resp1.MinutesAdded != 180 {
		t.Fatalf("unexpected ping 1 resp: %+v", resp1)
	}
	if resp1.Examinator.Locked || resp1.Examinator.RemainingSeconds != 120*60 {
		t.Fatalf("expected unlocked with 120m remaining, got %+v", resp1.Examinator)
	}

	// Duplicate retry with same session_id is ignored safely
	respDup, err := mgr.ApplyExaminatorPing(model.ExaminatorPingRequest{
		QuestionsCorrect: &q3,
		SessionID:        "sess-1",
	}, map[string]int{"Roblox": 60 * 60}, day1)
	if err != nil {
		t.Fatalf("ping dup: %v", err)
	}
	if !respDup.Duplicate || respDup.Examinator.EarnedMinutes != 180 {
		t.Fatalf("expected duplicate ignored, got %+v", respDup)
	}

	// Ping 2: 4 more correct questions -> capped at 5 questions / 300 min (5 hrs)
	q4 := 4
	resp2, err := mgr.ApplyExaminatorPing(model.ExaminatorPingRequest{
		Event:            "quiz_completed",
		QuestionsCorrect: &q4,
		SessionID:        "sess-2",
	}, map[string]int{"Roblox": 60 * 60}, day1)
	if err != nil {
		t.Fatalf("ping 2: %v", err)
	}
	if resp2.QuestionsAdded != 2 || resp2.MinutesAdded != 120 || resp2.Examinator.EarnedMinutes != 300 || resp2.Examinator.QuestionsEarned != 5 {
		t.Fatalf("expected cap at 5 questions / 300m, got %+v", resp2)
	}

	// Using all 300m locks again
	stUsed := mgr.BuildExaminatorStatus(map[string]int{"Roblox": 300 * 60, "Examinator": 900}, day1)
	if !stUsed.Locked || stUsed.RemainingSeconds != 0 {
		t.Fatalf("expected locked after 300m non-exempt use, got %+v", stUsed)
	}

	// Reload from disk preserves today's earned allowance
	mgr2, err := NewManager(rulesPath)
	if err != nil {
		t.Fatalf("reload NewManager: %v", err)
	}
	stReload := mgr2.BuildExaminatorStatus(nil, day1)
	if stReload.QuestionsEarned != 5 || stReload.EarnedMinutes != 300 {
		t.Fatalf("expected persisted 5q/300m, got %+v", stReload)
	}

	// Midnight rollover resets earned allowance to 0
	day2 := day1.Add(24 * time.Hour)
	stNext := mgr2.BuildExaminatorStatus(nil, day2)
	if stNext.QuestionsEarned != 0 || stNext.EarnedMinutes != 0 || !stNext.Locked {
		t.Fatalf("expected midnight rollover to reset and lock, got %+v", stNext)
	}
}

func TestExaminatorSecretAndActions(t *testing.T) {
	mgr, err := NewManager(filepath.Join(t.TempDir(), "rules.json"))
	if err != nil {
		t.Fatalf("NewManager: %v", err)
	}
	now := time.Date(2026, 12, 15, 12, 0, 0, 0, time.Local)
	secret := "top-secret-key"
	enableTrue := true
	lockMode := ExaminatorLockScreen
	exURL := "http://localhost:3000"
	if err := mgr.ApplyExaminatorAction(model.ExaminatorActionRequest{
		Action:        "configure",
		Enabled:       &enableTrue,
		LockAction:    &lockMode,
		ExaminatorURL: &exURL,
		WebhookSecret: &secret,
	}, now); err != nil {
		t.Fatalf("configure: %v", err)
	}

	if !mgr.HasExaminatorWebhookSecret() || !mgr.VerifyExaminatorSecret("top-secret-key") || mgr.VerifyExaminatorSecret("wrong") {
		t.Fatalf("unexpected webhook secret verification")
	}

	if !mgr.IsExaminatorExempt("Google Chrome", "chrome.exe", "Examinator Quiz", "localhost", true, false) {
		t.Fatalf("expected localhost ExaminatorURL browser tab to be exempt")
	}
	if !mgr.IsExaminatorExempt("Google Chrome", "chrome.exe", "YouTube", "youtube.com", true, true) {
		t.Fatalf("expected browser with active extension to remain exempt from killing when ExaminatorURL is set")
	}

	// Grant +1 question and unlock_today
	q1 := 1
	if err := mgr.ApplyExaminatorAction(model.ExaminatorActionRequest{Action: "grant", Questions: &q1}, now); err != nil {
		t.Fatalf("grant: %v", err)
	}
	if err := mgr.ApplyExaminatorAction(model.ExaminatorActionRequest{Action: "unlock_today"}, now); err != nil {
		t.Fatalf("unlock_today: %v", err)
	}
	st := mgr.BuildExaminatorStatus(map[string]int{"Roblox": 500 * 60}, now)
	if st.Locked || !st.UnlockedToday || st.EarnedMinutes != 60 {
		t.Fatalf("unexpected unlocked status: %+v", st)
	}
}
