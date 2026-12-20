package main

import (
	"encoding/hex"
	"encoding/json"
	"errors"
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"sync/atomic"
)

// These settings never travel through the paired API, even on a Mac.
type localOptions struct {
	Directory string          `json:"directory,omitempty"`
	Ask       bool            `json:"ask,omitempty"`
	Removed   map[string]bool `json:"removed,omitempty"`
}
type localStorage struct {
	options    localOptions
	picking    atomic.Bool
	recentDirs map[string]string
}

func (a *App) loadOptions() {
	data, err := os.ReadFile(a.path("local-options.json"))
	var opt localOptions
	if err == nil && json.Unmarshal(data, &opt) == nil {
		a.options = opt
	}
}
func (a *App) storeOptions(w http.ResponseWriter, next localOptions) {
	b, err := json.Marshal(next)
	if err != nil || writeAtomic(a.path("local-options.json"), b) != nil {
		fail(w, "无法保存本机设置，请检查磁盘空间和写入权限", 500)
		return
	}
	a.options = next
	reply(w, next)
}

func (a *App) history(w http.ResponseWriter, r *http.Request) {
	var x struct {
		Action string
		IDs    []string
	}
	if !decode(r, &x) || (x.Action != "remove" && x.Action != "restore") || len(x.IDs) == 0 || len(x.IDs) > maxBatch {
		fail(w, "请一次选择 1 至 100 条记录", 400)
		return
	}
	a.Lock()
	defer a.Unlock()
	next := a.options
	next.Removed = maps.Clone(next.Removed)
	if next.Removed == nil {
		next.Removed = make(map[string]bool)
	}
	for _, key := range x.IDs {
		if b, err := hex.DecodeString(key); err != nil || len(b) != 24 {
			fail(w, "记录无效", 400)
			return
		}
		if x.Action == "remove" {
			next.Removed[key] = true
		} else {
			delete(next.Removed, key)
		}
	}
	a.storeOptions(w, next)
}

func (a *App) pickDownloadDir() (string, error) {
	if !a.picking.CompareAndSwap(false, true) {
		return "", errors.New("请先完成当前的文件夹选择")
	}
	defer a.picking.Store(false)
	if a.test {
		dir := a.path("test-downloads")
		return dir, os.MkdirAll(dir, 0700)
	}
	return pickDownloadFolder()
}
func checkDirectory(dir string) error {
	if !filepath.IsAbs(dir) {
		return errors.New("请先选择下载位置")
	}
	st, err := os.Stat(dir)
	if err != nil || !st.IsDir() {
		return errors.New("下载文件夹不可用，请确认磁盘已连接或重新选择")
	}
	return nil
}
func (a *App) downloads(w http.ResponseWriter, r *http.Request) {
	if a.role != "pc" || r.Method != "POST" {
		http.NotFound(w, r)
		return
	}
	switch r.URL.Path {
	case "/downloads/save":
		a.saveDownload(w, r)
	case "/downloads/open":
		var x struct{ Key string }
		if !decode(r, &x) {
			fail(w, "无法打开文件夹", 400)
			return
		}
		a.Lock()
		dir := a.options.Directory
		if x.Key != "" {
			dir = a.recentDirs[x.Key]
		}
		a.Unlock()
		if checkDirectory(dir) != nil || !a.test && openDownloadFolder(dir) != nil {
			fail(w, "文件夹已移动或无法打开", 400)
			return
		}
		reply(w, true)
	case "/downloads/location":
		var x struct{ Action string }
		if !decode(r, &x) {
			fail(w, "设置无效", 400)
			return
		}
		var dir string
		switch x.Action {
		case "choose":
			var err error
			dir, err = a.pickDownloadDir()
			if err != nil {
				fail(w, err.Error(), 400)
				return
			}
			if dir == "" || r.Context().Err() != nil {
				reply(w, nil)
				return
			}
			if err = checkDirectory(dir); err != nil {
				fail(w, err.Error(), 400)
				return
			}
			probe, err := os.CreateTemp(dir, ".qingdu-write-*")
			if err != nil {
				fail(w, "此文件夹无法写入，请选择其他位置", 400)
				return
			}
			probe.Close()
			os.Remove(probe.Name())
		case "ask", "default":
		default:
			fail(w, "设置无效", 400)
			return
		}
		a.Lock()
		defer a.Unlock()
		next := a.options
		next.Directory, next.Ask = dir, x.Action == "ask"
		a.storeOptions(w, next)
	default:
		http.NotFound(w, r)
	}
}
