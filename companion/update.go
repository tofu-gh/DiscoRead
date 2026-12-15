package main

import (
	"archive/zip"
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
)

const Repo = "tofu-gh/DiscoRead"

type Release struct {
	Tag        string `json:"tag_name"`
	Draft      bool   `json:"draft"`
	Prerelease bool   `json:"prerelease"`
	URL        string `json:"html_url"`
	Assets     []struct {
		Name string `json:"name"`
		URL  string `json:"browser_download_url"`
	} `json:"assets"`
}

// Updater finds and installs newer releases of the helper.
type Updater struct {
	Client *http.Client
	API    string // https://api.github.com, swappable in tests
	Exe    string // path of the running helper
	OS     string
	Arch   string
}

func NewUpdater() *Updater {
	exe, _ := os.Executable()
	if resolved, err := filepath.EvalSymlinks(exe); err == nil {
		exe = resolved
	}
	return &Updater{
		Client: &http.Client{
			Timeout: 60 * time.Second,
			// Never follow an update download off HTTPS.
			CheckRedirect: func(req *http.Request, via []*http.Request) error {
				if req.URL.Scheme != "https" {
					return errors.New("refusing a non-HTTPS redirect")
				}
				return nil
			},
		},
		API:  "https://api.github.com",
		Exe:  exe,
		OS:   runtime.GOOS,
		Arch: runtime.GOARCH,
	}
}

// NewerVersion reports whether version a is newer than b ("v0.1.10" > "0.1.9").
// A suffix such as "-beta" is ignored.
func NewerVersion(a, b string) bool {
	parts := func(v string) []int {
		v = strings.TrimPrefix(strings.TrimSpace(v), "v")
		if i := strings.IndexAny(v, "-+"); i >= 0 {
			v = v[:i]
		}
		var out []int
		for _, p := range strings.Split(v, ".") {
			n, _ := strconv.Atoi(p)
			out = append(out, n)
		}
		return out
	}
	x, y := parts(a), parts(b)
	for i := 0; i < len(x) || i < len(y); i++ {
		var p, q int
		if i < len(x) {
			p = x[i]
		}
		if i < len(y) {
			q = y[i]
		}
		if p != q {
			return p > q
		}
	}
	return false
}

func (u *Updater) get(url string, accept string) ([]byte, error) {
	req, _ := http.NewRequest("GET", url, nil)
	req.Header.Set("User-Agent", "DiscoRead/"+Version)
	if accept != "" {
		req.Header.Set("Accept", accept)
	}
	resp, err := u.Client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("%s: HTTP %d", url, resp.StatusCode)
	}
	return io.ReadAll(io.LimitReader(resp.Body, 64<<20))
}

// Latest returns the newest published release, betas included.
func (u *Updater) Latest() (*Release, error) {
	body, err := u.get(u.API+"/repos/"+Repo+"/releases?per_page=10", "application/vnd.github+json")
	if err != nil {
		return nil, err
	}
	var releases []Release
	if err := json.Unmarshal(body, &releases); err != nil {
		return nil, err
	}
	var best *Release
	for i := range releases {
		r := &releases[i]
		if !r.Draft && (best == nil || NewerVersion(r.Tag, best.Tag)) {
			best = r
		}
	}
	if best == nil {
		return nil, errors.New("no releases found")
	}
	return best, nil
}

// AssetName is the download for this system, as build.sh names it.
func (u *Updater) AssetName() string {
	names := map[string]string{"darwin": "macos", "windows": "windows", "linux": "linux"}
	arches := map[string]string{"amd64": "x64", "arm64": "arm64"}
	name := fmt.Sprintf("discoread-%s-%s", names[u.OS], arches[u.Arch])
	if u.OS == "windows" {
		return name + ".exe"
	}
	return name + ".zip"
}

