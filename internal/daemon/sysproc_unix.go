//go:build !windows

package daemon

import "syscall"

// detachedSysProcAttr starts the daemon in its own session so it survives the
// spawning CLI process exiting.
func detachedSysProcAttr() *syscall.SysProcAttr {
	return &syscall.SysProcAttr{Setsid: true}
}
