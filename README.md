# EqlyticsParser

EverQuest combat log parser. The project is being rewritten in Go; see
[docs/migration-plan.md](docs/migration-plan.md). The original C# solution
lives in [legacy/](legacy/) until the Go version reaches parity.

## Go (work in progress)

Requires Go 1.26+ and a C compiler (cgo, for DuckDB): MinGW-w64 on Windows, gcc on Linux. Supported platforms are Windows (primary) and Linux; macOS is not supported.

```sh
go test ./...                                          # all tests
go run ./cmd/eqlytics coverage eqlog_Char_server.txt   # parser coverage report
go run ./cmd/eqlytics parse eqlog_Char_server.txt      # enriched events, fights, encounters, players (NDJSON)
go run ./cmd/eqlytics parse -only combats eqlog_Char_server.txt            # just the fight summaries
go run ./cmd/eqlytics parse -follow -state eq.state eqlog_Char_server.txt  # live; Ctrl-C and rerun to resume
go test ./internal/parser -update                      # regenerate the golden file after an intended change

go run ./cmd/eqlytics parse -out data eqlog_Char_server.txt            # write Parquet; rerun to add new lines
go run ./cmd/eqlytics parse -out data -follow eqlog_Char_server.txt    # live, flushes every 30 s
go run ./cmd/eqlytics query -data data "SELECT * FROM encounters ORDER BY damage_dealt DESC LIMIT 10"
go run ./cmd/eqlytics compact -data data                               # merge small files (parse does this too)
```

### Data folder

```
data/
  events/character=X/server=Y/date=YYYY-MM-DD/part-<log_id>-<first>-<last>.parquet
  unparsed/...     lines no rule recognised (log_id, line_no, ts, raw)
  combats/...      one row per fight (date = fight start)
  encounters/...   one row per encounter
  players/character=X/server=Y/players.parquet
  _manifest.json   per log: path and how far it has been written
```

- Files are written as `*.tmp`, fsynced and renamed, so a reader never sees a
  half-written file. Rows are flushed every 50k rows or 30 s, and the
  manifest position is saved only after the rows up to it are on disk.
- `parse -out` resumes from the manifest. `-fresh` re-imports a log from
  line 1 and removes its earlier files first, so a log is never stored twice.
- Compaction merges a log's files per partition into one sorted file (128k-row
  row groups). Inputs are renamed to `*.old` before the merged file appears, so
  queries never count rows twice.
- `ts` columns are plain `TIMESTAMP` holding the log's own wall-clock time.
  `character`, `server` and `date` are partition columns (Hive style), not
  stored in the files.
- The files open in any DuckDB:
  `SELECT * FROM read_parquet('data/events/**/*.parquet', hive_partitioning = true)`.
- `eqlytics query` defines the views `events`, `unparsed`, `combats`,
  `encounters` and `players` that way.

`parse` flags: `-follow`, `-from-end`, `-state FILE` (resume where the last run
stopped), `-roster FILE` (guild or raid `/outputfile` dump), `-character`,
`-server` (default from the file name), `-gap 15s` (fight timeout), `-only
all|events|combats|players`. Every output line has a `record` field:
`event`, `combat_start`, `combat_end`, `encounter` or `player`.

### How fights are found

- A **fight** is damage between the friendly side and one enemy name. It
  starts with any damage (melee, spell, proc, damage shield, DoT), is kept
  alive by damage and misses, and ends when the enemy is slain or after
  `-gap` without damage. Heals and buffs never start or extend a fight.
  `combat_id` is the line number of the fight's first event, so ids are
  stable when a log is parsed again.
- An **encounter** groups overlapping fights and ends when none is active.
  Events in it (heals too) carry `encounter_id`.
- **Friendly** means a known player or a pet of one. Players come from the
  roster file, the log owner, raid join/leave lines, guild/raid/group chat,
  `/who` output, and heals: whoever heals or is healed by a player is a player,
  unless they also trade damage with players (some damage spells are logged as
  heals on the enemy). A pass over the existing file learns players before
  enrichment starts, so early fights are attributed as well as late ones.
- `You`/`YOU`/`your` become the character name (`source_is_self`), and
  `` Name`s pet/ward/warder/familiar/Mount `` gets `source_owner = Name`.
- Generic NPC names are de-capitalised (`An enchanted unicorn` and `an
  enchanted unicorn` are one actor).

Known limits: several NPCs with the same name fighting at once count as one
fight; a follow that sees the file truncated and refilled past its old size
within one poll (250 ms) misses the reset. When a run resumes in the middle
of a fight, the rest of that fight becomes a new fight.

Layout so far:

| Path | |
|---|---|
| `internal/logline` | timestamp prefix split |
| `internal/model` | `Event` and event types |
| `internal/parser` | ordered rules (prefilter + RE2 regex + builder) |
| `internal/source` | file reader and follower: partial lines, truncation, rotation, resume position, log id |
| `internal/enrich` | self/pet/player flags, player learning, roster import, fight and encounter segmentation |
| `internal/pipeline` | reader -> parser -> enricher -> sink goroutines |
| `internal/store/parquet` | Parquet writer, manifest, compaction |
| `internal/store/duck` | in-process DuckDB with views over the data folder |
| `cmd/eqlytics` | CLI: `parse`, `query`, `compact`, `coverage` |
| `testdata/sample-excerpt.txt` | ~3k real lines covering every shape in a 1.18M-line raid log, with golden output |
