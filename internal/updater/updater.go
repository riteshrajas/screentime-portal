package updater

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"screentime-portal/internal/config"
	"screentime-portal/internal/model"
	"screentime-portal/internal/network"
)

const (
	StatusIdle            = "idle"
	StatusChecking        = "checking"
	StatusUpToDate        = "up_to_date"
	StatusUpdateAvailable = "update_available"
	StatusUnconfigured    = "unconfigured"
	StatusDownloading     = "downloading"
	StatusApplied         = "applied"
	StatusError           = "error"

	maxManifestBytes = 2 * 1024 * 1024
	maxDownloadBytes = 64 * 1024 * 1024
)

var (
	// ErrNoUpdateAvailable is returned when ApplyAvailable is called with no pending update.
	ErrNoUpdateAvailable = errors.New("no update available")
	// ErrInvalidUpdateURL is returned when an update URL fails validation.
	ErrInvalidUpdateURL = errors.New("invalid update URL")
)

// ApplyFunc replaces targetExe with newExe and invokes onRestart.
type ApplyFunc func(targetExe, newExe string, onRestart func()) error

// Updater checks, downloads, verifies, and applies ScreenTime Portal updates.
type Updater struct {
	mu             sync.RWMutex
	currentVersion string
	autoUpdate     bool
	updateURL      string
	intervalHours  int
	targetExePath  string
	httpClient     *http.Client
	state          model.UpdateState
	expectedSHA256 string
	onRestart      func()
	onNotify       func(title, message string)
	applyFunc      ApplyFunc
}

type simpleManifest struct {
	Version string `json:"version"`
	URL     string `json:"url"`
	SHA256  string `json:"sha256"`
	Notes   string `json:"notes"`
}

type githubReleaseManifest struct {
	TagName string `json:"tag_name"`
	Body    string `json:"body"`
	Assets  []struct {
		Name               string `json:"name"`
		BrowserDownloadURL string `json:"browser_download_url"`
	} `json:"assets"`
}

// New constructs an Updater initialized from settings.
func New(currentVersion string, cfg config.Settings, targetExePath string, onRestart func(), onNotify func(title, message string)) *Updater {
	if currentVersion == "" {
		currentVersion = model.Version
	}
	if cfg.UpdateIntervalHours < 1 {
		cfg.UpdateIntervalHours = 6
	}
	if targetExePath == "" {
		if exe, err := os.Executable(); err == nil {
			targetExePath = exe
		}
	}

	uURL := strings.TrimSpace(cfg.UpdateURL)
	initStatus := StatusIdle
	initMsg := "Ready to check for updates"
	if uURL == "" {
		initStatus = StatusUnconfigured
		initMsg = "No update URL configured"
	}

	return &Updater{
		currentVersion: currentVersion,
		autoUpdate:     cfg.AutoUpdate,
		updateURL:      uURL,
		intervalHours:  cfg.UpdateIntervalHours,
		targetExePath:  targetExePath,
		httpClient: &http.Client{
			Timeout: 30 * time.Second,
		},
		state: model.UpdateState{
			CurrentVersion: currentVersion,
			AutoUpdate:     cfg.AutoUpdate,
			UpdateURL:      uURL,
			Status:         initStatus,
			Message:        initMsg,
		},
		onRestart: onRestart,
		onNotify:  onNotify,
		applyFunc: applyBinary,
	}
}

// ValidateUpdateURL allows "", https://..., or http:// ONLY when the host is
// loopback (localhost, 127.0.0.1, ::1), Tailscale (100.64.0.0/10, fd7a:115c:a1e0::/48),
// or *.ts.net. Public http:// URLs are rejected.
func ValidateUpdateURL(raw string) error {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil
	}
	u, err := url.Parse(trimmed)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrInvalidUpdateURL, err)
	}
	scheme := strings.ToLower(u.Scheme)
	host := strings.ToLower(strings.TrimSuffix(strings.TrimSpace(u.Hostname()), "."))
	if host == "" {
		return fmt.Errorf("%w: missing host", ErrInvalidUpdateURL)
	}
	switch scheme {
	case "https":
		return nil
	case "http":
		if host == "localhost" || host == "localhost.localdomain" || strings.HasSuffix(host, ".localhost") ||
			strings.HasSuffix(host, ".ts.net") {
			return nil
		}
		if addr, err := netip.ParseAddr(host); err == nil {
			addr = addr.Unmap()
			if addr.IsLoopback() || network.IsTailscaleAddr(addr) {
				return nil
			}
		}
		return fmt.Errorf("%w: insecure http:// is only allowed for loopback or Tailscale hosts", ErrInvalidUpdateURL)
	default:
		return fmt.Errorf("%w: unsupported scheme %q (use https://)", ErrInvalidUpdateURL, u.Scheme)
	}
}

