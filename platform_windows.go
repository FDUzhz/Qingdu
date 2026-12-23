package main

import (
	"flag"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"

	"github.com/wailsapp/go-webview2/pkg/edge"
	"github.com/wailsapp/go-webview2/webviewloader"
	"golang.org/x/sys/windows"
)

var (
	user32        = windows.NewLazySystemDLL("user32.dll")
	kernel32      = windows.NewLazySystemDLL("kernel32.dll")
	shell32       = windows.NewLazySystemDLL("shell32.dll")
	createWindow  = user32.NewProc("CreateWindowExW")
	defaultProc   = user32.NewProc("DefWindowProcW")
	showWindow    = user32.NewProc("ShowWindow")
	setForeground = user32.NewProc("SetForegroundWindow")
	sendMessage   = user32.NewProc("SendMessageW")
	postMessage   = user32.NewProc("PostMessageW")
	destroyWindow = user32.NewProc("DestroyWindow")
	getMetrics    = user32.NewProc("GetSystemMetrics")
	mainHandle    atomic.Uintptr
	browser       *edge.Chromium
	windowReady   bool
	fullscreen    bool
	oldRect       winRect
	compat        = flag.Bool("compat", false, "use the system browser instead of WebView2")
	compatURL     string
	compatLabel   uintptr
	compatButton  uintptr
	compatFont    uintptr
	restartOnce   sync.Once
	closing       atomic.Bool
)

const (
	wmHideShot   = 0x8001
	wmRevealShot = 0x8002
	windowStyle  = 0x00CF0000 | 0x02000000 | 0x04000000
	compatWidth  = 376
	compatHeight = 180
)

type winRect struct{ Left, Top, Right, Bottom int32 }
type windowClass struct {
	Size, Style                        uint32
	Proc                               uintptr
	ClassExtra, WindowExtra            int32
	Instance, Icon, Cursor, Background uintptr
	Menu, Name                         *uint16
	SmallIcon                          uintptr
}
type winMsg struct {
	Hwnd    uintptr
	Message uint32
	W, L    uintptr
	Time    uint32
	X, Y    int32
	Private uint32
}

