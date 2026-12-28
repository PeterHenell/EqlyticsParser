// Package mcpserver exposes the analytics as a Model Context Protocol (MCP)
// server, so an AI agent (Claude Code, Claude Desktop, or any MCP client)
// can look through the saved fights itself: list encounters, open one,
// follow a player's trend, and run its own read-only SQL.
//
// Two ways in, the same tools:
//
//	eqlytics mcp [-data DIR]         stdio, for clients that start the
//	                                 server themselves
//	http://127.0.0.1:7070/mcp        streamable HTTP on the running app
//	                                 ("eqlytics serve"), which also has
//	                                 live_snapshot
//
// Every tool only reads. Renaming, merging and trimming encounters stay in the UI.
package mcpserver

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/PeterHenell/EqlyticsParser/internal/analytics"
	"github.com/PeterHenell/EqlyticsParser/internal/buildinfo"
	"github.com/PeterHenell/EqlyticsParser/internal/live"
	"github.com/PeterHenell/EqlyticsParser/internal/store/parquet"
)

// Options says where the tools get their data.
type Options struct {
	// Analytics returns the service over the data folder. It is called for
	// every tool call, so a changed data folder is picked up.
	Analytics func() (*analytics.Service, error)
	// Live, when set, adds the live_snapshot tool (only the running app
	// has a live view).
	Live func() live.Snapshot
	// Timeout bounds one tool call; 0 means 60 seconds.
	Timeout time.Duration
}

// Default and largest page of list_encounters.
const (
	defaultEncounters = 50
	maxEncounters     = 500
)

// Filter is the encounter filter shared by several tools.
type Filter struct {
	Character    string `json:"character,omitempty" jsonschema:"character name, exactly as in list_characters; the log owner is always this name, never 'You'"`
	Server       string `json:"server,omitempty" jsonschema:"server name, exactly as in list_characters"`
	From         string `json:"from,omitempty" jsonschema:"first day to include, YYYY-MM-DD"`
	To           string `json:"to,omitempty" jsonschema:"last day to include, YYYY-MM-DD"`
	Enemy        string `json:"enemy,omitempty" jsonschema:"part of an enemy name or of a name given to a renamed, merged or trimmed encounter, case-insensitive"`
	MinDurationS int64  `json:"min_duration_s,omitempty" jsonschema:"only encounters lasting at least this many seconds"`
}

func (f Filter) analytics() analytics.Filter {
	return analytics.Filter{Character: f.Character, Server: f.Server, From: f.From, To: f.To,
		Enemy: f.Enemy, MinDuration: f.MinDurationS}
}

type listEncountersIn struct {
	Filter
	Limit  int `json:"limit,omitempty" jsonschema:"rows to return, newest first (default 50, at most 500)"`
	Offset int `json:"offset,omitempty" jsonschema:"rows to skip, for paging"`
}

type encounterIn struct {
	LogID           string `json:"log_id" jsonschema:"the encounter's log_id from list_encounters"`
	ID              int64  `json:"id" jsonschema:"the encounter's id from list_encounters"`
	Actor           string `json:"actor,omitempty" jsonschema:"only this player's rows (case-insensitive), e.g. to see one player's skills"`
	MaxRows         int    `json:"max_rows,omitempty" jsonschema:"rows per section, biggest first (default 25); omitted tells how many were left out"`
	IncludeTimeline bool   `json:"include_timeline,omitempty" jsonschema:"also return damage, healing and damage taken per time step (large)"`
	IncludeSQL      bool   `json:"include_sql,omitempty" jsonschema:"also return the SQL behind each section, a good starting point for run_sql"`
}

type trendIn struct {
	Filter
	Actor string `json:"actor" jsonschema:"player name, as in list_actors; pets count for their owner"`
}

type sqlIn struct {
	SQL string `json:"sql" jsonschema:"one read-only DuckDB SELECT (or WITH ... SELECT); at most 1000 rows come back"`
}

type empty struct{}

