package network

import (
	"reflect"
	"testing"
)

func TestIsLoopbackRemoteAddr(t *testing.T) {
	tests := []struct {
		addr string
		want bool
	}{
		{"127.0.0.1:54321", true},
		{"127.0.0.1", true},
		{"[::1]:54321", true},
		{"::1", true},
		{"[::ffff:127.0.0.1]:54321", true},
		{"100.64.1.2:54321", false},
		{"192.168.1.50:54321", false},
		{"8.8.8.8:443", false},
		{"invalid", false},
		{"", false},
	}

	for _, tc := range tests {
		if got := IsLoopbackRemoteAddr(tc.addr); got != tc.want {
			t.Errorf("IsLoopbackRemoteAddr(%q) = %v, want %v", tc.addr, got, tc.want)
		}
	}
}

func TestIsAllowedRemoteAddr(t *testing.T) {
	tests := []struct {
		addr     string
		allowLAN bool
		want     bool
	}{
		// Loopback always allowed
		{"127.0.0.1:1234", false, true},
		{"[::1]:1234", false, true},
		{"[::ffff:127.0.0.1]:1234", false, true},

		// Tailscale CGNAT IPv4 & IPv4-mapped IPv6 always allowed
		{"100.64.0.1:5000", false, true},
		{"100.88.14.22:5000", false, true},
		{"100.127.255.254:5000", false, true},
		{"[::ffff:100.64.1.2]:5000", false, true},

		// Tailscale IPv6 ULA always allowed
		{"[fd7a:115c:a1e0::1]:5000", false, true},
		{"[fd7a:115c:a1e0:ab12::34]:5000", false, true},

		// LAN private IPs blocked unless allowLAN=true
		{"192.168.1.15:5000", false, false},
		{"10.0.0.5:5000", false, false},
		{"172.16.5.4:5000", false, false},
		{"[::ffff:192.168.1.15]:5000", false, false},
		{"[fe80::1]:5000", false, false},

		{"192.168.1.15:5000", true, true},
		{"10.0.0.5:5000", true, true},
		{"172.16.5.4:5000", true, true},
		{"[::ffff:192.168.1.15]:5000", true, true},
		{"[fe80::1]:5000", true, true},

		// Public IPs always blocked even with allowLAN=true
		{"8.8.8.8:5000", false, false},
		{"8.8.8.8:5000", true, false},
		{"1.1.1.1:5000", true, false},
		{"[::ffff:8.8.8.8]:5000", true, false},
		{"[2606:4700:4700::1111]:5000", true, false},
		{"bad-addr", true, false},
	}

	for _, tc := range tests {
		if got := IsAllowedRemoteAddr(tc.addr, tc.allowLAN); got != tc.want {
			t.Errorf("IsAllowedRemoteAddr(%q, %v) = %v, want %v", tc.addr, tc.allowLAN, got, tc.want)
		}
	}
}

func TestParseTailscaleStatusJSONAndURLs(t *testing.T) {
	raw := []byte(`{
		"BackendState": "Running",
		"Self": {
			"DNSName": "brother-pc.tail1234.ts.net.",
			"TailscaleIPs": ["fd7a:115c:a1e0::42", "100.88.14.22"],
			"Online": true
		}
	}`)
	var info TailscaleInfo
	parseTailscaleStatusJSON(raw, &info)
	if !info.Online {
		t.Fatalf("expected Online=true")
	}
	if info.IP != "100.88.14.22" {
		t.Fatalf("IP = %q, want 100.88.14.22", info.IP)
	}
	if info.DNS != "brother-pc.tail1234.ts.net" {
		t.Fatalf("DNS = %q, want brother-pc.tail1234.ts.net", info.DNS)
	}

	urls := BuildPortalURLs(info.IP, info.DNS, 8787)
	want := []string{
		"http://100.88.14.22:8787",
		"http://brother-pc.tail1234.ts.net:8787",
		"http://localhost:8787",
	}
	if !reflect.DeepEqual(urls, want) {
		t.Fatalf("BuildPortalURLs = %#v, want %#v", urls, want)
	}

	// Stopped state must not mark online.
	var stopped TailscaleInfo
	parseTailscaleStatusJSON([]byte(`{"BackendState":"Stopped","Self":{"DNSName":"pc.ts.net.","TailscaleIPs":["100.1.2.3"]}}`), &stopped)
	if stopped.Online {
		t.Fatalf("expected stopped state Online=false")
	}
}
