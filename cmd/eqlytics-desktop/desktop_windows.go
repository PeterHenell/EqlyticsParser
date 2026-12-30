package main

import "errors"

// hasTray: Windows always has one.
func hasTray() bool { return true }

func addToMenu() error {
	return errors.New("add-to-menu is for Linux; on Windows, right-click eqlytics-desktop.exe and pin it to Start")
}
