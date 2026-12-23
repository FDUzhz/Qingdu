package main

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"io"
	"mime"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

func TestTransferRetryConflict(t *testing.T) {
	a := setup(t)
	a.config.Peer = "test"
	// The first chunk matches, but the last byte changed after a lost response.
	prefix := strings.Repeat("x", 128<<10)
	send := func(last string) (Item, error) {
		return a.receiveFile("pc", "test", "报告.txt", int64(len(prefix)+1), strings.NewReader(prefix+last), "retry-conflict")
	}
	item, err := send("a")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := send("b"); err == nil {
		t.Fatal("different file acknowledged as a retry")
	}
	if len(a.config.Items) != 1 {
		t.Fatal("unexpected history change")
	}
	if files, err := os.ReadDir(a.path("files")); err != nil || len(files) != 1 {
		t.Fatal("orphan after retry", err)
	}
	if b, err := os.ReadFile(a.file(item.ID)); err != nil || string(b) != prefix+"a" {
		t.Fatal("original modified", err)
	}
	if err := os.Truncate(a.file(item.ID), 1); err != nil {
		t.Fatal(err)
	}
	for _, route := range []string{"download", "archive"} {
		expect(t, invoke(a, "GET", "/api/"+route+"?id="+item.ID, ""), 409)
	}
	if _, err := send("a"); err == nil {
		t.Fatal("truncated original acknowledged as saved")
	}
}

func TestTransferPortableNames(t *testing.T) {
	for raw, want := range map[string]string{
		"COM².txt":        "_COM².txt",
		"LpT³. ":          "_LpT³",
		"CONOUT$":         "_CONOUT$",
		"报告\u202egnp.exe": "报告_gnp.exe",
		"CON" + strings.Repeat(" ", 250) + "x.txt": "_CON.txt",
		"..": "文件",
		"/":  "_",
	} {
		if got := portableName(raw); got != want {
			t.Errorf("%q -> %q, expected %q", raw, got, want)
		}
	}
	long := portableName(strings.Repeat("轻渡", 100) + ".png")
	if !utf8.ValidString(long) || len(long) > 222 || !strings.HasSuffix(long, ".png") {
		t.Fatal("bad truncation", long)
	}
}

func TestTransferPortableFolderZip(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses filenames available on the sending Mac")
	}
	a := setup(t)
	a.config.Folder = t.TempDir()
	root := filepath.Join(a.config.Folder, "报告?")
	for _, dir := range []string{"照片*", "照片?", "空目录"} {
		if err := os.MkdirAll(filepath.Join(root, dir), 0700); err != nil {
			t.Fatal(err)
		}
	}
	for path, body := range map[string]string{
		"照片*/a.txt": "a", "照片?/a.txt": "b", "CON.txt": "1", "_CON.txt": "2", ".env": "secret",
	} {
		if err := os.WriteFile(filepath.Join(root, path), []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	w := invoke(a, "GET", "/api/zip?path="+url.QueryEscape("报告?"), "")
	expect(t, w, 200)
	z, err := zip.NewReader(bytes.NewReader(w.Body.Bytes()), int64(w.Body.Len()))
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"报告_/照片_/a.txt": "a", "报告_/照片_ (2)/a.txt": "b", "报告_/_CON.txt": "1", "报告_/_CON (2).txt": "2", "报告_/空目录/": ""}
	for _, entry := range z.File {
		f, err := entry.Open()
		if err != nil {
			t.Fatal(err)
		}
		body, err := io.ReadAll(f)
		f.Close()
		if expected, ok := want[entry.Name]; !ok || err != nil || expected != string(body) {
			t.Fatalf("unexpected entry %q (%q), %v", entry.Name, body, err)
		}
		delete(want, entry.Name)
	}
	if len(want) > 0 {
		t.Fatal("missing entries", want)
	}
	w = invoke(a, "GET", "/api/read?path="+url.QueryEscape("报告?/CON.txt"), "")
	expect(t, w, 200)
	if _, p, err := mime.ParseMediaType(w.Header().Get("Content-Disposition")); err != nil || p["filename"] != "_CON.txt" {
		t.Fatal("bad suggested download name", p, err)
	}
}

