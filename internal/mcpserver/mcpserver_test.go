package mcpserver

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/PeterHenell/EqlyticsParser/internal/analytics"
	"github.com/PeterHenell/EqlyticsParser/internal/ingest"
	"github.com/PeterHenell/EqlyticsParser/internal/live"
	"github.com/PeterHenell/EqlyticsParser/internal/store/duck"
)

// connect parses the sample excerpt into a data folder and returns a client
// session on an MCP server over it.
func connect(t *testing.T, withLive bool) *mcp.ClientSession {
	t.Helper()
	in, err := os.ReadFile("../../testdata/sample-excerpt.txt")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "eqlog_Anamorf_aradune.txt")
	os.WriteFile(path, in, 0o644)
	data := filepath.Join(dir, "data")
	if _, err := ingest.Run(context.Background(), ingest.Options{Path: path, Data: data}); err != nil {
		t.Fatal(err)
	}
	db, err := duck.Open(data)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	o := Options{Analytics: func() (*analytics.Service, error) { return &analytics.Service{DB: db}, nil }}
	if withLive {
		o.Live = func() live.Snapshot {
			return live.Snapshot{Lines: 7, Encounter: &live.Current{ID: 3, Series: &live.Series{}}, Feed: []live.FeedItem{{}}}
		}
	}
	ctx := context.Background()
	st, ct := mcp.NewInMemoryTransports()
	ss, err := New(o).Connect(ctx, st, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ss.Close() })
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "test"}, nil).Connect(ctx, ct, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cs.Close() })
	return cs
}

// call runs a tool and decodes its JSON answer into out.
func call(t *testing.T, cs *mcp.ClientSession, name string, args map[string]any, out any) *mcp.CallToolResult {
	t.Helper()
	res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	if out != nil && !res.IsError {
		if err := json.Unmarshal([]byte(res.Content[0].(*mcp.TextContent).Text), out); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
	}
	return res
}

func TestTools(t *testing.T) {
	cs := connect(t, false)
	ctx := context.Background()

	tools, err := cs.ListTools(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, tl := range tools.Tools {
		names = append(names, tl.Name)
		if tl.Annotations == nil || !tl.Annotations.ReadOnlyHint {
			t.Errorf("%s is not marked read-only", tl.Name)
		}
	}
	want := []string{"actor_trend", "describe_data", "get_encounter", "list_actors", "list_characters", "list_encounters", "parser_coverage", "run_sql"}
	slices.Sort(names)
	if !slices.Equal(names, want) {
		t.Errorf("tools %v, want %v", names, want)
	}
	if !strings.Contains(cs.InitializeResult().Instructions, "source_owner") {
		t.Error("instructions missing")
	}

	var chars []analytics.CharacterSummary
	call(t, cs, "list_characters", nil, &chars)
	if len(chars) != 1 || chars[0].Character != "Anamorf" || chars[0].Server != "aradune" {
		t.Fatalf("characters %+v", chars)
	}

	var list analytics.EncounterList
	call(t, cs, "list_encounters", map[string]any{"character": "Anamorf", "limit": 2}, &list)
	if list.Total == 0 || len(list.Rows) != min(2, int(list.Total)) || list.SQL != "" {
		t.Fatalf("encounters total %d rows %d sql %q", list.Total, len(list.Rows), list.SQL)
	}
	enc := list.Rows[0]

	var d Encounter
	call(t, cs, "get_encounter", map[string]any{"log_id": enc.LogID, "id": enc.ID}, &d)
	if d.Encounter.ID != enc.ID || d.Timeline != nil || d.Queries != nil {
		t.Errorf("detail %+v timeline %v queries %d", d.Encounter, d.Timeline != nil, len(d.Queries))
	}
	if len(d.Damage) == 0 {
		t.Fatal("no damage rows")
	}
	// One row per section, the rest counted; or one actor's rows only.
	full := len(d.DamageSpells)
	d = Encounter{}
	call(t, cs, "get_encounter", map[string]any{"log_id": enc.LogID, "id": enc.ID, "max_rows": 1}, &d)
	if len(d.DamageSpells) != 1 || d.Omitted["damage_spells"] != full-1 {
		t.Errorf("max_rows 1: %d rows, omitted %v (full %d)", len(d.DamageSpells), d.Omitted, full)
	}
	top := d.Damage[0].Actor
	d = Encounter{}
	call(t, cs, "get_encounter", map[string]any{"log_id": enc.LogID, "id": enc.ID, "actor": strings.ToLower(top)}, &d)
	for _, r := range d.DamageSpells {
		if r.Actor != top {
			t.Errorf("actor filter kept %s", r.Actor)
		}
	}
	if len(d.Damage) != 1 || len(d.DamageSpells) == 0 {
		t.Errorf("actor %s: damage %d spells %d", top, len(d.Damage), len(d.DamageSpells))
	}
	d = Encounter{}
	call(t, cs, "get_encounter", map[string]any{"log_id": enc.LogID, "id": enc.ID, "include_timeline": true, "include_sql": true}, &d)
	if d.Timeline == nil || d.Queries["damage"] == "" {
		t.Errorf("detail with timeline and sql: timeline %v queries %d", d.Timeline != nil, len(d.Queries))
	}
	if res := call(t, cs, "get_encounter", map[string]any{"log_id": enc.LogID, "id": -1}, nil); !res.IsError {
		t.Error("unknown encounter is not an error")
	}

	var actors []analytics.Actor
	call(t, cs, "list_actors", map[string]any{"character": "Anamorf"}, &actors)
	if len(actors) == 0 {
		t.Fatal("no actors")
	}
	var trend []analytics.TrendPoint
	call(t, cs, "actor_trend", map[string]any{"actor": actors[0].Name}, &trend)
	if len(trend) == 0 {
		t.Error("empty trend")
	}
	if res := call(t, cs, "actor_trend", map[string]any{}, nil); !res.IsError {
		t.Error("trend without actor is not an error")
	}

	var cov analytics.Coverage
	call(t, cs, "parser_coverage", nil, &cov)
	if cov.Lines == 0 {
		t.Error("coverage has no lines")
	}

	var desc Description
	call(t, cs, "describe_data", nil, &desc)
	var events *Table
	for i := range desc.Tables {
		if desc.Tables[i].Name == "events" {
			events = &desc.Tables[i]
		}
	}
	if events == nil || events.Rows == 0 || !slices.ContainsFunc(events.Columns, func(c Column) bool { return c.Name == "source_owner" }) {
		t.Errorf("describe %+v", desc)
	}

	var q analytics.ConsoleResult
	call(t, cs, "run_sql", map[string]any{"sql": "SELECT count(*) AS n FROM events"}, &q)
	if len(q.Rows) != 1 || q.Columns[0] != "n" {
		t.Errorf("sql %+v", q)
	}
	for _, bad := range []string{"DELETE FROM events", "SELECT 1; SELECT 2", "COPY events TO '/tmp/x.csv'", "SELECT * FROM read_csv('/etc/passwd')"} {
		if res := call(t, cs, "run_sql", map[string]any{"sql": bad}, nil); !res.IsError {
			t.Errorf("%q was allowed", bad)
		}
	}
}

func TestLiveSnapshot(t *testing.T) {
	cs := connect(t, true)
	var snap live.Snapshot
	call(t, cs, "live_snapshot", nil, &snap)
	if snap.Lines != 7 || snap.Encounter == nil || snap.Encounter.ID != 3 {
		t.Fatalf("snapshot %+v", snap)
	}
	if snap.Encounter.Series != nil || snap.Feed != nil {
		t.Error("series and feed should be left out")
	}
}
