package main

import (
	"context"
	"encoding/binary"
	"net/http"
	"sync"
	"sync/atomic"
	"time"
)

type videoProfile struct{ width, fps, bitrate int }

var profiles = map[string]videoProfile{
	"native": {3840, 60, 48000000},
	"sharp":  {2560, 60, 26000000},
	"smooth": {1920, 60, 14000000},
	"wan":    {1600, 30, 5000000},
	"lite":   {1280, 30, 2400000},
}

// Each stream owns one encoder. Tokens, unlike Go pointers, may survive in
// in-flight native callbacks after a user revokes access.
type liveVideo struct {
	token   uint64
	packets chan []byte
	ctx     context.Context
	stop    context.CancelFunc
}

var nextToken atomic.Uint64
var streams sync.Map

func newVideo(parent context.Context) *liveVideo {
	ctx, stop := context.WithCancel(parent)
	v := &liveVideo{token: nextToken.Add(1), ctx: ctx, stop: stop, packets: make(chan []byte, 10)}
	streams.Store(v.token, v)
	return v
}
func (v *liveVideo) close() {
	streams.Delete(v.token)
	v.stop()
}
func (v *liveVideo) push(config, data []byte, pts int64) {
	if len(data) == 0 || len(data) > 16<<20 || len(config) > 65535 {
		v.stop()
		return
	}
	// Network byte order: payload length, avcC length, PTS (microseconds),
	// optional avcC, then one AVCC access unit. A zero length is a heartbeat.
	n := len(config) + len(data)
	b := make([]byte, 16+n)
	binary.BigEndian.PutUint32(b, uint32(n))
	binary.BigEndian.PutUint32(b[4:], uint32(len(config)))
	binary.BigEndian.PutUint64(b[8:], uint64(pts))
	copy(b[16:], config)
	copy(b[16+len(config):], data)
	select {
	case v.packets <- b:
	default:
		// Delta frames depend on earlier frames. Reconnect with a fresh IDR
		// instead of dropping arbitrary frames and decoding a corrupted picture.
		v.stop()
	}
}

func (a *App) video(w http.ResponseWriter, r *http.Request, role, pin string) {
	profile, ok := profiles[r.URL.Query().Get("profile")]
	if !ok {
		fail(w, "未知画质", 400)
		return
	}
	a.Lock()
	if role != "pc" || pin == "" || a.config.Peer != pin || a.mode == "" || !time.Now().Before(a.until) {
		a.Unlock()
		fail(w, "共享已停止", 403)
		return
	}
	if a.videoLive != nil {
		a.videoLive.close()
	}
	v := newVideo(r.Context())
	a.videoLive = v
	a.Unlock()
	defer func() {
		v.close()
		a.Lock()
		if a.videoLive == v {
			a.videoLive = nil
		}
		a.Unlock()
	}()
	stop := startCapture(v.token, profile)
	if stop == nil {
		fail(w, "无法启动视频采集", 503)
		return
	}
	defer stop()
	a.serveVideo(w, v, pin)
}
func (a *App) serveVideo(w http.ResponseWriter, v *liveVideo, pin string) {
	ctrl := http.NewResponseController(w)
	heartbeat := time.NewTicker(2 * time.Second)
	defer heartbeat.Stop()
	timeout := time.NewTimer(7 * time.Second)
	defer timeout.Stop()
	started := false
	defer ctrl.SetWriteDeadline(time.Time{})
	for {
		var b []byte
		select {
		case <-v.ctx.Done():
			if !started {
				fail(w, "视频采集已结束", 503)
			}
			return
		case <-timeout.C:
			fail(w, "视频采集启动超时", 503)
			return
		case <-heartbeat.C:
			if !started {
				continue
			}
			b = make([]byte, 16)
		case b = <-v.packets:
			if !started {
				if binary.BigEndian.Uint32(b[4:]) == 0 {
					continue
				}
				timeout.Stop()
				started = true
				w.Header().Set("Content-Type", "application/octet-stream")
				w.Header().Set("Cache-Control", "no-store, no-transform")
			}
		}
		a.Lock()
		valid := a.videoLive == v && pin == a.config.Peer && a.mode != "" && time.Now().Before(a.until)
		a.Unlock()
		if !valid || v.ctx.Err() != nil {
			return
		}
		ctrl.SetWriteDeadline(time.Now().Add(1500 * time.Millisecond))
		if _, err := w.Write(b); err != nil {
			return
		}
		if ctrl.Flush() != nil {
			return
		}
		ctrl.SetWriteDeadline(time.Time{})
	}
}
