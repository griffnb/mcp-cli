//go:build windows

package daemon

import "syscall"

// detachedSysProcAttr starts the daemon detached from the console on Windows.
func detachedSysProcAttr() *syscall.SysProcAttr {
	const detachedProcess = 0x00000008
	return &syscall.SysProcAttr{CreationFlags: detachedProcess}
}
