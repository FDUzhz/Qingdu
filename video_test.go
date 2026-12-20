package main

import (
	"context"
	"encoding/binary"
	"net/http/httptest"
	"testing"
	"time"
)

type flushed struct {
	*httptest.ResponseRecorder
	notify chan struct{}
}

func (f *flushed) Flush() { f.ResponseRecorder.Flush(); f.notify <- struct{}{} }
func TestVideoAuthorization(t *testing.T) {
	a := setup(t)
	a.config.Peer = "test"
	expect(t, invoke(a, "GET", "/api/video?profile=sharp", ""), 403)
	expect(t, invoke(a, "GET", "/api/video?profile=unknown", ""), 400)
	a.mode = "view"
	a.until = time.Now().Add(-time.Second)
	expect(t, invoke(a, "GET", "/api/video?profile=sharp", ""), 403)
	a.until = time.Now().Add(time.Minute)
	r := httptest.NewRequest("GET", "/api/video?profile=sharp", nil)
	w := httptest.NewRecorder()
	a.video(w, r, "pc", "wrong")
	expect(t, w, 403)
}
func TestVideoFlushAndCancel(t *testing.T) {
	a := setup(t)
	a.config.Peer = "test"
	a.mode = "view"
	a.until = time.Now().Add(time.Minute)
	v := newVideo(context.Background())
	defer v.close()
	a.videoLive = v
	w := &flushed{httptest.NewRecorder(), make(chan struct{}, 3)}
	done := make(chan struct{})
	go func() { defer close(done); a.serveVideo(w, v, "test") }()
	v.push(nil, []byte{7}, 0) // An undecodable delta must never start a stream.
	v.push([]byte("example"), []byte{1, 2, 3}, 123456)
	select {
	case <-w.notify:
	case <-time.After(time.Second):
		t.Fatal("no keyframe flush")
	}
	v.push(nil, []byte{4, 5}, 130000)
	select {
	case <-w.notify:
	case <-time.After(time.Second):
		t.Fatal("no delta flush")
	}
	a.Lock()
	a.mode = ""
	v.close()
	a.Unlock()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("video continued after cancel")
	}
	b := w.Body.Bytes()
	if len(b) != 44 || binary.BigEndian.Uint32(b) != 10 || binary.BigEndian.Uint32(b[4:]) != 7 || binary.BigEndian.Uint64(b[8:]) != 123456 || string(b[16:23]) != "example" || binary.BigEndian.Uint32(b[26:]) != 2 || b[43] != 5 {
		t.Fatal("bad wire format")
	}
	if _, ok := streams.Load(v.token); ok {
		t.Fatal("stale native callback still registered")
	}
}
func TestVideoBackpressure(t *testing.T) {
	v := newVideo(context.Background())
	defer v.close()
	for i := 0; i <= cap(v.packets); i++ {
		v.push(nil, []byte{1}, int64(i))
	}
	if v.ctx.Err() == nil {
		t.Fatal("slow connection was allowed to build latency")
	}
}