// CompareVersions compares two semantic version strings (ignoring leading "v"),
// returning -1 if a < b, 0 if a == b, or 1 if a > b.
func CompareVersions(a, b string) int {
	pa := parseVersion(a)
	pb := parseVersion(b)
	maxLen := len(pa.nums)
	if len(pb.nums) > maxLen {
		maxLen = len(pb.nums)
	}
	for i := 0; i < maxLen; i++ {
		va, vb := 0, 0
		if i < len(pa.nums) {
			va = pa.nums[i]
		}
		if i < len(pb.nums) {
			vb = pb.nums[i]
		}
		if va < vb {
			return -1
		}
		if va > vb {
			return 1
		}
	}
	if pa.pre == pb.pre {
		return 0
	}
	if pa.pre == "" {
		return 1
	}
	if pb.pre == "" {
		return -1
	}
	if pa.pre < pb.pre {
		return -1
	}
	return 1
}

type parsedVersion struct {
	nums []int
	pre  string
}

func parseVersion(raw string) parsedVersion {
	s := strings.TrimSpace(raw)
	s = strings.TrimPrefix(s, "v")
	s = strings.TrimPrefix(s, "V")
	if idx := strings.IndexByte(s, '+'); idx >= 0 {
		s = s[:idx]
	}
	var pre string
	if idx := strings.IndexByte(s, '-'); idx >= 0 {
		pre = s[idx+1:]
		s = s[:idx]
	}
	parts := strings.Split(s, ".")
	nums := make([]int, 0, len(parts))
	for _, p := range parts {
		n, err := strconv.Atoi(strings.TrimSpace(p))
		if err != nil {
			n = 0
		}
		nums = append(nums, n)
	}
	return parsedVersion{nums: nums, pre: pre}
}

// State returns a snapshot of the updater's current UpdateState.
func (u *Updater) State() model.UpdateState {
	u.mu.RLock()
	defer u.mu.RUnlock()
	st := u.state
	st.CurrentVersion = u.currentVersion
	st.AutoUpdate = u.autoUpdate
	st.UpdateURL = u.updateURL
	return st
}

// UpdateSettings updates auto_update and update_url after validating updateURL.
func (u *Updater) UpdateSettings(autoUpdate bool, updateURL string) error {
	trimmed := strings.TrimSpace(updateURL)
	if err := ValidateUpdateURL(trimmed); err != nil {
		return err
	}

	u.mu.Lock()
	defer u.mu.Unlock()

	urlChanged := u.updateURL != trimmed
	u.autoUpdate = autoUpdate
	u.updateURL = trimmed
	u.state.AutoUpdate = autoUpdate
	u.state.UpdateURL = trimmed

	if trimmed == "" {
		u.state.Status = StatusUnconfigured
		u.state.Message = "No update URL configured"
		u.state.UpdateAvailable = false
		u.state.LatestVersion = ""
		u.state.DownloadURL = ""
		u.state.ReleaseNotes = ""
		u.expectedSHA256 = ""
	} else if urlChanged || u.state.Status == StatusUnconfigured {
		u.state.Status = StatusIdle
		u.state.Message = "Ready to check for updates"
		u.state.UpdateAvailable = false
		u.state.LatestVersion = ""
		u.state.DownloadURL = ""
		u.state.ReleaseNotes = ""
		u.expectedSHA256 = ""
	}
	return nil
}

