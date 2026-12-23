package main

import (
	"archive/zip"
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

const maxBatch = 100

// Resolve IDs against the current transfer history, never against arbitrary
// paths. Callers hold the app mutex through validation and commit/open.
func (a *App) selection(ids []string, pin string) ([]Item, error) {
	if pin != "" && pin != a.config.Peer {
		return nil, fmt.Errorf("配对已变更")
	}
	if len(ids) == 0 || len(ids) > maxBatch {
		return nil, fmt.Errorf("一次可选择 1 至 %d 条记录", maxBatch)
	}
	byID := make(map[string]Item, len(a.config.Items))
	for _, it := range a.config.Items {
		byID[it.ID] = it
	}
	items := make([]Item, 0, len(ids))
	for _, id := range ids {
		it, ok := byID[id]
		if !ok {
			return nil, fmt.Errorf("记录已变更，请刷新后重新选择")
		}
		items = append(items, it)
		delete(byID, id)
	}
	return items, nil
}

func (a *App) updateBatch(w http.ResponseWriter, r *http.Request, role, pin string) {
	var x struct {
		IDs    []string
		Action string
	}
	if !decode(r, &x) || !slices.Contains([]string{"star", "unstar", "delete"}, x.Action) {
		fail(w, "操作无效", 400)
		return
	}
	a.Lock()
	defer a.Unlock()
	selected, err := a.selection(x.IDs, pin)
	if err != nil {
		fail(w, err.Error(), 409)
		return
	}
	set := make(map[string]bool, len(selected))
	for _, it := range selected {
		if x.Action == "delete" && role != "mac" && it.From != "pc" {
			fail(w, "Windows 只能移除自己发送的记录", 403)
			return
		}
		set[it.ID] = true
	}
	old := a.config.Items
	next := make([]Item, 0, len(old))
	for _, it := range old {
		if set[it.ID] {
			if x.Action == "delete" {
				continue
			}
			it.Star = x.Action == "star"
		}
		next = append(next, it)
	}
	a.config.Items = next
	if a.save() != nil {
		a.config.Items = old
		fail(w, "保存失败，请重试", 500)
		return
	}
	missing := 0
	if x.Action == "delete" {
		if set[a.showID] {
			a.showID = ""
		}
		for _, it := range selected {
			if it.Text == "" {
				if err := os.Remove(a.file(it.ID)); err != nil && !os.IsNotExist(err) {
					missing++
				}
			}
		}
	}
	reply(w, M{"cleanupFailed": missing})
}

func archiveName(it Item, used map[string]bool) string {
	name := it.Name
	if it.Text != "" {
		name = "文字-" + time.UnixMilli(it.Time).Format("20060102-150405") + ".txt"
	}
	name = portableName(name)
	ext := path.Ext(name)
	stem := strings.TrimSuffix(name, ext)
	for n := 2; used[strings.ToLower(name)]; n++ {
		name = fmt.Sprintf("%s (%d)%s", stem, n, ext)
	}
	used[strings.ToLower(name)] = true
	return name
}

// ZIP entries and download suggestions must also work on Windows when the
// sender is a Mac. Leave room for a collision suffix in the destination.
func portableName(raw string) string {
	name := strings.TrimRight(cleanName(raw), " .")
	if len(name) > 222 {
		ext := path.Ext(name)
		if len(ext) > 32 {
			ext = ""
		}
		stem := strings.TrimSuffix(name, ext)
		for len(stem) > 190 {
			_, width := utf8.DecodeLastRuneInString(stem)
			stem = stem[:len(stem)-width]
		}
		name = strings.TrimRight(stem, " .") + ext
	}
	if name == "" {
		name = "文件"
	}
	base, _, _ := strings.Cut(name, ".")
	switch strings.ToUpper(strings.TrimSpace(base)) {
	case "CON", "AUX", "PRN", "NUL", "CONIN$", "CONOUT$",
		"COM1", "COM2", "COM3", "COM4", "COM5", "COM6", "COM7", "COM8", "COM9", "COM¹", "COM²", "COM³",
		"LPT1", "LPT2", "LPT3", "LPT4", "LPT5", "LPT6", "LPT7", "LPT8", "LPT9", "LPT¹", "LPT²", "LPT³":
		name = "_" + name
	}
	return name
}

func (a *App) downloadBatch(w http.ResponseWriter, r *http.Request, pin string) {
	a.Lock()
	items, err := a.selection(r.URL.Query()["id"], pin)
	if err != nil {
		a.Unlock()
		fail(w, err.Error(), 409)
		return
	}
	// Open before writing the response so a missing file fails the whole request.
	readers := make([]io.Reader, len(items))
	for i, it := range items {
		if it.Text != "" {
			readers[i] = strings.NewReader(it.Text)
			continue
		}
		f, err := os.Open(a.file(it.ID))
		if err != nil {
			a.Unlock()
			fail(w, "文件已移除，请刷新后重试", 404)
			return
		}
		defer f.Close()
		if info, err := f.Stat(); err != nil || !info.Mode().IsRegular() || info.Size() != it.Size {
			a.Unlock()
			fail(w, "轻渡中的文件副本不完整，请从源设备重新发送", 409)
			return
		}
		readers[i] = f
	}
	a.Unlock()
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", `attachment; filename="Qingdu-`+time.Now().Format("20060102-150405")+`.zip"`)
	archive := zip.NewWriter(w)
	used := map[string]bool{}
	for i, it := range items {
		header := &zip.FileHeader{Name: archiveName(it, used), Method: zip.Store, Modified: time.UnixMilli(it.Time)}
		dst, err := archive.CreateHeader(header)
		if err != nil {
			panic(http.ErrAbortHandler)
		}
		n, err := io.Copy(dst, readers[i])
		if err != nil || n != it.Size {
			panic(http.ErrAbortHandler)
		}
	}
	if archive.Close() != nil {
		panic(http.ErrAbortHandler)
	}
}
