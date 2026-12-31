# Eqlytics

EverQuest combat log parser: live DPS, healing and damage taken while you
play, analytics over every fight you have logged, and triggers that put timers
and warnings over the game, play sounds and speak. A desktop program for
Windows and Linux; the same UI also works in your browser.

**Players:** download the latest archive for your system from
[Releases](https://github.com/PeterHenell/EqlyticsParser/releases), unpack it
and start `eqlytics-desktop`. See the [user guide](docs/user-guide.md).

The project was rewritten from C# to Go; see
[docs/migration-plan.md](docs/migration-plan.md). The C# version is in the git
history (last in commit `cc98eba`).

## Development

Requires Go 1.26+ and a C compiler (cgo, for DuckDB): MinGW-w64 on Windows, gcc on Linux, plus Node 22+ to build the web UI. Supported platforms are Windows (primary) and Linux; macOS is not supported.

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

go run ./cmd/eqlytics                                                  # = serve: local web server on http://127.0.0.1:7070
go run ./cmd/eqlytics import-settings path/to/settings.json            # take log path and fight gap from the old C# app
go run ./cmd/eqlytics serve -log eqlog_Char_server.txt -data data      # start tailing a log right away
go run ./cmd/eqlytics serve -replay eqlog_Char_server.txt -speed 10    # play an old log back as if live, 10x
```

### Web UI

The UI lives in `web/` (Svelte 5, TypeScript, Vite, Tailwind CSS 4, uPlot). `npm run build` writes it to `internal/server/web/dist`, which the Go binary embeds, so build the UI before `go build`:

```sh
cd web && npm ci && npm run build && cd ..   # build the UI
scripts/build.sh                             # dist/eqlytics(.exe) with the UI inside (static C++ runtime on Windows)
cd web && npm run dev                        # UI development with hot reload; proxies /api to a running `eqlytics serve`
npm run check && npm test                    # type check and unit tests (in web/)
```

Without a built UI the server falls back to a bare status page. CI uploads the Windows and Linux binaries of every build as artifacts.

### Desktop program

`cmd/eqlytics-desktop` shows the UI of the same local server in a window ([Wails v3](https://v3.wails.io/), WebView2 on Windows, WebKitGTK 6.0 on Linux) with a tray icon; `cmd/eqlytics` stays the command line, browser and MCP program. On Linux, building it (and so `go build ./...` and `go test ./...`) needs the GTK 4 and WebKitGTK 6.0 development files: `sudo pacman -S gtk4 webkitgtk-6.0` or `sudo apt install libgtk-4-dev libwebkitgtk-6.0-dev`.

`scripts/desktop-test.mjs` drives the built program; CI runs it on both systems. The Windows icon and manifest are in `rsrc_windows_amd64.syso`; after changing `icon.png` or `winres.json` run `go-winres make --in winres.json --arch amd64` in that folder.

### Triggers

`internal/trigger` holds the library (folders, switches per character, packs, GINA import) and the `Engine`, which turns log lines into events (splash, sound, speech, timers) and draws nothing. The server runs it on its own reader of the log (10 ms poll) next to the tailer; keep it out of `internal/pipeline`, where saving fights would delay it. Expressions run in Go's engine, or in `dlclark/regexp2` with a time limit when they need .NET features.

`starter.json` is the starter set. Set `EQLYTICS_TEST_LOG=<log>` to see what it finds in a real log: `go test ./internal/trigger -run StarterOnLog -v`.

The server passes the events to `internal/hud` (timer bars and splashes, drawn into the windows of `internal/overlay`) and `internal/sound` (built-in sounds made in code, WAV/MP3/Ogg files, speech). Speech is SAPI on Windows and a running [Piper](https://github.com/rhasspy/piper) process on Linux, downloaded on request with pinned checksums, or `spd-say`. Phrases that never change are made ahead and kept in the user cache folder. `EQLYTICS_TEST_SOUND=1` and `EQLYTICS_TEST_VOICE=<folder of the voice>` make `go test ./internal/sound` use the real sound device and voice.

### Releases

Push a version tag (`git tag v1.0.0 && git push origin v1.0.0`). The `release` workflow builds Windows and Linux binaries natively (DuckDB needs cgo), stamps the version (`eqlytics version`), smoke-tests them and publishes a GitHub release with `eqlytics-<tag>-windows-amd64.zip`, `eqlytics-<tag>-linux-amd64.tar.gz` (each with both programs and the user guide) and `SHA256SUMS.txt`. Re-run it for an existing tag from the Actions tab. A first-run config stores fights in `%LocalAppData%\eqlytics\data` (`~/.local/share/eqlytics` on Linux).

The Live view shows the current encounter (timer, raid DPS, enemies), DPS over time for the top eight damage dealers, damage done (total, DPS, 10 s rolling DPS), healing (effective, overheal, HPS), damage taken, top heals, recent encounters and a kill/death feed, for the encounter or the whole session. The Analytics view reads the data folder: an encounter list with filters (character, dates, enemy, length), an encounter page (DPS and healing/damage-taken timelines, damage done with crit and hit rates, damage by spell or skill, healing with overheal, healing by spell, damage taken, healing received), trends of one player's DPS, HPS or damage share across encounters, parser coverage (unrecognised lines grouped by shape). The Search tab finds lines in the raw log and its archives. The SQL tab runs your own read-only queries over the same data; the title of each Analytics section opens that section's query there. Settings picks the log (found in the usual EverQuest folders), the data folder and the fight gap, and starts following or a replay.

### Local server

`eqlytics serve` listens on 127.0.0.1 only (it refuses other addresses), rejects requests whose `Host` is not localhost and writes whose `Origin` is not local, and keeps its settings in `config.json` under the user config folder (`%AppData%\eqlytics` on Windows). API:

| Method | Path | Purpose |
|---|---|---|
| GET | `/api/status` | tail state, character, line number, lines/s, caught up |
| GET, PUT | `/api/config` | log path, log folder, data folder, combat gap, roster, auto start |
| GET | `/api/triggers`, `/api/triggers/status` | the trigger library with each character's switches; what runs and fired last |
| POST | `/api/triggers/{save,folder,move,delete,switch,copy-switches,import,starter,sound,export}` | change the library (see `internal/server/triggersapi.go`) |
| POST | `/api/triggers/{line,preview,test}` | try a trigger on a line, on screen, or on the whole log |
| GET, PUT | `/api/overlays` | overlay areas, volume, mute and voice; GET also lists monitors and voices |
| POST | `/api/overlays/test` | show or play an example (`{"what": "overlays"}`, `"sound"` with `name`, `"speech"` with `text`) |
| POST | `/api/speech/download` | Linux: download the Piper voice |
| POST | `/api/config/import` | apply the old C# app's `settings.json` (`{"path": ...}`) |
| GET | `/api/version` | build version |
| GET | `/api/logs?dir=` | `eqlog_*.txt` files in a folder (defaults to the usual EQ folders) |
| POST | `/api/tail/start`, `/api/tail/stop` | start (optionally with `{"log_path": ...}`) or stop tailing |
| POST | `/api/replay/start` | replay an old log as if live (`{"log_path": ..., "speed": 10}`); nothing is saved |
| POST | `/api/shutdown` | save and exit (the Quit button); needs the `X-Eqlytics-Quit` header |
| GET | `/api/analytics/overview`, `encounters`, `encounter`, `actors`, `trend`, `coverage` | predefined DuckDB queries over the data folder (filters: `character`, `server`, `from`, `to`, `enemy`, `min_duration`) |
| POST | `/api/analytics/sql` | SQL tab: one read-only `SELECT` (`{"sql": ...}`), at most 1,000 rows; DuckDB may read only the data folder |
| GET | `/api/log/search`, `/api/log/context` | lines of the raw log and its archives that contain every word of `q` (newest first, `limit`), and the lines around one (`file`, `offset`); `log` picks another log from the log folder |
| GET, POST, DELETE | `/mcp` | MCP server (streamable HTTP) for AI agents: the analytics tools below plus `live_snapshot` |
| GET | `/api/live` | Server-Sent Events: a full `snapshot` every second (current encounter with DPS, 10 s rolling DPS, damage taken, healing, overheal, top spells; session totals; last 30 encounters; kill/death feed) |

### MCP server (agents)

`internal/mcpserver` exposes the analytics to AI agents over the Model Context Protocol (official Go SDK), on stdio with `eqlytics mcp [-data DIR]` and on the running app at `/mcp`. Tools, all read-only: `list_characters`, `list_encounters`, `get_encounter` (sections cut to the top 25 rows, or one `actor`, with `omitted` counts; timeline and SQL on request), `list_actors`, `actor_trend`, `parser_coverage`, `describe_data`, `run_sql` (the SQL tab's single-SELECT check and sandbox), and `live_snapshot` on `/mcp` only. The server instructions (`internal/mcpserver/instructions.go`) explain fights, encounters, owners and the metric definitions to the agent; keep them in step with `internal/analytics`.

Realtime figures use the same definitions as the DuckDB queries in `internal/metrics`; a test checks they match for every encounter in the excerpt.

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
| `internal/logsearch` | text search over the raw log and its archives; scans, no index (a scan of 500 MB is as fast as a Parquet copy) |
| `internal/mcpserver` | MCP tools for AI agents over `internal/analytics` |
| `cmd/eqlytics` | CLI: `parse`, `query`, `compact`, `coverage`, `mcp` |
| `testdata/sample-excerpt.txt` | ~3k real lines covering every shape in a 1.18M-line raid log, with golden output |
