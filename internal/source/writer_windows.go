package source

import (
	"errors"
	"os"
	"syscall"
)

const errSharingViolation = syscall.Errno(32)

// openNoWriter opens path for reading without sharing write access, so it
// fails with ErrInUse when any process has it open for writing, and nothing
// can start writing until the file is closed.
func openNoWriter(path string) (*os.File, error) {
	f, err := openSharing(path, syscall.FILE_SHARE_READ|shareDelete)
	if errors.Is(err, errSharingViolation) {
		return nil, ErrInUse
	}
	return f, err
}

// openLog opens path for reading without getting in anyone's way: unlike
// with os.Open, the file can be renamed or deleted meanwhile.
func openLog(path string) (*os.File, error) {
	return openSharing(path, syscall.FILE_SHARE_READ|syscall.FILE_SHARE_WRITE|shareDelete)
}

const shareDelete = 0x4 // FILE_SHARE_DELETE

func openSharing(path string, share uint32) (*os.File, error) {
	p, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return nil, err
	}
	h, err := syscall.CreateFile(p, syscall.GENERIC_READ, share, nil,
		syscall.OPEN_EXISTING, syscall.FILE_ATTRIBUTE_NORMAL, 0)
	if err != nil {
		return nil, &os.PathError{Op: "open", Path: path, Err: err}
	}
	return os.NewFile(uintptr(h), path), nil
}
