# EqlyticsParser → Go migration plan

Status: proposal, for review (rev 2: Peter's answers and real-log analysis folded in)
Implementation: all phases (0 to 7) done: Go module, parser core, pipeline and CLI, Parquet and DuckDB, local server with live updates, realtime UI, analytics UI, release builds; the C# code is retired, see section 4.
Date: 2026-12-11

## 1. Summary

Rewrite EqlyticsParser as a single Go binary that:

1. Tails (or bulk-reads) an EverQuest log file and parses each line into a typed combat event.
2. Enriches events (resolve "You", pets, raid roster, combat/encounter segmentation).
3. Fans the event stream out to two sinks:
   - a **Parquet writer** (durable, partitioned files on disk), and
   - an **in-memory realtime aggregator** that pushes metric updates to browsers.
4. Serves a **web UI** (embedded in the binary) with two views:
   - **Realtime**: live charts of predefined metrics (DPS, total damage, healing, overhealing, ...) fed by the stream, not by queries.
   - **Analytics**: historical exploration backed by **DuckDB** querying the Parquet files.

The WPF desktop app, the Sharprompt console app, the JSON-per-batch output and the Elastic/Logstash stack in `src/active/` are retired once the Go version reaches parity.

## 2. Current state

### 2.1 Projects

| Project | Role | Size |
|---|---|---|
| `src/ParseService` | Regex parsers (`Services/Parsing/*`), `PlayerAction` model, `RoosterService` | ~800 LOC |
| `src/App` | Console entrypoint, TPL Dataflow pipeline, producers (file, tail, stdin), consumers (JSON, Parquet single file, Parquet streaming), transformers | ~1,100 LOC |
| `src/Frontend` | WPF window: pick log file and output folder, "Parse Entire File" / "Monitor File" / "Stop", status log | ~800 LOC |
| `src/ParseService.Tests` | xUnit, 30 test methods / ~116 cases of real log lines | 480 LOC |
| `src/active/` | Elastic + Kibana + Logstash docker-compose, a sample raid roster dump | legacy |

Target framework is .NET 8; the Frontend is Windows-only (WPF).

### 2.2 Data flow today

```
EqLogSource (whole file) ─┐
EqLogStreamSource (tail) ─┼─> readLines -> ActionParser.Parse -> FixActors -> MarkIsPlayer
StdinProducer ────────────┘      -> AFKMeasure (no-op) -> CompatParser.AssignCombatID
                                 -> SequenceIdAssigner -> BatchBlock(batch_size, 5s flush)
                                 -> consumer.ConsumeBatch
                                      ├ ParquetFileConsumer      (file mode: buffers ALL rows, writes 1 file at end)
                                      ├ StreamingParquetConsumer (monitor mode: 1 parquet file per batch)
                                      └ SingleFilePerBatchConsumer (console app: 1 JSON-lines file per batch)
```

The user then queries output by hand with the DuckDB CLI (`SELECT * FROM 'folder/*.parquet'`).

### 2.3 Parsing

`ActionParser` tries 16 parsers in fixed order; the first whose `CanParse` regex matches wins (so each line is matched twice: `CanParse` + `Parse`). Everything else becomes `ParseFailed`.

| Event type | Parser | Notes |
|---|---|---|
| Hit | `DamageParser` | melee verbs list (hit, slash, kick, frenzy, ...), optional `points of X damage by <spell>`, `(Critical)` etc. |
| Heal / HealOverTime | `HealParser` | `for 0 (9742)`: first number = actual heal, parenthesised = intended. Overheal = intended − actual |
| DamageOverTime | `DamageOverTimeParser` | three variants (by other, "your", no actor) |
| DamageShield | `DamageShieldParser` | with and without actor |
| Miss | `MissParser` | `tries to X Y, but ...` |
| Slain | `SlainParser` | `has been slain by`, `You have slain` |
| Resisted | `ResistedParser` | |
| Cured | `CuredParser` | |
| Loot | `LootParser` | |
| BeginCasting, InteruptedOrFizzled, ActivateDiscs, AffectedBySpell | | non-combat-value events, useful for timelines |
| RaidAction | `RaidParser` | joined/left/disbanded |

Timestamp format: `[Mon Feb 07 21:36:36 2022]`, local time, second resolution, no timezone.

### 2.4 Output schema today (`StreamingParquetConsumer`)

`ActionSequence int, ParseMatchType string, ActingActor, Action, TargetActor string, Amount int?, Extra string, EventOccuredAt datetime, Skill string, UnrealizedAmount int?, Type, What string, CombatId string(guid), ActionId string(guid), ActingActorIsPlayer bool, TargetActorIsPlayer bool, ParsedLine string`

### 2.5 Issues found (to fix, not port)

Correctness
- Timestamp regex uses `[a-zA-z0-9:\s]`; `A-z` also matches `[ \ ] ^ _` and backtick. Harmless today but wrong.
- `CuredParser` is registered twice; `DamageOverTimeNoActorParser.CanParse` returns `false` (dead code).
- `LootParser` reads amount via numeric group index `Groups[4]` and only accepts `a` or a single digit.
- `AffectedBySpellParser` (`X is Y.`) is a catch-all that can swallow unrelated lines; it only works because it is near the end of the list.
- `RoosterService.FromFile` is commented out, so `ActingActorIsPlayer`/`TargetActorIsPlayer` are **always false**.
- Combat segmentation (`CompatParser`) only starts/extends a combat on melee `Hit`; DoTs, spells, damage shields and heals never keep a fight alive. Timeout is hard-coded to 10 s while `settings.json` has an unused `seconds_between_combats: 15`.
- Combat state and `SequenceIdAssigner` are **static globals** and never reset, so a second parse in the same WPF session continues the old sequence and can inherit an open combat.
- Lines that no parser recognises are routed to a `NullTarget` and silently dropped; `ParseErrorLogger` only sees exceptions. Parser coverage is therefore invisible.
- `ParsedLine` is only set for failed parses, so the column is always empty in Parquet.
- Pets/warders (`Kodiakbrujah`s warder`, `Hexellent`s pet`) are separate actors; there is no owner attribution.

Design
- File mode buffers the whole log in memory before writing; monitor mode writes one tiny Parquet file every ≤5 s (thousands of files per raid night, slow for DuckDB).
- `MaxDegreeOfParallelism = 16` on stateful stages guarded by locks: little real parallelism, extra complexity.
- Monitor mode seeks to end of file; no backfill, no handling of log rotation/truncation.
- No metrics are computed anywhere; all analysis is manual SQL.

What is worth keeping: the regexes and especially the **~116 real log lines in the tests**, which become the Go golden test corpus.

### 2.6 Coverage on a real log

Sample: `eqlog_Anamorf_aradune_20230827_202046.txt` (106 MB, 1,179,402 lines, CRLF, 15 to 27 Aug 2023, raid nights of 300k to 410k lines). The current regexes were run over it in a Python port (same patterns, same order, case-insensitive), so numbers are close to, not identical with, the C# result.

| Parser | Lines | Share |
|---|---:|---:|
| Damage (melee and "by spell") | 460,987 | 39.1% |
| Heal / HoT | 201,245 | 17.1% |
| **Unparsed** | **167,767** | **14.2%** |
| Miss | 127,465 | 10.8% |
| BeginCasting | 94,662 | 8.0% |
| AffectedBySpell | 78,101 | 6.6% |
| DoT | 20,928 | 1.8% |
| DamageShield | 20,019 | 1.7% |
| Disc, Slain, Loot, Resist, Interrupt, Cured, Raid | 7,230 | 0.6% |

Lines that carry an amount but are lost today (fix in phase 1):

| Gap | Lines | Example |
|---|---:|---|
| Damage shield / proc damage swallowed by the `X is Y.` catch-all, stored **without amount** | 8,628 | `Stormfur`s pet is pierced by Thornbustle's thorns for 1200 points of non-melee damage.` |
| Singular `1 point of damage` | 4,478 | `Neeltje`s pet bites Terris-Thule for 1 point of damage.` |
| Heal with no healer named | 3,902 | `Eldersongs has been healed for 354 hit points by Aura of Renewal Effect II.` |
| Hyphenated target (DS regex has no `-`) | 1,913 | `Terris-Thule is burned by Ixolotl's flames for 320 points of non-melee damage.` |
| Multi-word modifier | 865 | `... by Earnest Light Rk. II. (Critical Twincast)` |
| Spell names with parentheses, NPC names with commas | 264 | `... by Blood Magic III (Dena).`, `Gregan, Overseer of the Sands hits ...` |

The rest of the unparsed lines are mostly non-numeric spell landing messages (`X quivers as a bolt of energy surges through them.`, `X suffers.`), item focus procs (`Your ... feels alive with power.`), rune absorbs (`... magical skin absorbs the blow!`), loot rolls (`Balzar rolled a 371 on ...`, 4,358 lines), worn-off messages and experience. Absorbs and rolls get their own event types; the rest stay in `unparsed` for now. BeginCasting also misses hyphenated NPC casters (`Cazic-Thule begins casting Death Touch.`), which matters for boss timelines. Two lines in the file are corrupt (no timestamp) and must be skipped, not crash the reader.

Throughput needs: the busiest second has 860 lines and the median active second 5, so live parsing is trivial. Bulk import of this file should take a few seconds in Go; the Python port of the current regexes needs 21 s.

## 3. Target architecture

```
                         ┌─────────────────────── eqlytics (single Go binary) ───────────────────────┐
 eqlog_Char_server.txt ─>│ tailer/reader ─> parser ─> enricher ─> fan-out ─┬─> parquet writer ─> data/ │
                         │  (line_no,raw)   (typed)   (self, pets,         │                           │
                         │                            roster, combats)     └─> realtime aggregator     │
                         │                                                        │ snapshots/deltas  │
                         │  HTTP server ── /api/live (SSE) <────────────────────────┘                  │
                         │              ── /api/analytics/* ──> DuckDB (in-process) ──> read_parquet   │
                         │              ── /  (embedded web UI, go:embed)                              │
                         └─────────────────────────────────────────────────────────────────────────────┘
                                              ▲
                                     browser on localhost
```

**Local only** (decided): each player runs their own copy next to the game; no accounts, no uploads, no multi-user server. The HTTP server binds to `127.0.0.1` only. Windows amd64 is the primary target (EQ runs on Windows); Linux for development and for analysing copied logs. macOS is not supported (decided 2026-12-11: EverQuest support on macOS is poor). `eqlytics serve` opens `http://localhost:7070` in the default browser.

### 3.1 Repository layout

```
cmd/eqlytics/            main: subcommands serve | parse | query | version
internal/logline/        timestamp + line framing (fixed-width "[Ddd Mmm dd hh:mm:ss yyyy] ")
internal/parser/         one file per event family, table-driven matcher, golden tests
internal/model/          Event struct, EventType enum
internal/enrich/         self-name, pet owner, roster, combat segmenter
internal/source/         file reader, tailer (poll + fsnotify), rotation handling
internal/pipeline/       wiring, fan-out, backpressure, metrics counters
internal/store/parquet/  writer, rolling files, compaction, manifest
internal/store/duck/     DuckDB connection, views, predefined queries
internal/live/           aggregator, rolling windows, SSE hub
internal/server/         HTTP handlers, config API, embedded assets
web/                     Vite + TypeScript UI (built into internal/server/dist)
testdata/                golden log corpus + expected events (JSON)
legacy/                  the C# solution, moved here until parity, then deleted
```

### 3.2 Parser design

- Go `regexp` is RE2: linear time, so the 200 ms regex timeouts disappear. C# `(?'name'...)` becomes `(?P<name>...)`. Lazy quantifiers are supported. No lookarounds are used today, so every pattern ports.
- Parse the timestamp by slicing the fixed 26-char prefix (`time.Parse("Mon Jan 02 15:04:05 2006", ...)`) instead of capturing it in every regex. This also removes the `A-z` bug.
- Match once: each rule is `{type, prefilter, regex, build func}`. The prefilter is a cheap `strings.Contains` keyword (`" points of "`, `" healed "`, `" has taken "`, `" slain "`, ...) so most lines touch zero or one regex. Order is explicit and tested.
- Unknown lines become `EventType=unknown` events that are **counted and kept** (separate Parquet dataset) so coverage can be measured and new patterns added.
- Parse `extra` into a list of modifiers (`Critical`, `Flurry`, `Strikethrough`, `Lucky`, `Twincast`, `Rampage`, ...).
- RE2 on Go is slower than .NET compiled regex. With prefilters, a single goroutine should comfortably exceed live log rates by orders of magnitude; bulk import of large logs can use an ordered worker pool for the parse stage only (benchmark in phase 1 before adding it).

### 3.3 Pipeline

- Stages are goroutines connected by bounded channels. Parsing may be parallel; **enrichment is single-threaded and ordered** (it is stateful), which is simpler and correct.
- Event identity is deterministic: `(log_id, line_no)`. Re-parsing a log produces the same ids, so imports are idempotent and can be de-duplicated. `log_id` = hash of character + server + file creation info.
- Combat segmentation: a fight starts on any damage event between a hostile pair (hit, DoT, DS, spell damage) and ends after `combat_gap_seconds` (default 15, configurable) without damage. Track per target (NPC) to support overlapping fights, and roll up to an "encounter". Emit `combat_start` / `combat_end` signals to both sinks.
- Self name and server come from the file name `eqlog_<Char>_<server>.txt` (as today); "You/your/YOU" resolve to the character.
- Pets: `X`s pet`, `X`s warder`, `X`s familiar` → `source_owner = X`. Metrics can then show "player incl. pets".
- Roster: import the guild/raid dump format (tab-separated, sample in `src/active/`) and the in-log `/outputfile raid` lines; persist as `players.parquet` and mark `*_is_player`.

### 3.4 Storage: Parquet

Writer: `github.com/parquet-go/parquet-go` (pure Go, typed `GenericWriter[Event]`, latest v0.33.x). Keeps the parse path free of cgo.

Layout (Hive partitioning so DuckDB can prune):

```
data/
  events/character=Aradune/server=xegony/date=2026-12-11/part-<log_id>-<seq>.parquet
  unparsed/character=.../date=.../part-....parquet
  combats/character=.../date=.../part-....parquet      (one row per finished fight)
  players/players.parquet
  _manifest.json                                         (log offsets for resume)
```

File lifecycle:
- Live: rows buffered in memory and flushed to a **new hot file** every N seconds or M rows (e.g. 30 s / 50k). Write to `*.tmp`, fsync, then atomic rename, so DuckDB never sees a half-written file.
- Compaction: on session end (and hourly) merge the day's hot files into one file sorted by `ts` with 128k-row row groups. Delete inputs after the merged file is renamed in.
- Resume: the manifest stores `(log path, byte offset, line_no)` so restarting the server continues where it stopped instead of seeking to EOF and losing lines.

### 3.5 `events` schema

| Column | Type | Notes |
|---|---|---|
| log_id | VARCHAR (dict) | |
| line_no | BIGINT | with log_id = unique event id |
| ts | TIMESTAMP | log local time, second precision |
| character, server | VARCHAR (dict) | partition columns |
| event_type | VARCHAR (dict) | `melee`, `miss`, `dot`, `damage_shield`, `spell_damage`, `heal`, `hot`, `slain`, `resist`, `interrupt`, `begin_cast`, `affected`, `disc`, `cured`, `loot`, `raid` |
| source | VARCHAR | null when unknown |
| source_owner | VARCHAR | pet/warder owner, else = source |
| target | VARCHAR | |
| source_is_player, target_is_player, source_is_self, target_is_self | BOOLEAN | |
| verb | VARCHAR | `slashes`, `healed`, `looted`, ... |
| spell | VARCHAR | spell/skill/disc name |
| damage_type | VARCHAR | `fire`, `non-melee`, ... |
| amount | BIGINT | damage or actual heal |
| intended_amount | BIGINT | heals only (the `(N)` value) |
| overheal | BIGINT | `intended_amount - amount` when present, else 0 |
| outcome | VARCHAR | miss outcome (`misses`, `parries`, `dodges`, ...) |
| modifiers | LIST<VARCHAR> | `Critical`, `Flurry`, ... |
| item | VARCHAR | loot item |
| item_qty | INT | |
| combat_id | BIGINT | 0 = not in combat; unique per log_id |
| raw | VARCHAR | full original line (compresses well; drop later if size matters) |

`combats`: `log_id, combat_id, start_ts, end_ts, duration_s, primary_target, targets LIST, total_damage, total_healing, killed BOOLEAN, participants INT`.

### 3.6 Analytics: DuckDB

- Driver: `github.com/duckdb/duckdb-go/v2` (official, moved from `marcboeker/go-duckdb`; latest v2.20001.0 bundles DuckDB 2.0.x). It needs cgo but ships prebuilt static libraries for Windows and Linux, so no DuckDB build is required. Only the server binary links it.
- One in-process DuckDB (in-memory database) opened at startup with views:
  ```sql
  CREATE VIEW events  AS SELECT * FROM read_parquet('data/events/**/*.parquet',  hive_partitioning=true, union_by_name=true);
  CREATE VIEW combats AS SELECT * FROM read_parquet('data/combats/**/*.parquet', hive_partitioning=true, union_by_name=true);
  ```
  The glob is re-evaluated per query, so newly renamed files are picked up automatically.
- Predefined, parameterised queries behind `/api/analytics/*` (no SQL string building from the browser):
  - session and fight list (date range, character, min duration, target filter)
  - per-fight: damage by source (± pets), DPS over fight duration, damage taken, healing and overhealing by healer and by spell, crit rate, hit/miss/avoid breakdown
  - timeline: damage/heal per 1 s / 5 s bucket per actor (`time_bucket`)
  - spell breakdown per actor, top hits
  - cross-fight trends: a player's DPS per encounter over weeks
  - parse coverage: unparsed line counts and top unparsed shapes
- Optional "SQL console" tab: read-only connection, `SELECT`-only, row limit, for power users.
- Alternative considered: DuckDB-WASM in the browser reading the same files. Rejected as default because the server already has the files locally and server-side DuckDB is faster and simpler; it remains an option if the UI is ever hosted remotely.

### 3.7 Realtime aggregator

The Realtime view never queries DuckDB. The aggregator consumes enriched events and maintains, per current combat and per session:

- Total damage done, DPS (fight-duration based) and rolling DPS (last 10 s), per source and source_owner
- Damage taken per target-is-player
- Healing done, effective vs overhealing, HPS, per healer and per spell
- Kills / deaths feed (slain events), resists, interrupts
- Fight timer and current primary target

Transport: **Server-Sent Events** (`GET /api/live`). Every 1 s the server pushes a compact delta (`{combat_id, t, series:{dps:{actor:value}}, totals:{...}}`); on connect it first sends a full snapshot. SSE is one-directional, works through plain `net/http`, auto-reconnects in browsers and is enough here. Control actions (start/stop tailing, select log) are normal POST endpoints.

Metric definitions live in one Go package used by both the aggregator and the equivalent DuckDB queries, with a test that the realtime numbers for a fight equal the DuckDB numbers for the same fight.

### 3.8 Web UI

Goal (from Peter): modern and snappy. Chosen stack:

| Concern | Choice | Why |
|---|---|---|
| Framework | **Svelte 5** + TypeScript, built with **Vite** | compiled, no virtual DOM, fine-grained reactivity (runes): updating many live numbers per second stays cheap; small bundle, fast first paint |
| Styling | **Tailwind CSS v4** + a small component set (e.g. shadcn-svelte / Bits UI) | consistent modern look, dark mode by default (players run it beside the game at night) |
| Time-series charts | **uPlot** | canvas, built for streaming; handles tens of series at 1 Hz updates without jank |
| Bar / breakdown charts | **Apache ECharts** (tree-shaken, canvas renderer) | ranked bars, stacked areas, pies for spell breakdowns |
| Tables | **TanStack Table** (headless) with virtual scrolling | fight lists and spell tables with thousands of rows |
| Routing | single-page app, two top-level routes `/live` and `/analytics` plus `/settings` | |

No SSR or Node at runtime: `vite build` output is embedded with `go:embed`, so the shipped product is still one exe. Analytics responses are JSON at first; if large timelines get slow, switch those endpoints to Arrow IPC (DuckDB can produce it directly).

- Header: character/server, tail status (tailing / idle / error), lines/s, unparsed %.
- **Realtime view**: current fight card (target, timer, raid DPS), DPS-over-time line chart per actor, ranked bars for damage done / healing done / overhealing, damage taken, event ticker (kills, deaths, big crits). Toggle "group pets with owner". Previous fights in this session listed on the side.
- **Analytics view**: filter bar (date range, character, encounter/target), fight list table → fight detail (damage, healing/overheal, timeline, spell breakdown), trends tab, coverage tab, optional SQL console.
- Settings page replaces the WPF window: log file path (with auto-detection of `EverQuest\Logs\eqlog_*.txt`), data folder, combat gap, roster import, start/stop.

## 4. Phased migration

Each phase ends with something runnable. Sizes are rough (S ≈ days, M ≈ 1 to 2 weeks, L ≈ 2+ weeks of part-time work).

| # | Phase | Deliverable / exit criteria | Size |
|---|---|---|---|
| 0 | Baseline | Move C# to `legacy/`. Golden corpus: the 116 test lines plus Peter's sample log (kept in the project files, **not committed**: 106 MB and full of other players' names). Commit a trimmed excerpt (a few thousand lines covering every shape in 2.6) under `testdata/`. Run the C# console on the sample and save its output as reference if a Windows/.NET machine is handy; otherwise use the Python port from 2.6. Go module, CI (lint, test, build Windows/Linux). | S |
| 1 | Parser core | `internal/logline`, `internal/parser` with all event families. All xUnit cases ported as table tests and passing. Every gap in 2.6 fixed: **zero unparsed lines that contain an amount** on the sample log. Coverage report of remaining unparsed shapes. Bulk-parse benchmark on the sample (target: under 5 s). | M |
| 2 | Pipeline + CLI | Reader, tailer (rotation, resume from offset), enricher (self, pets, roster, new combat segmenter). `eqlytics parse <log>` writes NDJSON to stdout for inspection. | M |
| 3 | Parquet + DuckDB | Writer with tmp+rename, partitioning, compaction, manifest. `eqlytics parse --out data/` and `eqlytics query "<sql>"`. Verify files open in the stock DuckDB CLI. | M |
| 4 | Server + realtime backend | `eqlytics serve`: config API, start/stop tail, SSE hub, aggregator with metric tests (realtime == DuckDB for the same fight). | M |
| 5 | Realtime UI | Web app scaffold, embedding, Realtime view against a replayed log (`--replay` flag that feeds a file at original speed or x10). | M |
| 6 | Analytics UI | Predefined query endpoints and Analytics view, coverage tab, optional SQL console. | L |
| 7 | Release + retire | goreleaser builds (Windows exe first), README, settings migration from `settings.json`. Delete `legacy/`, `src/active/` Elastic stack, devcontainer switched to Go. | S |

Phase 0 and 1 status (2026-12-11): C# moved to `legacy/`, Go module with CI, all 112 distinct xUnit lines ported as table tests, golden excerpt of 3,166 real lines, every amount-bearing line of the sample log parsed (0 unknown lines with a damage or heal amount; 11% of lines remain unknown, all non-numeric spell landing and system text), full sample parsed in about 4.6 s on one core.

Phase 2 status (2026-12-11): reader and follower (partial lines, truncation, rotation, resume via `-state`), enricher (self, pets, roster import, player learning from raid/chat/who/heals with a hostile check, per-enemy fights rolled into encounters, ids = first line number), `eqlytics parse` NDJSON with event, combat_start, combat_end, encounter and player records. On the sample log: 145 players found, 1,735 fights in 468 encounters, 99.8% of damage events assigned to a fight (the rest name no attacker); about 8 s for the whole file including the player pass.

Phase 3 status (2026-12-11): `parse -out data/` writes Hive-partitioned Parquet (events, unparsed, combats, encounters, players) with tmp+fsync+rename, a manifest for resume, `-fresh` re-import without duplicates, and compaction that never exposes duplicate rows; `eqlytics query` runs SQL over views in an in-process DuckDB 2.0; `eqlytics compact`. Go 1.26 is now required (parquet-go v0.33). On the sample log: 106 MB log -> 18 MB of Parquet in 20 files, about 15 s end to end; the files read correctly in stock DuckDB 2.0.1. Combats and encounters are kept as their own datasets instead of the single `combats` table sketched in 3.4.

Phase 4 status (2026-12-11): `eqlytics serve` on 127.0.0.1 with config, log discovery, start/stop tail and status endpoints, Host and Origin checks, and `/api/live` SSE. The shared ingest package drives both `parse` and the server. The realtime aggregator keeps the current encounter, session totals, the last 30 encounters and a kill/death feed; it sends a full snapshot each second instead of deltas, which keeps clients simple (lists are capped, so snapshots stay small). Metric definitions live in `internal/metrics` with their SQL twins, and a test checks realtime damage done, damage taken, healing and duration equal DuckDB's for every encounter of the excerpt. On the sample log the server catches up on 1.18M lines and then follows the file.

Phase 5 status (2026-12-11): Svelte 5 + Vite + TypeScript + Tailwind 4 app in `web/`, built into `internal/server/web/dist` and embedded (the built files are not committed; CI builds them and uploads Windows and Linux binaries). Live view (encounter card, DPS chart with a 6 s average per top-8 actor in uPlot, ranked damage/healing/taken lists for the encounter or session, top heals, recent encounters, kill/death feed), Settings (log discovery, follow, replay, data folder, fight gap, roster, auto start), Analytics placeholder. `serve -replay FILE -speed N` and `POST /api/replay/start` replay a log into a temporary copy on a replay clock, skipping quiet gaps over 60 s; player detection pre-scans the original file. Ranked lists are plain HTML bars rather than ECharts, and TanStack Table waits for the analytics tables; the "group pets with owner" toggle is not there yet (pets always count for their owner).

Phase 6 status (2026-12-11): `internal/analytics` holds the predefined queries (overview, encounter list, encounter detail with per-actor damage/hits/crits/misses/max, spells, healing and overheal, healing received, timeline; actors and per-encounter trends; coverage with unparsed shapes) behind `/api/analytics/*`, plus a SQL console that DuckDB itself checks is a single SELECT (`json_serialize_sql`), capped at 1,000 rows. The server opens DuckDB lazily over the configured data folder. UI: Encounters (virtualised TanStack Table), encounter page (ECharts timelines), Trends, Parser coverage, SQL; the analytics code is a lazily loaded chunk so the Live view stays small. On the sample data every query answers in under 0.2 s. Decided (Peter, 2026-12-11): damage done stays fight-based, so damage an NPC does to another NPC fought in the same encounter counts (on the sample, Cazic-Thule's Death Touch on "an adventurer" is 20.9M of 252M); such NPCs show in italics as non-players.

Phase 7 status (2026-12-11): a `release` workflow builds Windows and Linux binaries natively on a `v*` tag (goreleaser was dropped: its open-source edition cannot combine per-OS cgo builds into one release, and the GitHub workflow does the same in a few lines), stamps the version, smoke-tests and publishes them with checksums; `scripts/build.sh` links the C++ runtime statically on Windows and fails if eqlytics.exe still needs a MinGW DLL (CI runs it on every push). Double-clicking eqlytics.exe runs `serve`; a second start opens the running copy; a first run stores fights in `%LocalAppData%\eqlytics\data`. `eqlytics import-settings` and Settings import the old `settings.json` (log path, fight gap; the old output folder and batch size do not carry over). `legacy/` (C# solution, Elastic/Kibana/Logstash docker-compose, sample roster) and `.dockerignore` are deleted, the devcontainer and VS Code launch/tasks are Go + Node, and `docs/user-guide.md` ships in the release zip.

Phases 5 and 6 can run in parallel once phase 4's API shapes are fixed. A `--replay` mode is important early: it makes the realtime view developable without being logged in to EQ.

## 5. Testing strategy

- Golden tests: `testdata/lines/*.txt` → `*.golden.json`, regenerated with `go test -update`.
- Differential test vs the C# output (phase 1 only; removed with `legacy/`).
- Fuzz test the parser (`go test -fuzz`) for panics on arbitrary lines.
- Segmenter tests with synthetic timelines (gap edges, overlapping targets, DoT-only fights).
- Metric parity test realtime vs DuckDB.
- Playwright smoke test for the UI against `--replay`.

## 6. Risks

- **cgo on Windows**: DuckDB requires cgo. Mitigated by prebuilt bindings; CI must cross-build the Windows exe (zig cc or a Windows runner). Parser/writer stay pure Go.
- **Regex behaviour differences** between .NET and RE2 (case-insensitivity, `\s`, lazy matching). Mitigated by the golden and differential tests.
- **Log format coverage**: the sample log covers one character, class mix and expansion era (Aug 2023). Other players' logs (different classes, newer expansions, other client languages or settings) will show new shapes; the `unparsed` dataset and coverage tab make them visible instead of silently dropped.
- **File churn while querying**: solved by atomic rename + compaction; needs a Windows test because rename-over-open-file semantics differ.

## 7. Decisions and open questions

Decided (Peter, 2026-12-11):
- **Sample data**: `eqlog_Anamorf_aradune_20230827_202046.txt`, multi-day, used as the golden corpus (see 2.6).
- **Deployment**: local only; each user runs their own copy.
- **UI**: modern and snappy, tooling left to us; chosen stack in 3.8.

Still open (defaults in brackets; work proceeds on the default unless told otherwise):
1. **Combat definition**: per-target fights rolled into encounters, 15 s gap; heals and buffs do not keep a fight alive. [as stated]
2. **Raw line retention**: keep `raw` in `events` or only in `unparsed`? [keep in both; revisit if files get large]
3. **Roster source**: guild dump file, in-log raid output, or both? [both]
4. **Elastic stack** in `src/active/`: delete in phase 7? [yes]
5. **Existing Parquet files** from the C# version: import, or just re-parse the original logs? [re-parse]
