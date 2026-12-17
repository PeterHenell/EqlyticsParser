// Package update checks GitHub for a newer Eqlytics release and installs it
// in place of the running binary.
//
// A check reads the latest release from the GitHub API. An install downloads
// the archive for this OS, verifies it against the release's SHA256SUMS.txt,
// takes eqlytics(.exe) out of it and swaps it in: the running file is renamed
// to eqlytics(.exe).old (Windows cannot overwrite a running exe, but it can
// rename one) and the new file takes its name. The caller then restarts.
package update

import (
	"archive/tar"
	"archive/zip"
	"bufio"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
)

// DefaultAPI is the GitHub endpoint for the latest release.
const DefaultAPI = "https://api.github.com/repos/PeterHenell/EqlyticsParser/releases/latest"

// Interval between automatic checks.
const Interval = time.Hour

// RetryInterval between checks while a new release's downloads are missing.
const RetryInterval = 2 * time.Minute

// maxArchive caps a download (the archives are about 30 MB).
const maxArchive = 512 << 20

// Status is what the UI shows.
type Status struct {
	Current   string `json:"current"`
	Latest    string `json:"latest,omitempty"`
	Available bool   `json:"available"`
	// CanInstall is false for dev builds and when no archive for this OS
	// is attached to the release; the UI then links to the release page.
	CanInstall bool `json:"can_install"`
	// Reason says why an available update cannot be installed from the app.
	Reason string `json:"reason,omitempty"`
	// Pending is true while the release exists but its downloads are not
	// all uploaded yet (the release build takes a few minutes); Run then
	// checks again every RetryInterval.
	Pending    bool      `json:"pending"`
	ReleaseURL string    `json:"release_url,omitempty"`
	Notes      string    `json:"notes,omitempty"`
	CheckedAt  time.Time `json:"checked_at,omitzero"`
	Checking   bool      `json:"checking"`
	Installing bool      `json:"installing"`
	Error      string    `json:"error,omitempty"`
}

type release struct {
	TagName string  `json:"tag_name"`
	HTMLURL string  `json:"html_url"`
	Body    string  `json:"body"`
	Draft   bool    `json:"draft"`
	Pre     bool    `json:"prerelease"`
	Assets  []asset `json:"assets"`
}

type asset struct {
	Name string `json:"name"`
	// URL is the API endpoint for the asset. Asked for
	// application/octet-stream it redirects to the file, and unlike the
	// browser download URL it accepts a token for a private repository.
	URL  string `json:"url"`
	Size int64  `json:"size"`
}

// APIEnv overrides DefaultAPI (testing, forks).
const APIEnv = "EQLYTICS_UPDATE_API"

// TokenEnv names an optional GitHub token for checks and downloads, needed
// while the repository is private.
const TokenEnv = "EQLYTICS_GITHUB_TOKEN"

// Updater holds the latest check result. The zero value is not usable; use New.
type Updater struct {
	Current string       // running version, e.g. v1.1.0 or dev
	API     string       // latest-release URL
	Client  *http.Client // for the API and downloads
	Exe     string       // the binary to replace (default Executable())
	GOOS    string       // default runtime.GOOS
	Token   string       // optional GitHub token (default $EQLYTICS_GITHUB_TOKEN)
	// Verify runs the new binary before it replaces the old one (default
	// RunVersion), so one that cannot start on this machine is never
	// swapped in.
	Verify func(ctx context.Context, path, tag string) error

	mu     sync.Mutex
	st     Status
	rel    *release
	manual time.Time // last manual check, for throttling
}

// New returns an Updater for the running version.
func New(current string) *Updater {
	u := &Updater{
		Current: current,
		API:     DefaultAPI,
		Client:  &http.Client{Timeout: 5 * time.Minute},
		GOOS:    runtime.GOOS,
		Token:   os.Getenv(TokenEnv),
		Verify:  RunVersion,
	}
	if api := os.Getenv(APIEnv); api != "" {
		u.API = api
	}
	u.st.Current = current
	return u
}

// Status returns the latest check result.
func (u *Updater) Status() Status {
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.st
}

