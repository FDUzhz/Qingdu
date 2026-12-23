package main

import (
	"bytes"
	"image/jpeg"
	"image/png"
	"runtime"
	"syscall"
	"unicode/utf16"
	"unsafe"
)

const wmSharing = 0x8000 + 67

var stopBar, barClass uintptr

func indicator(mode string) {
	if h := mainHandle.Load(); h != 0 {
		postMessage.Call(h, wmSharing, map[string]uintptr{"view": 1, "control": 2}[mode], 0)
	}
}
func clearCapture() {}
func enableCapture(control bool) string {
	h := mainHandle.Load()
	if h == 0 {
		return "请在 Windows 轻渡窗口中启动共享"
	}
	action := "查看 Windows 主屏幕"
	if control {
		action = "查看主屏幕并使用键鼠控制这台 Windows 电脑"
	}
	msg := "允许已配对的 Mac " + action + "？\n\n对方将看到屏幕上的所有信息。点击屏幕顶部的停止按钮或在轻渡中停止共享。"
	answer, _, _ := user32.NewProc("MessageBoxW").Call(h, uintptr(unsafe.Pointer(utf(msg))), uintptr(unsafe.Pointer(utf("轻渡 · 确认限时共享"))), 0x10000|0x100|0x30|4)
	if answer != 6 {
		return "已取消授权"
	}
	return ""
}
func stopWindowsSharing() {
	current.Lock()
	current.stopScreen()
	current.Unlock()
}
func sharingProc(h, msg, w, l uintptr) uintptr {
	if msg == 0x111 && w&0xffff == 1 || msg == 0x10 {
		stopWindowsSharing()
		return 0
	}
	v, _, _ := defaultProc.Call(h, msg, w, l)
	return v
}

// The stop button stays visible even when the embedded browser is minimized.
func showSharing(h, mode uintptr) {
	if stopBar != 0 {
		destroyWindow.Call(stopBar)
		stopBar = 0
		user32.NewProc("UnregisterHotKey").Call(h, 2)
	}
	title := "轻渡"
	if compatURL != "" {
		title += " · 兼容模式"
	}
	if mode == 0 {
		user32.NewProc("SetWindowTextW").Call(h, uintptr(unsafe.Pointer(utf(title))))
		return
	}
	title += " · Mac 正在查看"
	if mode == 2 {
		title = "轻渡 · Mac 可控制此电脑"
	}
	user32.NewProc("SetWindowTextW").Call(h, uintptr(unsafe.Pointer(utf(title))))
	instance, _, _ := kernel32.NewProc("GetModuleHandleW").Call(0)
	if barClass == 0 {
		cl := windowClass{Instance: instance, Name: utf("QingduSharing"), Proc: syscall.NewCallback(sharingProc), Background: 6}
		cl.Size = uint32(unsafe.Sizeof(cl))
		barClass, _, _ = user32.NewProc("RegisterClassExW").Call(uintptr(unsafe.Pointer(&cl)))
	}
	dpi := max(96, metric(11)*3)
	width, height := uintptr(270*dpi/96), uintptr(34*dpi/96)
	stopBar, _, _ = createWindow.Call(0x08000088, barClass, 0, 0x80000000, uintptr(metric(0)/2)-width/2, 0, width, height, 0, 0, instance, 0)
	if stopBar == 0 {
		stopWindowsSharing()
		return
	}
	b, _, _ := createWindow.Call(0, uintptr(unsafe.Pointer(utf("BUTTON"))), uintptr(unsafe.Pointer(utf(title+"  |  停止共享"))), 0x50000000, 0, 0, width, height, stopBar, 1, instance, 0)
	if b == 0 {
		stopWindowsSharing()
		return
	}
	showWindow.Call(stopBar, 4)
	user32.NewProc("RegisterHotKey").Call(h, 2, 0x4003, 0x1b)
}

