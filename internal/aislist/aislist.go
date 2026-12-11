package aislist

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	_ "embed"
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
	"sort"
	"strings"
	"sync"
	"time"

	"screentime-portal/internal/model"
	"screentime-portal/internal/network"
)

const (
	// DefaultSourceURL is the upstream GitHub raw URL for AiSList.
	DefaultSourceURL = "https://raw.githubusercontent.com/Override92/AiSList/main/AiSList/aislist_blocklist.txt"

	// DefaultRefreshInterval controls automatic background refreshes when enabled.
	DefaultRefreshInterval = 24 * time.Hour

	cacheFileName = "aislist_blocklist.txt"
	metaFileName  = "aislist_meta.json"
	maxListBytes  = 16 * 1024 * 1024
)

//go:embed aislist_blocklist.txt.gz
var bundledGzip []byte

type persistedMeta struct {
	Source        string    `json:"source"`
	LastSyncedAt  time.Time `json:"last_synced_at"`
	LastAttemptAt time.Time `json:"last_attempt_at"`
	LastError     string    `json:"last_error"`
	Version       string    `json:"version"`
	ChannelCount  int       `json:"channel_count"`
}

// Options configures an AiSList Manager.
type Options struct {
	SourceURL       string
	RefreshInterval time.Duration
	HTTPClient      *http.Client
}

// Manager loads, caches, and periodically refreshes the AiSList YouTube channel blocklist.
type Manager struct {
	dataDir         string
	sourceURL       string
	refreshInterval time.Duration
	httpClient      *http.Client

	mu            sync.RWMutex
	refreshMu     sync.Mutex
	entriesText   string
	channelCount  int
	version       string
	source        string
	updatedAt     time.Time
	lastSyncedAt  time.Time
	lastAttemptAt time.Time
	lastError     string
	syncing       bool
}

// NewManager creates an AiSList Manager using dataDir for persistent GitHub cache
// and falling back to the bundled gzipped snapshot.
func NewManager(dataDir string, opts ...Options) (*Manager, error) {
	if strings.TrimSpace(dataDir) == "" {
		return nil, fmt.Errorf("aislist dataDir must not be empty")
	}
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		return nil, fmt.Errorf("create aislist data dir: %w", err)
	}

	var opt Options
	if len(opts) > 0 {
		opt = opts[0]
	}
	srcURL := strings.TrimSpace(opt.SourceURL)
	if srcURL == "" {
		srcURL = DefaultSourceURL
	}
	interval := opt.RefreshInterval
	if interval <= 0 {
		interval = DefaultRefreshInterval
	}
	client := opt.HTTPClient
	if client == nil {
		client = &http.Client{Timeout: 30 * time.Second}
	}

	m := &Manager{
		dataDir:         dataDir,
		sourceURL:       srcURL,
		refreshInterval: interval,
		httpClient:      client,
		source:          "bundled",
	}

	if err := m.loadBundled(); err != nil {
		return nil, err
	}
	m.loadCachedIfPresent()
	return m, nil
}

func (m *Manager) loadBundled() error {
	zr, err := gzip.NewReader(bytes.NewReader(bundledGzip))
	if err != nil {
		return fmt.Errorf("open bundled aislist: %w", err)
	}
	defer zr.Close()

	raw, err := io.ReadAll(io.LimitReader(zr, maxListBytes+1))
	if err != nil {
		return fmt.Errorf("read bundled aislist: %w", err)
	}
	entriesText, count, ver, err := ParseBlocklist(raw)
	if err != nil {
		return fmt.Errorf("parse bundled aislist: %w", err)
	}

	m.mu.Lock()
	m.entriesText = entriesText
	m.channelCount = count
	m.version = ver
	m.source = "bundled"
	m.updatedAt = time.Now().UTC()
	m.mu.Unlock()
	return nil
}

func (m *Manager) loadCachedIfPresent() {
	cachePath := filepath.Join(m.dataDir, cacheFileName)
	metaPath := filepath.Join(m.dataDir, metaFileName)

	var meta persistedMeta
	if rawMeta, err := os.ReadFile(metaPath); err == nil {
		_ = json.Unmarshal(rawMeta, &meta)
	}

	raw, err := os.ReadFile(cachePath)
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			m.mu.Lock()
			m.lastError = fmt.Sprintf("read cached aislist: %v", err)
			m.mu.Unlock()
		}
		return
	}

	entriesText, count, ver, err := ParseBlocklist(raw)
	if err != nil {
		return
	}

	m.mu.Lock()
	m.entriesText = entriesText
	m.channelCount = count
	m.version = ver
	m.source = "github"
	m.lastSyncedAt = meta.LastSyncedAt
	m.lastAttemptAt = meta.LastAttemptAt
	m.lastError = meta.LastError
	if !meta.LastSyncedAt.IsZero() {
		m.updatedAt = meta.LastSyncedAt
	} else {
		m.updatedAt = time.Now().UTC()
	}
	m.mu.Unlock()
}

