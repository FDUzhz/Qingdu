package main

import (
	"archive/zip"
	"bytes"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func setup(t *testing.T) *App {
	t.Helper()
	a, err := initApp(t.TempDir(), "mac")
	if err != nil {
		t.Fatal(err)
	}
	a.origin = "http://127.0.0.1:56789"
	return a
}
func expect(t *testing.T, w *httptest.ResponseRecorder, status int) {
	t.Helper()
	if w.Code != status {
		t.Fatalf("expected %d, got %d %s", status, w.Code, w.Body.String())
	}
}
func invoke(a *App, method, path, body string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	w := httptest.NewRecorder()
	a.api(w, r, "pc", "test")
	return w
}
func TestStorage(t *testing.T) {
	a := setup(t)
	a.config.Peer = "test"
	w := invoke(a, "POST", "/api/file?name="+url.QueryEscape("../测试.txt"), "0123456789")
	expect(t, w, 200)
	var it Item
	if json.Unmarshal(w.Body.Bytes(), &it) != nil || it.Name != "测试.txt" {
		t.Fatalf("unexpected record %s", w.Body.String())
	}
	b, e := initApp(a.dir, "mac")
	if e != nil || b.pin != a.pin || len(b.config.Items) != 1 {
		t.Fatal("restart lost device or item", e)
	}
	r := httptest.NewRequest("GET", "/api/download?id="+it.ID, nil)
	r.Header.Set("Range", "bytes=2-5")
	w = httptest.NewRecorder()
	b.api(w, r, "pc", "test")
	expect(t, w, 206)
	if w.Body.String() != "2345" {
		t.Error("range failed")
	}
	rev := b.revision
	w = invoke(b, "GET", "/api/state?rev="+rev, "")
	if strings.Contains(w.Body.String(), "items") {
		t.Fatal("unchanged history was re-sent")
	}
	expect(t, invoke(b, "POST", "/api/star", `{"ID":"`+it.ID+`"}`), 200)
	if b.revision == rev || !b.config.Items[0].Star {
		t.Fatal("star not reflected")
	}
	expect(t, invoke(b, "POST", "/api/delete", `{"ID":"`+it.ID+`"}`), 200)
	if _, e = os.Stat(b.file(it.ID)); !os.IsNotExist(e) {
		t.Fatal("file still exists")
	}
	if _, err := b.acceptFile("pc", "test", "broken", 9, strings.NewReader("partial")); err == nil {
		t.Fatal("partial upload accepted")
	}
	if _, err := b.acceptFile("pc", "revoked", "denied", 1, strings.NewReader("1")); err == nil {
		t.Fatal("revoked upload accepted")
	}
	fs, _ := os.ReadDir(b.path("files"))
	if len(fs) != 0 {
		t.Fatal("orphan files")
	}
}
func TestReadOnlyShare(t *testing.T) {
	a := setup(t)
	root := t.TempDir()
	a.config.Folder = root
	os.Mkdir(filepath.Join(root, "sub"), 0700)
	os.WriteFile(filepath.Join(root, "sub", "x.txt"), []byte("content"), 0600)
	os.WriteFile(filepath.Join(root, ".env"), []byte("secret"), 0600)
	if err := os.Symlink(a.dir, filepath.Join(root, "link")); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"../device.pem", "/etc/hosts", ".env", "link/device.pem", "sub/../.env", "sub//x.txt"} {
		expect(t, invoke(a, "GET", "/api/read?path="+url.QueryEscape(path), ""), 403)
	}
	w := invoke(a, "GET", "/api/read?path=sub/x.txt", "")
	expect(t, w, 200)
	if w.Body.String() != "content" {
		t.Fail()
	}
	expect(t, invoke(a, "POST", "/api/read?path=sub/x.txt", "change"), 405)
	w = invoke(a, "GET", "/api/zip", "")
	expect(t, w, 200)
	z, err := zip.NewReader(bytes.NewReader(w.Body.Bytes()), int64(w.Body.Len()))
	if err != nil || len(z.File) != 1 || !strings.HasSuffix(z.File[0].Name, "/sub/x.txt") {
		t.Fatal("zip scope", err)
	}
	in, e := z.File[0].Open()
	if e != nil {
		t.Fatal(e)
	}
	defer in.Close()
	b, _ := io.ReadAll(in)
	if string(b) != "content" {
		t.Fatal("wrong zip data")
	}
	a.config.Folder = ""
	expect(t, invoke(a, "GET", "/api/read?path=sub/x.txt", ""), 404)
}
func TestAuthorization(t *testing.T) {
	a := setup(t)
	peer := setup(t)
	call := func(method, path string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, path, nil)
		r.RemoteAddr = "192.168.1.2:1024"
		r.TLS = &tls.ConnectionState{PeerCertificates: []*x509.Certificate{peer.cert.Leaf}}
		w := httptest.NewRecorder()
		a.network(w, r)
		return w
	}
	expect(t, call("GET", "/api/state"), 403)
	expect(t, call("POST", "/join"), 403)
	a.pairing = time.Now().Add(time.Minute)
	expect(t, call("POST", "/join?name=test"), 200)
	if a.pending.Code != compareCode(a.pin, peer.pin) {
		t.Fatal("different codes")
	}
	expect(t, call("GET", "/api/state"), 403)
	a.config.Peer = peer.pin
	expect(t, call("GET", "/api/state"), 200)
	expect(t, call("GET", "/api/frame"), 403)
	expect(t, call("POST", "/screen"), 405)
	a.config.Peer = "test"
	expect(t, invoke(a, "POST", "/api/input", `{"Kind":"move"}`), 403)
	a.mode = "view"
	a.until = time.Now().Add(time.Hour)
	expect(t, invoke(a, "POST", "/api/input", `{"Kind":"move"}`), 403)
	a.mode = "control"
	a.until = time.Now().Add(-time.Minute)
	expect(t, invoke(a, "POST", "/api/input", `{"Kind":"move"}`), 403)
	a.mode = ""
	a.config.Peer = peer.pin
	expect(t, call("POST", "/api/unpair"), 200)
	expect(t, call("GET", "/api/state"), 403)
}
func TestLoopback(t *testing.T) {
	a := setup(t)
	a.test = true
	defer func() { a.Lock(); a.stopPairing(); a.Unlock() }()
	r := httptest.NewRequest("POST", a.origin+"/pair", nil)
	w := httptest.NewRecorder()
	a.local(w, r)
	expect(t, w, 403)
	r.Header.Set("Origin", a.origin)
	w = httptest.NewRecorder()
	a.local(w, r)
	expect(t, w, 401)
	r.AddCookie(&http.Cookie{Name: "qd56789", Value: a.secret})
	w = httptest.NewRecorder()
	a.local(w, r)
	expect(t, w, 200)
	r.Host = "untrusted.test:56789"
	w = httptest.NewRecorder()
	a.local(w, r)
	expect(t, w, 403)
}