type revokingResponse struct {
	*httptest.ResponseRecorder
	revoke func()
}

func (w revokingResponse) Write(b []byte) (int, error) {
	n, err := w.ResponseRecorder.Write(b)
	w.revoke()
	return n, err
}

func TestTransferStopSharingDuringRead(t *testing.T) {
	a := setup(t)
	a.config.Folder = t.TempDir()
	data := make([]byte, 256<<10)
	if err := os.WriteFile(filepath.Join(a.config.Folder, "file"), data, 0600); err != nil {
		t.Fatal(err)
	}
	w := revokingResponse{httptest.NewRecorder(), func() { a.Lock(); a.config.Folder = ""; a.Unlock() }}
	a.browse(w, httptest.NewRequest("GET", "/api/read?path=file", nil))
	if w.Code != 200 || w.Body.Len() == 0 || w.Body.Len() >= len(data) {
		t.Fatal("expected partial transfer on revocation", w.Code, w.Body.Len())
	}
}

type stalledReader struct{ ctx context.Context }

func (b stalledReader) Read([]byte) (int, error) {
	<-b.ctx.Done()
	return 0, b.ctx.Err()
}

func TestTransferIdleTimeout(t *testing.T) {
	a := setup(t)
	dir := t.TempDir()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	data := io.MultiReader(strings.NewReader("partial"), stalledReader{ctx})
	body := &timedDownloadBody{ReadCloser: io.NopCloser(data), cancel: cancel, limit: 20 * time.Millisecond}
	src := downloadSource{name: "video.mov", body: body, length: -1, peer: "test"}
	if _, err := a.writeDownload(ctx, dir, src, func(int64) error { return nil }); !errors.Is(err, errDownloadIdle) {
		t.Fatal("idle download was not interrupted", err)
	}
	if files, err := os.ReadDir(dir); err != nil || len(files) != 0 {
		t.Fatal("orphan after timeout", err)
	}
}

type firstRead struct {
	io.Reader
	hook func()
}

func (r *firstRead) Read(p []byte) (int, error) {
	if fn := r.hook; fn != nil {
		r.hook = nil
		fn()
	}
	return r.Reader.Read(p)
}

func TestTransferOverlappingRetries(t *testing.T) {
	a := setup(t)
	a.config.Peer = "test"
	send := func(src io.Reader) (Item, error) {
		return a.receiveFile("pc", "test", "photo.jpg", 3, src, "same-task")
	}
	// Let the second upload commit after the first opened its temporary file.
	var firstID string
	first, err := send(&firstRead{strings.NewReader("abc"), func() {
		other, err := send(strings.NewReader("abc"))
		if err != nil {
			t.Fatal(err)
		}
		firstID = other.ID
	}})
	if err != nil || first.ID != firstID || len(a.config.Items) != 1 {
		t.Fatal("retry lost the original history", err)
	}
	for _, data := range []string{"ab", "abcd"} {
		if _, err := send(strings.NewReader(data)); err == nil {
			t.Fatal("retry accepted the wrong length", data)
		}
	}
	_, err = send(&firstRead{strings.NewReader("abc"), func() {
		if files, err := os.ReadDir(a.path("files")); err != nil || len(files) != 1 {
			t.Fatal("unexpected retry copy", err)
		}
		a.config.Peer = ""
	}})
	if err == nil {
		t.Fatal("revoked retry acknowledged")
	}
}

func TestTransferDeepDestination(t *testing.T) {
	dir := filepath.Join(t.TempDir(), strings.Repeat("dir", 40), strings.Repeat("sub", 40))
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	a := setup(t)
	for _, want := range []string{"deep.txt", "deep (2).txt"} {
		src := downloadSource{name: "deep.txt", body: io.NopCloser(strings.NewReader("ok")), length: 2}
		got, err := a.writeDownload(context.Background(), dir, src, func(int64) error { return nil })
		if err != nil || got != want {
			t.Fatal("deep download", got, err)
		}
	}
}
