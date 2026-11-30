//go:build darwin

package app

import (
	"os"
	"syscall"
)

func birthMs(fi os.FileInfo) (int64, bool) {
	st, ok := fi.Sys().(*syscall.Stat_t)
	if !ok || st.Birthtimespec.Sec == 0 {
		return 0, false
	}
	return st.Birthtimespec.Sec*1000 + int64(st.Birthtimespec.Nsec)/1e6, true
}