func TestShotsLocalOnly(t *testing.T) {
	a := setup(t)
	a.config.Peer = "test"
	local := func(method, path string, auth bool) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		r := httptest.NewRequest(method, a.origin+path, nil)
		r.Header.Set("Origin", a.origin)
		if auth {
			r.AddCookie(&http.Cookie{Name: "qd56789", Value: a.secret})
		}
		a.local(w, r)
		return w
	}
	img := &localShot{ID: id(), Name: "测试截图.png", data: []byte("private pixels")}
	a.keepShot(img)
	url := "/shot/image?id=" + img.ID
	expect(t, local("POST", "/shot/take", false), 401)
	expect(t, local("GET", url, false), 401)
	expect(t, invoke(a, "GET", url, ""), 404)
	expect(t, invoke(a, "POST", "/shot/take", `{"Mode":"full"}`), 405)
	if strings.Contains(invoke(a, "GET", "/api/state", "").Body.String(), img.ID) {
		t.Fatal("peer received screenshot metadata")
	}
	w := local("GET", "/local", true)
	expect(t, w, 200)
	var info struct{ Shot map[string]string }
	if json.Unmarshal(w.Body.Bytes(), &info) != nil || info.Shot["ID"] != img.ID || len(info.Shot) != 3 {
		t.Fatal("expected metadata only")
	}
	expect(t, local("POST", "/shot/discard?id=old", true), 200)
	w = local("GET", url+"&save=1", true)
	expect(t, w, 200)
	if !bytes.Equal(w.Body.Bytes(), img.data) || w.Header().Get("Content-Type") != "image/png" || !strings.HasPrefix(w.Header().Get("Content-Disposition"), "attachment") || w.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("invalid screenshot response")
	}
	expect(t, local("POST", "/shot/discard?id="+img.ID, true), 200)
	expect(t, local("GET", url, true), 404)
	if len(a.config.Items) != 0 {
		t.Fatal("preview was auto-sent")
	}
}