// ParseBlocklist parses an AiSList text payload into deduplicated sorted lowercase
// entries (@handle or uc... channel IDs), ignoring blank lines and !/# comments.
func ParseBlocklist(raw []byte) (entriesText string, count int, version string, err error) {
	seen := make(map[string]struct{}, 4096)
	scanner := bufio.NewScanner(bytes.NewReader(raw))
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)

	for scanner.Scan() {
		norm := NormalizeChannelEntry(scanner.Text())
		if norm == "" {
			continue
		}
		seen[norm] = struct{}{}
	}
	if scanErr := scanner.Err(); scanErr != nil {
		return "", 0, "", fmt.Errorf("scan blocklist: %w", scanErr)
	}
	if len(seen) == 0 {
		return "", 0, "", fmt.Errorf("blocklist contained no valid channel entries")
	}

	entries := make([]string, 0, len(seen))
	for k := range seen {
		entries = append(entries, k)
	}
	sort.Strings(entries)

	joined := strings.Join(entries, "\n")
	sum := sha256.Sum256([]byte(joined))
	ver := hex.EncodeToString(sum[:8])
	return joined, len(entries), ver, nil
}

// NormalizeChannelEntry normalizes a single YouTube @handle, UC... channel ID, or YouTube channel URL.
// Returns "" for comments, blanks, or invalid inputs.
func NormalizeChannelEntry(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" || strings.HasPrefix(s, "!") || strings.HasPrefix(s, "#") {
		return ""
	}
	if idx := strings.IndexAny(s, " \t"); idx >= 0 {
		// Reject unexpected multi-token lines unless it's a single token with trailing comment.
		return ""
	}

	lower := strings.ToLower(s)
	if strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://") {
		u, err := url.Parse(s)
		if err != nil {
			return ""
		}
		host := strings.TrimPrefix(strings.ToLower(u.Hostname()), "www.")
		if host != "youtube.com" && host != "m.youtube.com" {
			return ""
		}
		p := strings.Trim(u.Path, "/")
		if strings.HasPrefix(p, "@") {
			seg := strings.SplitN(p, "/", 2)[0]
			return normalizeHandle(seg)
		}
		if strings.HasPrefix(strings.ToLower(p), "channel/") {
			rest := strings.TrimPrefix(p[len("channel/"):], "/")
			seg := strings.SplitN(rest, "/", 2)[0]
			return normalizeChannelID(seg)
		}
		return ""
	}

	lower = strings.TrimPrefix(lower, "/")
	if strings.HasPrefix(lower, "@") {
		return normalizeHandle(lower)
	}
	if strings.HasPrefix(lower, "channel/") {
		return normalizeChannelID(strings.TrimPrefix(lower, "channel/"))
	}
	if strings.HasPrefix(lower, "uc") {
		return normalizeChannelID(lower)
	}
	return ""
}

func normalizeHandle(raw string) string {
	h := strings.ToLower(strings.TrimSpace(raw))
	if !strings.HasPrefix(h, "@") || len(h) < 2 || strings.ContainsAny(h, "/?#\\") {
		return ""
	}
	return h
}

func normalizeChannelID(raw string) string {
	id := strings.ToLower(strings.TrimSpace(raw))
	if !strings.HasPrefix(id, "uc") || len(id) < 10 || strings.ContainsAny(id, "/?#\\") {
		return ""
	}
	return id
}

// Status returns a lightweight snapshot of the AiSList state.
func (m *Manager) Status(enabled bool) model.AiSListStatus {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return model.AiSListStatus{
		Enabled:       enabled,
		Version:       m.version,
		ChannelCount:  m.channelCount,
		Source:        m.source,
		SourceURL:     m.sourceURL,
		LastSyncedAt:  m.lastSyncedAt,
		LastAttemptAt: m.lastAttemptAt,
		Syncing:       m.syncing,
		LastError:     m.lastError,
	}
}

// Payload returns the normalized channel list payload for the companion extension.
func (m *Manager) Payload() model.AiSListPayload {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return model.AiSListPayload{
		Version:      m.version,
		ChannelCount: m.channelCount,
		Source:       m.source,
		UpdatedAt:    m.updatedAt,
		EntriesText:  m.entriesText,
	}
}

