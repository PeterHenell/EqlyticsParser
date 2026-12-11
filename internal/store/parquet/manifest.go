package parquet

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"time"

	"github.com/PeterHenell/EqlyticsParser/internal/source"
)

// Manifest records, per log, how far it has been written, so a restart
// continues where it stopped instead of re-reading or skipping lines.
type Manifest struct {
	Logs map[string]LogState `json:"logs"` // by log id
}

// LogState is one log's entry.
type LogState struct {
	Path      string          `json:"path"`
	Character string          `json:"character"`
	Server    string          `json:"server"`
	Position  source.Position `json:"position"`
	UpdatedAt time.Time       `json:"updated_at"`
}

const manifestName = "_manifest.json"

// LoadManifest reads <data>/_manifest.json; a missing file is an empty manifest.
func LoadManifest(data string) (*Manifest, error) {
	m := &Manifest{Logs: map[string]LogState{}}
	b, err := os.ReadFile(filepath.Join(data, manifestName))
	if errors.Is(err, os.ErrNotExist) {
		return m, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(b, m); err != nil {
		return nil, err
	}
	if m.Logs == nil {
		m.Logs = map[string]LogState{}
	}
	return m, nil
}

// Save writes the manifest atomically.
func (m *Manifest) Save(data string) error {
	if err := os.MkdirAll(data, 0o755); err != nil {
		return err
	}
	b, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	p := filepath.Join(data, manifestName)
	if err := os.WriteFile(p+".tmp", b, 0o644); err != nil {
		return err
	}
	return os.Rename(p+".tmp", p)
}
