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
	if mgr.IsExaminatorExempt("Google Chrome", "chrome.exe", "YouTube", "youtube.com", true, true) {
		t.Fatalf("expected non-Examinator domain (youtube.com) to NOT be exempt even when extension is active")
	}
	if mgr.IsExaminatorExempt("Comet", "comet.exe", "Chess.com", "chess.com", true, true) {
		t.Fatalf("expected chess.com to NOT be exempt even when extension is active")
	}
	if !mgr.IsExaminatorExempt("Comet", "comet.exe", "New Tab", "", true, true) {
		t.Fatalf("expected blank browser tab to stay exempt only when lock-capable extension is active")
	}
	if mgr.IsExaminatorExempt("Comet", "comet.exe", "New Tab", "", true, false) {
		t.Fatalf("expected blank browser tab to NOT be exempt when lock-capable extension is inactive/outdated")
	}

	// 30-minute temporary PIN override unlocks immediately and re-locks after expiry
	mins30 := 30
	if err := mgr.ApplyExaminatorAction(model.ExaminatorActionRequest{
		Action:            "unlock_temp",
		TempUnlockMinutes: &mins30,
	}, now); err != nil {
		t.Fatalf("unlock_temp: %v", err)
	}
	stTemp := mgr.BuildExaminatorStatus(map[string]int{"Roblox": 500 * 60}, now.Add(5*time.Minute))
	if stTemp.Locked || stTemp.TempUnlockRemainingSeconds != 25*60 {
		t.Fatalf("expected temp unlocked with 25m remaining, got %+v", stTemp)
	}
	stExpired := mgr.BuildExaminatorStatus(map[string]int{"Roblox": 500 * 60}, now.Add(31*time.Minute))
	if !stExpired.Locked || stExpired.TempUnlockRemainingSeconds != 0 {
		t.Fatalf("expected re-locked after 30m override expiry, got %+v", stExpired)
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

func TestExaminatorTargetDateTomorrowRolloverAndTestPing(t *testing.T) {
	rulesPath := filepath.Join(t.TempDir(), "rules.json")
	mgr, err := NewManager(rulesPath)
	if err != nil {
		t.Fatalf("NewManager: %v", err)
	}

	day1 := time.Date(2026, 12, 16, 16, 0, 0, 0, time.Local)
	day2 := time.Date(2026, 12, 17, 9, 0, 0, 0, time.Local)
	tomorrowStr := "2026-12-17"

	enableTrue := true
	if err := mgr.ApplyExaminatorAction(model.ExaminatorActionRequest{
		Action:  "configure",
		Enabled: &enableTrue,
	}, day1); err != nil {
		t.Fatalf("configure enable: %v", err)
	}

	// 1. test_ping updates last_ping_at/last_event without changing any day's earned minutes.
	q0 := 0
	testResp, err := mgr.ApplyExaminatorPing(model.ExaminatorPingRequest{
		Event:            "test_ping",
		QuestionsCorrect: &q0,
		SessionID:        "test-2026-12-16-1",
		Message:          "Connection test from Examinator settings",
	}, nil, day1)
	if err != nil {
		t.Fatalf("test_ping: %v", err)
	}
	if !testResp.OK || testResp.MinutesAdded != 0 || testResp.Examinator.EarnedMinutes != 0 || testResp.Examinator.LastEvent != "test_ping" {
		t.Fatalf("unexpected test_ping response: %+v", testResp)
	}

	// 2. Regular quiz targeting tomorrow (2026-12-17) banks 4 questions (240m) without unlocking today.
	q4 := 4
	tomResp, err := mgr.ApplyExaminatorPing(model.ExaminatorPingRequest{
		Event:            "quiz_completed",
		TargetDate:       tomorrowStr,
		QuestionsCorrect: &q4,
		TotalQuestions:   5,
		Mode:             "add",
		SessionID:        "2026-12-16-v1",
		Message:          "Passed 4/5 questions",
	}, nil, day1)
	if err != nil {
		t.Fatalf("tomorrow ping: %v", err)
	}
	if tomResp.TargetDate != tomorrowStr || tomResp.MinutesAdded != 240 || tomResp.QuestionsAdded != 4 {
		t.Fatalf("unexpected tomorrow ping response: %+v", tomResp)
	}
	if !tomResp.Examinator.Locked || tomResp.Examinator.EarnedMinutes != 0 || tomResp.Examinator.RemainingSeconds != 0 {
		t.Fatalf("expected today to stay locked at 0m, got %+v", tomResp.Examinator)
	}
	if tomResp.Examinator.Tomorrow.Date != tomorrowStr || tomResp.Examinator.Tomorrow.QuestionsEarned != 4 || tomResp.Examinator.Tomorrow.EarnedMinutes != 240 {
		t.Fatalf("expected tomorrow bucket 4q/240m, got %+v", tomResp.Examinator.Tomorrow)
	}

	// 3. Duplicate (target_date, session_id) is deduplicated for tomorrow, while same session_id for today (makeup) is distinct.
	tomDup, err := mgr.ApplyExaminatorPing(model.ExaminatorPingRequest{
		Event:            "quiz_completed",
		TargetDate:       tomorrowStr,
		QuestionsCorrect: &q4,
		SessionID:        "2026-12-16-v1",
	}, nil, day1)
	if err != nil {
		t.Fatalf("tomorrow dup: %v", err)
	}
	if !tomDup.Duplicate || tomDup.Examinator.Tomorrow.EarnedMinutes != 240 {
		t.Fatalf("expected duplicate for tomorrow, got %+v", tomDup)
	}

	// 4. Makeup quiz targeting today unlocks today immediately (1 question = 60m) without altering tomorrow.
	q1 := 1
	makeupResp, err := mgr.ApplyExaminatorPing(model.ExaminatorPingRequest{
		Event:            "quiz_completed",
		TargetDate:       "2026-12-16",
		QuestionsCorrect: &q1,
		TotalQuestions:   5,
		SessionID:        "makeup-1",
		Message:          "Makeup quiz: passed 1/5 questions",
	}, nil, day1)
	if err != nil {
		t.Fatalf("makeup ping: %v", err)
	}
	if makeupResp.Examinator.Locked || makeupResp.Examinator.EarnedMinutes != 60 || makeupResp.Examinator.Tomorrow.EarnedMinutes != 240 {
		t.Fatalf("expected today=60m unlocked & tomorrow=240m, got %+v", makeupResp.Examinator)
	}

	// 5. mode: "max" on tomorrow with 5/5 bumps tomorrow to 300m.
	q5 := 5
	maxResp, err := mgr.ApplyExaminatorPing(model.ExaminatorPingRequest{
		Event:            "quiz_completed",
		TargetDate:       tomorrowStr,
		QuestionsCorrect: &q5,
		Mode:             "max",
		SessionID:        "2026-12-16-v2",
	}, nil, day1)
	if err != nil {
		t.Fatalf("tomorrow mode=max: %v", err)
	}
	if maxResp.Examinator.Tomorrow.QuestionsEarned != 5 || maxResp.Examinator.Tomorrow.EarnedMinutes != 300 {
		t.Fatalf("expected tomorrow bumped to 5q/300m, got %+v", maxResp.Examinator.Tomorrow)
	}

	// 6. Past target_date rejected.
	if _, err := mgr.ApplyExaminatorPing(model.ExaminatorPingRequest{
		TargetDate:       "2026-12-15",
		QuestionsCorrect: &q1,
	}, nil, day1); err == nil {
		t.Fatalf("expected error for past target_date")
	}

	// 7. Reload from disk and cross midnight to day2 (2026-12-17): banked 300m becomes today's active allowance!
	mgr2, err := NewManager(rulesPath)
	if err != nil {
		t.Fatalf("reload NewManager: %v", err)
	}
	stDay2 := mgr2.BuildExaminatorStatus(nil, day2)
	if stDay2.Date != tomorrowStr || stDay2.QuestionsEarned != 5 || stDay2.EarnedMinutes != 300 || stDay2.Locked {
		t.Fatalf("expected day2 to promote scheduled 5q/300m, got %+v", stDay2)
	}
	if stDay2.Tomorrow.Date != "2026-12-18" || stDay2.Tomorrow.EarnedMinutes != 0 {
		t.Fatalf("expected day2 tomorrow (2026-12-18) to be 0m, got %+v", stDay2.Tomorrow)
	}
}
