// Command eqlytics parses EverQuest combat logs.
//
//	eqlytics parse [flags] <log>      enriched events and fights as NDJSON,
//	                                  or Parquet files with -out DIR
//	eqlytics query [-data DIR] "<sql>" run SQL (DuckDB) over the Parquet files
//	eqlytics compact [-data DIR]      merge small Parquet files
//	eqlytics mcp [-data DIR]          MCP server on stdin/stdout, so an AI
//	                                  agent can analyse the saved fights
//	eqlytics [serve] [flags]          local web server with live metrics and
//	                                  analytics (the default, so double-clicking
//	                                  eqlytics.exe opens the app)
//	eqlytics import-settings <file>   take the log path and fight gap from the
//	                                  old C# app's settings.json
//	eqlytics triggers <command>       list, test, import and export triggers
//	eqlytics version
//	eqlytics coverage [-parser ID] <log> [top]
//	                                  parser coverage report: counts per event
//	                                  type, unrecognised lines and their shapes
//
// Run "eqlytics <command> -h" for flags.
package main

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/PeterHenell/EqlyticsParser/internal/buildinfo"
	"github.com/PeterHenell/EqlyticsParser/internal/parser"
	"github.com/PeterHenell/EqlyticsParser/internal/server"
	"github.com/PeterHenell/EqlyticsParser/internal/source"
)

func main() {
	args := os.Args[1:]
	// No command, or flags only: run the app.
	if len(args) == 0 || strings.HasPrefix(args[0], "-") && args[0] != "-h" && args[0] != "--help" {
		args = append([]string{"serve"}, args...)
	}
	var err error
	switch args[0] {
	case "version":
		fmt.Println("eqlytics", buildinfo.String())
	case "import-settings":
		if len(args) != 2 {
			usage()
		}
		err = importSettingsCmd(args[1], os.Stdout)
	case "parse":
		err = parseCmd(args[1:], os.Stdout, os.Stderr)
	case "query":
		err = queryCmd(args[1:], os.Stdout, os.Stderr)
	case "compact":
		err = compactCmd(args[1:], os.Stdout, os.Stderr)
	case "mcp":
		err = mcpCmd(args[1:], os.Stderr)
	case "serve":
		err = serveCmd(args[1:], os.Stdout, os.Stderr)
	case "triggers":
		err = triggersCmd(args[1:], os.Stdout, os.Stderr)
	case "coverage":
		pid := "auto"
		if len(args) > 2 && (args[1] == "-parser" || args[1] == "--parser") {
			pid, args = args[2], append(args[:1:1], args[3:]...)
		}
		if len(args) < 2 {
			usage()
		}
		top := 40
		if len(args) > 2 {
			fmt.Sscan(args[2], &top)
		}
		_, srv, _ := source.CharacterServer(args[1])
		var p *parser.Parser
		if p, err = parser.Lookup(pid, srv); err == nil {
			fmt.Printf("parser: %s\n", p.Name)
			err = withFile(args[1], func(r io.Reader) error { return coverageCmd(r, os.Stdout, top, p) })
		}
	default:
		usage()
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "eqlytics:", err)
		if len(os.Args) == 1 {
			// Started by double-click: keep the window open long enough to read.
			fmt.Fprint(os.Stderr, "Press Enter to close.")
			bufio.NewReader(os.Stdin).ReadString('\n')
		}
		os.Exit(1)
	}
}

func usage() {
	fmt.Fprintln(os.Stderr, "usage: eqlytics [serve|parse|query|compact|mcp|coverage|triggers|import-settings|version] ... (eqlytics <command> -h for help)")
	os.Exit(2)
}

func withFile(path string, f func(io.Reader) error) error {
	fh, err := source.Open(path)
	if err != nil {
		return err
	}
	defer fh.Close()
	return f(fh)
}

func newScanner(r io.Reader) *bufio.Scanner {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 1024*1024), 16*1024*1024)
	return sc
}

// importSettingsCmd applies the old app's settings.json to the saved settings.
func importSettingsCmd(path string, stdout io.Writer) error {
	cfgPath := server.DefaultConfigPath()
	c, err := server.LoadConfig(cfgPath)
	if err != nil {
		return err
	}
	if c, err = server.ImportLegacySettings(path, c); err != nil {
		return err
	}
	if err := c.Validate(); err != nil {
		return err
	}
	if err := server.SaveConfig(cfgPath, c); err != nil {
		return err
	}
	fmt.Fprintf(stdout, "saved %s: log %s, fight gap %d s, data folder %s\n", cfgPath, c.LogPath, c.CombatGapS, c.DataDir)
	return nil
}
