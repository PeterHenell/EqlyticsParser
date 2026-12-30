package update

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestNewer(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want bool
	}{
		{"v1.1.0", "v1.0.0", true},
		{"v1.0.0", "v1.1.0", false},
		{"v1.0.0", "v1.0.0", false},
		{"v1.10.0", "v1.9.3", true},
		{"v2.0.0", "v1.99.99", true},
		{"v1.0.0", "dev", true},
		{"dev", "v1.0.0", false},
		{"v1.2.0", "v1.2.0-rc1", true},
		{"v1.2.0-rc2", "v1.2.0-rc1", true},
		{"v1.2.0-rc1", "v1.2.0", false},
		{"v1.1.0", "v1.0.0 (abc1234)", true},
	} {
		if got := Newer(c.a, c.b); got != c.want {
			t.Errorf("Newer(%q, %q) = %v, want %v", c.a, c.b, got, c.want)
		}
	}
}

func targz(t *testing.T, files map[string]string) []byte {
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	for name, body := range files {
		tw.WriteHeader(&tar.Header{Name: name, Mode: 0o755, Size: int64(len(body)), Typeflag: tar.TypeReg})
		tw.Write([]byte(body))
	}
	tw.Close()
	gz.Close()
	return buf.Bytes()
}

func zipped(t *testing.T, files map[string]string) []byte {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, body := range files {
		w, _ := zw.Create(name)
		w.Write([]byte(body))
	}
	zw.Close()
	return buf.Bytes()
}

// fakeGitHub serves a release with one archive and SHA256SUMS.txt.
func fakeGitHub(t *testing.T, tag, archiveName string, archive []byte, badSum bool) *httptest.Server {
	sum := sha256.Sum256(archive)
	hexSum := hex.EncodeToString(sum[:])
	if badSum {
		hexSum = strings.Repeat("0", 64)
	}
	mux := http.NewServeMux()
	var srv *httptest.Server
	mux.HandleFunc("/latest", func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(release{
			TagName: tag,
			HTMLURL: srv.URL + "/page",
			Body:    "notes",
			Assets: []asset{
				{Name: archiveName, URL: srv.URL + "/a"},
				{Name: "SHA256SUMS.txt", URL: srv.URL + "/sums"},
			},
		})
	})
	mux.HandleFunc("/a", func(w http.ResponseWriter, r *http.Request) { w.Write(archive) })
	mux.HandleFunc("/sums", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, "%s  %s\n%s  other.zip\n", hexSum, archiveName, strings.Repeat("1", 64))
	})
	srv = httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

func newTest(t *testing.T, srv *httptest.Server, current, goos string) (*Updater, string) {
	dir := t.TempDir()
	name := "eqlytics"
	if goos == "windows" {
		name += ".exe"
	}
	exe := filepath.Join(dir, name)
	if err := os.WriteFile(exe, []byte("old binary"), 0o755); err != nil {
		t.Fatal(err)
	}
	u := New(current)
	u.API, u.Client, u.Exe, u.GOOS = srv.URL+"/latest", srv.Client(), exe, goos
	u.Verify = nil // the fake binaries are text
	return u, exe
}

func TestInstallLinux(t *testing.T) {
	arc := targz(t, map[string]string{
		"eqlytics-v1.2.0-linux-amd64/README.md": "readme",
		"eqlytics-v1.2.0-linux-amd64/eqlytics":  "new binary",
	})
	srv := fakeGitHub(t, "v1.2.0", "eqlytics-v1.2.0-linux-amd64.tar.gz", arc, false)
	u, exe := newTest(t, srv, "v1.1.0", "linux")
	st := u.Check(context.Background())
	if !st.Available || !st.CanInstall || st.Latest != "v1.2.0" || st.Error != "" {
		t.Fatalf("status %+v", st)
	}
	v, err := u.Install(context.Background())
	if err != nil || v != "v1.2.0" {
		t.Fatalf("Install = %q, %v", v, err)
	}
	if b, _ := os.ReadFile(exe); string(b) != "new binary" {
		t.Errorf("exe = %q", b)
	}
	if b, _ := os.ReadFile(exe + ".old"); string(b) != "old binary" {
		t.Errorf("old = %q", b)
	}
	if fi, _ := os.Stat(exe); fi.Mode()&0o100 == 0 {
		t.Errorf("new exe is not executable: %v", fi.Mode())
	}
	leftovers, _ := filepath.Glob(filepath.Join(filepath.Dir(exe), ".eqlytics-update-*"))
	if len(leftovers) != 0 {
		t.Errorf("temp files left: %v", leftovers)
	}
}