// CheckNow immediately checks the configured update URL and updates State.
func (u *Updater) CheckNow(ctx context.Context) model.UpdateState {
	u.mu.Lock()
	uURL := u.updateURL
	curVer := u.currentVersion
	if uURL == "" {
		u.state.Status = StatusUnconfigured
		u.state.Message = "No update URL configured"
		u.state.UpdateAvailable = false
		u.state.LastCheckedAt = time.Now().UTC()
		st := u.snapshotLocked()
		u.mu.Unlock()
		return st
	}
	u.state.Status = StatusChecking
	u.state.Message = "Checking for updates..."
	u.mu.Unlock()

	setErr := func(msg string) model.UpdateState {
		u.mu.Lock()
		defer u.mu.Unlock()
		u.state.Status = StatusError
		u.state.Message = msg
		u.state.UpdateAvailable = false
		u.state.LastCheckedAt = time.Now().UTC()
		return u.snapshotLocked()
	}

	if err := ValidateUpdateURL(uURL); err != nil {
		return setErr(err.Error())
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, uURL, nil)
	if err != nil {
		return setErr(fmt.Sprintf("invalid update request: %v", err))
	}
	req.Header.Set("User-Agent", "ScreenTimePortal/"+curVer)
	req.Header.Set("Accept", "application/json")

	resp, err := u.httpClient.Do(req)
	if err != nil {
		return setErr(fmt.Sprintf("update check failed: %v", err))
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return setErr(fmt.Sprintf("update check returned HTTP %d", resp.StatusCode))
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxManifestBytes+1))
	if err != nil {
		return setErr(fmt.Sprintf("failed reading update manifest: %v", err))
	}
	if len(body) > maxManifestBytes {
		return setErr("update manifest exceeds maximum size")
	}

	latestVer, dlURL, sha, notes, err := parseManifest(body)
	if err != nil {
		return setErr(err.Error())
	}
	if dlURL != "" {
		if err := ValidateUpdateURL(dlURL); err != nil {
			return setErr(fmt.Sprintf("invalid release download URL: %v", err))
		}
	}

	u.mu.Lock()
	defer u.mu.Unlock()
	u.state.LatestVersion = latestVer
	u.state.DownloadURL = dlURL
	u.state.ReleaseNotes = notes
	u.state.LastCheckedAt = time.Now().UTC()
	u.expectedSHA256 = sha

	if CompareVersions(latestVer, curVer) > 0 {
		if dlURL == "" {
			u.state.Status = StatusError
			u.state.UpdateAvailable = false
			u.state.Message = "Update found, but no Windows .exe download URL was provided"
		} else {
			u.state.Status = StatusUpdateAvailable
			u.state.UpdateAvailable = true
			u.state.Message = fmt.Sprintf("Update available: v%s", strings.TrimPrefix(latestVer, "v"))
		}
	} else {
		u.state.Status = StatusUpToDate
		u.state.UpdateAvailable = false
		u.state.Message = fmt.Sprintf("Up to date (v%s)", strings.TrimPrefix(curVer, "v"))
	}

	return u.snapshotLocked()
}

func (u *Updater) snapshotLocked() model.UpdateState {
	st := u.state
	st.CurrentVersion = u.currentVersion
	st.AutoUpdate = u.autoUpdate
	st.UpdateURL = u.updateURL
	return st
}

func parseManifest(body []byte) (version, downloadURL, sha256Hex, notes string, err error) {
	var simple simpleManifest
	if err := json.Unmarshal(body, &simple); err == nil && strings.TrimSpace(simple.Version) != "" {
		return strings.TrimSpace(simple.Version), strings.TrimSpace(simple.URL), strings.TrimSpace(simple.SHA256), simple.Notes, nil
	}

	var gh githubReleaseManifest
	if err := json.Unmarshal(body, &gh); err == nil && strings.TrimSpace(gh.TagName) != "" {
		ver := strings.TrimPrefix(strings.TrimSpace(gh.TagName), "v")
		var picked string
		for _, asset := range gh.Assets {
			nameLow := strings.ToLower(strings.TrimSpace(asset.Name))
			if strings.HasSuffix(nameLow, ".exe") && strings.TrimSpace(asset.BrowserDownloadURL) != "" {
				if nameLow == "screentimeportal.exe" {
					picked = strings.TrimSpace(asset.BrowserDownloadURL)
					break
				}
				if picked == "" {
					picked = strings.TrimSpace(asset.BrowserDownloadURL)
				}
			}
		}
		return ver, picked, "", gh.Body, nil
	}

	return "", "", "", "", fmt.Errorf("unrecognized update manifest format")
}

