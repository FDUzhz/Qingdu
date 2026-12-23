package main

import (
	"context"
	"math"
	"net/http"
	"runtime"
	"strconv"
	"sync"
	"time"
)

type Input struct {
	Kind, Code, Text      string
	X, Y, Delta           float64
	Button, Clicks, Flags int
	Buttons               *uint16 `json:",omitempty"`
	GrantUntil            int64   `json:",omitempty"`
}

var capture sync.Mutex

func (a *App) stopScreen() {
	a.grantEpoch++
	if s := a.reverse; s != nil {
		s.cancel()
		a.reverse = nil
	}
	if link := a.desktop; link != nil {
		a.desktop = nil
		go link.call(context.Background(), "stop", nil, nil)
	}
	if a.videoLive != nil {
		a.videoLive.close()
		a.videoLive = nil
	}
	if a.mode != "" {
		if a.mouseTimer != nil {
			a.mouseTimer.Stop()
			a.mouseTimer = nil
		}
		a.mode = ""
		a.until = time.Time{}
		indicator("")
		releaseInputs()
		clearCapture()
	}
}
func validGrant(mode string, hours int) bool {
	return (mode == "view" || mode == "control") && hours >= 1 && hours <= 24
}

// The viewer echoes the host's deadline verbatim, without comparing device
// clocks. Older viewers omit it. A delayed request from an earlier grant must
// never replace a new stream or deliver a click on a different display.
func (a *App) canView(r *http.Request, role, pin string) bool {
	grant := r.URL.Query().Get("until")
	return (role == "mac" || role == "pc" && pin != "" && a.config.Peer == pin) &&
		a.mode != "" && time.Now().Before(a.until) && r.Context().Err() == nil &&
		(grant == "" || grant == strconv.FormatInt(a.until.UnixMilli(), 10))
}
func (a *App) grant(w http.ResponseWriter, mode string, hours int) {
	if mode == "" {
		a.Lock()
		a.stopScreen()
		a.Unlock()
		reply(w, true)
		return
	}
	if !validGrant(mode, hours) {
		fail(w, "授权设置无效", 400)
		return
	}
	a.Lock()
	pin, addr, tr := a.config.Peer, a.config.Address, a.client
	if pin == "" {
		a.Unlock()
		fail(w, "请先配对另一台电脑", 400)
		return
	}
	if a.mode != "" || a.granting || a.reverse != nil {
		a.Unlock()
		fail(w, "请先停止当前共享或完成授权", 409)
		return
	}
	pc := a.role == "pc"
	if a.test || pc && (runtime.GOOS != "windows" || tr == nil) || !pc && runtime.GOOS != "darwin" {
		a.Unlock()
		fail(w, "请在被控电脑的轻渡应用内授权", 400)
		return
	}
	a.granting = true
	epoch := a.grantEpoch
	a.Unlock()
	err := enableCapture(mode == "control")
	a.Lock()
	defer a.Unlock()
	defer func() { a.granting = false }()
	if err != "" {
		fail(w, err, 403)
		return
	}
	if a.config.Peer != pin || epoch != a.grantEpoch {
		clearCapture()
		fail(w, "授权已取消或配对已变更", 409)
		return
	}
	end := time.Now().Add(time.Duration(hours) * time.Hour)
	if pc {
		s := newSession(id(), mode, pin, end)
		link := desktopLink{tr, addr, s.id}
		a.reverse, a.desktop = s, &link
		a.Unlock()
		err := link.call(s.ctx, "start?mode="+mode+"&hours="+strconv.Itoa(hours), nil, nil)
		a.Lock()
		if err != nil || !a.validSession(s) {
			if a.reverse == s {
				a.stopScreen()
			}
			fail(w, "无法开始共享。请确认 Mac 已更新至 1.5.0、在线且没有其他共享。", 409)
			return
		}
		grab := func(quality string) []byte {
			data, _ := screenshot(quality)
			return data
		}
		go a.hostWindows(s, link, "frame", grab, postInput)
		if mode == "control" {
			go a.hostWindows(s, link, "input", grab, postInput)
		}
	}
	a.mode = mode
	a.until = end
	indicator(mode)
	time.AfterFunc(time.Until(end), func() {
		a.Lock()
		defer a.Unlock()
		if a.until == end {
			a.stopScreen()
		}
	})
	reply(w, true)
}
func (a *App) frame(w http.ResponseWriter, r *http.Request, role, pin string) {
	capture.Lock()
	defer capture.Unlock()
	a.Lock()
	epoch := a.grantEpoch
	ok := a.canView(r, role, pin)
	a.Unlock()
	if !ok {
		fail(w, "共享已停止", 403)
		return
	}
	quality := r.URL.Query().Get("quality")
	data, revoked := screenshot(quality)
	a.Lock()
	if revoked && epoch == a.grantEpoch {
		a.stopScreen()
	}
	stillAllowed := epoch == a.grantEpoch && a.canView(r, role, pin)
	a.Unlock()
	if !stillAllowed {
		fail(w, "共享已停止", 403)
		return
	}
	if len(data) == 0 {
		fail(w, "无法捕获屏幕，请检查 Mac 录屏权限或锁屏状态", 503)
		return
	}
	if quality == "still" {
		w.Header().Set("Content-Type", "image/png")
	} else {
		w.Header().Set("Content-Type", "image/jpeg")
	}
	w.Write(data)
}
func (a *App) input(w http.ResponseWriter, r *http.Request, role, pin string) {
	var x Input
	if !decode(r, &x) || !validInput(x) {
		fail(w, "输入无效", 400)
		return
	}
	a.Lock()
	defer a.Unlock()
	if role != "pc" || !a.canView(r, role, pin) || a.mode != "control" ||
		x.GrantUntil != 0 && x.GrantUntil != a.until.UnixMilli() {
		fail(w, "未授权控制", 403)
		return
	}
	if !canControlDesktop() {
		a.stopScreen()
		fail(w, "屏幕已断开或控制权限已撤销，请在 Mac 上重新授权", 403)
		return
	}
	a.applyInput(x, postInput)
	reply(w, true)
}
func validInput(x Input) bool {
	switch x.Kind {
	case "down", "move", "up", "key", "text", "scroll", "release":
		return !(len(x.Text) > 2048 || len(x.Code) > 32 || x.X < 0 || x.X > 1 || x.Y < 0 || x.Y > 1 || math.Abs(x.Delta) > 1000 || x.Flags < 0 || x.Flags > 15 || x.Button < 0 || x.Button > 2 || x.Clicks < 0 || x.Clicks > 3)
	}
	return false
}
func (a *App) applyInput(x Input, inject func(Input)) {
	// A lost mouseup can be detected on the next unpressed move. Also release
	// the previous button before starting a different drag.
	if a.mouseTimer != nil && (x.Kind == "down" || x.Kind == "move" && x.Buttons != nil && *x.Buttons == 0) {
		a.mouseTimer.Stop()
		a.mouseTimer = nil
		inject(Input{Kind: "release"})
	}
	// Never leave a remote drag pressed when the viewer loses its connection.
	if x.Kind == "down" || x.Kind == "move" && a.mouseTimer != nil {
		a.lastInput = time.Now()
		if a.mouseTimer == nil {
			var timer *time.Timer
			timer = time.AfterFunc(5*time.Second, func() {
				a.Lock()
				defer a.Unlock()
				if a.mouseTimer != timer {
					return
				}
				if d := time.Since(a.lastInput); d < 5*time.Second {
					a.mouseTimer.Reset(5*time.Second - d)
					return
				}
				inject(Input{Kind: "release"})
				a.mouseTimer = nil
			})
			a.mouseTimer = timer
		}
	} else if (x.Kind == "release" || x.Kind == "up") && a.mouseTimer != nil {
		a.mouseTimer.Stop()
		a.mouseTimer = nil
	}
	inject(x)
}