// New returns the MCP server with all tools.
func New(o Options) *mcp.Server {
	if o.Timeout == 0 {
		o.Timeout = 60 * time.Second
	}
	s := mcp.NewServer(&mcp.Implementation{Name: "eqlytics", Title: "Eqlytics", Version: buildinfo.Version},
		&mcp.ServerOptions{Instructions: Instructions})
	readOnly := &mcp.ToolAnnotations{ReadOnlyHint: true, OpenWorldHint: new(bool)}

	tool := func(name, title, desc string) *mcp.Tool {
		return &mcp.Tool{Name: name, Title: title, Description: desc, Annotations: readOnly}
	}

	add(s, o, tool("list_characters", "List characters",
		"Every character and server with saved data: first and last time seen, number of encounters, seconds in combat and damage done. Start here to learn the names the other tools filter on."),
		func(ctx context.Context, svc *analytics.Service, _ empty) (any, error) {
			return svc.Overview(ctx)
		})
	add(s, o, tool("list_encounters", "List encounters",
		"Encounters (a group of overlapping fights, e.g. a raid boss with its adds) matching the filter, newest first, with duration, primary enemy, damage dealt and taken, healing, overheal, kills and DPS. Renamed, merged and trimmed encounters are copies: they have is_copy and a name, and the originals are listed too. Use log_id and id with get_encounter."),
		func(ctx context.Context, svc *analytics.Service, in listEncountersIn) (any, error) {
			limit := in.Limit
			if limit <= 0 {
				limit = defaultEncounters
			}
			limit = min(limit, maxEncounters)
			l, err := svc.Encounters(ctx, in.Filter.analytics(), limit, max(in.Offset, 0))
			if err != nil {
				return nil, err
			}
			l.SQL = "" // long, and the same for every page
			return l, nil
		})
	add(s, o, tool("get_encounter", "Get encounter detail",
		"Everything about one encounter: its fights (one per enemy), damage done per actor with hits, misses, crits and max hit and how attacks failed, damage taken, healing done and received with overheal, damage per actor and skill (melee verb, spell, damage shield), damage by type (melee, spell by resist, dot, damage shield, proc) and healing per spell. Pets count for their owner."),
		func(ctx context.Context, svc *analytics.Service, in encounterIn) (any, error) {
			if in.LogID == "" {
				return nil, errors.New("log_id is required: take it from list_encounters")
			}
			d, err := svc.Encounter(ctx, in.LogID, in.ID)
			if err != nil {
				return nil, err
			}
			if !in.IncludeTimeline {
				d.Timeline = nil
			}
			if !in.IncludeSQL {
				d.Queries = nil
			}
			return trim(d, in.Actor, in.MaxRows), nil
		})
	add(s, o, tool("list_actors", "List actors",
		"Players (pets folded into their owner) in the filtered encounters, with total damage, healing and the number of encounters they took part in, most damage first."),
		func(ctx context.Context, svc *analytics.Service, f Filter) (any, error) {
			return svc.Actors(ctx, f.analytics())
		})
	add(s, o, tool("actor_trend", "Player trend",
		"One player's damage, DPS, healing, HPS and share of the raid's damage in every filtered encounter they took part in, oldest first: use it to see whether someone improves over time or against a given enemy."),
		func(ctx context.Context, svc *analytics.Service, in trendIn) (any, error) {
			if strings.TrimSpace(in.Actor) == "" {
				return nil, errors.New("actor is required: take a name from list_actors")
			}
			return svc.Trend(ctx, in.Filter.analytics(), in.Actor)
		})
	add(s, o, tool("parser_coverage", "Parser coverage",
		"How many log lines were parsed, per event type and per day, and the most common shapes of lines the parser did not understand (numbers shown as N). Only character, server, from and to are used."),
		func(ctx context.Context, svc *analytics.Service, f Filter) (any, error) {
			return svc.Coverage(ctx, f.analytics())
		})
	add(s, o, tool("describe_data", "Describe the data",
		"The tables (views) run_sql can read, with their columns and types, and row counts. Read the server instructions for what the columns mean."),
		func(ctx context.Context, svc *analytics.Service, _ empty) (any, error) {
			return describe(ctx, svc)
		})
	add(s, o, tool("run_sql", "Run SQL",
		"Run one read-only DuckDB SELECT over the saved data (views events, combats, encounters, players, unparsed; see describe_data). At most 1000 rows come back; aggregate in SQL rather than pulling raw events. Nothing outside the data folder can be read and nothing can be changed."),
		func(ctx context.Context, svc *analytics.Service, in sqlIn) (any, error) {
			return svc.Console(ctx, in.SQL)
		})

	if o.Live != nil {
		mcp.AddTool(s, &mcp.Tool{Name: "live_snapshot", Title: "Live snapshot", Annotations: readOnly,
			Description: "What the Live view shows right now, from the log being followed: the current encounter (or the last one when idle) with DPS, damage taken and healing per actor and heals by spell, session totals and recent encounters. Recent encounters are also in list_encounters once saved."},
			func(ctx context.Context, _ *mcp.CallToolRequest, _ empty) (*mcp.CallToolResult, any, error) {
				snap := o.Live()
				snap.Feed = nil
				if snap.Encounter != nil {
					cur := *snap.Encounter
					cur.Series = nil
					snap.Encounter = &cur
				}
				return text(snap)
			})
	}
	return s
}

