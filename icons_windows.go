package main

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

// Owned by the window thread. Keep a separate HICON for each physical size
// until process exit, including when monitors have different scale factors.
var windowIcons = make(map[int]uintptr)
var windowDPI = user32.NewProc("GetDpiForWindow")
var metricForDPI = user32.NewProc("GetSystemMetricsForDpi")
var loadImage = user32.NewProc("LoadImageW")
var createIcon = user32.NewProc("CreateIconFromResourceEx")

func iconFor(size int) uintptr {
	size = min(max(size, 16), 256)
	if icon := windowIcons[size]; icon != 0 {
		return icon
	}
	// The assembly embeds each PNG as RT_ICON #1..N, indexed by group #1.
	// Select the next larger source for non-standard scaling, never enlarge
	// the smaller caption icon. LR_SHARED can reuse a different size.
	var icon uintptr
	if res, err := windows.FindResource(0, windows.ResourceID(1), windows.RT_GROUP_ICON); err == nil {
		group, _ := windows.LoadResourceData(0, res)
		for i := 6; i+14 <= len(group); i += 14 {
			if group[i] != 0 && int(group[i]) < size {
				continue
			}
			id := windows.ResourceID(group[i+12]) | windows.ResourceID(group[i+13])<<8
			if info, e := windows.FindResource(0, id, windows.RT_ICON); e == nil {
				if data, e := windows.LoadResourceData(0, info); e == nil && len(data) > 0 {
					icon, _, _ = createIcon.Call(uintptr(unsafe.Pointer(&data[0])), uintptr(len(data)), 1, 0x30000, uintptr(size), uintptr(size), 0)
				}
			}
			break
		}
	}
	if icon == 0 {
		instance, _, _ := kernel32.NewProc("GetModuleHandleW").Call(0)
		icon, _, _ = loadImage.Call(instance, 1, 1, uintptr(size), uintptr(size), 0)
	}
	windowIcons[size] = icon
	return icon
}
func dpiFor(h uintptr) uintptr {
	if windowDPI.Find() == nil {
		if dpi, _, _ := windowDPI.Call(h); dpi > 0 {
			return dpi
		}
	}
	return 96
}
func windowIcon(dpi uintptr, big bool) uintptr {
	idx := 49
	if big {
		idx = 11
	}
	if dpi >= 48 && dpi <= 768 && metricForDPI.Find() == nil {
		if n, _, _ := metricForDPI.Call(uintptr(idx), dpi); n > 0 {
			return iconFor(int(n))
		}
	}
	return iconFor(metric(idx))
}
func setWindowIcons(h, dpi uintptr) {
	sendMessage.Call(h, 0x0080, 1, windowIcon(dpi, true))
	sendMessage.Call(h, 0x0080, 0, windowIcon(dpi, false))
}