func TestBatchArchiveAndRetry(t *testing.T) {
	a := setup(t)
	a.config.Peer = "test"
	first, err := a.receiveFile("pc", "test", "报告.txt", 3, strings.NewReader("one"), "retry-1")
	if err != nil {
		t.Fatal(err)
	}
	// Retry after a restart, as when the server committed but the response was lost.
	a, err = initApp(a.dir, "mac")
	if err != nil {
		t.Fatal(err)
	}
	again, err := a.receiveFile("pc", "test", "报告.txt", 3, strings.NewReader("one"), "retry-1")
	if err != nil || first.ID != again.ID || len(a.config.Items) != 1 {
		t.Fatal("retry committed twice", err)
	}
	files, err := os.ReadDir(a.path("files"))
	if err != nil || len(files) != 1 {
		t.Fatal("redundant file after retry", err)
	}
	second, err := a.acceptFile("pc", "test", "报告.txt", 3, strings.NewReader("two"))
	if err != nil {
		t.Fatal(err)
	}
	textItem, err := a.acceptText("mac", "", "链接和文本")
	if err != nil {
		t.Fatal(err)
	}
	ids := []string{first.ID, second.ID, textItem.ID}
	w := invoke(a, "GET", "/api/archive?id="+strings.Join(ids, "&id="), "")
	expect(t, w, 200)
	z, err := zip.NewReader(bytes.NewReader(w.Body.Bytes()), int64(w.Body.Len()))
	if err != nil || len(z.File) != 3 {
		t.Fatal("invalid archive", err)
	}
	if z.File[0].Name != "报告.txt" || z.File[1].Name != "报告 (2).txt" || !strings.HasSuffix(z.File[2].Name, ".txt") {
		t.Fatal("unsafe or duplicate names")
	}
	for i, want := range []string{"one", "two", textItem.Text} {
		f, err := z.File[i].Open()
		if err != nil {
			t.Fatal(err)
		}
		got, err := io.ReadAll(f)
		f.Close()
		if err != nil || string(got) != want {
			t.Fatal("bad archive content", err)
		}
	}
	do := func(action string, selection []string) *httptest.ResponseRecorder {
		body, _ := json.Marshal(M{"Action": action, "IDs": selection})
		return invoke(a, "POST", "/api/batch", string(body))
	}
	expect(t, do("star", ids), 200)
	expect(t, do("delete", ids), 403)
	expect(t, do("unstar", []string{first.ID, "missing"}), 409)
	if len(a.config.Items) != 3 || !a.config.Items[2].Star {
		t.Fatal("invalid batch was partially applied")
	}
	expect(t, do("delete", ids[:2]), 200)
	if len(a.config.Items) != 1 || a.config.Items[0].ID != textItem.ID {
		t.Fatal("incorrect batch removal")
	}
}
