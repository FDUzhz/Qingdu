package main

import (
	"context"
	"crypto/tls"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func localDesktop(a *App, method, path, body string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, a.origin+path, strings.NewReader(body))
	r.Header.Set("Origin", a.origin)
	r.AddCookie(&http.Cookie{Name: "qd56789", Value: a.secret})
	w := httptest.NewRecorder()
	a.local(w, r)
	return w
}
func TestWindowsDesktop(t *testing.T) {
	mac, pc := setup(t), setup(t)
	pc.role = "pc"
	mac.config.Peer, pc.config.Peer = pc.pin, mac.pin
	mac.test = true
	server := httptest.NewUnstartedServer(http.HandlerFunc(mac.network))
	server.TLS = &tls.Config{Certificates: []tls.Certificate{mac.cert}, ClientAuth: tls.RequireAnyClientCert, MinVersion: tls.VersionTLS13}
	server.StartTLS()
	defer server.Close()
	s := newSession(id(), "control", mac.pin, time.Now().Add(time.Minute))
	defer s.cancel()
	link := desktopLink{pc.transport(mac.pin), server.Listener.Addr().String(), s.id}
	defer link.tr.CloseIdleConnections()
	if err := link.call(s.ctx, "start?mode=control&hours=1", nil, nil); err != nil {
		t.Fatal(err)
	}
	pc.reverse = s
	pc.mode = s.mode
	pc.until = s.until
	injected := make(chan Input, 4)
	inject := func(x Input) { injected <- x }
	grab := func(q string) []byte { return []byte("pixels " + q) }
	go pc.hostWindows(s, link, "frame", grab, inject)
	go pc.hostWindows(s, link, "input", grab, inject)
	for _, q := range []string{"smooth", "native", "still"} {
		resp := localDesktop(mac, "GET", "/reverse/frame?id="+s.id+"&quality="+q, "")
		expect(t, resp, 200)
		if resp.Body.String() != "pixels "+q {
			t.Fatal("wrong frame")
		}
	}
	path := "/reverse/input?id=" + s.id
	expect(t, localDesktop(mac, "POST", path, `{"Kind":"text","Text":"示例文字"}`), 200)
	select {
	case x := <-injected:
		if x.Text != "示例文字" {
			t.Fatal("text mismatch")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("input timeout")
	}
	expect(t, localDesktop(mac, "POST", path, `{"Kind":"down","X":2}`), 400)
	expect(t, localDesktop(mac, "POST", path, `{"Kind":"invalid"}`), 400)
	expect(t, localDesktop(mac, "POST", "/screen", "{}"), 200)
	expect(t, localDesktop(mac, "POST", path, `{"Kind":"key","Code":"KeyZ"}`), 403)
	select {
	case <-s.ctx.Done():
	case <-time.After(2 * time.Second):
		t.Fatal("host did not revoke")
	}
	pc.Lock()
	defer pc.Unlock()
	if pc.mode != "" || pc.reverse != nil {
		t.Fatal("host retained permission")
	}
}

func TestWindowsViewOnly(t *testing.T) {
	a := setup(t)
	key := id()
	start := "/api/reverse/start?mode=view&hours=1&id=" + key
	expect(t, invoke(a, "POST", start, ""), 403)
	a.config.Peer = "test"
	expect(t, localDesktop(a, "POST", start, ""), 404)
	expect(t, invoke(a, "POST", start, ""), 200)
	expect(t, invoke(a, "POST", start, ""), 409)
	expect(t, invoke(a, "POST", "/api/reverse/poll?lane=input&id="+key, ""), 403)
	expect(t, localDesktop(a, "POST", "/reverse/input?id="+key, `{"Kind":"down"}`), 403)
	expect(t, invoke(a, "POST", "/api/reverse/stop?id="+id(), ""), 403)
	expect(t, invoke(a, "POST", "/api/reverse/stop?id="+key, ""), 200)
	expect(t, invoke(a, "POST", start, ""), 200)
	a.Lock()
	s := a.reverse
	a.forget()
	a.Unlock()
	if s.ctx.Err() != context.Canceled {
		t.Fatal("unpair did not stop viewer")
	}
	expect(t, localDesktop(a, "GET", "/reverse/frame?quality=still&id="+key, ""), 403)
}
