package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type downloadSource struct {
	name   string
	body   io.ReadCloser
	length int64
	peer   string
}

var errDownloadIdle = errors.New("下载长时间没有进展，请检查网络后重试")

// Limit the wait for each network read. A total deadline would break large
// transfers and slow disks, even while the connection is making progress.
type timedDownloadBody struct {
	io.ReadCloser
	cancel context.CancelFunc
	limit  time.Duration
	timer  *time.Timer
}

func (b *timedDownloadBody) Read(p []byte) (int, error) {
	if b.timer == nil {
		b.timer = time.AfterFunc(b.limit, b.cancel)
	} else {
		b.timer.Reset(b.limit)
	}
	n, err := b.ReadCloser.Read(p)
	if !b.timer.Stop() {
		return 0, errDownloadIdle
	}
	return n, err
}

// Only the four existing paired GET routes and the user's current local
// screenshot are eligible. Never fetch a client-supplied origin or redirect.
func (a *App) downloadSource(ctx context.Context, raw string) (downloadSource, error) {
	var src downloadSource
	u, err := url.ParseRequestURI(raw)
	if err != nil || u.IsAbs() || u.Host != "" || u.RawPath != "" || u.Opaque != "" {
		return src, errors.New("下载链接无效")
	}
	q := u.Query()
	switch u.Path {
	case "/shot/image":
		a.Lock()
		defer a.Unlock()
		if img := a.shot; img != nil && img.ID == q.Get("id") && len(img.data) > 0 {
			return downloadSource{img.Name, io.NopCloser(bytes.NewReader(img.data)), int64(len(img.data)), ""}, nil
		}
		return src, errors.New("截图已过期，请重新截取")
	case "/api/download", "/api/archive", "/api/zip", "/api/read":
	default:
		return src, errors.New("不支持该下载类型")
	}
	a.Lock()
	tr, addr, pin := a.client, a.config.Address, a.config.Peer
	a.Unlock()
	if tr == nil || pin == "" {
		return src, errors.New("请先连接 Mac")
	}
	u.Scheme, u.Host = "https", addr
	q.Del("preview")
	u.RawQuery = q.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return src, errors.New("下载请求无效")
	}
	resp, err := tr.RoundTrip(req)
	if err != nil {
		return src, errors.New("连接中断，请确认 Mac 在线")
	}
	disposition, params, err := mime.ParseMediaType(resp.Header.Get("Content-Disposition"))
	if resp.StatusCode != 200 || err != nil || disposition != "attachment" || params["filename"] == "" {
		resp.Body.Close()
		return src, errors.New("文件不可用，请刷新列表或检查共享状态")
	}
	return downloadSource{params["filename"], resp.Body, resp.ContentLength, pin}, nil
}

func publishUnique(dir, tmp, name string) (string, error) {
	safe := portableName(name)
	if !filepath.IsLocal(safe) || safe == "." || safe != filepath.Base(safe) {
		return "", errors.New("文件名无效")
	}
	ext := filepath.Ext(safe)
	for n := 1; n <= 10000; n++ {
		candidate := safe
		if n > 1 {
			candidate = fmt.Sprintf("%s (%d)%s", strings.TrimSuffix(safe, ext), n, ext)
		}
		err := publishDownload(tmp, filepath.Join(dir, candidate))
		if err == nil {
			return candidate, nil
		}
		if !errors.Is(err, os.ErrExist) {
			break
		}
	}
	return "", errors.New("保存失败，请检查文件夹权限、文件名长度或磁盘空间")
}

func (a *App) writeDownload(ctx context.Context, dir string, src downloadSource, progress func(int64) error) (string, error) {
	tmp, err := os.CreateTemp(dir, ".qingdu-*.part")
	if err != nil {
		return "", errors.New("无法写入下载位置，请在设置中重新选择")
	}
	defer os.Remove(tmp.Name())
	defer tmp.Close()
	buf := make([]byte, 256<<10)
	var total int64
	var last time.Time
	for {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		n, readErr := src.body.Read(buf)
		if n > 0 {
			if _, err := tmp.Write(buf[:n]); err != nil {
				return "", errors.New("写入失败，请检查磁盘空间")
			}
			total += int64(n)
			if time.Since(last) >= 250*time.Millisecond {
				if err := progress(total); err != nil {
					return "", err
				}
				last = time.Now()
			}
		}
		if readErr == io.EOF {
			break
		}
		if readErr == errDownloadIdle {
			return "", readErr
		}
		if readErr != nil {
			return "", errors.New("下载中断，请重试")
		}
	}
	if src.length >= 0 && total != src.length {
		return "", errors.New("文件不完整，请重试")
	}
	if src.peer != "" && markDownload(tmp) != nil {
		return "", errors.New("无法写入 Windows 下载标记，请更换位置或恢复默认下载")
	}
	if tmp.Sync() != nil || tmp.Close() != nil {
		return "", errors.New("无法保存，请检查磁盘空间")
	}
	if src.peer != "" {
		a.Lock()
		paired := src.peer == a.config.Peer
		a.Unlock()
		if !paired {
			return "", errors.New("配对已变更，下载已取消")
		}
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	return publishUnique(dir, tmp.Name(), src.name)
}

func (a *App) saveDownload(w http.ResponseWriter, r *http.Request) {
	var x struct{ Source string }
	if !decode(r, &x) || len(x.Source) > 32768 {
		fail(w, "无效的下载请求", 400)
		return
	}
	a.Lock()
	opt := a.options
	a.Unlock()
	dir := opt.Directory
	if opt.Ask {
		var err error
		dir, err = a.pickDownloadDir()
		if err != nil {
			fail(w, err.Error(), 400)
			return
		}
		if dir == "" {
			reply(w, M{"cancelled": true})
			return
		}
	}
	if err := checkDirectory(dir); err != nil {
		fail(w, err.Error(), 400)
		return
	}
	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()
	src, err := a.downloadSource(ctx, x.Source)
	if err != nil {
		fail(w, err.Error(), 400)
		return
	}
	defer src.body.Close()
	if src.peer != "" {
		src.body = &timedDownloadBody{ReadCloser: src.body, cancel: cancel, limit: 45 * time.Second}
	}
	w.Header().Set("Content-Type", "application/x-ndjson")
	enc := json.NewEncoder(w)
	ctrl := http.NewResponseController(w)
	name, err := a.writeDownload(ctx, dir, src, func(n int64) error {
		if err := enc.Encode(M{"loaded": n, "total": src.length}); err != nil {
			return err
		}
		return ctrl.Flush()
	})
	if err != nil {
		enc.Encode(M{"error": err.Error()})
		return
	}
	a.Lock()
	if a.recentDirs == nil {
		a.recentDirs = make(map[string]string)
	}
	key := hash([]byte(dir))
	a.recentDirs[key] = dir
	a.Unlock()
	var size int64
	if st, err := os.Stat(filepath.Join(dir, name)); err == nil {
		size = st.Size()
	}
	enc.Encode(M{"saved": name, "directory": dir, "key": key, "bytes": size})
}