// DownloadAndVerify downloads downloadURL (up to 64MB), verifies PE MZ header when
// requirePE is true, and verifies SHA-256 when expectedSHA256 is non-empty.
// The caller owns removing the returned temp file path on completion.
func (u *Updater) DownloadAndVerify(ctx context.Context, downloadURL, expectedSHA256 string, requirePE bool) (string, error) {
	if err := ValidateUpdateURL(downloadURL); err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, downloadURL, nil)
	if err != nil {
		return "", fmt.Errorf("create download request: %w", err)
	}
	req.Header.Set("User-Agent", "ScreenTimePortal/"+u.currentVersion)

	resp, err := u.httpClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("download update: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("download update returned HTTP %d", resp.StatusCode)
	}

	tmp, err := os.CreateTemp("", "screentime-update-*.exe")
	if err != nil {
		return "", fmt.Errorf("create temp download file: %w", err)
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()

	hasher := sha256.New()
	limited := io.LimitReader(resp.Body, maxDownloadBytes+1)

	// Read header first to verify MZ magic bytes cleanly when required.
	var first [2]byte
	nFirst, readErr := io.ReadFull(limited, first[:])
	if readErr != nil && !errors.Is(readErr, io.EOF) && !errors.Is(readErr, io.ErrUnexpectedEOF) {
		_ = tmp.Close()
		return "", fmt.Errorf("read update header: %w", readErr)
	}
	if nFirst == 0 {
		_ = tmp.Close()
		return "", fmt.Errorf("downloaded update is empty")
	}
	if requirePE && (nFirst < 2 || first[0] != 'M' || first[1] != 'Z') {
		_ = tmp.Close()
		return "", fmt.Errorf("downloaded file is not a valid Windows executable (missing MZ header)")
	}

	if _, err := tmp.Write(first[:nFirst]); err != nil {
		_ = tmp.Close()
		return "", fmt.Errorf("write update file: %w", err)
	}
	_, _ = hasher.Write(first[:nFirst])

	copied, err := io.Copy(io.MultiWriter(tmp, hasher), limited)
	if err != nil {
		_ = tmp.Close()
		return "", fmt.Errorf("write update body: %w", err)
	}
	total := int64(nFirst) + copied
	if total > maxDownloadBytes {
		_ = tmp.Close()
		return "", fmt.Errorf("downloaded update exceeds 64MB limit")
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return "", fmt.Errorf("sync update file: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return "", fmt.Errorf("close update file: %w", err)
	}

	if want := strings.TrimSpace(expectedSHA256); want != "" {
		got := hex.EncodeToString(hasher.Sum(nil))
		if !strings.EqualFold(got, want) {
			return "", fmt.Errorf("SHA-256 verification failed: got %s, want %s", got, want)
		}
	}

	cleanup = false
	return tmpPath, nil
}

// ApplyAvailable downloads, verifies, and applies the currently available update.
func (u *Updater) ApplyAvailable(ctx context.Context) (string, error) {
	u.mu.RLock()
	available := u.state.UpdateAvailable
	dlURL := u.state.DownloadURL
	uURL := u.updateURL
	u.mu.RUnlock()

	if !available || dlURL == "" {
		if uURL == "" {
			return "", ErrNoUpdateAvailable
		}
		st := u.CheckNow(ctx)
		if !st.UpdateAvailable || st.DownloadURL == "" {
			return "", ErrNoUpdateAvailable
		}
	}

	u.mu.Lock()
	dlURL = u.state.DownloadURL
	expectedSHA := u.expectedSHA256
	latestVer := u.state.LatestVersion
	targetExe := u.targetExePath
	applyFn := u.applyFunc
	onRestart := u.onRestart
	u.state.Status = StatusDownloading
	u.state.Message = "Downloading update..."
	u.mu.Unlock()

	requirePE := runtime.GOOS == "windows"
	if parsed, err := url.Parse(dlURL); err == nil && strings.HasSuffix(strings.ToLower(parsed.Path), ".exe") {
		requirePE = true
	}

	tmpPath, err := u.DownloadAndVerify(ctx, dlURL, expectedSHA, requirePE)
	if err != nil {
		u.mu.Lock()
		u.state.Status = StatusError
		u.state.Message = err.Error()
		u.mu.Unlock()
		return "", err
	}
	defer func() {
		_ = os.Remove(tmpPath)
	}()

	if applyFn == nil {
		applyFn = applyBinary
	}
	if err := applyFn(targetExe, tmpPath, onRestart); err != nil {
		u.mu.Lock()
		u.state.Status = StatusError
		u.state.Message = err.Error()
		u.mu.Unlock()
		return "", err
	}

	msg := fmt.Sprintf("Update v%s applied; restarting...", strings.TrimPrefix(latestVer, "v"))
	u.mu.Lock()
	u.state.Status = StatusApplied
	u.state.UpdateAvailable = false
	u.state.Message = msg
	u.mu.Unlock()
	return msg, nil
}

// StartLoop runs background update checks starting 60s after boot and repeating every intervalHours
// whenever auto_update is enabled and update_url is configured.
func (u *Updater) StartLoop(ctx context.Context) {
	startupTimer := time.NewTimer(60 * time.Second)
	defer startupTimer.Stop()

	select {
	case <-ctx.Done():
		return
	case <-startupTimer.C:
		u.runAutoCycle(ctx)
	}

	u.mu.RLock()
	hrs := u.intervalHours
	u.mu.RUnlock()
	if hrs < 1 {
		hrs = 6
	}
	ticker := time.NewTicker(time.Duration(hrs) * time.Hour)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			u.runAutoCycle(ctx)
		}
	}
}

