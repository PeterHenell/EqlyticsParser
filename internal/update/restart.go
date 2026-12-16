package update

import (
	"errors"
	"os"
	"path/filepath"
)

// startExe is the binary's path as it was at start. After an update has
// renamed it, os.Executable on Linux names the .old file instead.
var startExe, startExeErr = func() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	return filepath.EvalSymlinks(exe)
}()

// Executable is the running binary's path, resolved at start.
func Executable() (string, error) {
	if startExe == "" && startExeErr == nil {
		return "", errors.New("cannot find the running program")
	}
	return startExe, startExeErr
}

// RestartedEnv is set in the environment of a process started by Restart, so
// it can wait for the old one's port and skip opening another browser tab.
const RestartedEnv = "EQLYTICS_RESTARTED"

// Restarted reports whether this process was started by Restart.
func Restarted() bool { return os.Getenv(RestartedEnv) != "" }

// Restart runs the (new) binary with the same arguments. On Linux it replaces
// this process; on Windows it starts a new one in the same console and the
// caller should exit.
func Restart() error {
	exe, err := Executable()
	if err != nil {
		return err
	}
	return restart(exe, os.Args, append(os.Environ(), RestartedEnv+"=1"))
}
