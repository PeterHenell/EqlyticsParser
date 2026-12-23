package server

import (
	"net/http"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/PeterHenell/EqlyticsParser/internal/analytics"
	"github.com/PeterHenell/EqlyticsParser/internal/live"
	"github.com/PeterHenell/EqlyticsParser/internal/mcpserver"
)

// mcpHandler serves the MCP tools over streamable HTTP. The tools use the
// same DuckDB as /api/analytics, so they follow a changed data folder, and
// live_snapshot reads the tailer. guard keeps other web pages out.
func (s *Server) mcpHandler() http.Handler {
	srv := mcpserver.New(mcpserver.Options{
		Analytics: func() (*analytics.Service, error) { return s.analytics.service(s.Config().DataDir) },
		Live: func() live.Snapshot {
			snap := s.snapshot()
			snap.Snapshot.Status = snap.Status
			return snap.Snapshot
		},
	})
	return mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return srv }, nil)
}
