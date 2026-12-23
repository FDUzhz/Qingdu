package main

import (
	"crypto/tls"
	"crypto/x509"
	"net"
	"net/http/httptest"
	"testing"
	"time"
)

func TestDiscoveryTargets(t *testing.T) {
	for cidr, want := range map[string]string{
		"192.168.1.3/24": "192.168.1.255", "10.7.10.64/21": "10.7.15.255",
		"172.20.0.6/30": "172.20.0.7", "10.7.10.2/31": "", "10.0.0.2/32": "",
		"100.68.0.1/24": "", "127.0.0.1/8": "", "203.0.113.2/24": "", "fd00::3/64": "",
	} {
		ip, network, err := net.ParseCIDR(cidr)
		if err != nil {
			t.Fatal(err)
		}
		network.IP = ip
		got := broadcastIPv4(network)
		if (got != nil || want != "") && got.String() != want {
			t.Errorf("broadcast %s: %v, want %s", cidr, got, want)
		}
	}
}

func TestWithdrawOnlyMatchingAttempt(t *testing.T) {
	mac, pc, other := setup(t), setup(t), setup(t)
	mac.pairing = time.Now().Add(pairingWindow)
	call := func(peer *App, method, path, attempt string, status int) {
		t.Helper()
		r := httptest.NewRequest(method, path, nil)
		r.RemoteAddr = "192.168.1.8:40000"
		r.TLS = &tls.ConnectionState{PeerCertificates: []*x509.Certificate{peer.cert.Leaf}}
		r.Header.Set("X-Qingdu-Attempt", attempt)
		w := httptest.NewRecorder()
		mac.network(w, r)
		expect(t, w, status)
	}
	call(pc, "POST", "/join", "first", 200)
	call(pc, "POST", "/join", "second", 200)
	call(pc, "POST", "/withdraw", "first", 200)
	call(other, "POST", "/withdraw", "second", 200)
	call(pc, "GET", "/api/state", "second", 403)
	if !mac.matchesAttempt(pc.pin, "second") {
		t.Fatal("stale cancellation removed the new request")
	}
	call(pc, "POST", "/withdraw", "second", 200)
	if mac.pending != nil {
		t.Fatal("cancelled request still active")
	}
	call(pc, "GET", "/api/state", "second", 410)
	call(pc, "GET", "/api/state", "", 403)
	call(pc, "POST", "/join", "third", 200)
	mac.config.Peer = pc.pin
	mac.stopPairing()
	call(pc, "POST", "/withdraw", "third", 200)
	call(pc, "GET", "/api/state", "third", 200)
}

func TestPairingGraceOnlyOnWindows(t *testing.T) {
	deadline := time.Now().Add(-time.Second)
	mac := &App{role: "mac", pairing: deadline}
	pc := &App{role: "pc", pairing: deadline}
	if !mac.pendingExpired() || pc.pendingExpired() {
		t.Fatal("only Windows should allow a final status poll")
	}
	pc.pairing = deadline.Add(-10 * time.Second)
	if !pc.pendingExpired() {
		t.Fatal("expired request not discarded")
	}
}

func TestLegacyPreferences(t *testing.T) {
	a := setup(t)
	if err := writeAtomic(a.path("preferences.json"), []byte(`{"Theme":"dark","Quality":"smooth","Quiet":true}`)); err != nil {
		t.Fatal(err)
	}
	a.loadPreferences()
	if a.prefs.Theme != "dark" || !a.prefs.Quiet || a.prefs.TextSize != "" {
		t.Fatalf("lost existing preferences: %+v", a.prefs)
	}
	for _, v := range []string{"large", "largest", "invalid"} {
		a.prefs.TextSize = v
		if a.prefs.valid() != (v != "invalid") {
			t.Fatalf("incorrect size validation for %q", v)
		}
	}
}
