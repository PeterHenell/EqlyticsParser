package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/PeterHenell/EqlyticsParser/internal/analytics"
	"github.com/PeterHenell/EqlyticsParser/internal/mcpserver"
	"github.com/PeterHenell/EqlyticsParser/internal/server"
	"github.com/PeterHenell/EqlyticsParser/internal/store/duck"
)

// mcpCmd implements "eqlytics mcp": an MCP server on stdin/stdout over the
// data folder, for agents that start their tools themselves.
func mcpCmd(args []string, stderr io.Writer) error {
	fs := flag.NewFlagSet("mcp", flag.ContinueOnError)
	fs.SetOutput(stderr)
	configPath := fs.String("config", server.DefaultConfigPath(), "settings file to take the data folder from")
	data := fs.String("data", "", "Parquet data folder (default: the one in the settings)")
	fs.Usage = func() {
		fmt.Fprintln(stderr, `usage: eqlytics mcp [-data DIR]

Runs an MCP (Model Context Protocol) server on stdin/stdout so an AI agent
can analyse the saved fights. Example for Claude Code:

  claude mcp add eqlytics -- /path/to/eqlytics mcp

The running app also serves the same tools at http://127.0.0.1:7070/mcp.

flags:`)
		fs.PrintDefaults()
	}
	if err := fs.Parse(args); err != nil {
		return err
	}
	dir := *data
	if dir == "" {
		cfg, err := server.LoadConfig(*configPath)
		if err != nil {
			return err
		}
		dir = cfg.DataDir
	}
	if dir == "" {
		return errors.New("mcp: no data folder: pass -data or choose one in the app's Settings")
	}
	if _, err := os.Stat(dir); err != nil {
		return fmt.Errorf("mcp: data folder: %w", err)
	}
	db, err := duck.Open(dir)
	if err != nil {
		return err
	}
	defer db.Close()
	svc := &analytics.Service{DB: db}
	srv := mcpserver.New(mcpserver.Options{Analytics: func() (*analytics.Service, error) { return svc, nil }})
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	err = srv.Run(ctx, &mcp.StdioTransport{})
	if errors.Is(err, context.Canceled) || errors.Is(err, io.EOF) {
		return nil
	}
	return err
}
