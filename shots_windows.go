package main

import (
	"bytes"
	"errors"
	"image"
	"image/png"
	"runtime"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	gdi32        = windows.NewLazySystemDLL("gdi32.dll")
	bitBlt       = gdi32.NewProc("BitBlt")
	selectObject = gdi32.NewProc("SelectObject")
	deleteObject = gdi32.NewProc("DeleteObject")
)

func revealShot() {
	if h := mainHandle.Load(); h != 0 {
		postMessage.Call(h, wmRevealShot, 0, 0)
	}
}

type bitmapHeader struct {
	Size                   uint32
	Width, Height          int32
	Planes, Bits           uint16
	Compression, SizeImage uint32
	X, Y                   int32
	Used, Important        uint32
}
type selection struct {
	dc                 uintptr
	w, h               int
	origin, last       image.Point
	dragging, accepted bool
}

var picker *selection // Confined to the single screenshot thread during selection.
var overlayClass uintptr
var registerPicker sync.Once

func (s *selection) bounds() image.Rectangle {
	return image.Rectangle{Min: s.origin, Max: s.last}.Canon().Intersect(image.Rect(0, 0, s.w, s.h))
}
func point(l uintptr) image.Point { return image.Pt(int(int16(l)), int(int16(l>>16))) }
func repaint(h uintptr) {
	user32.NewProc("InvalidateRect").Call(h, 0, 0)
	user32.NewProc("UpdateWindow").Call(h)
}
func pickerProc(h, msg, w, l uintptr) uintptr {
	s := picker
	switch msg {
	case 0x0002: // WM_DESTROY ends only this picker thread's message loop.
		user32.NewProc("PostQuitMessage").Call(0)
		return 0
	case 0x0014:
		return 1
	case 0x000f: // WM_PAINT
		var paint struct {
			DC                 uintptr
			Erase              int32
			Rect               winRect
			Restore, IncUpdate int32
			Reserved           [32]byte
		}
		dc, _, _ := user32.NewProc("BeginPaint").Call(h, uintptr(unsafe.Pointer(&paint)))
		bitBlt.Call(dc, 0, 0, uintptr(s.w), uintptr(s.h), s.dc, 0, 0, 0x00cc0020)
		if s.dragging {
			b := s.bounds()
			rect := winRect{int32(b.Min.X), int32(b.Min.Y), int32(b.Max.X), int32(b.Max.Y)}
			user32.NewProc("DrawFocusRect").Call(dc, uintptr(unsafe.Pointer(&rect)))
		}
		user32.NewProc("EndPaint").Call(h, uintptr(unsafe.Pointer(&paint)))
		return 0
	case 0x0201:
		s.origin = point(l)
		s.last = s.origin
		s.dragging = true
		user32.NewProc("SetCapture").Call(h)
		return 0
	case 0x0200:
		if s.dragging {
			s.last = point(l)
			repaint(h)
		}
		return 0
	case 0x0202:
		if s.dragging {
			s.last = point(l)
			s.dragging = false
			s.accepted = !s.bounds().Empty()
			user32.NewProc("ReleaseCapture").Call()
			destroyWindow.Call(h)
		}
		return 0
	case 0x0100, 0x0104:
		if w == 27 {
			destroyWindow.Call(h)
			return 0
		}
	case 0x0204, 0x0010, 0x0113:
		destroyWindow.Call(h)
		return 0
	case 0x0006:
		if w&0xffff == 0 {
			postMessage.Call(h, 0x0010, 0, 0)
		}
	}
	v, _, _ := defaultProc.Call(h, msg, w, l)
	return v
}
func pickRectangle(dc uintptr, left, top, w, h int) (image.Rectangle, error) {
	instance, _, _ := kernel32.NewProc("GetModuleHandleW").Call(0)
	registerPicker.Do(func() {
		cl := windowClass{Instance: instance, Proc: syscall.NewCallback(pickerProc), Name: utf("QingduRegionPicker")}
		cl.Size = uint32(unsafe.Sizeof(cl))
		cl.Cursor, _, _ = user32.NewProc("LoadCursorW").Call(0, 32515) // IDC_CROSS
		overlayClass, _, _ = user32.NewProc("RegisterClassExW").Call(uintptr(unsafe.Pointer(&cl)))
	})
	if overlayClass == 0 {
		return image.Rectangle{}, errors.New("无法启动选区")
	}
	s := &selection{dc: dc, w: w, h: h}
	picker = s
	defer func() { picker = nil }()
	overlay, _, _ := createWindow.Call(0x88, overlayClass, 0, 0x80000000, uintptr(left), uintptr(top), uintptr(w), uintptr(h), 0, 0, instance, 0)
	if overlay == 0 {
		return image.Rectangle{}, errors.New("无法显示选区")
	}
	user32.NewProc("SetTimer").Call(overlay, 1, 120000, 0)
	showWindow.Call(overlay, 5)
	setForeground.Call(overlay)
	user32.NewProc("SetFocus").Call(overlay)
	repaint(overlay)
	processMessages()
	if !s.accepted {
		return image.Rectangle{}, nil
	}
	return s.bounds(), nil
}

