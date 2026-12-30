package source

import (
	"errors"
	"os"
	"syscall"
	"time"
)

const fSetLease = 1024 // F_SETLEASE

func openLog(path string) (*os.File, error) { return os.Open(path) }

// openNoWriter opens path for reading, or returns ErrInUse when any process
// has it open for writing: the kernel grants a read lease only then.
func openNoWriter(path string) (*os.File, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	rc, err := f.SyscallConn()
	if err != nil {
		f.Close()
		return nil, err
	}
	var errno syscall.Errno
	err = rc.Control(func(fd uintptr) {
		if _, _, errno = syscall.Syscall(syscall.SYS_FCNTL, fd, fSetLease, syscall.F_RDLCK); errno == 0 {
			syscall.Syscall(syscall.SYS_FCNTL, fd, fSetLease, syscall.F_UNLCK)
		}
	})
	if err != nil {
		f.Close()
		return nil, err
	}
	if errno != 0 {
		// Some file systems have no leases, and another user's file cannot
		// be leased. Then only a long quiet time tells.
		fi, serr := f.Stat()
		if errors.Is(errno, syscall.EAGAIN) || serr != nil || time.Since(fi.ModTime()) < 10*time.Minute {
			f.Close()
			return nil, ErrInUse
		}
	}
	return f, nil
}
