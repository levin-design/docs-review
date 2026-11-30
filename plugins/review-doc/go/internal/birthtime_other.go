//go:build !darwin && !windows

package app

import "os"

func birthMs(fi os.FileInfo) (int64, bool) { return 0, false }
