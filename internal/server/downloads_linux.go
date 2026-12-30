package server

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

var downloadDirRe = regexp.MustCompile(`(?m)^\s*XDG_DOWNLOAD_DIR="([^"]+)"`)

// downloadsDir is the player's Downloads folder.
func downloadsDir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	if conf, err := os.UserConfigDir(); err == nil {
		b, _ := os.ReadFile(filepath.Join(conf, "user-dirs.dirs"))
		if m := downloadDirRe.FindSubmatch(b); m != nil {
			if d := strings.ReplaceAll(string(m[1]), "$HOME", home); filepath.IsAbs(d) {
				return d, nil
			}
		}
	}
	return filepath.Join(home, "Downloads"), nil
}