// Windows uses the authenticated reverse session, never direct /api/input.
func canControlDesktop() bool { return false }
func screenshot(q string) (data []byte, revoked bool) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	img, err := desktopImage("remote", profiles[q].width)
	if err != nil || img == nil {
		return nil, false
	}
	var buf bytes.Buffer
	if q == "still" {
		enc := png.Encoder{CompressionLevel: png.BestSpeed}
		err = enc.Encode(&buf, img)
	} else {
		quality := 83
		if q == "native" || q == "sharp" {
			quality = 90
		} else if q == "lite" || q == "wan" {
			quality = 70
		}
		err = jpeg.Encode(&buf, img, &jpeg.Options{Quality: quality})
	}
	if err != nil {
		return nil, false
	}
	return buf.Bytes(), false
}

// Win64 INPUT's union begins at offset 8 and occupies 32 bytes.
type desktopInput struct {
	Type, pad   uint32
	A, B, C, D  uint32
	Time, align uint32
	Extra       uintptr
}

func keyInput(vk, scan, flags uint32) desktopInput {
	return desktopInput{Type: 1, A: vk | scan<<16, B: flags}
}

var heldButton uint32

func releaseInputs() { postInput(Input{Kind: "release"}) }

var desktopKeys = map[string]uint32{
	"Backspace": 8, "Tab": 9, "Enter": 13, "Escape": 27, "Space": 32, "PageUp": 33, "PageDown": 34, "End": 35, "Home": 36, "ArrowLeft": 37, "ArrowUp": 38, "ArrowRight": 39, "ArrowDown": 40, "Insert": 45, "Delete": 46,
	"Semicolon": 186, "Equal": 187, "Comma": 188, "Minus": 189, "Period": 190, "Slash": 191, "Backquote": 192, "BracketLeft": 219, "Backslash": 220, "BracketRight": 221, "Quote": 222,
}

func virtualKey(code string) uint32 {
	if len(code) == 4 && code[:3] == "Key" && code[3] >= 'A' && code[3] <= 'Z' {
		return uint32(code[3])
	}
	if len(code) == 6 && code[:5] == "Digit" && code[5] >= '0' && code[5] <= '9' {
		return uint32(code[5])
	}
	return desktopKeys[code]
}
func postInput(x Input) {
	var events []desktopInput
	switch x.Kind {
	case "key":
		vk := virtualKey(x.Code)
		if vk == 0 {
			return
		}
		var mods []uint32
		for i, k := range []uint32{17, 16, 18} {
			if x.Flags&(1<<i) != 0 {
				mods = append(mods, k)
				events = append(events, keyInput(k, 0, 0))
			}
		}
		var flags uint32
		if vk >= 33 && vk <= 46 {
			flags = 1
		}
		events = append(events, keyInput(vk, 0, flags), keyInput(vk, 0, flags|2))
		for i := len(mods) - 1; i >= 0; i-- {
			events = append(events, keyInput(mods[i], 0, 2))
		}
	case "text":
		for _, c := range utf16.Encode([]rune(x.Text)) {
			events = append(events, keyInput(0, uint32(c), 4), keyInput(0, uint32(c), 6))
		}
	case "scroll":
		events = append(events, desktopInput{C: uint32(-int32(x.Delta)), D: 0x800})
	case "down", "up", "move", "release":
		if x.Kind != "release" {
			user32.NewProc("SetCursorPos").Call(uintptr(x.X*float64(metric(0)-1)+0.5), uintptr(x.Y*float64(metric(1)-1)+0.5))
		}
		if x.Kind == "move" {
			return
		}
		if heldButton != 0 {
			events = append(events, desktopInput{D: heldButton})
			heldButton = 0
		}
		if x.Kind == "down" {
			flags := [3]uint32{2, 32, 8}[x.Button]
			heldButton = flags << 1
			events = append(events, desktopInput{D: flags})
		}
	}
	if len(events) > 0 {
		user32.NewProc("SendInput").Call(uintptr(len(events)), uintptr(unsafe.Pointer(&events[0])), unsafe.Sizeof(events[0]))
	}
}