// Install downloads the release for this system, checks it against the
// release's SHA256SUMS.txt, and replaces the running helper.
func (u *Updater) Install(r *Release) error {
	want := u.AssetName()
	var assetURL, sumsURL string
	for _, a := range r.Assets {
		switch a.Name {
		case want:
			assetURL = a.URL
		case "SHA256SUMS.txt":
			sumsURL = a.URL
		}
	}
	if assetURL == "" || sumsURL == "" {
		return fmt.Errorf("release %s has no %s or checksums", r.Tag, want)
	}
	// Real releases download from github.com over HTTPS. (Tests use a local
	// server, which has no https:// API address.)
	if strings.HasPrefix(u.API, "https://") &&
		(!strings.HasPrefix(assetURL, "https://github.com/") || !strings.HasPrefix(sumsURL, "https://github.com/")) {
		return errors.New("the release points outside GitHub, so it was not installed")
	}
	sums, err := u.get(sumsURL, "")
	if err != nil {
		return err
	}
	expected := ""
	scanner := bufio.NewScanner(bytes.NewReader(sums))
	for scanner.Scan() {
		fields := strings.Fields(scanner.Text())
		if len(fields) == 2 && strings.TrimPrefix(fields[1], "*") == want {
			expected = strings.ToLower(fields[0])
		}
	}
	if expected == "" {
		return fmt.Errorf("no checksum for %s", want)
	}
	data, err := u.get(assetURL, "")
	if err != nil {
		return err
	}
	sum := sha256.Sum256(data)
	if hex.EncodeToString(sum[:]) != expected {
		return errors.New("the download doesn't match its checksum, so it was not installed")
	}

	binary := data
	if strings.HasSuffix(want, ".zip") {
		if binary, err = unzipFile(data, "discoread"); err != nil {
			return err
		}
	}
	return replaceExecutable(u.Exe, binary)
}

func unzipFile(data []byte, name string) ([]byte, error) {
	archive, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, err
	}
	for _, f := range archive.File {
		if filepath.Base(f.Name) == name {
			rc, err := f.Open()
			if err != nil {
				return nil, err
			}
			defer rc.Close()
			return io.ReadAll(io.LimitReader(rc, 64<<20))
		}
	}
	return nil, fmt.Errorf("%s not found in the download", name)
}

// replaceExecutable swaps in the new helper. A running program can be renamed
// on every system, so the old one is moved aside first.
func replaceExecutable(exe string, binary []byte) error {
	dir := filepath.Dir(exe)
	tmp, err := os.CreateTemp(dir, ".discoread-update-*")
	if err != nil {
		return fmt.Errorf("can't write next to %s: %w", exe, err)
	}
	if _, err := tmp.Write(binary); err != nil {
		tmp.Close()
		os.Remove(tmp.Name())
		return err
	}
	tmp.Close()
	if err := os.Chmod(tmp.Name(), 0o755); err != nil {
		os.Remove(tmp.Name())
		return err
	}
	old := exe + ".old"
	_ = os.Remove(old)
	if err := os.Rename(exe, old); err != nil {
		os.Remove(tmp.Name())
		return err
	}
	if err := os.Rename(tmp.Name(), exe); err != nil {
		_ = os.Rename(old, exe) // put the old one back
		return err
	}
	if runtime.GOOS != "windows" {
		_ = os.Remove(old) // Windows keeps it until the next update
	}
	return nil
}

// LatestWithin is Latest, giving up after the timeout so an offline
// computer doesn't hold up starting the helper.
func (u *Updater) LatestWithin(timeout time.Duration) (*Release, error) {
	type result struct {
		r   *Release
		err error
	}
	ch := make(chan result, 1)
	go func() {
		r, err := u.Latest()
		ch <- result{r, err}
	}()
	select {
	case res := <-ch:
		return res.r, res.err
	case <-time.After(timeout):
		return nil, errors.New("timed out")
	}
}

// OfferUpdate tells the person about a newer release r. In a terminal it asks
// whether to install it, and reports whether it did.
func OfferUpdate(u *Updater, r *Release, interactive bool, in io.Reader, out io.Writer) (updated bool) {
	if r == nil || !NewerVersion(r.Tag, Version) {
		return false
	}
	newVersion := strings.TrimPrefix(r.Tag, "v")
	if !interactive {
		fmt.Fprintf(out, "DiscoRead %s is available (this is %s). Run DiscoRead with -update, or download it from %s\n", newVersion, Version, r.URL)
		return false
	}
	fmt.Fprintf(out, "\nDiscoRead %s is available (this is %s). Update now? [Y/n] ", newVersion, Version)
	answer, _ := bufio.NewReader(in).ReadString('\n')
	if a := strings.ToLower(strings.TrimSpace(answer)); a != "" && a != "y" && a != "yes" {
		fmt.Fprintln(out, "  Skipped. Run DiscoRead with -update to update later.")
		return false
	}
	return installAndReport(u, r, out)
}

func installAndReport(u *Updater, r *Release, out io.Writer) bool {
	fmt.Fprintf(out, "  Downloading %s…\n", u.AssetName())
	if err := u.Install(r); err != nil {
		fmt.Fprintf(out, "  Update failed: %v\n", err)
		return false
	}
	fmt.Fprintf(out, "  Updated to %s.\n", strings.TrimPrefix(r.Tag, "v"))
	return true
}