// Run checks now and then every Interval (RetryInterval while a new
// release's downloads are still being uploaded) until ctx is done.
func (u *Updater) Run(ctx context.Context) {
	for {
		wait := Interval
		if u.Check(ctx).Pending {
			wait = RetryInterval
		}
		t := time.NewTimer(wait)
		select {
		case <-ctx.Done():
			t.Stop()
			return
		case <-t.C:
		}
	}
}

// Check asks GitHub for the latest release and updates the status.
func (u *Updater) Check(ctx context.Context) Status {
	u.mu.Lock()
	if u.st.Checking || u.st.Installing {
		st := u.st
		u.mu.Unlock()
		return st
	}
	u.st.Checking = true
	u.mu.Unlock()

	rel, err := u.fetch(ctx)

	u.mu.Lock()
	defer u.mu.Unlock()
	u.st.Checking = false
	u.st.CheckedAt = time.Now()
	if err != nil {
		u.st.Error = "update check failed: " + err.Error()
		return u.st
	}
	u.rel = rel
	u.st.Error = ""
	u.st.Latest = rel.TagName
	u.st.ReleaseURL = rel.HTMLURL
	u.st.Notes = rel.Body
	u.st.Available = Newer(rel.TagName, u.Current)
	_, hasArchive := u.archiveFor(rel)
	hasSums := false
	for _, a := range rel.Assets {
		hasSums = hasSums || a.Name == "SHA256SUMS.txt"
	}
	u.st.Pending = u.st.Available && (!hasArchive || !hasSums)
	u.st.CanInstall = u.st.Available && hasArchive && hasSums && isRelease(u.Current)
	u.st.Reason = ""
	switch {
	case !u.st.Available || u.st.CanInstall:
	case !isRelease(u.Current):
		u.st.Reason = "This is a development build (" + u.Current + "), so it does not replace itself."
	case u.st.Pending:
		u.st.Reason = "The downloads for " + rel.TagName + " are not on GitHub yet (the release build takes a few minutes). Eqlytics checks again every few minutes."
	}
	return u.st
}

// CheckManual is Check, at most once every 10 seconds (the GitHub API
// allows 60 unauthenticated requests an hour).
func (u *Updater) CheckManual(ctx context.Context) Status {
	u.mu.Lock()
	recent := time.Since(u.manual) < 10*time.Second
	if !recent {
		u.manual = time.Now()
	}
	u.mu.Unlock()
	if recent {
		return u.Status()
	}
	return u.Check(ctx)
}

func (u *Updater) fetch(ctx context.Context) (*release, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.API, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	u.auth(req)
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	res, err := u.Client.Do(req.WithContext(ctx))
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode == http.StatusNotFound && u.Token == "" {
		return nil, fmt.Errorf("GitHub answered %s (a private repository needs a token in %s)", res.Status, TokenEnv)
	}
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GitHub answered %s", res.Status)
	}
	var rel release
	if err := json.NewDecoder(io.LimitReader(res.Body, 4<<20)).Decode(&rel); err != nil {
		return nil, err
	}
	if rel.TagName == "" {
		return nil, errors.New("GitHub returned a release without a tag")
	}
	return &rel, nil
}

// archiveFor finds this OS's archive, named by release.yml as
// eqlytics-<tag>-<goos>-amd64.(zip|tar.gz).
func (u *Updater) archiveFor(rel *release) (asset, bool) {
	ext := ".tar.gz"
	if u.GOOS == "windows" {
		ext = ".zip"
	}
	want := fmt.Sprintf("eqlytics-%s-%s-amd64%s", rel.TagName, u.GOOS, ext)
	for _, a := range rel.Assets {
		if a.Name == want {
			return a, true
		}
	}
	return asset{}, false
}

func (u *Updater) exeName() string {
	if u.GOOS == "windows" {
		return "eqlytics.exe"
	}
	return "eqlytics"
}

