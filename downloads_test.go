package main

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDownloadDestination(t *testing.T) {
	a := setup(t)
	a.role = "pc"
	a.test = true
	expect(t, localDesktop(a, "POST", "/downloads/location", `{"Action":"choose","Directory":"/"}`), 200)
	dir := a.path("test-downloads")
	if a.options.Directory != dir {
		t.Fatal("client supplied destination was used")
	}
	key := id()
	change := func(action string) string { return `{"IDs":["` + key + `"],"Action":"` + action + `"}` }
	expect(t, localDesktop(a, "POST", "/history", change("remove")), 200)
	fresh, err := initApp(a.dir, "pc")
	if err != nil || fresh.options.Directory != dir || !fresh.options.Removed[key] {
		t.Fatal("settings lost on restart", err)
	}
	expect(t, localDesktop(a, "POST", "/history", change("restore")), 200)
	if len(a.options.Removed) != 0 || a.options.Directory != dir {
		t.Fatal("restore damaged settings")
	}
	expect(t, localDesktop(a, "POST", "/history", `{"IDs":["../a"],"Action":"remove"}`), 400)
	expect(t, invoke(a, "POST", "/downloads/location", `{"Action":"choose"}`), 405)
	expect(t, invoke(a, "POST", "/history", change("remove")), 405)
	if strings.Contains(invoke(a, "GET", "/api/state", "").Body.String(), dir) {
		t.Fatal("path was shared")
	}
	a.shot = &localShot{ID: key, Name: "截图.png", data: []byte("PNG")}
	expect(t, localDesktop(a, "POST", "/downloads/save", `{"Source":"/shot/image?id=`+key+`"}`), 200)
	b, err := os.ReadFile(filepath.Join(dir, "截图.png"))
	if err != nil || string(b) != "PNG" {
		t.Fatal("offline screenshot failed", err)
	}
	for _, raw := range []string{"https://invalid.test/api/download", "/api/state", "/api/download/../state", "/shot/image?id=stale", "/api/reverse/poll"} {
		if _, err := a.downloadSource(context.Background(), raw); err == nil {
			t.Fatalf("accepted %q", raw)
		}
	}
	expect(t, localDesktop(a, "POST", "/downloads/location", `{"Action":"default"}`), 200)
	if a.options.Directory != "" || a.options.Ask {
		t.Fatal("reset failed")
	}
}
func TestDownloadPublish(t *testing.T) {
	a := setup(t)
	dir := t.TempDir()
	write := func(ctx context.Context, name, body string, size int64) (string, error) {
		src := downloadSource{name, io.NopCloser(strings.NewReader(body)), size, ""}
		return a.writeDownload(ctx, dir, src, func(int64) error { return nil })
	}
	ctx := context.Background()
	if name, err := write(ctx, "../报告.pdf", "first", 5); err != nil || name != "报告.pdf" {
		t.Fatal(name, err)
	}
	if name, err := write(ctx, "报告.pdf", "second", 6); err != nil || name != "报告 (2).pdf" {
		t.Fatal(name, err)
	}
	if name, err := write(ctx, `..\CON.txt`, "", 0); err != nil || name != "_CON.txt" {
		t.Fatal(name, err)
	}
	if _, err := write(ctx, "missing", "short", 41); err == nil {
		t.Fatal("published short file")
	}
	canceled, stop := context.WithCancel(ctx)
	stop()
	if _, err := write(canceled, "cancel", "", 0); err == nil {
		t.Fatal("published canceled file")
	}
	items, err := os.ReadDir(dir)
	if err != nil || len(items) != 3 {
		t.Fatal("temporary files left behind", items, err)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "报告.pdf")); string(b) != "first" {
		t.Fatal("overwrite")
	}
}
func TestDownloadShare(t *testing.T) {
	m, p := setup(t), setup(t)
	p.role = "pc"
	m.test = true
	m.config.Peer, p.config.Peer = p.pin, m.pin
	m.config.Folder = t.TempDir()
	if err := os.WriteFile(filepath.Join(m.config.Folder, "共享内容.txt"), []byte("hello"), 0600); err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewUnstartedServer(http.HandlerFunc(m.network))
	srv.TLS = &tls.Config{Certificates: []tls.Certificate{m.cert}, ClientAuth: tls.RequireAnyClientCert, MinVersion: tls.VersionTLS13}
	srv.StartTLS()
	defer srv.Close()
	p.client = p.transport(m.pin)
	defer p.client.CloseIdleConnections()
	p.config.Address = srv.Listener.Addr().String()
	p.options.Directory = t.TempDir()
	save := func(source string) []byte {
		data, _ := json.Marshal(M{"Source": source})
		resp := localDesktop(p, "POST", "/downloads/save", string(data))
		expect(t, resp, 200)
		lines := strings.Split(strings.TrimSpace(resp.Body.String()), "\n")
		var result struct{ Saved, Error string }
		if json.Unmarshal([]byte(lines[len(lines)-1]), &result) != nil || result.Saved == "" {
			t.Fatal(resp.Body.String())
		}
		b, err := os.ReadFile(filepath.Join(p.options.Directory, result.Saved))
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	if string(save("/api/read?path="+url.QueryEscape("共享内容.txt"))) != "hello" {
		t.Fatal("shared file mismatch")
	}
	b := save("/api/zip?path=")
	z, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil || len(z.File) != 1 || !strings.HasSuffix(z.File[0].Name, "共享内容.txt") {
		t.Fatal("invalid shared archive", err)
	}
}