func (u *Updater) runAutoCycle(ctx context.Context) {
	u.mu.RLock()
	auto := u.autoUpdate
	uURL := u.updateURL
	notify := u.onNotify
	u.mu.RUnlock()

	if !auto || uURL == "" {
		return
	}
	st := u.CheckNow(ctx)
	if !st.UpdateAvailable {
		return
	}
	if _, err := u.ApplyAvailable(ctx); err != nil {
		if notify != nil {
			notify("ScreenTime Portal Update", fmt.Sprintf("Update v%s available, auto-install failed: %v", st.LatestVersion, err))
		}
	}
}

// CleanupOldBinary removes any leftover .old executable left behind by a prior self-update.
func CleanupOldBinary() {
	exe, err := os.Executable()
	if err != nil || exe == "" {
		return
	}
	cleanupOldAtPath(exe)
}

func cleanupOldAtPath(exePath string) {
	oldPath := exePath + ".old"
	if _, err := os.Stat(oldPath); err != nil {
		return
	}
	for i := 0; i < 5; i++ {
		if err := os.Remove(oldPath); err == nil || errors.Is(err, os.ErrNotExist) {
			return
		}
		time.Sleep(150 * time.Millisecond)
	}
}

func copyFile(src, dst string, mode os.FileMode) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()

	dir := filepath.Dir(dst)
	tmp, err := os.CreateTemp(dir, filepath.Base(dst)+".*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()

	if _, err := io.Copy(tmp, in); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if mode != 0 {
		_ = os.Chmod(tmpPath, mode)
	}
	if err := os.Rename(tmpPath, dst); err != nil {
		return err
	}
	cleanup = false
	return nil
}

func relaunchArgsFromOS() []string {
	var out []string
	for _, arg := range os.Args[1:] {
		low := strings.ToLower(arg)
		if low == "--install" || strings.HasPrefix(low, "--install=") ||
			low == "--uninstall" || strings.HasPrefix(low, "--uninstall=") ||
			low == "--apply-update" || strings.HasPrefix(low, "--apply-update=") {
			continue
		}
		out = append(out, arg)
	}
	return out
}
