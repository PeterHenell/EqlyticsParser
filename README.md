# EqlyticsParser

EverQuest combat log parser. The project is being rewritten in Go; see
[docs/migration-plan.md](docs/migration-plan.md). The original C# solution
lives in [legacy/](legacy/) until the Go version reaches parity.

## Go (work in progress)

Requires Go 1.24+.

```sh
go test ./...                                    # unit, legacy xUnit cases, golden excerpt
go run ./cmd/eqlytics coverage eqlog_Char_server.txt   # parser coverage report
go run ./cmd/eqlytics parse eqlog_Char_server.txt      # one JSON event per line
go test ./internal/parser -update                # regenerate the golden file after an intended change
```

Layout so far:

| Path | |
|---|---|
| `internal/logline` | timestamp prefix split |
| `internal/model` | `Event` and event types |
| `internal/parser` | ordered rules (prefilter + RE2 regex + builder) |
| `cmd/eqlytics` | CLI: `parse`, `coverage` |
| `testdata/sample-excerpt.txt` | ~3k real lines covering every shape in a 1.18M-line raid log, with golden output |