// add registers an analytics tool. The handler gets the service and a
// bounded context; its errors become tool errors the agent can read and
// act on.
func add[In any](s *mcp.Server, o Options, t *mcp.Tool, h func(context.Context, *analytics.Service, In) (any, error)) {
	mcp.AddTool(s, t, func(ctx context.Context, _ *mcp.CallToolRequest, in In) (*mcp.CallToolResult, any, error) {
		svc, err := o.Analytics()
		if err != nil {
			return nil, nil, err
		}
		ctx, cancel := context.WithTimeout(ctx, o.Timeout)
		defer cancel()
		out, err := h(ctx, svc, in)
		if err != nil {
			return nil, nil, err
		}
		return text(out)
	})
}

// text returns v as compact JSON text. The SDK would also send it as
// structured content, doubling the answer, and some answers are arrays,
// which older clients reject as structured content.
func text(v any) (*mcp.CallToolResult, any, error) {
	b, err := json.Marshal(v)
	if err != nil {
		return nil, nil, err
	}
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: string(b)}}}, nil, nil
}

// Table is one view and its columns.
type Table struct {
	Name    string   `json:"name"`
	Rows    int64    `json:"rows"`
	Columns []Column `json:"columns"`
}

// Column is one column of a view.
type Column struct {
	Name string `json:"name"`
	Type string `json:"type"`
}

// Description is describe_data's answer.
type Description struct {
	DataFolder string  `json:"data_folder"`
	Tables     []Table `json:"tables"`
	// Missing lists the datasets with no files yet.
	Missing []string `json:"missing,omitempty"`
}

func describe(ctx context.Context, svc *analytics.Service) (*Description, error) {
	d := &Description{DataFolder: svc.DB.Dir(), Tables: []Table{}}
	for _, ds := range parquet.Datasets {
		ok, err := svc.DB.Has(ctx, ds)
		if err != nil {
			return nil, err
		}
		if !ok {
			d.Missing = append(d.Missing, ds)
			continue
		}
		t := Table{Name: ds, Columns: []Column{}}
		r, err := svc.DB.Query(ctx, `SELECT column_name, column_type FROM (DESCRIBE `+ds+`)`)
		if err != nil {
			return nil, fmt.Errorf("describe %s: %w", ds, err)
		}
		for _, row := range r.Rows {
			t.Columns = append(t.Columns, Column{Name: fmt.Sprint(row[0]), Type: fmt.Sprint(row[1])})
		}
		if r, err = svc.DB.Query(ctx, `SELECT count(*) FROM `+ds); err != nil {
			return nil, fmt.Errorf("count %s: %w", ds, err)
		}
		if len(r.Rows) == 1 {
			if n, ok := r.Rows[0][0].(int64); ok {
				t.Rows = n
			}
		}
		d.Tables = append(d.Tables, t)
	}
	return d, nil
}
