package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"time"
)

// Windows initiates all network traffic on the existing pinned connection.
// The Mac can request a frame or enqueue input only from its authenticated
// local UI. A new session never inherits queued work from an earlier grant.
const maxPicture = 40 << 20

type reverseSession struct {
	id, mode, pin string
	until, seen   time.Time
	ctx           context.Context
	cancel        context.CancelFunc
	requests      chan *frameRequest
	pending       *frameRequest // protected by App.Mutex
	inputReady    chan struct{}
	input         []queuedInput // protected by App.Mutex
}

type queuedInput struct {
	event Input
	at    time.Time
}

// Coalesce adjacent pointer positions, never clicks or motion across a click.
// On overload abandon the backlog and lift any held button. Replaying an old
// drag after the viewer has moved on could affect an unrelated window.
func (s *reverseSession) enqueue(event Input) bool {
	n := len(s.input)
	if n > 0 && event.Kind == "move" && s.input[n-1].event.Kind == "move" {
		s.input[n-1] = queuedInput{event, time.Now()}
		return true
	}
	ok := true
	if n >= 128 {
		s.input = nil
		ok = event.Kind == "release" || event.Kind == "up"
		event = Input{Kind: "release"}
	}
	s.input = append(s.input, queuedInput{event, time.Now()})
	if n == 0 {
		s.notifyInput()
	}
	return ok
}

func (s *reverseSession) notifyInput() {
	select {
	case s.inputReady <- struct{}{}:
	default:
	}
}

func (s *reverseSession) takeInput() []Input {
	if len(s.input) == 0 {
		return nil
	}
	if time.Since(s.input[0].at) > 2*time.Second {
		s.input = nil
		return []Input{{Kind: "release"}}
	}
	n := min(32, len(s.input))
	events := make([]Input, n)
	for i, x := range s.input[:n] {
		events[i] = x.event
	}
	s.input = s.input[n:]
	if len(s.input) > 0 {
		s.notifyInput()
	}
	return events
}

type frameRequest struct {
	Seq, Quality string
	result       chan []byte
}
type pollResult struct {
	Seq, Quality string
	Events       []Input
}

func newSession(key, mode, pin string, until time.Time) *reverseSession {
	ctx, cancel := context.WithDeadline(context.Background(), until)
	return &reverseSession{id: key, mode: mode, pin: pin, until: until, seen: time.Now(), ctx: ctx, cancel: cancel, requests: make(chan *frameRequest), inputReady: make(chan struct{}, 1)}
}
func (a *App) validSession(s *reverseSession) bool {
	return s != nil && s == a.reverse && s.pin == a.config.Peer && s.ctx.Err() == nil && time.Now().Before(s.until)
}
func (a *App) expireReverse(s *reverseSession) {
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ticker.C:
		case <-s.ctx.Done():
		}
		a.Lock()
		if !a.validSession(s) || time.Since(s.seen) > 10*time.Second {
			if a.reverse == s {
				a.stopScreen()
			}
			a.Unlock()
			return
		}
		a.Unlock()
	}
}
func (a *App) remoteWindows(w http.ResponseWriter, r *http.Request, role, pin string) {
	q := r.URL.Query()
	key := q.Get("id")
	path := r.URL.Path
	a.Lock()
	if role != "pc" || a.role != "mac" || pin == "" || a.config.Peer != pin || r.Method != "POST" || len(key) != 48 {
		a.Unlock()
		fail(w, "未配对的桌面会话", 403)
		return
	}
	if path == "/api/reverse/start" {
		defer a.Unlock()
		mode := q.Get("mode")
		hours, err := strconv.Atoi(q.Get("hours"))
		if err != nil || !validGrant(mode, hours) {
			fail(w, "授权设置无效", 400)
			return
		}
		if a.mode != "" || a.granting || a.reverse != nil {
			fail(w, "请先停止当前共享", 409)
			return
		}
		s := newSession(key, mode, pin, time.Now().Add(time.Duration(hours)*time.Hour))
		a.reverse = s
		go a.expireReverse(s)
		reply(w, true)
		return
	}
	s := a.reverse
	if !a.validSession(s) || s.id != key {
		a.Unlock()
		fail(w, "共享已结束", 403)
		return
	}
	s.seen = time.Now()
	if path == "/api/reverse/stop" {
		a.stopScreen()
		a.Unlock()
		reply(w, true)
		return
	}
	a.Unlock()
	switch path {
	case "/api/reverse/poll":
		var jobs <-chan *frameRequest
		var events <-chan struct{}
		if q.Get("lane") == "frame" {
			jobs = s.requests
		} else if q.Get("lane") == "input" && s.mode == "control" {
			events = s.inputReady
		} else {
			fail(w, "未授权控制", 403)
			return
		}
		var result pollResult
		select {
		case <-r.Context().Done():
			return
		case <-s.ctx.Done():
			fail(w, "共享已结束", 403)
			return
		case <-time.After(time.Second):
		case req := <-jobs:
			result.Seq, result.Quality = req.Seq, req.Quality
		case <-events:
			a.Lock()
			if !a.validSession(s) || r.Context().Err() != nil {
				a.Unlock()
				fail(w, "共享已结束", 403)
				return
			}
			result.Events = s.takeInput()
			a.Unlock()
		}
		reply(w, result)
	case "/api/reverse/picture":
		b, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxPicture))
		if err != nil {
			fail(w, "画面过大", 413)
			return
		}
		a.Lock()
		defer a.Unlock()
		if !a.validSession(s) {
			fail(w, "共享已结束", 403)
			return
		}
		if p := s.pending; p != nil && p.Seq == q.Get("seq") {
			select {
			case p.result <- b:
			default:
			}
		}
		reply(w, true)
	default:
		http.NotFound(w, r)
	}
}

