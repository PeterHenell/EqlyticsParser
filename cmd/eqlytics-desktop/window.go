package main

import (
	"encoding/json"
	"os"
	"path/filepath"

	"github.com/wailsapp/wails/v3/pkg/application"
)

const (
	minWidth  = 800
	minHeight = 500
)

// windowState is what the window remembers between runs.
type windowState struct {
	Width     int  `json:"width"`
	Height    int  `json:"height"`
	Maximised bool `json:"maximised"`
}

func loadWindow(path string) windowState {
	st := windowState{Width: 1360, Height: 860}
	if b, err := os.ReadFile(path); err == nil {
		var saved windowState
		if json.Unmarshal(b, &saved) == nil && saved.Width >= minWidth && saved.Height >= minHeight {
			st = saved
		}
	}
	return st
}

func saveWindow(path string, win *application.WebviewWindow) {
	st := loadWindow(path)
	if st.Maximised = win.IsMaximised(); !st.Maximised {
		st.Width, st.Height = win.Size()
	}
	if st.Width < minWidth || st.Height < minHeight {
		return
	}
	b, _ := json.Marshal(st)
	os.MkdirAll(filepath.Dir(path), 0o755)
	os.WriteFile(path, b, 0o644) // losing it only means the default size
}
