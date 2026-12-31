package server

import "golang.org/x/sys/windows"

// downloadsDir is the player's Downloads folder.
func downloadsDir() (string, error) {
	return windows.KnownFolderPath(windows.FOLDERID_Downloads, windows.KF_FLAG_DEFAULT)
}
