package main

import (
	"errors"
	"os"
)

// macOS keeps its existing WKDownload save sheet. The loopback test client
// exercises Windows' download protocol on macOS without a native UI.
func pickDownloadFolder() (string, error) {
	return "", errors.New("请在 Windows 端设置下载位置")
}
func openDownloadFolder(dir string) error    { return errors.New("请在 Windows 端打开下载位置") }
func publishDownload(tmp, dest string) error { return os.Link(tmp, dest) }
func markDownload(f *os.File) error          { return nil }