func captureLocal(mode string, delay, hide bool) ([]byte, error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	h := mainHandle.Load()
	if h == 0 {
		return nil, errors.New("请从轻渡应用启动截图")
	}
	if hide {
		sendMessage.Call(h, wmHideShot, 0, 0)
		time.Sleep(240 * time.Millisecond)
	}
	if delay {
		time.Sleep(3 * time.Second)
	}
	img, err := desktopImage(mode, 0)
	if err != nil || img == nil {
		return nil, err
	}
	var out bytes.Buffer
	enc := png.Encoder{CompressionLevel: png.BestSpeed}
	if err := enc.Encode(&out, img); err != nil {
		return nil, errors.New("无法保存截图")
	}
	return out.Bytes(), nil
}

func desktopImage(mode string, limit int) (image.Image, error) {
	x, y, w, height := 0, 0, metric(0), metric(1)
	if mode == "region" {
		// The desktop origin can be negative for displays left of the primary.
		x, y, w, height = metric(76), metric(77), metric(78), metric(79)
	}
	if w <= 0 || height <= 0 || int64(w)*int64(height) > 100000000 {
		return nil, errors.New("显示器尺寸无效或过大")
	}
	sw, sh := w, height
	if limit > 0 && max(w, height) > limit {
		w, height = max(1, w*limit/max(sw, sh)), max(1, height*limit/max(sw, sh))
	}
	screen, _, _ := user32.NewProc("GetDC").Call(0)
	if screen == 0 {
		return nil, errors.New("无法访问当前桌面")
	}
	defer user32.NewProc("ReleaseDC").Call(0, screen)
	mem, _, _ := gdi32.NewProc("CreateCompatibleDC").Call(screen)
	if mem == 0 {
		return nil, errors.New("无法创建截图设备")
	}
	defer gdi32.NewProc("DeleteDC").Call(mem)
	bmp, _, _ := gdi32.NewProc("CreateCompatibleBitmap").Call(screen, uintptr(w), uintptr(height))
	if bmp == 0 {
		return nil, errors.New("无法创建截图位图")
	}
	defer deleteObject.Call(bmp)
	old, _, _ := selectObject.Call(mem, bmp)
	defer func() {
		if old != 0 {
			selectObject.Call(mem, old)
		}
	}()
	var ok uintptr
	if sw != w || sh != height {
		gdi32.NewProc("SetStretchBltMode").Call(mem, 4)
		gdi32.NewProc("SetBrushOrgEx").Call(mem, 0, 0, 0)
		ok, _, _ = gdi32.NewProc("StretchBlt").Call(mem, 0, 0, uintptr(w), uintptr(height), screen, 0, 0, uintptr(sw), uintptr(sh), 0x40cc0020)
	} else {
		ok, _, _ = bitBlt.Call(mem, 0, 0, uintptr(w), uintptr(height), screen, uintptr(x), uintptr(y), 0x40cc0020)

	}
	if mode == "remote" {
		var cursor struct {
			Size, Flags uint32
			Handle      uintptr
			X, Y        int32
		}
		cursor.Size = uint32(unsafe.Sizeof(cursor))
		visible, _, _ := user32.NewProc("GetCursorInfo").Call(uintptr(unsafe.Pointer(&cursor)))
		if visible != 0 && cursor.Flags == 1 && cursor.X >= 0 && cursor.Y >= 0 && int(cursor.X) < sw && int(cursor.Y) < sh {
			user32.NewProc("DrawIconEx").Call(mem, uintptr(int(cursor.X)*w/sw), uintptr(int(cursor.Y)*height/sh), cursor.Handle, uintptr(metric(13)*w/sw), uintptr(metric(14)*height/sh), 0, 0, 3)
		}
	}
	if ok == 0 {
		return nil, errors.New("无法截取桌面")
	}
	area := image.Rect(0, 0, w, height)
	if mode == "region" {
		var err error
		area, err = pickRectangle(mem, x, y, w, height)
		if err != nil || area.Empty() {
			return nil, err
		}
	}
	selectObject.Call(mem, old)
	old = 0
	header := bitmapHeader{Size: 40, Width: int32(w), Height: -int32(height), Planes: 1, Bits: 32}
	img := image.NewRGBA(image.Rect(0, 0, w, height))
	rows, _, _ := gdi32.NewProc("GetDIBits").Call(screen, bmp, 0, uintptr(height), uintptr(unsafe.Pointer(&img.Pix[0])), uintptr(unsafe.Pointer(&header)), 0)
	if int(rows) != height {
		return nil, errors.New("无法读取截图")
	}
	for y := area.Min.Y; y < area.Max.Y; y++ {
		row := img.Pix[y*img.Stride+4*area.Min.X : y*img.Stride+4*area.Max.X]
		for i := 0; i < len(row); i += 4 {
			row[i], row[i+2], row[i+3] = row[i+2], row[i], 255
		}
	}
	return img.SubImage(area), nil
}