// Refresh downloads the latest AiSList blocklist from SourceURL, parses it,
// persists it atomically to disk, and updates the active in-memory snapshot.
func (m *Manager) Refresh(ctx context.Context) (model.AiSListStatus, error) {
	m.refreshMu.Lock()
	defer m.refreshMu.Unlock()

	m.mu.Lock()
	m.syncing = true
	m.lastAttemptAt = time.Now().UTC()
	srcURL := m.sourceURL
	m.mu.Unlock()

	defer func() {
		m.mu.Lock()
		m.syncing = false
		m.mu.Unlock()
	}()

	fail := func(err error) (model.AiSListStatus, error) {
		m.mu.Lock()
		m.lastError = err.Error()
		meta := m.buildMetaLocked()
		m.mu.Unlock()
		_ = m.saveMeta(meta)
		return m.Status(true), err
	}

	if err := validateSourceURL(srcURL); err != nil {
		return fail(err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, srcURL, nil)
	if err != nil {
		return fail(fmt.Errorf("invalid aislist request: %w", err))
	}
	req.Header.Set("User-Agent", "ScreenTimePortal/"+model.Version)
	req.Header.Set("Accept", "text/plain")

	resp, err := m.httpClient.Do(req)
	if err != nil {
		return fail(fmt.Errorf("fetch aislist failed: %w", err))
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fail(fmt.Errorf("aislist download returned HTTP %d", resp.StatusCode))
	}

	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxListBytes+1))
	if err != nil {
		return fail(fmt.Errorf("read aislist response: %w", err))
	}
	if len(raw) > maxListBytes {
		return fail(fmt.Errorf("aislist response exceeds %d bytes", maxListBytes))
	}

	entriesText, count, ver, err := ParseBlocklist(raw)
	if err != nil {
		return fail(err)
	}

	now := time.Now().UTC()
	if err := writeAtomic(filepath.Join(m.dataDir, cacheFileName), []byte(entriesText+"\n")); err != nil {
		return fail(fmt.Errorf("save cached aislist: %w", err))
	}

	m.mu.Lock()
	m.entriesText = entriesText
	m.channelCount = count
	m.version = ver
	m.source = "github"
	m.updatedAt = now
	m.lastSyncedAt = now
	m.lastAttemptAt = now
	m.lastError = ""
	meta := m.buildMetaLocked()
	m.mu.Unlock()

	_ = m.saveMeta(meta)
	return m.Status(true), nil
}

// TriggerBackgroundRefreshIfStale kicks off a non-blocking refresh when enabled
// if the list has not been synced from GitHub within refreshInterval.
func (m *Manager) TriggerBackgroundRefreshIfStale(ctx context.Context) {
	if !m.needsRefresh() {
		return
	}
	go func() {
		reqCtx, cancel := context.WithTimeout(ctx, 45*time.Second)
		defer cancel()
		_, _ = m.Refresh(reqCtx)
	}()
}

// StartLoop periodically refreshes the AiSList blocklist when enabled and stale.
func (m *Manager) StartLoop(ctx context.Context, isEnabled func() bool) {
	if isEnabled != nil && isEnabled() {
		m.TriggerBackgroundRefreshIfStale(ctx)
	}

	ticker := time.NewTicker(1 * time.Hour)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if isEnabled != nil && isEnabled() && m.needsRefresh() {
				reqCtx, cancel := context.WithTimeout(ctx, 45*time.Second)
				_, _ = m.Refresh(reqCtx)
				cancel()
			}
		}
	}
}

func (m *Manager) needsRefresh() bool {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if m.syncing {
		return false
	}
	if m.source != "github" || m.lastSyncedAt.IsZero() {
		return true
	}
	return time.Since(m.lastSyncedAt) >= m.refreshInterval
}

func (m *Manager) buildMetaLocked() persistedMeta {
	return persistedMeta{
		Source:        m.source,
		LastSyncedAt:  m.lastSyncedAt,
		LastAttemptAt: m.lastAttemptAt,
		LastError:     m.lastError,
		Version:       m.version,
		ChannelCount:  m.channelCount,
	}
}

func (m *Manager) saveMeta(meta persistedMeta) error {
	data, err := json.MarshalIndent(meta, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	return writeAtomic(filepath.Join(m.dataDir, metaFileName), data)
}

func validateSourceURL(raw string) error {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return fmt.Errorf("invalid aislist source URL: %w", err)
	}
	scheme := strings.ToLower(u.Scheme)
	host := strings.ToLower(strings.TrimSuffix(strings.TrimSpace(u.Hostname()), "."))
	if host == "" {
		return fmt.Errorf("invalid aislist source URL: missing host")
	}
	if scheme == "https" {
		return nil
	}
	if scheme == "http" {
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
	}
	return fmt.Errorf("aislist source URL must use https:// (or loopback/Tailscale http://)")
}

func writeAtomic(targetPath string, data []byte) error {
	dir := filepath.Dir(targetPath)
	base := filepath.Base(targetPath)
	tmp, err := os.CreateTemp(dir, base+".*.tmp")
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

	if _, err := tmp.Write(data); err != nil {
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
	if err := os.Rename(tmpPath, targetPath); err != nil {
		return err
	}
	cleanup = false
	return nil
}