func TestInstallWindows(t *testing.T) {
	arc := zipped(t, map[string]string{"eqlytics-v1.2.0-windows-amd64/eqlytics.exe": "new binary"})
	srv := fakeGitHub(t, "v1.2.0", "eqlytics-v1.2.0-windows-amd64.zip", arc, false)
	u, exe := newTest(t, srv, "v1.1.0", "windows")
	u.Check(context.Background())
	if _, err := u.Install(context.Background()); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(exe); string(b) != "new binary" {
		t.Errorf("exe = %q", b)
	}
}

func TestInstallBadChecksum(t *testing.T) {
	arc := targz(t, map[string]string{"x/eqlytics": "evil"})
	srv := fakeGitHub(t, "v1.2.0", "eqlytics-v1.2.0-linux-amd64.tar.gz", arc, true)
	u, exe := newTest(t, srv, "v1.1.0", "linux")
	u.Check(context.Background())
	_, err := u.Install(context.Background())
	if err == nil || !strings.Contains(err.Error(), "checksum mismatch") {
		t.Fatalf("err = %v", err)
	}
	if b, _ := os.ReadFile(exe); string(b) != "old binary" {
		t.Errorf("exe changed: %q", b)
	}
	if _, err := os.Stat(exe + ".new"); !os.IsNotExist(err) {
		t.Errorf(".new left behind")
	}
	if st := u.Status(); !strings.Contains(st.Error, "checksum") {
		t.Errorf("status error = %q", st.Error)
	}
}

func TestUpToDateAndDev(t *testing.T) {
	arc := targz(t, map[string]string{"x/eqlytics": "b"})
	srv := fakeGitHub(t, "v1.2.0", "eqlytics-v1.2.0-linux-amd64.tar.gz", arc, false)

	u, _ := newTest(t, srv, "v1.2.0", "linux")
	if st := u.Check(context.Background()); st.Available || st.CanInstall {
		t.Errorf("same version: %+v", st)
	}
	if _, err := u.Install(context.Background()); err == nil {
		t.Error("Install with nothing new succeeded")
	}

	// A dev build sees the release but does not replace itself.
	u, _ = newTest(t, srv, "dev", "linux")
	if st := u.Check(context.Background()); !st.Available || st.CanInstall {
		t.Errorf("dev: %+v", st)
	}

	if st := u.Status(); !strings.Contains(st.Reason, "development build") || st.Pending {
		t.Errorf("dev reason: %+v", st)
	}

	// No archive for this OS (yet): pending, with a reason, retried soon.
	u, _ = newTest(t, srv, "v1.0.0", "windows")
	if st := u.Check(context.Background()); !st.Available || st.CanInstall || !st.Pending || st.Reason == "" || st.ReleaseURL == "" {
		t.Errorf("no windows asset: %+v", st)
	}
}

func TestCheckError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "rate limited", http.StatusForbidden)
	}))
	defer srv.Close()
	u, _ := newTest(t, srv, "v1.0.0", "linux")
	st := u.Check(context.Background())
	if st.Error == "" || st.Available || st.CheckedAt.IsZero() {
		t.Errorf("status %+v", st)
	}
}

