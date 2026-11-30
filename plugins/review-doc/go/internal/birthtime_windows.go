//go:build windows

package app

import (
	"os"
	"syscall"
)

func birthMs(fi os.FileInfo) (int64, bool) {
	st, ok := fi.Sys().(*syscall.Win32FileAttributeData)
	if !ok || st.CreationTime.Nanoseconds() == 0 {
		return 0, false
	}
	return st.CreationTime.Nanoseconds() / 1e6, true
}
