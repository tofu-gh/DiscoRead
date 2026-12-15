package main

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestNewerVersion(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want bool
	}{
		{"v0.1.3", "0.1.2", true}, {"v0.1.10", "0.1.9", true}, {"v0.2.0", "0.1.99", true},
		{"v1.0.0", "0.9.9", true}, {"v0.1.2", "0.1.2", false}, {"v0.1.1", "0.1.2", false},
		{"v0.1.3-beta", "0.1.2", true}, {"0.1", "0.1.0", false},
	} {
		if got := NewerVersion(c.a, c.b); got != c.want {
			t.Errorf("NewerVersion(%q, %q) = %v", c.a, c.b, got)
		}
	}
}

// fakeGitHub serves a release list, checksums and a zipped helper.
func fakeGitHub(t *testing.T, binary []byte, tamper bool) *httptest.Server {
	var zipped bytes.Buffer
	w := zip.NewWriter(&zipped)
	f, _ := w.Create("discoread")
	f.Write(binary)
	w.Close()
	sum := sha256.Sum256(zipped.Bytes())
	if tamper {
		sum[0] ^= 0xff
	}
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/repos/" + Repo + "/releases":
			fmt.Fprintf(rw, `[
			 {"tag_name":"v9.0.0","draft":true,"assets":[]},
			 {"tag_name":"v0.1.1","prerelease":true,"assets":[]},
			 {"tag_name":"v0.2.0","prerelease":true,"html_url":"https://example/rel","assets":[
			   {"name":"discoread-linux-x64.zip","browser_download_url":"%[1]s/dl/zip"},
			   {"name":"SHA256SUMS.txt","browser_download_url":"%[1]s/dl/sums"}]}]`, srv.URL)
		case "/dl/zip":
			rw.Write(zipped.Bytes())
		case "/dl/sums":
			fmt.Fprintf(rw, "%s  discoread-linux-x64.zip\n0000  discoread-macos-arm64.zip\n", hex.EncodeToString(sum[:]))
		default:
			rw.WriteHeader(404)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

func testUpdater(t *testing.T, srv *httptest.Server) *Updater {
	exe := filepath.Join(t.TempDir(), "discoread")
	os.WriteFile(exe, []byte("old helper"), 0o755)
	return &Updater{Client: srv.Client(), API: srv.URL, Exe: exe, OS: "linux", Arch: "amd64"}
}

func TestLatestSkipsDraftsAndInstallsVerifiedUpdate(t *testing.T) {
	u := testUpdater(t, fakeGitHub(t, []byte("new helper"), false))
	r, err := u.Latest()
	if err != nil || r.Tag != "v0.2.0" {
		t.Fatalf("latest = %v %v, want v0.2.0 (drafts skipped)", r, err)
	}
	if err := u.Install(r); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(u.Exe)
	info, _ := os.Stat(u.Exe)
	if string(got) != "new helper" || info.Mode()&0o100 == 0 {
		t.Fatalf("helper not replaced correctly: %q %v", got, info.Mode())
	}
	if _, err := os.Stat(u.Exe + ".old"); !os.IsNotExist(err) {
		t.Fatal("the old helper should be cleaned up")
	}
}

func TestTamperedDownloadIsRejected(t *testing.T) {
	u := testUpdater(t, fakeGitHub(t, []byte("evil helper"), true))
	r, _ := u.Latest()
	if err := u.Install(r); err == nil || !strings.Contains(err.Error(), "checksum") {
		t.Fatalf("expected a checksum failure, got %v", err)
	}
	if got, _ := os.ReadFile(u.Exe); string(got) != "old helper" {
		t.Fatal("a rejected download must leave the helper untouched")
	}
}

func TestOfferUpdate(t *testing.T) {
	u := testUpdater(t, fakeGitHub(t, []byte("new helper"), false))
	r, _ := u.Latest()
	var out strings.Builder
	if OfferUpdate(u, r, true, strings.NewReader("n\n"), &out) {
		t.Fatal("answering n must not update")
	}
	if OfferUpdate(u, r, false, nil, &out) || !strings.Contains(out.String(), "-update") {
		t.Fatalf("without a terminal it should only mention the update: %q", out.String())
	}
	if !OfferUpdate(u, r, true, strings.NewReader("\n"), &out) {
		t.Fatalf("Return should accept the update: %q", out.String())
	}
	if got, _ := os.ReadFile(u.Exe); string(got) != "new helper" {
		t.Fatal("helper not replaced")
	}
	if OfferUpdate(u, &Release{Tag: "v" + Version}, true, strings.NewReader("\n"), &out) {
		t.Fatal("the same version is not an update")
	}
}

func TestAssetNames(t *testing.T) {
	for _, c := range [][3]string{
		{"darwin", "arm64", "discoread-macos-arm64.zip"}, {"darwin", "amd64", "discoread-macos-x64.zip"},
		{"windows", "amd64", "discoread-windows-x64.exe"}, {"windows", "arm64", "discoread-windows-arm64.exe"},
		{"linux", "amd64", "discoread-linux-x64.zip"}, {"linux", "arm64", "discoread-linux-arm64.zip"},
	} {
		if got := (&Updater{OS: c[0], Arch: c[1]}).AssetName(); got != c[2] {
			t.Errorf("%s/%s: %s, want %s", c[0], c[1], got, c[2])
		}
	}
}