func utf(s string) *uint16 { p, _ := syscall.UTF16PtrFromString(s); return p }
func metric(idx int) int   { n, _, _ := getMetrics.Call(uintptr(idx)); return int(int32(n)) }
func fatal(s string) {
	user32.NewProc("MessageBoxW").Call(0, uintptr(unsafe.Pointer(utf(s))), uintptr(unsafe.Pointer(utf("轻渡"))), 16)
}
func processMessages() {
	var msg winMsg
	get := user32.NewProc("GetMessageW")
	translate := user32.NewProc("TranslateMessage")
	dispatch := user32.NewProc("DispatchMessageW")
	for {
		result, _, _ := get.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0)
		if int32(result) <= 0 {
			return
		}
		translate.Call(uintptr(unsafe.Pointer(&msg)))
		dispatch.Call(uintptr(unsafe.Pointer(&msg)))
	}
}
func showApp(h uintptr) {
	if iconic, _, _ := user32.NewProc("IsIconic").Call(h); iconic != 0 {
		showWindow.Call(h, 9)
	} else {
		showWindow.Call(h, 5)
	}
	setForeground.Call(h)
}
func toggleFullscreen(h uintptr, on bool) {
	if fullscreen == on {
		return
	}
	style := uintptr(windowStyle | 0x10000000)
	rect := oldRect
	if on {
		user32.NewProc("GetWindowRect").Call(h, uintptr(unsafe.Pointer(&oldRect)))
		monitor, _, _ := user32.NewProc("MonitorFromWindow").Call(h, 2)
		mi := struct {
			Size       uint32
			Rect, Work winRect
			Flags      uint32
		}{Size: 40}
		if ok, _, _ := user32.NewProc("GetMonitorInfoW").Call(monitor, uintptr(unsafe.Pointer(&mi))); ok == 0 {
			return
		}
		rect = mi.Rect
		style = 0x96000000 // WS_POPUP | WS_VISIBLE | WS_CLIPCHILDREN | WS_CLIPSIBLINGS
	}
	fullscreen = on
	user32.NewProc("SetWindowLongPtrW").Call(h, ^uintptr(15), style)
	user32.NewProc("SetWindowPos").Call(h, 0, uintptr(rect.Left), uintptr(rect.Top), uintptr(rect.Right-rect.Left), uintptr(rect.Bottom-rect.Top), 0x0024)
}
func windowProc(h, msg, w, l uintptr) uintptr {
	switch msg {
	case 0x0010: // Closing during Embed must not leave its nested loop using a nil controller.
		if browser != nil && !windowReady {
			closing.Store(true)
			os.Exit(0)
		}
	case 0x0002: // WM_DESTROY
		stopWindowsSharing()
		closing.Store(true)
		mainHandle.Store(0)
		user32.NewProc("UnregisterHotKey").Call(h, 1)
		if browser != nil {
			browser.ShuttingDown()
		}
		user32.NewProc("PostQuitMessage").Call(0)
		return 0
	case 0x007f: // WM_GETICON: shell may specify a target DPI in lParam.
		if l == 0 {
			l = dpiFor(h)
		}
		if icon := windowIcon(l, w == 1); icon != 0 {
			return icon
		}
	case 0x0112: // WM_SYSCOMMAND
		if w&0xfff0 == 0x1f10 {
			restartCompat()
			return 0
		}
	case 0x0111: // WM_COMMAND
		if w&0xffff == 200 && compatURL != "" {
			openCompat(h)
			return 0
		}
	case 0x0018: // WM_SHOWWINDOW
		if windowReady {
			if w == 0 {
				_ = browser.Hide()
			} else {
				_ = browser.Show()
				browser.Resize()
			}
		}
	case 0x0005: // WM_SIZE
		if windowReady {
			if w == 1 {
				_ = browser.Hide()
			} else {
				browser.Resize()
				_ = browser.Show()
			}
		}
		return 0
	case 0x0003: // WM_MOVE
		if windowReady {
			_ = browser.NotifyParentWindowPositionChanged()
		}
	case 0x0007:
		if windowReady {
			_ = browser.GetController().MoveFocus(edge.COREWEBVIEW2_MOVE_FOCUS_REASON_PROGRAMMATIC)
		} else if compatButton != 0 {
			user32.NewProc("SetFocus").Call(compatButton)
		}
	case 0x02e0: // WM_DPICHANGED
		// Let Windows resize this window for the target monitor.
		setWindowIcons(h, w&0xffff)
		var r winRect
		user32.NewProc("CopyRect").Call(uintptr(unsafe.Pointer(&r)), l)
		user32.NewProc("SetWindowPos").Call(h, 0, uintptr(r.Left), uintptr(r.Top), uintptr(r.Right-r.Left), uintptr(r.Bottom-r.Top), 0x14)
		if compatButton != 0 {
			layoutCompat(w & 0xffff)
		}
		return 0
	case wmSharing:
		showSharing(h, w)
		return 0
	case 0x0312: // WM_HOTKEY
		if w == 2 {
			stopWindowsSharing()
			return 0
		}
		if w == 1 && (windowReady || compatURL != "") {
			if compatURL != "" {
				go func() {
					current.quickShot()
					postMessage.Call(h, 0x0111, 200, 0)
				}()
			} else {
				go current.quickShot()
			}
		}
		return 0
	case wmHideShot:
		showWindow.Call(h, 0)
		return 0
	case wmRevealShot:
		if compatURL != "" {
			showWindow.Call(h, 6)
			return 0
		}
		showApp(h)
		if windowReady {
			browser.Eval("window.qingduRefresh?.()")
		}
		return 0
	}
	ret, _, _ := defaultProc.Call(h, msg, w, l)
	return ret
}

// The WebView2 library exits the process on some initialization errors.
// Run the fallback in a fresh process so neither a dead WebView nor its COM
// message loop can prevent access to the local UI.
func restartCompat() {
	if closing.Load() {
		return
	}
	restartOnce.Do(func() {
		exe, err := os.Executable()
		if err == nil {
			if h := mainHandle.Load(); h != 0 {
				user32.NewProc("UnregisterHotKey").Call(h, 1)
			}
			err = exec.Command(exe, "-compat", "-data", current.dir).Start()
		}
		if err != nil {
			fatal("无法打开兼容模式，请按住 Shift 重新启动轻渡。")
		}
		os.Exit(0)
	})
}
func openCompat(h uintptr) {
	if err := windows.ShellExecute(windows.Handle(h), utf("open"), utf(compatURL), nil, nil, 1); err != nil {
		fatal("无法打开系统浏览器，请设置默认浏览器并重试。")
		return
	}
	showWindow.Call(h, 6)
}

