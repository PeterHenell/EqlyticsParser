//go:build !windows

package update

import "syscall"

func restart(exe string, args, env []string) error {
	return syscall.Exec(exe, args, env)
}
