package main

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

// The shell dialog runs in its own STA. The embedded WebView and compatibility
// browser use the same native picker and neither supplies a destination path.
func pickDownloadFolder() (string, error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	ole := windows.NewLazySystemDLL("ole32.dll")
	hr, _, _ := ole.NewProc("OleInitialize").Call(0)
	if int32(hr) < 0 {
		return "", errors.New("无法初始化文件夹选择器")
	}
	defer ole.NewProc("OleUninitialize").Call()
	var display [windows.MAX_PATH]uint16
	info := struct {
		Owner, Root     uintptr
		Display, Title  *uint16
		Flags           uint32
		Callback, Param uintptr
		Image           int32
	}{Owner: mainHandle.Load(), Display: &display[0], Title: utf("选择轻渡下载文件夹"), Flags: 0x51} // BIF_USENEWUI | BIF_RETURNONLYFSDIRS
	pidl, _, _ := shell32.NewProc("SHBrowseForFolderW").Call(uintptr(unsafe.Pointer(&info)))
	runtime.KeepAlive(info)
	if pidl == 0 {
		return "", nil
	}
	defer ole.NewProc("CoTaskMemFree").Call(pidl)
	var buf [32768]uint16
	ok, _, _ := shell32.NewProc("SHGetPathFromIDListEx").Call(pidl, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)), 0)
	if ok == 0 {
		return "", errors.New("请选择实际的文件夹")
	}
	return windows.UTF16ToString(buf[:]), nil
}
func openDownloadFolder(dir string) error {
	return windows.ShellExecute(windows.Handle(mainHandle.Load()), utf("open"), utf(dir), nil, nil, 1)
}
func publishDownload(tmp, dest string) error {
	// MoveFile does not replace an existing destination.
	return windows.MoveFile(utf(movePath(tmp)), utf(movePath(dest)))
}

// os.CreateTemp handles long paths itself. MoveFileW also needs the extended
// path prefix when the chosen folder and suggested filename exceed MAX_PATH.
func movePath(name string) string {
	if len(name) < windows.MAX_PATH || !filepath.IsAbs(name) || strings.HasPrefix(name, `\\?\`) || strings.HasPrefix(name, `\\.\`) {
		return name
	}
	name = filepath.Clean(name)
	if strings.HasPrefix(name, `\\`) {
		return `\\?\UNC\` + name[2:]
	}
	return `\\?\` + name
}

func markDownload(f *os.File) error {
	// Keep Windows' normal downloaded-file protection on NTFS.
	var flags uint32
	if err := windows.GetVolumeInformationByHandle(windows.Handle(f.Fd()), nil, 0, nil, nil, &flags, nil, 0); err != nil {
		return err
	}
	if flags&windows.FILE_NAMED_STREAMS == 0 {
		return nil
	} // FILE_NAMED_STREAMS
	return os.WriteFile(f.Name()+":Zone.Identifier", []byte("[ZoneTransfer]\r\nZoneId=3\r\n"), 0600)
}
