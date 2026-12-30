package server

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"

	"github.com/PeterHenell/EqlyticsParser/internal/parser"
	"github.com/PeterHenell/EqlyticsParser/internal/source"
)

// Config is the user's settings, saved as JSON.
type Config struct {
	LogPath    string `json:"log_path"`     // the eqlog_<Char>_<server>.txt to follow
	LogDir     string `json:"log_dir"`      // where to look for logs (default: detected EverQuest\Logs)
	DataDir    string `json:"data_dir"`     // Parquet folder; "" = do not store
	CombatGapS int    `json:"combat_gap_s"` // default 15
	Parser     string `json:"parser"`       // parser id; "" or "auto" = by the server in the log file name
	RosterPath string `json:"roster_path"`
	AutoStart  bool   `json:"auto_start"` // start following LogPath when the server starts
	// ArchiveMB archives the followed log when it reaches this many
	// megabytes; 0 = only when asked.
	ArchiveMB int `json:"archive_mb"`
	// StayOnLog keeps following LogPath when the player goes on with another
	// character.
	StayOnLog bool `json:"stay_on_log"`
	// QuitOnClose makes closing the desktop window quit the app instead of
	// leaving it in the tray.
	QuitOnClose bool `json:"quit_on_close"`
}

func (c *Config) defaults() {
	if c.CombatGapS <= 0 {
		c.CombatGapS = 15
	}
}

// Validate checks paths that must exist.
func (c *Config) Validate() error {
	if c.CombatGapS < 1 || c.CombatGapS > 600 {
		return errors.New("combat_gap_s must be between 1 and 600")
	}
	if _, err := parser.Lookup(c.Parser, ""); err != nil {
		return fmt.Errorf("parser: %w", err)
	}
	if c.ArchiveMB < 0 {
		return errors.New("archive_mb must not be negative")
	}
	if c.LogPath != "" {
		// Right after archiving there is no log until the game writes again.
		fi, err := os.Stat(c.LogPath)
		if errors.Is(err, os.ErrNotExist) {
			if arcs, _ := source.Archives(c.LogPath); len(arcs) > 0 {
				err = nil
			}
		}
		if err != nil || fi != nil && fi.IsDir() {
			return fmt.Errorf("log_path: not a file: %s", c.LogPath)
		}
	}
	if c.RosterPath != "" {
		if _, err := os.Stat(c.RosterPath); err != nil {
			return fmt.Errorf("roster_path: %v", err)
		}
	}
	return nil
}

// DefaultDataDir is where fights are stored unless the user picks another
// folder: %LocalAppData%\eqlytics\data on Windows, $XDG_DATA_HOME/eqlytics
// (~/.local/share/eqlytics) elsewhere.
func DefaultDataDir() string {
	if runtime.GOOS == "windows" {
		if d := os.Getenv("LOCALAPPDATA"); d != "" {
			return filepath.Join(d, "eqlytics", "data")
		}
	}
	if d := os.Getenv("XDG_DATA_HOME"); d != "" {
		return filepath.Join(d, "eqlytics")
	}
	if h, err := os.UserHomeDir(); err == nil {
		return filepath.Join(h, ".local", "share", "eqlytics")
	}
	return "eqlytics-data"
}

// DefaultConfigPath is <user config dir>/eqlytics/config.json.
func DefaultConfigPath() string {
	d, err := os.UserConfigDir()
	if err != nil {
		return "eqlytics.json"
	}
	return filepath.Join(d, "eqlytics", "config.json")
}

// LoadConfig reads the file; a missing file gives defaults.
func LoadConfig(path string) (Config, error) {
	var c Config
	b, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return c, err
	}
	if err == nil {
		if err := json.Unmarshal(b, &c); err != nil {
			return c, fmt.Errorf("%s: %w", path, err)
		}
	} else {
		// First run: store fights for analytics by default.
		c.DataDir = DefaultDataDir()
	}
	c.defaults()
	return c, nil
}

// SaveConfig writes the file atomically.
func SaveConfig(path string, c Config) error { return writeFileJSON(path, c) }

func writeFileJSON(path string, v any) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	b, _ := json.MarshalIndent(v, "", "  ")
	if err := os.WriteFile(path+".tmp", b, 0o644); err != nil {
		return err
	}
	return os.Rename(path+".tmp", path)
}

// LogFile is a candidate log in the picker.
type LogFile struct {
	Path      string    `json:"path"`
	Character string    `json:"character"`
	Server    string    `json:"server"`
	Size      int64     `json:"size"`
	Modified  time.Time `json:"modified"`
}

// logDirCandidates are the usual EverQuest log folders.
func logDirCandidates() []string {
	if runtime.GOOS != "windows" {
		return nil
	}
	return []string{
		`C:\Users\Public\Daybreak Game Company\Installed Games\EverQuest\Logs`,
		`C:\Program Files (x86)\Steam\steamapps\common\Everquest F2P\Logs`,
		`C:\EverQuest\Logs`,
		`C:\Program Files\Sony\EverQuest\Logs`,
	}
}

// FindLogs lists eqlog_*.txt in dir, or in the first usual folder that has
// any when dir is empty. Newest first.
func FindLogs(dir string) (string, []LogFile, error) {
	dirs := []string{dir}
	if dir == "" {
		dirs = logDirCandidates()
	}
	for _, d := range dirs {
		matches, err := filepath.Glob(filepath.Join(d, "eqlog_*.txt"))
		if err != nil || len(matches) == 0 {
			if dir != "" {
				if _, serr := os.Stat(dir); serr != nil {
					return dir, nil, serr
				}
			}
			continue
		}
		var out []LogFile
		for _, m := range matches {
			fi, err := os.Stat(m)
			if err != nil {
				continue
			}
			c, s, _ := source.CharacterServer(m)
			out = append(out, LogFile{Path: m, Character: c, Server: s, Size: fi.Size(), Modified: fi.ModTime()})
		}
		sort.Slice(out, func(i, j int) bool { return out[i].Modified.After(out[j].Modified) })
		return d, out, nil
	}
	return dir, nil, nil
}

func isLocalHost(host string) bool {
	h := host
	if i := strings.LastIndex(h, ":"); i >= 0 && !strings.HasSuffix(h, "]") {
		h = h[:i]
	}
	switch strings.Trim(h, "[]") {
	case "localhost", "127.0.0.1", "::1":
		return true
	}
	return false
}
