package main

import (
	"archive/zip"
	"bytes"
	"fmt"
	"io"
	"io/fs"
	"mime"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode"
)

func (a *App) file(id string) string { return a.path(filepath.Join("files", id)) }
func (a *App) api(w http.ResponseWriter, r *http.Request, role, pin string) {
	p := r.URL.Path
	if strings.HasPrefix(p, "/api/reverse/") {
		a.remoteWindows(w, r, role, pin)
		return
	}
	if r.Method == "POST" {
		switch p {
		case "/api/batch":
			a.updateBatch(w, r, role, pin)
			return
		case "/api/show":
			var x struct{ ID string }
			if role != "mac" || !decode(r, &x) {
				fail(w, "需要从 Mac 发起", 403)
				return
			}
			a.Lock()
			defer a.Unlock()
			if time.Now().After(a.viewerUntil) {
				fail(w, "请先在 Windows 开启大屏模式", 409)
				return
			}
			if !slices.ContainsFunc(a.config.Items, func(it Item) bool { return it.ID == x.ID }) {
				fail(w, "记录已移除", 404)
				return
			}
			a.showID = x.ID
			reply(w, true)
			return
		case "/api/leave":
			a.Lock()
			defer a.Unlock()
			if role != "pc" || pin != a.config.Peer {
				fail(w, "无法操作", 403)
				return
			}
			a.viewerUntil = time.Time{}
			a.showID = ""
			reply(w, true)
			return
		case "/api/unpair":
			a.Lock()
			defer a.Unlock()
			if role != "pc" || pin == "" || pin != a.config.Peer {
				fail(w, "未配对", 403)
				return
			}
			previous := a.config
			a.forget()
			if a.save() != nil {
				a.config = previous
				fail(w, "无法移除配对", 500)
				return
			}
			reply(w, true)
			return
		case "/api/input":
			a.input(w, r, role, pin)
			return
		case "/api/file", "/api/text":
			a.store(w, r, role, pin)
			return
		case "/api/star", "/api/delete":
			var x struct{ ID string }
			if !decode(r, &x) {
				fail(w, "无效请求", 400)
				return
			}
			a.Lock()
			defer a.Unlock()
			if pin != "" && pin != a.config.Peer {
				fail(w, "已断开", 403)
				return
			}
			old := a.config.Items
			list := slices.Clone(old)
			i := slices.IndexFunc(list, func(it Item) bool { return it.ID == x.ID })
			if i < 0 {
				fail(w, "已删除", 404)
				return
			}
			if p == "/api/delete" {
				if role != "mac" && list[i].From != "pc" {
					fail(w, "只可撤回自己发送的内容", 403)
					return
				}
				list = slices.Delete(list, i, i+1)
			} else {
				list[i].Star = !list[i].Star
			}
			a.config.Items = list
			if a.save() != nil {
				a.config.Items = old
				fail(w, "无法保存变更", 500)
				return
			}
			if p == "/api/delete" && a.showID == x.ID {
				a.showID = ""
			}
			if p == "/api/delete" && old[i].Text == "" {
				if err := os.Remove(a.file(x.ID)); err != nil && !os.IsNotExist(err) {
					reply(w, M{"cleanupFailed": 1})
					return
				}
			}
			reply(w, true)
			return
		}
	}
	if r.Method != "GET" {
		fail(w, "不支持此操作", 405)
		return
	}
	switch p {
	case "/api/ping":
		reply(w, true)
	case "/api/state":
		a.Lock()
		mode := a.mode
		if time.Now().After(a.until) {
			mode = ""
		}
		if role == "pc" && r.URL.Query().Get("show") == "1" {
			a.viewerUntil = time.Now().Add(8 * time.Second)
		}
		state := M{"batch": true, "showID": a.showID, "presenting": time.Now().Before(a.viewerUntil), "revision": a.revision, "online": role == "pc" || time.Since(a.seen) < 15*time.Second, "mode": mode, "until": a.until.UnixMilli(), "folder": folderName(a.config.Folder)}
		state["bidirectional"] = true
		if role == "mac" {
			state["peerVersion"] = a.peerVersion
		} else {
			state["peerVersion"] = appVersion
		}
		if s := a.reverse; a.validSession(s) {
			state["reverseMode"], state["reverseUntil"], state["reverseID"] = s.mode, s.until.UnixMilli(), s.id
		}
		if r.URL.Query().Get("rev") != a.revision {
			state["items"] = a.config.Items
		}
		a.Unlock()
		reply(w, state)
	case "/api/video":
		a.video(w, r, role, pin)
	case "/api/frame":
		a.frame(w, r, role, pin)
	case "/api/archive":
		a.downloadBatch(w, r, pin)
	case "/api/download":
		a.Lock()
		for _, it := range a.config.Items {
			if it.ID == r.URL.Query().Get("id") && it.Text == "" {
				a.Unlock()
				f, e := os.Open(a.file(it.ID))
				if e != nil {
					fail(w, "文件已不存在", 404)
					return
				}
				defer f.Close()
				info, err := f.Stat()
				if err != nil || !info.Mode().IsRegular() || info.Size() != it.Size {
					fail(w, "轻渡中的文件副本不完整，请从源设备重新发送", 409)
					return
				}
				serve(w, r, f, it.Name, info.ModTime())
				return
			}
		}
		a.Unlock()
		fail(w, "文件已移除", 404)
	case "/api/browse", "/api/read", "/api/zip":
		a.browse(w, r)
	default:
		http.NotFound(w, r)
	}
}
func folderName(dir string) string {
	if dir == "" {
		return ""
	}
	return filepath.Base(dir)
}
func cleanName(s string) string {
	s = path.Base(strings.ReplaceAll(s, "\\", "/"))
	return strings.Map(func(c rune) rune {
		if unicode.IsControl(c) || unicode.Is(unicode.Bidi_Control, c) || strings.ContainsRune("/<>:\"|?*", c) {
			return '_'
		}
		return c
	}, s)
}
func (a *App) store(w http.ResponseWriter, r *http.Request, role, pin string) {
	var it Item
	var err error
	if r.URL.Path == "/api/file" {
		token := r.Header.Get("X-Qingdu-Upload")
		if len(token) > 64 {
			fail(w, "传输编号无效", 400)
			return
		}
		it, err = a.receiveFile(role, pin, r.URL.Query().Get("name"), r.ContentLength, r.Body, token)
	} else {
		var x struct{ Text string }
		if !decode(r, &x) {
			fail(w, "无效文字", 400)
			return
		}
		it, err = a.acceptText(role, pin, x.Text)
	}
	if err != nil {
		fail(w, err.Error(), 400)
		return
	}
	reply(w, it)
}
func (a *App) acceptText(role, pin, text string) (Item, error) {
	if strings.TrimSpace(text) == "" || len(text) > 256<<10 {
		return Item{}, fmt.Errorf("文字为空或超过 256 KB")
	}
	it := Item{ID: id(), From: role, Time: time.Now().UnixMilli(), Text: text, Size: int64(len(text))}
	return a.commit(pin, it)
}
func (a *App) acceptFile(role, pin, name string, size int64, src io.Reader) (Item, error) {
	return a.receiveFile(role, pin, name, size, src, "")
}
func (a *App) receiveFile(role, pin, name string, size int64, src io.Reader, token string) (Item, error) {
	it := Item{ID: id(), From: role, Time: time.Now().UnixMilli(), Name: cleanName(name), UploadID: token, Size: size}
	if it.Name == "" || it.Name == "." || it.Name == ".." || len(it.Name) > 1024 {
		return it, fmt.Errorf("无效文件名")
	}
	if size < 0 || size > 64<<30 {
		return it, fmt.Errorf("请发送不超过 64 GB 的单个文件")
	}
	// A lost acknowledgement can trigger another multi-GB upload. Compare the
	// stream directly instead of requiring room for a second copy on disk.
	if token != "" {
		a.Lock()
		saved, err := a.priorUpload(pin, it)
		a.Unlock()
		if err != nil {
			return Item{}, err
		}
		if saved.ID != "" {
			return a.verifyRetry(pin, saved, src)
		}
	}
	f, e := os.OpenFile(a.file(it.ID), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if e != nil {
		return it, fmt.Errorf("无法创建文件")
	}
	it.Size, e = io.Copy(f, io.LimitReader(src, size+1))
	closeErr := f.Close()
	if e != nil || closeErr != nil || it.Size != size {
		os.Remove(a.file(it.ID))
		return it, fmt.Errorf("传输不完整，请检查磁盘空间和连接")
	}
	committed, err := a.commit(pin, it)
	if err == nil && committed.ID == it.ID {
		return committed, nil
	}
	defer os.Remove(a.file(it.ID))
	if err != nil {
		return Item{}, err
	}
	// Another copy finished while this upload was still in progress.
	incoming, err := os.Open(a.file(it.ID))
	if err != nil {
		return Item{}, fmt.Errorf("无法核对传输内容，请重试")
	}
	defer incoming.Close()
	return a.verifyRetry(pin, committed, incoming)
}

func (a *App) verifyRetry(pin string, saved Item, src io.Reader) (Item, error) {
	old, err := os.Open(a.file(saved.ID))
	if err != nil {
		return Item{}, fmt.Errorf("原文件已移除，请重新选择文件发送")
	}
	defer old.Close()
	info, err := old.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() != saved.Size {
		return Item{}, fmt.Errorf("原文件不完整，请重新选择文件发送")
	}
	left, right := make([]byte, 128<<10), make([]byte, 128<<10)
	for size := saved.Size; size > 0; {
		n := min(size, int64(len(left)))
		if _, err := io.ReadFull(old, left[:n]); err != nil {
			return Item{}, fmt.Errorf("无法读取原文件，请重新选择文件发送")
		}
		if _, err := io.ReadFull(src, right[:n]); err != nil {
			return Item{}, fmt.Errorf("传输不完整，请检查连接后重试")
		}
		if !bytes.Equal(left[:n], right[:n]) {
			return Item{}, fmt.Errorf("重试内容与原记录不一致，请重新选择文件发送")
		}
		size -= n
	}
	if _, err := io.ReadFull(src, right[:1]); err != io.EOF {
		return Item{}, fmt.Errorf("重试文件长度有误，请重新选择文件发送")
	}
	// A pairing or a history entry can be removed while the body is read.
	a.Lock()
	defer a.Unlock()
	current, err := a.priorUpload(pin, saved)
	if err != nil {
		return Item{}, err
	}
	if current.ID != saved.ID {
		return Item{}, fmt.Errorf("原记录已变化，请重新选择文件发送")
	}
	return current, nil
}

// Caller holds the application mutex. A zero Item means a new transfer.
func (a *App) priorUpload(pin string, it Item) (Item, error) {
	if pin != "" && pin != a.config.Peer {
		return Item{}, fmt.Errorf("已取消配对")
	}
	if it.UploadID != "" {
		for _, saved := range a.config.Items {
			if saved.UploadID == it.UploadID && saved.From == it.From {
				if saved.Name != it.Name || saved.Size != it.Size {
					return Item{}, fmt.Errorf("任务对应的文件已变化，请重新选择")
				}
				return saved, nil
			}
		}
	}
	return Item{}, nil
}

func (a *App) commit(pin string, it Item) (Item, error) {
	a.Lock()
	defer a.Unlock()
	if saved, err := a.priorUpload(pin, it); err != nil || saved.ID != "" {
		return saved, err
	}
	old := a.config.Items
	a.config.Items = append([]Item{it}, old...)
	if a.save() != nil {
		a.config.Items = old
		return Item{}, fmt.Errorf("保存记录失败")
	}
	if it.From == "mac" && time.Now().Before(a.viewerUntil) {
		a.showID = it.ID
	}
	return it, nil
}
func serve(w http.ResponseWriter, r *http.Request, f io.ReadSeeker, name string, modified time.Time) {
	t := "application/octet-stream"
	disposition := "attachment"
	if r.URL.Query().Get("preview") == "1" {
		if s, ok := map[string]string{".jpg": "image/jpeg", ".jpeg": "image/jpeg", ".png": "image/png", ".bmp": "image/bmp", ".webp": "image/webp", ".gif": "image/gif", ".avif": "image/avif", ".mp4": "video/mp4", ".mov": "video/quicktime", ".webm": "video/webm", ".mp3": "audio/mpeg", ".wav": "audio/wav", ".m4a": "audio/mp4", ".ogg": "audio/ogg", ".pdf": "application/pdf"}[strings.ToLower(path.Ext(name))]; ok {
			t = s
			disposition = "inline"
		}
	}
	w.Header().Set("Content-Type", t)
	w.Header().Set("Content-Disposition", mime.FormatMediaType(disposition, map[string]string{"filename": portableName(name)}))
	w.Header().Set("Content-Security-Policy", "default-src 'none'; frame-ancestors 'self'; object-src 'self'; style-src 'unsafe-inline'")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	http.ServeContent(w, r, name, modified, f)
}

// Never follow links, reveal dotfiles or resolve a path outside the selected folder.
func allowed(root *os.Root, s string) bool {
	if s == "." {
		return true
	}
	if !fs.ValidPath(s) || strings.Contains(s, "\\") {
		return false
	}
	parts := strings.Split(s, "/")
	for i, k := range parts {
		if strings.HasPrefix(k, ".") {
			return false
		}
		fi, e := root.Lstat(strings.Join(parts[:i+1], "/"))
		if e != nil || (!fi.IsDir() && !fi.Mode().IsRegular()) {
			return false
		}
	}
	return true
}

// Check the live share for every read, including a long-running single file.
// Embedding ReadSeeker rather than *os.File prevents io.Copy skipping Read.
type sharedReader struct {
	io.ReadSeeker
	check func() error
}

func (f sharedReader) Read(p []byte) (int, error) {
	if err := f.check(); err != nil {
		return 0, err
	}
	return f.ReadSeeker.Read(p)
}

func addSharedFile(z *zip.Writer, root *os.Root, src, dst string, check func() error) error {
	f, err := root.Open(src)
	if err != nil {
		return err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() {
		return fmt.Errorf("共享文件不可用")
	}
	entry, err := z.CreateHeader(&zip.FileHeader{Name: dst, Method: zip.Store, Modified: info.ModTime()})
	if err != nil {
		return err
	}
	n, err := io.Copy(entry, sharedReader{f, check})
	if err != nil {
		return err
	}
	if n != info.Size() {
		return fmt.Errorf("打包时文件大小已变化")
	}
	return nil
}

func addSharedFolder(z *zip.Writer, root *os.Root, src, dst string, check func() error) error {
	entries, err := fs.ReadDir(root.FS(), src)
	if err != nil {
		return err
	}
	// Keep a separate collision set at each level for files and directories.
	used := make(map[string]bool)
	for _, entry := range entries {
		if err := check(); err != nil {
			return err
		}
		name := entry.Name()
		if strings.HasPrefix(name, ".") || strings.Contains(name, "\\") {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		if !info.IsDir() && !info.Mode().IsRegular() {
			continue
		}
		in := path.Join(src, name)
		if !allowed(root, in) {
			return fmt.Errorf("共享路径已变化")
		}
		out := path.Join(dst, archiveName(Item{Name: name}, used))
		if info.IsDir() {
			err = addSharedFolder(z, root, in, out, check)
		} else {
			err = addSharedFile(z, root, in, out, check)
		}
		if err != nil {
			return err
		}
	}
	// The ZIP path of a descendant already implies its parent.
	if len(used) == 0 {
		_, err = z.Create(dst + "/")
	}
	return err
}

func (a *App) browse(w http.ResponseWriter, r *http.Request) {
	a.Lock()
	dir := a.config.Folder
	a.Unlock()
	if dir == "" {
		fail(w, "Mac 尚未共享文件夹", 404)
		return
	}
	root, e := os.OpenRoot(dir)
	if e != nil {
		fail(w, "无法打开共享目录", 404)
		return
	}
	defer root.Close()
	s := r.URL.Query().Get("path")
	if s == "" {
		s = "."
	}
	if !allowed(root, s) {
		fail(w, "无法访问该路径", 403)
		return
	}
	f, e := root.Open(s)
	if e != nil {
		fail(w, "文件不可用", 404)
		return
	}
	defer f.Close()
	check := func() error {
		if err := r.Context().Err(); err != nil {
			return err
		}
		a.Lock()
		valid := a.config.Folder == dir
		a.Unlock()
		if !valid {
			return fmt.Errorf("共享已停止")
		}
		return nil
	}
	if r.URL.Path == "/api/read" {
		info, err := f.Stat()
		if err != nil || !info.Mode().IsRegular() || check() != nil {
			fail(w, "共享文件不可用", 404)
			return
		}
		serve(w, r, sharedReader{f, check}, path.Base(s), info.ModTime())
		return
	}
	if r.URL.Path == "/api/zip" {
		info, err := f.Stat()
		if err != nil || !info.IsDir() || check() != nil {
			fail(w, "共享目录不可用", 404)
			return
		}
		name := path.Base(s)
		if s == "." {
			name = folderName(dir)
		}
		name = portableName(name)
		w.Header().Set("Content-Type", "application/zip")
		w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": name + ".zip"}))
		z := zip.NewWriter(w)
		if addSharedFolder(z, root, s, name, check) != nil || check() != nil || z.Close() != nil {
			panic(http.ErrAbortHandler)
		}
		return
	}
	entries, e := f.ReadDir(-1)
	if e != nil {
		fail(w, "无法读取目录", 404)
		return
	}
	out := []M{}
	for _, d := range entries {
		if strings.HasPrefix(d.Name(), ".") || strings.Contains(d.Name(), "\\") {
			continue
		}
		info, e := d.Info()
		if e != nil || (!info.IsDir() && !info.Mode().IsRegular()) {
			continue
		}
		out = append(out, M{"Name": d.Name(), "Size": info.Size(), "Dir": info.IsDir(), "Time": info.ModTime().UnixMilli(), "Path": path.Join(s, d.Name())})
	}
	reply(w, out)
}