func dpiPixels(dip, dpi uintptr) uintptr { return (dip*dpi + 48) / 96 }

// PerMonitorV2 scales the frame. The two child controls and their shared
// font must be rescaled explicitly when moving between monitors.
func layoutCompat(dpi uintptr) {
	px := func(dip uintptr) uintptr { return dpiPixels(dip, dpi) }
	font, _, _ := gdi32.NewProc("CreateFontW").Call(-px(16), 0, 0, 0, 400, 0, 0, 0, 1, 0, 0, 0, 0, uintptr(unsafe.Pointer(utf("Microsoft YaHei UI"))))
	if font != 0 {
		sendMessage.Call(compatLabel, 0x0030, font, 1) // WM_SETFONT
		sendMessage.Call(compatButton, 0x0030, font, 1)
		if compatFont != 0 {
			deleteObject.Call(compatFont)
		}
		compatFont = font
	}
	move := user32.NewProc("MoveWindow")
	move.Call(compatLabel, px(20), px(16), px(320), px(52), 1)
	move.Call(compatButton, px(20), px(76), px(166), px(40), 1)
}

func attachCompat(h, instance uintptr, url string) {
	compatURL = url
	user32.NewProc("SetWindowTextW").Call(h, uintptr(unsafe.Pointer(utf("轻渡 · 兼容模式"))))
	dpi := dpiFor(h)
	user32.NewProc("SetWindowPos").Call(h, 0, 0, 0, dpiPixels(compatWidth, dpi), dpiPixels(compatHeight, dpi), 0x16)
	compatLabel, _, _ = createWindow.Call(0, uintptr(unsafe.Pointer(utf("STATIC"))), uintptr(unsafe.Pointer(utf("轻渡在默认浏览器中运行。\r\n使用期间请保持此窗口开启。"))), 0x50000000, 0, 0, 0, 0, h, 0, instance, 0)
	compatButton, _, _ = createWindow.Call(0, uintptr(unsafe.Pointer(utf("BUTTON"))), uintptr(unsafe.Pointer(utf("重新打开轻渡"))), 0x50010000, 0, 0, 0, 0, h, 200, instance, 0)
	layoutCompat(dpiFor(h))
	showApp(h)
	openCompat(h)
}

// A hidden WebView can suspend requestAnimationFrame. Give the first paint
// a full 15 seconds after restoring the window, even after a long minimize.
func waitForPaint(ready <-chan struct{}, visible func() bool) bool {
	const timeout = 15 * time.Second
	tick := time.NewTicker(500 * time.Millisecond)
	defer tick.Stop()
	deadline := time.Now().Add(timeout)
	for {
		select {
		case <-ready:
			return true
		case <-tick.C:
			if !visible() {
				deadline = time.Time{}
			} else if deadline.IsZero() {
				deadline = time.Now().Add(timeout)
			} else if !time.Now().Before(deadline) {
				// The paint acknowledgement may have raced the final tick.
				select {
				case <-ready:
					return true
				default:
					return false
				}
			}
		}
	}
}

