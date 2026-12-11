# EqlyticsParser

EverQuest combat log parser. The project is being rewritten in Go; see
[docs/migration-plan.md](docs/migration-plan.md). The original C# solution
lives in [legacy/](legacy/) until the Go version reaches parity.

## Go (work in progress)

Requires Go 1.24+.

```sh
go test ./...                                          # all tests
go run ./cmd/eqlytics coverage eqlog_Char_server.txt   # parser coverage report
go run ./cmd/eqlytics parse eqlog_Char_server.txt      # enriched events, fights, encounters, players (NDJSON)
go run ./cmd/eqlytics parse -only combats eqlog_Char_server.txt            # just the fight summaries
go run ./cmd/eqlytics parse -follow -state eq.state eqlog_Char_server.txt  # live; Ctrl-C and rerun to resume
go test ./internal/parser -update                      # regenerate the golden file after an intended change
```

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
within one poll (250 ms) misses the reset.

Layout so far:

| Path | |
|---|---|
| `internal/logline` | timestamp prefix split |
| `internal/model` | `Event` and event types |
| `internal/parser` | ordered rules (prefilter + RE2 regex + builder) |
| `internal/source` | file reader and follower: partial lines, truncation, rotation, resume position, log id |
| `internal/enrich` | self/pet/player flags, player learning, roster import, fight and encounter segmentation |
| `internal/pipeline` | reader -> parser -> enricher -> sink goroutines |
| `cmd/eqlytics` | CLI: `parse`, `coverage` |
| `testdata/sample-excerpt.txt` | ~3k real lines covering every shape in a 1.18M-line raid log, with golden output |
