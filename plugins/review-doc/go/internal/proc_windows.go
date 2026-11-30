//go:build windows

package app

import "syscall"

var sigZero = syscall.Signal(0)

func detachedProcAttr() *syscall.SysProcAttr {
	const createNoWindow = 0x08000000
	const createNewProcessGroup = 0x00000200
	return &syscall.SysProcAttr{HideWindow: true, CreationFlags: createNoWindow | createNewProcessGroup}
}
