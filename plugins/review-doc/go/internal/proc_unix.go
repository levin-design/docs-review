//go:build !windows

package app

import "syscall"

var sigZero = syscall.Signal(0)

func detachedProcAttr() *syscall.SysProcAttr {
	return &syscall.SysProcAttr{Setsid: true}
}