func TestVerifyRejects(t *testing.T) {
	arc := targz(t, map[string]string{"x/eqlytics": "not a program"})
	srv := fakeGitHub(t, "v1.2.0", "eqlytics-v1.2.0-linux-amd64.tar.gz", arc, false)
	u, exe := newTest(t, srv, "v1.1.0", "linux")
	u.Verify = RunVersion
	u.Check(context.Background())
	if _, err := u.Install(context.Background()); err == nil || !strings.Contains(err.Error(), "does not start") {
		t.Fatalf("err = %v", err)
	}
	if b, _ := os.ReadFile(exe); string(b) != "old binary" {
		t.Errorf("exe changed: %q", b)
	}
	if _, err := os.Stat(exe + ".new"); !os.IsNotExist(err) {
		t.Errorf(".new left behind")
	}
}

// The two programs lie in one folder and are always replaced together.
func TestInstallBothPrograms(t *testing.T) {
	for _, running := range []string{"eqlytics", "eqlytics-desktop"} {
		t.Run(running, func(t *testing.T) {
			arc := targz(t, map[string]string{"x/eqlytics": "new cli", "x/eqlytics-desktop": "new desktop"})
			srv := fakeGitHub(t, "v1.2.0", "eqlytics-v1.2.0-linux-amd64.tar.gz", arc, false)
			u, exe := newTest(t, srv, "v1.1.0", "linux")
			desktop := exe + "-desktop"
			os.WriteFile(desktop, []byte("old desktop"), 0o755)
			u.Exe = filepath.Join(filepath.Dir(exe), running)
			verified := ""
			u.Verify = func(_ context.Context, path, _ string) error { verified = filepath.Base(path); return nil }
			u.Check(context.Background())
			if _, err := u.Install(context.Background()); err != nil {
				t.Fatal(err)
			}
			wantFiles(t, filepath.Dir(exe), map[string]string{
				"eqlytics": "new cli", "eqlytics.old": "old binary",
				"eqlytics-desktop": "new desktop", "eqlytics-desktop.old": "old desktop",
			})
			if verified != running+".new" {
				t.Errorf("verified %q, want the running program", verified)
			}
			cleanup(u.Exe, "linux")
			wantFiles(t, filepath.Dir(exe), map[string]string{"eqlytics": "new cli", "eqlytics-desktop": "new desktop"})
		})
	}
}

// A release that lacks one of the programs changes neither.
func TestInstallMissingProgram(t *testing.T) {
	arc := targz(t, map[string]string{"x/eqlytics": "new cli"})
	srv := fakeGitHub(t, "v1.2.0", "eqlytics-v1.2.0-linux-amd64.tar.gz", arc, false)
	u, exe := newTest(t, srv, "v1.1.0", "linux")
	os.WriteFile(exe+"-desktop", []byte("old desktop"), 0o755)
	u.Check(context.Background())
	if _, err := u.Install(context.Background()); err == nil {
		t.Fatal("Install succeeded")
	}
	wantFiles(t, filepath.Dir(exe), map[string]string{"eqlytics": "old binary", "eqlytics-desktop": "old desktop"})
}

func TestSwapUndoesAll(t *testing.T) {
	dir := t.TempDir()
	a, b := filepath.Join(dir, "a"), filepath.Join(dir, "b")
	for path, s := range map[string]string{a: "old a", a + ".new": "new a", b: "old b"} { // b.new is missing
		os.WriteFile(path, []byte(s), 0o644)
	}
	if err := swap([]string{a, b}); err == nil {
		t.Fatal("swap succeeded")
	}
	wantFiles(t, dir, map[string]string{"a": "old a", "b": "old b"})
}

func wantFiles(t *testing.T, dir string, want map[string]string) {
	t.Helper()
	entries, _ := os.ReadDir(dir)
	got := map[string]string{}
	for _, e := range entries {
		b, _ := os.ReadFile(filepath.Join(dir, e.Name()))
		got[e.Name()] = string(b)
	}
	if !maps.Equal(got, want) {
		t.Errorf("files = %v, want %v", got, want)
	}
}
