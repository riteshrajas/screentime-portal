package updater

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"screentime-portal/internal/config"
)

func TestValidateUpdateURL(t *testing.T) {
	valid := []string{
		"",
		"https://github.com/org/repo/releases/latest",
		"https://updates.example.com/manifest.json",
		"http://localhost:8080/update.json",
		"http://127.0.0.1:9000/update.json",
		"http://[::1]:8080/update.json",
		"http://100.64.1.2:8080/update.json",
		"http://100.120.5.4:8080/update.json",
		"http://[fd7a:115c:a1e0::1]:8080/update.json",
		"http://brother-pc.tail1234.ts.net:8080/update.json",
	}
	for _, u := range valid {
		if err := ValidateUpdateURL(u); err != nil {
			t.Errorf("ValidateUpdateURL(%q) returned unexpected error: %v", u, err)
		}
	}

	invalid := []string{
		"http://insecure.example.com/update.json",
		"http://192.168.1.50:8080/update.json",
		"http://8.8.8.8/update.json",
		"ftp://example.com/update.json",
		"not-a-url",
	}
	for _, u := range invalid {
		if err := ValidateUpdateURL(u); err == nil {
			t.Errorf("ValidateUpdateURL(%q) succeeded, expected rejection", u)
		}
	}
}

func TestCompareVersions(t *testing.T) {
	if CompareVersions("1.2.0", "1.1.0") != 1 {
		t.Fatalf("expected 1.2.0 > 1.1.0")
	}
	if CompareVersions("v1.1.0", "1.1.0") != 0 {
		t.Fatalf("expected v1.1.0 == 1.1.0")
	}
	if CompareVersions("1.0.9", "1.1.0") != -1 {
		t.Fatalf("expected 1.0.9 < 1.1.0")
	}
	if CompareVersions("1.1.0-rc1", "1.1.0") != -1 {
		t.Fatalf("expected 1.1.0-rc1 < 1.1.0")
	}
}

func TestCheckDownloadVerifyAndApplySimpleAndGitHub(t *testing.T) {
	fakePE := append([]byte("MZ"), make([]byte, 256)...)
	sum := sha256.Sum256(fakePE)
	shaHex := hex.EncodeToString(sum[:])

	var serverURL string
	mux := http.NewServeMux()
	mux.HandleFunc("/ScreenTimePortal.exe", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(fakePE)
	})
	mux.HandleFunc("/bad-pe.exe", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("not-a-pe-executable"))
	})
	mux.HandleFunc("/simple.json", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"version": "1.2.0",
			"url":     serverURL + "/ScreenTimePortal.exe",
			"sha256":  shaHex,
			"notes":   "Bug fixes",
		})
	})
	mux.HandleFunc("/github.json", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"tag_name": "v1.3.0",
			"body":     "GitHub release notes",
			"assets": []map[string]string{
				{"name": "checksums.txt", "browser_download_url": serverURL + "/checksums.txt"},
				{"name": "ScreenTimePortal.exe", "browser_download_url": serverURL + "/ScreenTimePortal.exe"},
			},
		})
	})

	ts := httptest.NewServer(mux)
	defer ts.Close()
	serverURL = ts.URL

	targetDir := t.TempDir()
	targetExe := filepath.Join(targetDir, "ScreenTimePortal.exe")
	if err := os.WriteFile(targetExe, []byte("old-binary"), 0o755); err != nil {
		t.Fatalf("write targetExe: %v", err)
	}

	restarted := false
	upd := New("1.1.0", config.Settings{
		AutoUpdate:          true,
		UpdateURL:           serverURL + "/simple.json",
		UpdateIntervalHours: 6,
	}, targetExe, func() { restarted = true }, nil)

	st := upd.CheckNow(context.Background())
	if st.Status != StatusUpdateAvailable || !st.UpdateAvailable || st.LatestVersion != "1.2.0" {
		t.Fatalf("unexpected simple CheckNow state: %+v", st)
	}

	msg, err := upd.ApplyAvailable(context.Background())
	if err != nil {
		t.Fatalf("ApplyAvailable: %v", err)
	}
	if !restarted || !strings.Contains(msg, "1.2.0") {
		t.Fatalf("expected restart and version message, got restarted=%v msg=%q", restarted, msg)
	}
	gotData, err := os.ReadFile(targetExe)
	if err != nil || len(gotData) != len(fakePE) || gotData[0] != 'M' || gotData[1] != 'Z' {
		t.Fatalf("expected updated PE binary at %s", targetExe)
	}
	if _, err := os.Stat(targetExe + ".old"); err != nil {
		t.Fatalf("expected .old backup before cleanup: %v", err)
	}
	cleanupOldAtPath(targetExe)
	if _, err := os.Stat(targetExe + ".old"); !os.IsNotExist(err) {
		t.Fatalf("expected .old backup removed by cleanup")
	}

	// Verify PE MZ header check & SHA-256 rejection
	if _, err := upd.DownloadAndVerify(context.Background(), serverURL+"/bad-pe.exe", "", true); err == nil {
		t.Fatalf("expected PE header verification failure")
	}
	if _, err := upd.DownloadAndVerify(context.Background(), serverURL+"/ScreenTimePortal.exe", strings.Repeat("0", 64), true); err == nil {
		t.Fatalf("expected SHA-256 verification failure")
	}

	// GitHub Releases format
	if err := upd.UpdateSettings(true, serverURL+"/github.json"); err != nil {
		t.Fatalf("UpdateSettings github: %v", err)
	}
	stGH := upd.CheckNow(context.Background())
	if stGH.Status != StatusUpdateAvailable || stGH.LatestVersion != "1.3.0" || !strings.HasSuffix(stGH.DownloadURL, "/ScreenTimePortal.exe") {
		t.Fatalf("unexpected GitHub CheckNow state: %+v", stGH)
	}

	// Unconfigured URL
	if err := upd.UpdateSettings(false, ""); err != nil {
		t.Fatalf("UpdateSettings empty: %v", err)
	}
	stEmpty := upd.CheckNow(context.Background())
	if stEmpty.Status != StatusUnconfigured || stEmpty.UpdateAvailable {
		t.Fatalf("expected unconfigured state, got %+v", stEmpty)
	}

	// Check invalid URL via UpdateSettings
	if err := upd.UpdateSettings(true, fmt.Sprintf("http://public.example.org/u.json")); err == nil {
		t.Fatalf("expected error on public http update URL")
	}
}