func nativeRun(url string) {
	shell32.NewProc("SetCurrentProcessExplicitAppUserModelID").Call(uintptr(unsafe.Pointer(utf("Qingdu.Desktop"))))
	// The embedded PerMonitorV2 manifest takes effect before COM initialization.
	shift, _, _ := user32.NewProc("GetAsyncKeyState").Call(0x10)
	useCompat := *compat || shift&0x8000 != 0
	if !useCompat {
		version, err := webviewloader.GetAvailableCoreWebView2BrowserVersionString("")
		useCompat = err != nil || version == ""
	}
	instance, _, _ := kernel32.NewProc("GetModuleHandleW").Call(0)
	class := windowClass{Instance: instance, Name: utf("QingduMainWindow"), Proc: syscall.NewCallback(windowProc), Background: 6, Icon: iconFor(metric(11)), SmallIcon: iconFor(metric(49))}
	class.Size = uint32(unsafe.Sizeof(class))
	class.Cursor, _, _ = user32.NewProc("LoadCursorW").Call(0, 32512)
	atom, _, _ := user32.NewProc("RegisterClassExW").Call(uintptr(unsafe.Pointer(&class)))
	if atom == 0 {
		fatal("无法注册轻渡窗口")
		return
	}
	scale := max(96, metric(11)*3)
	width, height := min(1150*scale/96, metric(0)*9/10), min(820*scale/96, metric(1)*9/10)
	style := uintptr(windowStyle)
	if useCompat {
		style &^= 0x00040000 | 0x00010000 // Fixed-size notice, still minimizable.
		width, height = compatWidth*scale/96, compatHeight*scale/96
	}
	h, _, _ := createWindow.Call(0x40000, atom, uintptr(unsafe.Pointer(utf("轻渡 · 正在启动…"))), style, 0x80000000, 0x80000000, uintptr(width), uintptr(height), 0, 0, instance, 0)
	if h == 0 {
		fatal("无法创建轻渡窗口")
		return
	}
	mainHandle.Store(h)
	setWindowIcons(h, dpiFor(h))
	ok, _, _ := user32.NewProc("RegisterHotKey").Call(h, 1, 0x4003, 'A')
	current.shotHotkey.Store(ok != 0)
	if useCompat {
		attachCompat(h, instance, url)
		processMessages()
		if compatFont != 0 {
			deleteObject.Call(compatFont)
		}
		return
	}
	menu, _, _ := user32.NewProc("GetSystemMenu").Call(h, 0)
	user32.NewProc("AppendMenuW").Call(menu, 0, 0x1f10, uintptr(unsafe.Pointer(utf("切换至浏览器兼容模式"))))
	showApp(h)
	// A stalled Embed pumps Win32 messages but may never return. Wait for
	// confirmation from the painted UI rather than for the remote Mac.
	go func() {
		iconic, visible := user32.NewProc("IsIconic"), user32.NewProc("IsWindowVisible")
		painted := waitForPaint(current.uiReady, func() bool {
			minimized, _, _ := iconic.Call(h)
			shown, _, _ := visible.Call(h)
			return shown != 0 && minimized == 0
		})
		if closing.Load() {
			return
		}
		if painted {
			user32.NewProc("SetWindowTextW").Call(h, uintptr(unsafe.Pointer(utf("轻渡"))))
		} else {
			restartCompat()
		}
	}()
	browser = edge.NewChromium()
	browser.DataPath = filepath.Join(os.Getenv("LOCALAPPDATA"), "Qingdu", "WebView2-v2")
	browser.SetErrorCallback(func(error) { restartCompat() })
	browser.ProcessFailedCallback = func(_ *edge.ICoreWebView2, args *edge.ICoreWebView2ProcessFailedEventArgs) {
		kind, err := args.GetProcessFailedKind()
		if err == nil && (kind == edge.COREWEBVIEW2_PROCESS_FAILED_KIND_BROWSER_PROCESS_EXITED || kind == edge.COREWEBVIEW2_PROCESS_FAILED_KIND_RENDER_PROCESS_EXITED) {
			restartCompat()
		}
	}
	browser.ContainsFullScreenElementChangedCallback = func(sender *edge.ICoreWebView2, _ *edge.ICoreWebView2ContainsFullScreenElementChangedEventArgs) {
		if on, err := sender.GetContainsFullScreenElement(); err == nil {
			toggleFullscreen(h, on)
		}
	}
	if !browser.Embed(h) || browser.GetController() == nil {
		restartCompat()
		return
	}
	if closing.Load() {
		return
	}
	if ctl := browser.GetController().GetICoreWebView2Controller3(); ctl != nil {
		_ = ctl.PutShouldDetectMonitorScaleChanges(true)
		ctl.Vtbl.Release.Call(uintptr(unsafe.Pointer(ctl)))
	}
	windowReady = true
	browser.Resize()
	if err := browser.Show(); err != nil {
		restartCompat()
		return
	}
	browser.Navigate(url)
	processMessages()
	runtime.KeepAlive(browser)
}
func chooseDir() string                        { return "" }
func startCapture(uint64, videoProfile) func() { return nil }
