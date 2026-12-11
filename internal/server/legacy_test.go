package server

import (
	"os"
	"path/filepath"
	"testing"
)

func TestImportLegacySettings(t *testing.T) {
	dir := t.TempDir()
	settings := filepath.Join(dir, "settings.json")
	os.WriteFile(settings, []byte(`{
  "logfile_path": "C:\\Games\\EverQuest\\Logs\\eqlog_Micel_teek.txt",
  "batch_size": 1000,
  "seconds_between_combats": 20,
  "output_folder": "output"
}`), 0o644)
	c, err := ImportLegacySettings(settings, Config{CombatGapS: 15, DataDir: "keep"})
	if err != nil {
		t.Fatal(err)
	}
	if c.LogPath != `C:\Games\EverQuest\Logs\eqlog_Micel_teek.txt` || c.CombatGapS != 20 || c.DataDir != "keep" {
		t.Errorf("%+v", c)
	}
	// A relative log path is taken from the settings file's folder.
	os.WriteFile(settings, []byte(`{"logfile_path": "eqlog_A_b.txt", "seconds_between_combats": 0}`), 0o644)
	if c, _ = ImportLegacySettings(settings, Config{CombatGapS: 15}); c.LogPath != filepath.Join(dir, "eqlog_A_b.txt") || c.CombatGapS != 15 {
		t.Errorf("relative %+v", c)
	}
	os.WriteFile(settings, []byte(`{"something": "else"}`), 0o644)
	if _, err := ImportLegacySettings(settings, Config{}); err == nil {
		t.Error("unrelated JSON accepted")
	}
}

func TestFirstRunStoresData(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	t.Setenv("LOCALAPPDATA", t.TempDir())
	c, err := LoadConfig(filepath.Join(t.TempDir(), "config.json"))
	if err != nil || c.DataDir == "" || c.DataDir != DefaultDataDir() {
		t.Errorf("first run %+v %v", c, err)
	}
	// An explicit empty data folder in a saved config stays empty.
	p := filepath.Join(t.TempDir(), "config.json")
	SaveConfig(p, Config{CombatGapS: 15})
	if c, _ := LoadConfig(p); c.DataDir != "" {
		t.Errorf("saved empty data dir replaced: %q", c.DataDir)
	}
}