func (a *App) localWindows(w http.ResponseWriter, r *http.Request) {
	a.Lock()
	s := a.reverse
	if a.role != "mac" || !a.validSession(s) || s.id != r.URL.Query().Get("id") {
		a.Unlock()
		fail(w, "Windows 共享已停止", 403)
		return
	}
	a.Unlock()
	switch {
	case r.URL.Path == "/reverse/input" && r.Method == "POST":
		var event Input
		if !decode(r, &event) || !validInput(event) {
			fail(w, "输入无效", 400)
			return
		}
		a.Lock()
		defer a.Unlock()
		if !a.validSession(s) || s.mode != "control" || r.Context().Err() != nil {
			fail(w, "未授权控制", 403)
			return
		}
		if s.enqueue(event) {
			reply(w, true)
		} else {
			fail(w, "输入积压，已取消未执行的操作", 429)
		}
	case r.URL.Path == "/reverse/frame" && r.Method == "GET":
		quality := r.URL.Query().Get("quality")
		if !windowsQuality(quality) {
			fail(w, "未知画质", 400)
			return
		}
		capture.Lock()
		defer capture.Unlock()
		ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
		defer cancel()
		req := &frameRequest{id(), quality, make(chan []byte, 1)}
		a.Lock()
		s.pending = req
		a.Unlock()
		defer func() { a.Lock(); s.pending = nil; a.Unlock() }()
		var data []byte
		select {
		case s.requests <- req:
			select {
			case data = <-req.result:
			case <-ctx.Done():
			case <-s.ctx.Done():
			}
		case <-ctx.Done():
		case <-s.ctx.Done():
		}
		if len(data) == 0 || s.ctx.Err() != nil {
			fail(w, "未收到 Windows 画面，请确认桌面未锁定", 503)
			return
		}
		if quality == "still" {
			w.Header().Set("Content-Type", "image/png")
		} else {
			w.Header().Set("Content-Type", "image/jpeg")
		}
		w.Write(data)
	default:
		http.NotFound(w, r)
	}
}

func windowsQuality(q string) bool {
	_, ok := profiles[q]
	return ok || q == "still"
}

// The Windows host owns the deadline, consent level and cancellation token.
// A peer response cannot extend or upgrade a grant.
type desktopLink struct {
	tr        *http.Transport
	addr, key string
}

func (l desktopLink) call(ctx context.Context, action string, body []byte, out *pollResult) error {
	ctx, cancel := context.WithTimeout(ctx, 7*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, "POST", "https://"+l.addr+"/api/reverse/"+action, bytes.NewReader(body))
	if err != nil {
		return err
	}
	q := req.URL.Query()
	q.Set("id", l.key)
	req.URL.RawQuery = q.Encode()
	resp, err := l.tr.RoundTrip(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return errors.New("桌面连接已结束")
	}
	if out != nil {
		// One batch can contain 32 text entries, each up to 2048 bytes.
		// JSON escaping can turn a single byte into six bytes.
		return json.NewDecoder(io.LimitReader(resp.Body, 512<<10)).Decode(out)
	}
	_, err = io.Copy(io.Discard, io.LimitReader(resp.Body, 1024))
	return err
}
func (a *App) hostWindows(s *reverseSession, l desktopLink, lane string, grab func(string) []byte, inject func(Input)) {
	defer func() {
		a.Lock()
		if a.reverse == s {
			a.stopScreen()
		}
		a.Unlock()
	}()
	for s.ctx.Err() == nil {
		var result pollResult
		if l.call(s.ctx, "poll?lane="+lane, nil, &result) != nil {
			return
		}
		if lane == "frame" {
			if result.Seq == "" {
				continue
			}
			if !windowsQuality(result.Quality) || s.ctx.Err() != nil {
				return
			}
			data := grab(result.Quality)
			if len(data) > maxPicture {
				data = nil
			}
			if l.call(s.ctx, "picture?seq="+url.QueryEscape(result.Seq), data, nil) != nil {
				return
			}
		} else {
			for _, event := range result.Events {
				a.Lock()
				if !a.validSession(s) || a.mode != "control" || s.mode != "control" || !validInput(event) {
					a.Unlock()
					return
				}
				a.applyInput(event, inject)
				a.Unlock()
			}
		}
	}
}
