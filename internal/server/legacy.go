package server

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

// legacySettings is the settings.json of the C# app (App/Configuration).
type legacySettings struct {
	LogfilePath          string `json:"logfile_path"`
	BatchSize            int    `json:"batch_size"`
	SecondsBetweenCombat int    `json:"seconds_between_combats"`
	OutputFolder         string `json:"output_folder"`
}

// ImportLegacySettings reads the old app's settings.json and applies the
// settings that still mean something to c: the log file (relative paths are
// taken from the settings file's folder) and the fight gap. The old output
// folder held Parquet in another layout, so the data folder is left alone,
// and batch_size has no equivalent.
func ImportLegacySettings(path string, c Config) (Config, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return c, err
	}
	var old legacySettings
	if err := json.Unmarshal(b, &old); err != nil {
		return c, fmt.Errorf("%s: not a settings.json from the old app: %w", path, err)
	}
	if old.LogfilePath == "" && old.SecondsBetweenCombat == 0 {
		return c, fmt.Errorf("%s: no logfile_path or seconds_between_combats", path)
	}
	if p := old.LogfilePath; p != "" {
		if !filepath.IsAbs(p) && !isWindowsAbs(p) {
			p = filepath.Join(filepath.Dir(path), p)
		}
		c.LogPath = p
		c.LogDir = filepath.Dir(p)
	}
	if s := old.SecondsBetweenCombat; s >= 1 && s <= 600 {
		c.CombatGapS = s
	}
	return c, nil
}

// isWindowsAbs recognises C:\... and \\server\... on any OS, so a Windows
// settings file read in tests or on Linux keeps its path.
func isWindowsAbs(p string) bool {
	return (len(p) > 2 && p[1] == ':' && (p[2] == '\\' || p[2] == '/')) || (len(p) > 1 && p[0] == '\\' && p[1] == '\\')
}
