package server

import (
	"net/http"
	"strings"
	"testing"
)

func TestDesktopRoutes(t *testing.T) {
	s, ts, _ := newTestServer(t)
	post := func(path, body string) int {
		t.Helper()
		res, err := http.Post(ts.URL+path, "application/json", strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		return res.StatusCode
	}
	if c := post("/api/desktop/show", ""); c != http.StatusNotFound {
		t.Errorf("show without a window = %d", c)
	}
	shown, opened := 0, ""
	s.ShowWindow = func() { shown++ }
	s.OpenURL = func(u string) { opened = u }
	if c := post("/api/desktop/show", ""); c != http.StatusOK || shown != 1 {
		t.Errorf("show = %d, shown %d times", c, shown)
	}
	for _, u := range []string{"https://example.com/", "file:///etc/passwd", "https://github.com/PeterHenell/EqlyticsParserX/"} {
		if c := post("/api/open", `{"url":"`+u+`"}`); c != http.StatusBadRequest || opened != "" {
			t.Errorf("open %s = %d, opened %q", u, c, opened)
		}
	}
	const rel = projectURL + "releases/tag/v1.4.0"
	if c := post("/api/open", `{"url":"`+rel+`"}`); c != http.StatusOK || opened != rel {
		t.Errorf("open release = %d, opened %q", c, opened)
	}
}