// Install downloads and verifies the latest release and swaps it in for the
// running binary. It returns the new version. The caller must restart.
func (u *Updater) Install(ctx context.Context) (string, error) {
	u.mu.Lock()
	if u.st.Installing {
		u.mu.Unlock()
		return "", errors.New("an update is already being installed")
	}
	rel := u.rel
	st := u.st
	if rel == nil || !st.CanInstall {
		u.mu.Unlock()
		return "", errors.New("no update to install; check for updates first")
	}
	u.st.Installing = true
	u.st.Error = ""
	u.mu.Unlock()

	err := u.install(ctx, rel)

	u.mu.Lock()
	defer u.mu.Unlock()
	u.st.Installing = false
	if err != nil {
		u.st.Error = "update failed: " + err.Error()
		return "", err
	}
	return rel.TagName, nil
}

func (u *Updater) install(ctx context.Context, rel *release) error {
	arch, _ := u.archiveFor(rel)
	var sums asset
	for _, a := range rel.Assets {
		if a.Name == "SHA256SUMS.txt" {
			sums = a
		}
	}
	if sums.URL == "" {
		return errors.New("the release has no SHA256SUMS.txt")
	}
	exe, err := u.exePath()
	if err != nil {
		return err
	}
	dir := filepath.Dir(exe)

	var sumsBuf strings.Builder
	if err := u.download(ctx, sums.URL, &sumsBuf, 1<<20); err != nil {
		return fmt.Errorf("SHA256SUMS.txt: %w", err)
	}
	want, err := sumFor(sumsBuf.String(), arch.Name)
	if err != nil {
		return err
	}

	// The archive goes next to the exe so the final rename stays on one
	// volume, and a folder we cannot write to fails before any download.
	tmp, err := os.CreateTemp(dir, ".eqlytics-update-*")
	if err != nil {
		return fmt.Errorf("cannot write to %s: %w", dir, err)
	}
	defer os.Remove(tmp.Name())
	defer tmp.Close()
	h := sha256.New()
	if err := u.download(ctx, arch.URL, io.MultiWriter(tmp, h), maxArchive); err != nil {
		return fmt.Errorf("%s: %w", arch.Name, err)
	}
	if got := hex.EncodeToString(h.Sum(nil)); got != want {
		return fmt.Errorf("%s: checksum mismatch (got %s, want %s)", arch.Name, got, want)
	}

	newPath := exe + ".new"
	out, err := os.OpenFile(newPath, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o755)
	if err != nil {
		return err
	}
	if strings.HasSuffix(arch.Name, ".zip") {
		err = extractZip(tmp, u.exeName(), out)
	} else {
		err = extractTarGz(tmp, u.exeName(), out)
	}
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	if err == nil && u.Verify != nil {
		err = u.Verify(ctx, newPath, rel.TagName)
	}
	if err != nil {
		os.Remove(newPath)
		return err
	}
	return swap(exe, newPath)
}

// RunVersion runs "path version" and checks that it names tag.
func RunVersion(ctx context.Context, path, tag string) error {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, path, "version").CombinedOutput()
	msg := strings.TrimSpace(string(out))
	if err != nil {
		return fmt.Errorf("the new version does not start on this computer: %v: %s", err, msg)
	}
	if !strings.Contains(msg, tag) {
		return fmt.Errorf("the new program reports %q, expected %s", msg, tag)
	}
	return nil
}

// swap moves exe to exe.old and newPath to exe, undoing the first rename if
// the second fails.
func swap(exe, newPath string) error {
	old := exe + ".old"
	os.Remove(old) // left by an earlier update
	if err := os.Rename(exe, old); err != nil {
		os.Remove(newPath)
		return fmt.Errorf("cannot move the running program aside: %w", err)
	}
	if err := os.Rename(newPath, exe); err != nil {
		os.Rename(old, exe)
		os.Remove(newPath)
		return fmt.Errorf("cannot put the new program in place: %w", err)
	}
	return nil
}

func (u *Updater) exePath() (string, error) {
	if u.Exe != "" {
		return u.Exe, nil
	}
	return Executable()
}

func (u *Updater) download(ctx context.Context, url string, w io.Writer, limit int64) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/octet-stream")
	u.auth(req)
	res, err := u.Client.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("download answered %s", res.Status)
	}
	n, err := io.Copy(w, io.LimitReader(res.Body, limit+1))
	if err != nil {
		return err
	}
	if n > limit {
		return errors.New("download is too large")
	}
	return nil
}

