package network

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/netip"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"time"
)

var (
	tailscaleV4Prefix = netip.MustParsePrefix("100.64.0.0/10")
	tailscaleV6Prefix = netip.MustParsePrefix("fd7a:115c:a1e0::/48")
)

// TailscaleInfo holds detected Tailscale networking state and portal URLs.
type TailscaleInfo struct {
	Online     bool
	IP         string
	DNS        string
	PortalURLs []string
}

type tailscaleCLIStatus struct {
	BackendState string `json:"BackendState"`
	Self         *struct {
		DNSName      string   `json:"DNSName"`
		TailscaleIPs []string `json:"TailscaleIPs"`
		Online       bool     `json:"Online"`
	} `json:"Self"`
}

// DetectTailscale inspects the local Tailscale CLI and network interfaces to
// discover Tailscale IP, MagicDNS hostname, online status, and portal URLs.
func DetectTailscale(port int) TailscaleInfo {
	info := TailscaleInfo{
		PortalURLs: []string{},
	}

	if out, err := runTailscaleStatus(); err == nil && len(out) > 0 {
		parseTailscaleStatusJSON(out, &info)
	}

	// Fallback / supplement via OS network interfaces.
	ifaceIP := detectInterfaceTailscaleIP()
	if info.IP == "" && ifaceIP != "" {
		info.IP = ifaceIP
		info.Online = true
	}

	info.PortalURLs = BuildPortalURLs(info.IP, info.DNS, port)
	return info
}

// BuildPortalURLs builds a non-null deduplicated list of portal access URLs.
func BuildPortalURLs(tsIP, tsDNS string, port int) []string {
	urls := make([]string, 0, 3)
	seen := make(map[string]bool)
	add := func(u string) {
		if u != "" && !seen[u] {
			seen[u] = true
			urls = append(urls, u)
		}
	}

	if tsIP != "" {
		host := tsIP
		if strings.Contains(host, ":") && !strings.HasPrefix(host, "[") {
			host = "[" + host + "]"
		}
		add(fmt.Sprintf("http://%s:%d", host, port))
	}
	if tsDNS != "" {
		add(fmt.Sprintf("http://%s:%d", strings.TrimSuffix(tsDNS, "."), port))
	}
	add(fmt.Sprintf("http://localhost:%d", port))
	return urls
}

func runTailscaleStatus() ([]byte, error) {
	bin := findTailscaleBinary()
	if bin == "" {
		return nil, os.ErrNotExist
	}

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	cmd := exec.CommandContext(ctx, bin, "status", "--json")
	HideWindow(cmd)
	return cmd.Output()
}

func findTailscaleBinary() string {
	if p, err := exec.LookPath("tailscale"); err == nil {
		return p
	}
	if runtime.GOOS == "windows" {
		candidates := []string{
			`C:\Program Files\Tailscale\tailscale.exe`,
			`C:\Program Files (x86)\Tailscale\tailscale.exe`,
		}
		for _, c := range candidates {
			if _, err := os.Stat(c); err == nil {
				return c
			}
		}
	}
	return ""
}

func parseTailscaleStatusJSON(raw []byte, info *TailscaleInfo) {
	var st tailscaleCLIStatus
	if err := json.Unmarshal(raw, &st); err != nil {
		return
	}
	if st.Self == nil {
		return
	}

	running := strings.EqualFold(st.BackendState, "Running")
	info.DNS = strings.TrimSuffix(strings.TrimSpace(st.Self.DNSName), ".")

	// Prefer IPv4 100.x address from TailscaleIPs.
	var firstValid string
	for _, rawIP := range st.Self.TailscaleIPs {
		addr, err := netip.ParseAddr(strings.TrimSpace(rawIP))
		if err != nil {
			continue
		}
		addr = addr.Unmap()
		if firstValid == "" {
			firstValid = addr.String()
		}
		if addr.Is4() && tailscaleV4Prefix.Contains(addr) {
			info.IP = addr.String()
			break
		}
	}
	if info.IP == "" {
		info.IP = firstValid
	}
	if running && info.IP != "" {
		info.Online = true
	}
}

func detectInterfaceTailscaleIP() string {
	ifaces, err := net.Interfaces()
	if err != nil {
		return ""
	}
	var fallbackV6 string
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 {
			continue
		}
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, a := range addrs {
			ipNet, ok := a.(*net.IPNet)
			if !ok {
				continue
			}
			addr, ok := netip.AddrFromSlice(ipNet.IP)
			if !ok {
				continue
			}
			addr = addr.Unmap()
			if tailscaleV4Prefix.Contains(addr) {
				return addr.String()
			}
			if fallbackV6 == "" && tailscaleV6Prefix.Contains(addr) {
				fallbackV6 = addr.String()
			}
		}
	}
	return fallbackV6
}

// parseRemoteAddr parses a RemoteAddr ("ip:port", "[ipv6]:port", or bare ip)
// and unmaps IPv4-mapped IPv6 addresses into canonical IPv4 form.
func parseRemoteAddr(remoteAddr string) netip.Addr {
	s := strings.TrimSpace(remoteAddr)
	if s == "" {
		return netip.Addr{}
	}
	if host, _, err := net.SplitHostPort(s); err == nil {
		s = host
	}
	s = strings.Trim(s, "[]")
	addr, err := netip.ParseAddr(s)
	if err != nil {
		return netip.Addr{}
	}
	return addr.Unmap()
}

// IsTailscaleAddr reports whether addr falls inside Tailscale's CGNAT IPv4
// range (100.64.0.0/10) or Tailscale IPv6 ULA range (fd7a:115c:a1e0::/48).
func IsTailscaleAddr(addr netip.Addr) bool {
	addr = addr.Unmap()
	if !addr.IsValid() {
		return false
	}
	return tailscaleV4Prefix.Contains(addr) || tailscaleV6Prefix.Contains(addr)
}

// IsLoopbackRemoteAddr reports whether remoteAddr is a loopback address
// (127.0.0.0/8, ::1, or IPv4-mapped ::ffff:127.0.0.1).
func IsLoopbackRemoteAddr(remoteAddr string) bool {
	addr := parseRemoteAddr(remoteAddr)
	return addr.IsValid() && addr.IsLoopback()
}

// IsAllowedRemoteAddr reports whether remoteAddr is permitted to access the
// portal: loopback and Tailscale addresses are always allowed; private/link-local
// LAN addresses are allowed only when allowLAN is true.
func IsAllowedRemoteAddr(remoteAddr string, allowLAN bool) bool {
	addr := parseRemoteAddr(remoteAddr)
	if !addr.IsValid() {
		return false
	}
	if addr.IsLoopback() {
		return true
	}
	if IsTailscaleAddr(addr) {
		return true
	}
	if allowLAN && (addr.IsPrivate() || addr.IsLinkLocalUnicast()) {
		return true
	}
	return false
}
