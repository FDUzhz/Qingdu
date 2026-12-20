package main

import (
	"errors"
	"mime"
	"net/http"
	"os"
	"sync/atomic"
	"time"
)

type localShot struct {
	ID, Name, Error string
	data            []byte
}
type shotState struct {
	shotHotkey atomic.Bool
	shotBusy   atomic.Bool
	shot       *localShot // Protected by the App mutex. Never persisted or included in /api/state.
}

// Shots live only in the local app. The transfer API is used separately and
// only when the user chooses Send in the preview.
func (a *App) takeShot(mode string, delay, hide bool) (*localShot, error) {
	if mode != "region" && mode != "full" {
		return nil, errors.New("不支持这种截图方式")
	}
	if !a.shotBusy.CompareAndSwap(false, true) {
		return nil, errors.New("已有截图正在进行")
	}
	defer a.shotBusy.Store(false)
	var data []byte
	var err error
	if a.test {
		// Loopback integration tests must never access the desktop.
		data, err = os.ReadFile(a.path("fixture-" + mode + ".png"))
		if os.IsNotExist(err) {
			return nil, nil
		}
	} else {
		defer revealShot()
		data, err = captureLocal(mode, delay, hide)
	}
	if err != nil {
		return nil, err
	}
	if len(data) == 0 {
		return nil, nil
	}
	img := &localShot{ID: id(), Name: "轻渡截图-" + time.Now().Format("20060102-150405") + ".png", data: data}
	a.keepShot(img)
	return img, nil
}
func (a *App) keepShot(img *localShot) {
	a.Lock()
	a.shot = img
	a.Unlock()
	key := img.ID
	time.AfterFunc(10*time.Minute, func() { a.discardShot(key) })
}
func (a *App) discardShot(key string) {
	a.Lock()
	defer a.Unlock()
	if a.shot != nil && a.shot.ID == key {
		a.shot = nil
	}
}
func (a *App) quickShot() {
	if a.shotBusy.Load() {
		return
	}
	_, err := a.takeShot("region", false, true)
	if err != nil {
		a.keepShot(&localShot{ID: id(), Error: err.Error()})
		revealShot()
	}
}
func (a *App) shotAPI(w http.ResponseWriter, r *http.Request) {
	key := r.URL.Query().Get("id")
	switch {
	case r.Method == "POST" && r.URL.Path == "/shot/take":
		var x struct {
			Mode        string
			Delay, Hide bool
		}
		if !decode(r, &x) {
			fail(w, "截图参数错误", 400)
			return
		}
		img, err := a.takeShot(x.Mode, x.Delay, x.Hide)
		if err != nil {
			fail(w, err.Error(), 400)
			return
		}
		reply(w, img)
	case r.Method == "POST" && r.URL.Path == "/shot/discard":
		a.discardShot(key)
		reply(w, true)
	case r.Method == "GET" && r.URL.Path == "/shot/image":
		a.Lock()
		img := a.shot
		a.Unlock()
		if img == nil || img.ID != key || len(img.data) == 0 {
			fail(w, "截图已过期，请重新截取", 404)
			return
		}
		w.Header().Set("Content-Type", "image/png")
		if r.URL.Query().Get("save") == "1" {
			w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": img.Name}))
		}
		w.Write(img.data)
	default:
		http.NotFound(w, r)
	}
}
