package main

/*
#cgo LDFLAGS: -framework Carbon
int prepareShot(int hide);
void restoreShot(void);
*/
import "C"
import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"time"
)

//export qdHotkey
func qdHotkey() { go current.quickShot() }

//export qdHotkeyStatus
func qdHotkeyStatus(registered C.int) { current.shotHotkey.Store(registered != 0) }

func revealShot() { C.restoreShot() }
func captureLocal(mode string, delay, hide bool) ([]byte, error) {
	dir, err := os.MkdirTemp("", "Qingdu-shot-")
	if err != nil {
		return nil, errors.New("无法创建截图临时目录")
	}
	defer os.RemoveAll(dir)
	file := filepath.Join(dir, "shot.png")
	var shouldHide C.int
	if hide {
		shouldHide = 1
	}
	if C.prepareShot(shouldHide) == 0 {
		return nil, errors.New("请在「系统设置 → 隐私与安全性 → 录屏与系统录音」允许轻渡录屏，再重新打开应用")
	}
	if hide {
		time.Sleep(300 * time.Millisecond)
	}
	if delay {
		time.Sleep(3 * time.Second)
	}
	args := []string{"-x", "-t", "png"}
	if mode == "region" {
		args = append(args, "-i")
	} else {
		args = append(args, "-m")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	err = exec.CommandContext(ctx, "/usr/sbin/screencapture", append(args, file)...).Run()
	if ctx.Err() != nil {
		return nil, errors.New("截图超时，请重试")
	}
	data, readErr := os.ReadFile(file)
	if mode == "region" && os.IsNotExist(readErr) {
		return nil, nil
	}
	if err != nil || readErr != nil || len(data) == 0 {
		return nil, errors.New("截图失败，请检查录屏权限")
	}
	return data, nil
}
