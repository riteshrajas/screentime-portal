package aislist

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestBundledSnapshotLoadsAndParses(t *testing.T) {
	dir := t.TempDir()
	mgr, err := NewManager(dir)
	if err != nil {
		t.Fatalf("NewManager: %v", err)
	}

	st := mgr.Status(true)
	if st.Source != "bundled" {
		t.Fatalf("expected source=bundled, got %q", st.Source)
	}
	if st.ChannelCount < 80000 {
		t.Fatalf("expected bundled snapshot >= 80000 channels, got %d", st.ChannelCount)
	}
	if st.Version == "" {
		t.Fatalf("expected non-empty bundled version hash")
	}

	payload := mgr.Payload()
	if payload.ChannelCount != st.ChannelCount || payload.Version != st.Version {
		t.Fatalf("payload/status mismatch: %+v vs %+v", payload.ChannelCount, st.ChannelCount)
	}
	if !strings.Contains(payload.EntriesText, "@") {
		t.Fatalf("expected @handle entries in bundled EntriesText")
	}
}

func TestNormalizeAndParseBlocklist(t *testing.T) {
	raw := `
! Comment line
# Hash comment

@TestChannel
@testchannel
UC1234567890ABCDEFGHijkl
https://www.youtube.com/@RayWilliamJohnson/videos
https://youtube.com/channel/UCabcdefghijklmnopqrstuv
invalid entry with spaces
`
	entriesText, count, ver, err := ParseBlocklist([]byte(raw))
	if err != nil {
		t.Fatalf("ParseBlocklist: %v", err)
	}
	if count != 4 {
		t.Fatalf("expected 4 unique normalized entries, got %d (%q)", count, entriesText)
	}
	if ver == "" {
		t.Fatalf("expected non-empty version")
	}
	for _, want := range []string{
		"@raywilliamjohnson",
		"@testchannel",
		"uc1234567890abcdefghijkl",
		"ucabcdefghijklmnopqrstuv",
	} {
		if !strings.Contains(entriesText, want) {
			t.Errorf("missing %q in %q", want, entriesText)
		}
	}

	if _, _, _, err := ParseBlocklist([]byte("! only comments\n\n")); err == nil {
		t.Fatalf("expected error on empty/comments-only blocklist")
	}
}

func TestRefreshPersistsAndPreservesOnFailure(t *testing.T) {
	failNext := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if failNext {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		_, _ = w.Write([]byte("! AiSList mock\n@AlphaSlop\n@BetaSlop\nUC1234567890123456789012\n"))
	}))
	defer srv.Close()

	dir := t.TempDir()
	mgr, err := NewManager(dir, Options{
		SourceURL:       srv.URL + "/aislist_blocklist.txt",
		RefreshInterval: time.Hour,
	})
	if err != nil {
		t.Fatalf("NewManager: %v", err)
	}

	st, err := mgr.Refresh(context.Background())
	if err != nil {
		t.Fatalf("Refresh: %v", err)
	}
	if st.Source != "github" || st.ChannelCount != 3 || st.LastError != "" {
		t.Fatalf("unexpected status after refresh: %+v", st)
	}

	// Reload from disk in a fresh manager
	mgr2, err := NewManager(dir, Options{SourceURL: srv.URL + "/aislist_blocklist.txt"})
	if err != nil {
		t.Fatalf("reload NewManager: %v", err)
	}
	st2 := mgr2.Status(true)
	if st2.Source != "github" || st2.ChannelCount != 3 || st2.Version != st.Version {
		t.Fatalf("reloaded manager mismatch: %+v", st2)
	}
	if _, err := os.Stat(filepath.Join(dir, cacheFileName)); err != nil {
		t.Fatalf("expected cached blocklist file: %v", err)
	}

	// Failed refresh preserves existing 3-channel list and records LastError
	failNext = true
	stErr, err := mgr2.Refresh(context.Background())
	if err == nil {
		t.Fatalf("expected error on 502 refresh")
	}
	if stErr.ChannelCount != 3 || stErr.Source != "github" || stErr.LastError == "" {
		t.Fatalf("expected preserved list + LastError, got %+v", stErr)
	}
}
