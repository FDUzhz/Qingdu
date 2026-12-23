package main

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"strconv"
	"testing"
	"testing/synctest"
	"time"
)

func TestViewerGrant(t *testing.T) {
	a := setup(t)
	a.mode, a.config.Peer = "control", "test"
	a.until = time.Now().Add(time.Hour)
	v := newVideo(context.Background())
	a.videoLive = v
	defer v.close()
	current := strconv.FormatInt(a.until.UnixMilli(), 10)
	stale := strconv.FormatInt(a.until.Add(-time.Minute).UnixMilli(), 10)
	for _, token := range []string{"", current} {
		r := httptest.NewRequest("GET", "/api/frame?until="+token, nil)
		if !a.canView(r, "pc", "test") {
			t.Fatal("current or legacy viewer rejected")
		}
		ctx, cancel := context.WithCancel(r.Context())
		cancel()
		if a.canView(r.WithContext(ctx), "pc", "test") {
			t.Fatal("cancelled viewer still accepted")
		}
	}
	expect(t, invoke(a, "GET", "/api/video?profile=sharp&until="+stale, ""), 403)
	expect(t, invoke(a, "GET", "/api/frame?quality=still&until="+stale, ""), 403)
	expect(t, invoke(a, "POST", "/api/input", `{"Kind":"release","GrantUntil":`+stale+`}`), 403)
	if a.videoLive != v || v.ctx.Err() != nil || a.mode != "control" {
		t.Fatal("late request interrupted another grant")
	}
}

func TestDragRecovery(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a := new(App)
		var sequence string
		send := func(x Input) {
			a.Lock()
			defer a.Unlock()
			a.applyInput(x, func(i Input) { sequence += i.Kind + " " })
		}
		check := func(want string, dragging bool) {
			t.Helper()
			synctest.Wait()
			a.Lock()
			defer a.Unlock()
			if sequence != want || (a.mouseTimer != nil) != dragging {
				t.Fatal("unexpected drag state", sequence, a.mouseTimer != nil)
			}
		}
		up, held := uint16(0), uint16(1)
		send(Input{Kind: "down"})
		send(Input{Kind: "move", Buttons: &up})
		send(Input{Kind: "down"})
		send(Input{Kind: "down", Button: 2})
		time.Sleep(4 * time.Second)
		send(Input{Kind: "move", Buttons: &held})
		time.Sleep(4 * time.Second)
		check("down release move down release down move ", true)
		time.Sleep(2 * time.Second)
		check("down release move down release down move release ", false)
	})
}

func TestRemoteInputBacklog(t *testing.T) {
	a := setup(t)
	a.config.Peer = "test"
	s := newSession(id(), "control", "test", time.Now().Add(time.Minute))
	defer s.cancel()
	a.reverse = s
	poll := func() []Input {
		w := invoke(a, "POST", "/api/reverse/poll?lane=input&id="+s.id, "")
		expect(t, w, 200)
		var result pollResult
		if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil {
			t.Fatal(err)
		}
		return result.Events
	}
	s.enqueue(Input{Kind: "down"})
	for i := 0; i <= 250; i++ {
		s.enqueue(Input{Kind: "move", X: float64(i) / 250})
	}
	s.enqueue(Input{Kind: "up"})
	if got := poll(); len(got) != 3 || got[0].Kind != "down" || got[1].X != 1 || got[2].Kind != "up" {
		t.Fatal("pointer motion displaced button changes", got)
	}
	for range 33 {
		s.enqueue(Input{Kind: "key", Code: "KeyA"})
	}
	if len(poll()) != 32 || len(poll()) != 1 {
		t.Fatal("multi-batch input was lost")
	}
	for range 128 {
		s.enqueue(Input{Kind: "key", Code: "KeyA"})
	}
	expect(t, localDesktop(a, "POST", "/reverse/input?id="+s.id, `{"Kind":"up"}`), 200)
	if got := poll(); len(got) != 1 || got[0].Kind != "release" {
		t.Fatal("overflow did not cancel queued operations", got)
	}
	s.enqueue(Input{Kind: "down"})
	s.input[0].at = time.Now().Add(-3 * time.Second)
	if got := poll(); len(got) != 1 || got[0].Kind != "release" {
		t.Fatal("stale click was replayed", got)
	}
}
