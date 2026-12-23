package main

/*
#cgo CFLAGS: -mmacosx-version-min=14.0
#cgo LDFLAGS: -framework Cocoa -framework WebKit -framework ApplicationServices -framework ScreenCaptureKit -framework CoreMedia -framework ImageIO -framework CoreVideo -framework VideoToolbox
#include <stdlib.h>
void runApp(const char*);
char* pick(void);
void showError(const char*);
void status(int);
int permission(int);
void clearCapture(void);
void *startVideo(unsigned long long,int,int,int);
void stopVideo(void*);
void* grab(int,int*);
int qdCanControl(void);
void sendInput(const char*,int,const char*,double,double,int,int,int,int);
*/
import "C"
import (
	"bytes"
	"os"
	"path/filepath"
	"time"
	"unsafe"
)

func nativeRun(url string)  { s := C.CString(url); defer C.free(unsafe.Pointer(s)); C.runApp(s) }
func fatal(msg string)      { s := C.CString(msg); defer C.free(unsafe.Pointer(s)); C.showError(s) }
func chooseDir() string     { s := C.pick(); defer C.free(unsafe.Pointer(s)); return C.GoString(s) }
func indicator(mode string) { C.status(map[string]C.int{"view": 1, "control": 2}[mode]) }
func clearCapture()         { C.clearCapture() }
func enableCapture(control bool) string {
	var ct C.int
	if control {
		ct = 1
	}
	switch C.permission(ct) {
	case 1:
		return "系统没有返回可共享的显示器。请解锁 Mac，确认显示器已连接后重新选择。"
	case 2:
		return "控制需要「辅助功能」权限。请在系统设置 → 隐私与安全性 → 辅助功能中允许应用程序里的轻渡，或改用只读投屏。"
	case 4:
		return "选择屏幕超时，请重新开始授权"
	case 5:
		return "macOS 15.2 以前请只连接一台显示器后共享"
	case 3:
		return "已取消授权"
	}
	return ""
}
func canControlDesktop() bool { return C.qdCanControl() != 0 }
func screenshot(quality string) (data []byte, revoked bool) {
	var n, q C.int
	switch quality {
	case "high":
		q = 1
	case "still":
		q = 2
	}
	p := C.grab(q, &n)
	if p == nil {
		return nil, n < 0
	}
	defer C.free(p)
	return C.GoBytes(p, n), false
}

//export stopSharing
func stopSharing() { current.Lock(); defer current.Unlock(); current.stopScreen() }

var keymap = map[string]int{
	"KeyA": 0, "KeyS": 1, "KeyD": 2, "KeyF": 3, "KeyH": 4, "KeyG": 5, "KeyZ": 6, "KeyX": 7, "KeyC": 8, "KeyV": 9, "KeyB": 11, "KeyQ": 12, "KeyW": 13, "KeyE": 14, "KeyR": 15, "KeyY": 16, "KeyT": 17,
	"Digit1": 18, "Digit2": 19, "Digit3": 20, "Digit4": 21, "Digit6": 22, "Digit5": 23, "Equal": 24, "Digit9": 25, "Digit7": 26, "Minus": 27, "Digit8": 28, "Digit0": 29, "BracketRight": 30, "KeyO": 31, "KeyU": 32, "BracketLeft": 33, "KeyI": 34, "KeyP": 35, "Enter": 36, "KeyL": 37, "KeyJ": 38, "Quote": 39, "KeyK": 40, "Semicolon": 41, "Backslash": 42, "Comma": 43, "Slash": 44, "KeyN": 45, "KeyM": 46, "Period": 47, "Tab": 48, "Space": 49, "Backquote": 50, "Backspace": 51, "Escape": 53, "Home": 115, "PageUp": 116, "Delete": 117, "End": 119, "PageDown": 121, "ArrowLeft": 123, "ArrowRight": 124, "ArrowDown": 125, "ArrowUp": 126,
}

func postInput(x Input) {
	key, ok := keymap[x.Code]
	if x.Kind == "key" && !ok {
		return
	}
	k := C.CString(x.Kind)
	defer C.free(unsafe.Pointer(k))
	s := C.CString(x.Text)
	defer C.free(unsafe.Pointer(s))
	C.sendInput(k, C.int(key), s, C.double(x.X), C.double(x.Y), C.int(x.Delta), C.int(x.Button), C.int(x.Clicks), C.int(x.Flags))
}
func releaseInputs() { postInput(Input{Kind: "release"}) }

//export quickFile
func quickFile(path *C.char) C.int {
	file := C.GoString(path)
	f, err := os.Open(file)
	if err != nil {
		return 0
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil || !st.Mode().IsRegular() {
		return 0
	}
	if _, err = current.acceptFile("mac", "", filepath.Base(file), st.Size(), f); err != nil {
		return 0
	}
	return 1
}

//export quickText
func quickText(text *C.char) C.int {
	if _, err := current.acceptText("mac", "", C.GoString(text)); err != nil {
		return 0
	}
	return 1
}

//export quickImage
func quickImage(data unsafe.Pointer, n C.int) C.int {
	if n < 1 {
		return 0
	}
	src := bytes.NewReader(unsafe.Slice((*byte)(data), int(n)))
	if _, err := current.acceptFile("mac", "", "截图-"+time.Now().Format("20060102-150405")+".png", int64(n), src); err != nil {
		return 0
	}
	return 1
}

func startCapture(token uint64, p videoProfile) func() {
	ptr := C.startVideo(C.ulonglong(token), C.int(p.width), C.int(p.fps), C.int(p.bitrate))
	if ptr == nil {
		return nil
	}
	return func() { C.stopVideo(ptr) }
}

//export qdVideoPacket
func qdVideoPacket(token C.ulonglong, data unsafe.Pointer, n C.int, config unsafe.Pointer, c C.int, pts C.longlong) {
	obj, ok := streams.Load(uint64(token))
	if !ok {
		return
	}
	v := obj.(*liveVideo)
	if n < 0 {
		current.Lock()
		if current.videoLive == v {
			current.stopScreen()
		}
		current.Unlock()
	}
	if n <= 0 || c < 0 {
		v.stop()
		return
	}
	v.push(unsafe.Slice((*byte)(config), int(c)), unsafe.Slice((*byte)(data), int(n)), int64(pts))
}