// auth sets the User-Agent and the token, if any. Go drops the
// Authorization header when a download redirects to another host.
func (u *Updater) auth(req *http.Request) {
	req.Header.Set("User-Agent", "eqlytics/"+u.Current)
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	if u.Token != "" {
		req.Header.Set("Authorization", "Bearer "+u.Token)
	}
}

// sumFor finds name's hash in sha256sum output ("<hex>  <name>").
func sumFor(sums, name string) (string, error) {
	sc := bufio.NewScanner(strings.NewReader(sums))
	for sc.Scan() {
		f := strings.Fields(sc.Text())
		if len(f) == 2 && strings.TrimPrefix(f[1], "*") == name && len(f[0]) == 64 {
			return strings.ToLower(f[0]), nil
		}
	}
	return "", fmt.Errorf("SHA256SUMS.txt has no entry for %s", name)
}

func extractZip(f *os.File, name string, w io.Writer) error {
	fi, err := f.Stat()
	if err != nil {
		return err
	}
	zr, err := zip.NewReader(f, fi.Size())
	if err != nil {
		return err
	}
	for _, e := range zr.File {
		if path.Base(e.Name) == name && !e.FileInfo().IsDir() {
			rc, err := e.Open()
			if err != nil {
				return err
			}
			defer rc.Close()
			_, err = io.Copy(w, io.LimitReader(rc, maxArchive))
			return err
		}
	}
	return fmt.Errorf("%s is not in the archive", name)
}

func extractTarGz(f *os.File, name string, w io.Writer) error {
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return err
	}
	gz, err := gzip.NewReader(f)
	if err != nil {
		return err
	}
	defer gz.Close()
	tr := tar.NewReader(gz)
	for {
		h, err := tr.Next()
		if err == io.EOF {
			return fmt.Errorf("%s is not in the archive", name)
		}
		if err != nil {
			return err
		}
		if h.Typeflag == tar.TypeReg && path.Base(h.Name) == name {
			_, err = io.Copy(w, io.LimitReader(tr, maxArchive))
			return err
		}
	}
}

// Cleanup removes the .old binary an earlier update left behind. On Windows
// the old process may still hold it for a moment, so it retries briefly.
func Cleanup() {
	exe, err := Executable()
	if err != nil {
		return
	}
	old := exe + ".old"
	for i := 0; i < 10; i++ {
		err := os.Remove(old)
		if err == nil || errors.Is(err, os.ErrNotExist) {
			return
		}
		time.Sleep(500 * time.Millisecond)
	}
}

// Newer reports whether release tag a is newer than b. Tags are
// vMAJOR.MINOR.PATCH with an optional -prerelease; a dev build is older
// than any release.
func Newer(a, b string) bool {
	pa, oka := parse(a)
	pb, okb := parse(b)
	if !oka {
		return false
	}
	if !okb {
		return true
	}
	for i := 0; i < 3; i++ {
		if pa.n[i] != pb.n[i] {
			return pa.n[i] > pb.n[i]
		}
	}
	// 1.2.0 > 1.2.0-rc1; otherwise compare the pre-release text.
	switch {
	case pa.pre == pb.pre:
		return false
	case pa.pre == "":
		return true
	case pb.pre == "":
		return false
	}
	return pa.pre > pb.pre
}

func isRelease(v string) bool {
	_, ok := parse(v)
	return ok
}

type version struct {
	n   [3]int
	pre string
}

func parse(v string) (version, bool) {
	v = strings.TrimPrefix(strings.TrimSpace(v), "v")
	if i := strings.IndexAny(v, " +"); i >= 0 {
		v = v[:i]
	}
	var out version
	if i := strings.IndexByte(v, '-'); i >= 0 {
		v, out.pre = v[:i], v[i+1:]
	}
	parts := strings.Split(v, ".")
	if len(parts) != 3 {
		return out, false
	}
	for i, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil || n < 0 {
			return out, false
		}
		out.n[i] = n
	}
	return out, true
}
