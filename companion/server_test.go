package main

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// fakeDiscord speaks the Discord IPC protocol over an in-memory pipe and
// records every SET_ACTIVITY it receives.
type fakeDiscord struct {
	mu         sync.Mutex
	activities []map[string]any // nil entry = cleared
	handshakes int
	refuse     bool
}

func (f *fakeDiscord) dial() (io.ReadWriteCloser, error) {
	client, server := net.Pipe()
	go func() {
		defer server.Close()
		op, msg, err := readFrame(server)
		if err != nil || op != opHandshake || msg["client_id"] != "123" {
			return
		}
		f.mu.Lock()
		f.handshakes++
		refuse := f.refuse
		f.mu.Unlock()
		if refuse {
			_ = writeFrame(server, opClose, map[string]any{"code": 4000, "message": "Invalid Client ID"})
			return
		}
		_ = writeFrame(server, opFrame, map[string]any{"evt": "READY", "cmd": "DISPATCH"})
		for {
			_, msg, err := readFrame(server)
			if err != nil {
				return
			}
			args := msg["args"].(map[string]any)
			activity, _ := args["activity"].(map[string]any)
			f.mu.Lock()
			f.activities = append(f.activities, activity)
			f.mu.Unlock()
			_ = writeFrame(server, opFrame, map[string]any{"evt": nil, "cmd": "SET_ACTIVITY", "nonce": msg["nonce"]})
		}
	}()
	return client, nil
}

func (f *fakeDiscord) last(t *testing.T, n int) map[string]any {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		f.mu.Lock()
		if len(f.activities) >= n {
			a := f.activities[n-1]
			f.mu.Unlock()
			return a
		}
		f.mu.Unlock()
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("expected %d Discord updates", n)
	return nil
}

func covers(t *testing.T) *CoverFinder {
	t.Helper()
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		switch {
		case strings.HasPrefix(r.URL.Path, "/b/isbn/9780857870698"):
			w.WriteHeader(200)
		case strings.HasPrefix(r.URL.Path, "/b/isbn/"):
			w.WriteHeader(404)
		case r.URL.Path == "/search.json" && q.Get("title") == "Between Two Fires":
			w.Write([]byte(`{"docs":[{"title":"Between Two Fires","author_name":["Christopher Buehlman"],"cover_i":0},
				{"title":"Between Two Fires","author_name":["Christopher Buehlman"],"cover_i":42}]}`))
		case r.URL.Path == "/search.json" && q.Get("title") == "Starving Saints" && q.Get("author") == "":
			// A same-titled book by someone else must not be used.
			w.Write([]byte(`{"docs":[{"title":"Starving Saints","author_name":["Someone Else"],"cover_i":7}]}`))
		case r.URL.Path == "/search.json":
			w.Write([]byte(`{"docs":[]}`))
		case r.URL.Path == "/books/v1/volumes" && strings.Contains(q.Get("q"), `intitle:"HIS BLACK TONGUE"`) &&
			strings.Contains(q.Get("q"), `inauthor:"luthi"`):
			w.Write([]byte(`{"items":[{"volumeInfo":{"title":"His Black Tongue","authors":["Mitchell Luthi"],
				"imageLinks":{"thumbnail":"http://books.google.com/books/content?id=hbt&zoom=1&edge=curl"}}}]}`))
		case r.URL.Path == "/books/v1/volumes":
			w.Write([]byte(`{"items":[]}`))
		case r.URL.Path == "/search":
			w.Write([]byte(`{"results":[]}`))
		}
	}))
	t.Cleanup(api.Close)
	c := NewCoverFinder()
	c.OpenLibrary, c.OpenLibraryCovers, c.GoogleBooks, c.ITunes = api.URL, api.URL, api.URL, api.URL
	return c
}

func setup(t *testing.T) (*fakeDiscord, *Server, *httptest.Server, *string) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir()) // keep -code's file away from the real one
	fake := &fakeDiscord{}
	d := NewDiscord("123")
	d.dial = fake.dial
	code := new(string)
	cfgPath := filepath.Join(t.TempDir(), "config.json")
	cfg := loadConfig(cfgPath)
	cfg.Remote = "https://reader-mac.tail1234.ts.net"
	s := NewServer(d, covers(t), cfgPath, cfg, func(c string) { *code = c })
	s.AllowLocalPairing = true // httptest connects from localhost
	s.OpenPairing()
	ts := httptest.NewServer(s.Handler())
	t.Cleanup(ts.Close)
	return fake, s, ts, code
}

func post(t *testing.T, url, token string, body any) (int, map[string]any) {
	t.Helper()
	data, _ := json.Marshal(body)
	req, _ := http.NewRequest("POST", url, bytes.NewReader(data))
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var out map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&out)
	return resp.StatusCode, out
}

func pair(t *testing.T, ts *httptest.Server, code string) string {
	status, out := post(t, ts.URL+"/pair", "", map[string]string{"code": code, "device": "Kobo Libra"})
	if status != 200 {
		t.Fatalf("pairing failed: %d %v", status, out)
	}
	return out["token"].(string)
}

func TestPairingAndPresence(t *testing.T) {
	fake, _, ts, code := setup(t)

	if s, _ := post(t, ts.URL+"/presence", "", map[string]any{"title": "x"}); s != 401 {
		t.Fatalf("unpaired presence should be refused, got %d", s)
	}
	if s, _ := post(t, ts.URL+"/pair", "", map[string]string{"code": "wrong"}); s != 403 {
		t.Fatalf("wrong code should be refused, got %d", s)
	}
	used := *code
	token := pair(t, ts, used)
	if *code == used {
		t.Fatal("a used pairing code must be replaced")
	}
	if s, _ := post(t, ts.URL+"/pair", "", map[string]string{"code": used}); s != 403 {
		t.Fatal("a used pairing code must not work twice")
	}

	pct := 0.4397
	status, _ := post(t, ts.URL+"/presence", token, PresenceRequest{
		Book: "abc", Title: "Xenos", Authors: []string{"Dan Abnett"}, Percent: &pct, ISBN: "9780857870698",
	})
	if status != 202 {
		t.Fatalf("presence: %d", status)
	}
	a := fake.last(t, 1)
	if a["details"] != "Xenos" || a["state"] != "by Dan Abnett • 44.0%" {
		t.Fatalf("unexpected activity %v", a)
	}
	assets := a["assets"].(map[string]any)
	if !strings.Contains(assets["large_image"].(string), "9780857870698") || assets["small_image"] != "koreader" {
		t.Fatalf("expected ISBN cover, got %v", assets)
	}

	// Clearing another book leaves the status alone; clearing this one clears it.
	if _, out := post(t, ts.URL+"/presence/clear", token, map[string]string{"book": "other"}); out["cleared"] != false {
		t.Fatal("clearing a different book must not clear the status")
	}
	if _, out := post(t, ts.URL+"/presence/clear", token, map[string]string{"book": "abc"}); out["cleared"] != true {
		t.Fatal("clear failed")
	}
	if fake.last(t, 2) != nil {
		t.Fatal("expected a cleared activity")
	}
}

func TestHiddenTitleAndSearchCover(t *testing.T) {
	fake, _, ts, code := setup(t)
	token := pair(t, ts, *code)
	pct := 0.031
	post(t, ts.URL+"/presence", token, PresenceRequest{Book: "b", Title: "Between Two Fires", Authors: []string{"Christopher Buehlman"}, Percent: &pct, HideTitle: true})
	a := fake.last(t, 1)
	if a["details"] != "Reading a book" || a["state"] != "3.1%" || a["assets"].(map[string]any)["large_image"] != "koreader" {
		t.Fatalf("hidden title leaked: %v", a)
	}
	post(t, ts.URL+"/presence", token, PresenceRequest{Book: "b", Title: "Between Two Fires: A Novel", Percent: &pct})
	a = fake.last(t, 2)
	if !strings.Contains(a["assets"].(map[string]any)["large_image"].(string), "%2Fb%2Fid%2F42-L.jpg") {
		t.Fatalf("expected the search cover, got %v", a["assets"])
	}
}

func TestPairingSurvivesRestartAndBruteForceRotatesCode(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	fake := &fakeDiscord{}
	d := NewDiscord("123")
	d.dial = fake.dial
	cfgPath := filepath.Join(t.TempDir(), "config.json")
	var code string
	s1 := NewServer(d, nil, cfgPath, loadConfig(cfgPath), func(c string) { code = c })
	s1.AllowLocalPairing = true
	s1.OpenPairing()
	ts1 := httptest.NewServer(s1.Handler())
	token := pair(t, ts1, code)
	ts1.Close()

	s2 := NewServer(d, nil, cfgPath, loadConfig(cfgPath), func(c string) { code = c })
	s2.AllowLocalPairing = true
	s2.OpenPairing()
	ts2 := httptest.NewServer(s2.Handler())
	defer ts2.Close()
	if s, _ := post(t, ts2.URL+"/presence", token, PresenceRequest{Title: "x"}); s != 202 {
		t.Fatalf("pairing lost after restart: %d", s)
	}
	before := code
	for i := 0; i < maxPairFailures; i++ {
		post(t, ts2.URL+"/pair", "", map[string]string{"code": "zzzz"})
	}
	if code == before {
		t.Fatal("code must rotate after repeated wrong guesses")
	}
	if s, out := post(t, ts2.URL+"/pair", "", map[string]string{"code": code}); s != 403 || out["error"] != "pairing_closed" {
		t.Fatalf("after repeated wrong guesses pairing must close, got %d %v", s, out)
	}
}

func TestRefusedClientIDIsReported(t *testing.T) {
	fake := &fakeDiscord{refuse: true}
	d := NewDiscord("123")
	d.dial = fake.dial
	if err := d.SetActivity(&Activity{Details: "x"}); err == nil || !strings.Contains(err.Error(), "Invalid Client ID") {
		t.Fatalf("expected refusal, got %v", err)
	}
}

func TestReconnectAfterDiscordRestart(t *testing.T) {
	fake := &fakeDiscord{}
	d := NewDiscord("123")
	d.dial = fake.dial
	if err := d.SetActivity(&Activity{Details: "one"}); err != nil {
		t.Fatal(err)
	}
	d.conn.Close() // Discord quits
	if err := d.SetActivity(&Activity{Details: "two"}); err != nil {
		t.Fatalf("should reconnect: %v", err)
	}
	if fake.handshakes != 2 || fake.last(t, 2)["details"] != "two" {
		t.Fatal("expected a second handshake and update")
	}
}

func TestDiscoveryOnlyWhilePairing(t *testing.T) {
	_, s, _, _ := setup(t)
	go s.ServeDiscovery(7732)
	time.Sleep(100 * time.Millisecond)
	ask := func() string {
		conn, err := net.DialUDP("udp4", nil, &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: DiscoveryPort})
		if err != nil {
			t.Fatal(err)
		}
		defer conn.Close()
		conn.Write([]byte("DISCOREAD?"))
		conn.SetReadDeadline(time.Now().Add(500 * time.Millisecond))
		buf := make([]byte, 64)
		n, _ := conn.Read(buf)
		return string(buf[:n])
	}
	if got := ask(); !strings.HasPrefix(got, "DISCOREAD 1 7732 ") {
		t.Fatalf("bad discovery reply %q", got)
	}
	s.mu.Lock()
	s.closePairingLocked()
	s.mu.Unlock()
	if got := ask(); got != "" {
		t.Fatalf("discovery must stay quiet while pairing is closed, got %q", got)
	}
}

func signed(t *testing.T, url, token string, ts int64, body []byte) int {
	t.Helper()
	key := hashToken(token)
	path := strings.TrimPrefix(url, url[:strings.Index(url[8:], "/")+8])
	mac := hmac.New(sha256.New, []byte(key))
	fmt.Fprintf(mac, "%d\nPOST\n%s\n%s", ts, path, body)
	req, _ := http.NewRequest("POST", url, bytes.NewReader(body))
	req.Header.Set("Authorization", fmt.Sprintf("DiscoRead-HMAC ts=%d,sig=%s", ts, hex.EncodeToString(mac.Sum(nil))))
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	return resp.StatusCode
}

func TestSignedRequests(t *testing.T) {
	fake, _, ts, code := setup(t)
	token := pair(t, ts, *code)
	body := []byte(`{"book":"b","title":"Xenos"}`)
	now := time.Now().Unix()
	if got := signed(t, ts.URL+"/presence", token, now, body); got != 202 {
		t.Fatalf("a correctly signed request should pass, got %d", got)
	}
	if fake.last(t, 1)["details"] != "Xenos" {
		t.Fatal("signed update not shown")
	}
	if got := signed(t, ts.URL+"/presence", "wrong-token", now, body); got != 401 {
		t.Fatalf("a wrong key must fail, got %d", got)
	}
	if got := signed(t, ts.URL+"/presence", token, now-int64(10*time.Minute/time.Second), body); got != 401 {
		t.Fatalf("an old signature must fail, got %d", got)
	}
	// A signature for one body doesn't cover another.
	key := hashToken(token)
	mac := hmac.New(sha256.New, []byte(key))
	fmt.Fprintf(mac, "%d\nPOST\n/presence\n%s", now, body)
	req, _ := http.NewRequest("POST", ts.URL+"/presence", strings.NewReader(`{"title":"Forged"}`))
	req.Header.Set("Authorization", fmt.Sprintf("DiscoRead-HMAC ts=%d,sig=%s", now, hex.EncodeToString(mac.Sum(nil))))
	resp, _ := http.DefaultClient.Do(req)
	if resp.StatusCode != 401 {
		t.Fatalf("a changed body must fail, got %d", resp.StatusCode)
	}
}

func TestPairingWindow(t *testing.T) {
	_, s, ts, code := setup(t)
	s.mu.Lock()
	s.closePairingLocked()
	s.mu.Unlock()
	if st, out := post(t, ts.URL+"/pair", "", map[string]string{"code": *code}); st != 403 || out["error"] != "pairing_closed" {
		t.Fatalf("pairing while closed: %d %v", st, out)
	}
	resp, _ := http.Get(ts.URL + "/healthcheck")
	var health map[string]any
	json.NewDecoder(resp.Body).Decode(&health)
	resp.Body.Close()
	if _, shown := health["name"]; shown {
		t.Fatal("the computer's name must stay hidden while pairing is closed")
	}
	requestPairing(PairingWindow) // what -code does
	pair(t, ts, *code)
	if s.PairingOpen() {
		t.Fatal("pairing must close after a device pairs")
	}
}

func TestCoversCanBeTurnedOff(t *testing.T) {
	fake, s, ts, code := setup(t)
	token := pair(t, ts, *code)
	s.mu.Lock()
	s.cfg.NoCovers = true
	s.mu.Unlock()
	post(t, ts.URL+"/presence", token, PresenceRequest{Book: "a", Title: "Xenos", ISBN: "9780857870698"})
	if img := fake.last(t, 1)["assets"].(map[string]any)["large_image"]; img != "koreader" {
		t.Fatalf("covers are off, got %v", img)
	}
}

func TestPairingReturnsAwayAddress(t *testing.T) {
	_, _, ts, code := setup(t)
	_, out := post(t, ts.URL+"/pair", "", map[string]string{"code": *code})
	if out["remote"] != "https://reader-mac.tail1234.ts.net" {
		t.Fatalf("pairing should hand over the away address, got %v", out)
	}
}

func TestPairingRefusedThroughFunnelAndInternet(t *testing.T) {
	_, s, ts, code := setup(t)
	s.AllowLocalPairing = false // Funnel and Serve arrive from localhost
	status, out := post(t, ts.URL+"/pair", "", map[string]string{"code": *code})
	if status != 403 || out["error"] != "home_network_only" {
		t.Fatalf("pairing via localhost must be refused, got %d %v", status, out)
	}
	for addr, want := range map[string]bool{
		"192.168.1.40:5000": true, "10.0.0.8:1": true, "172.16.3.2:1": true,
		"100.101.102.103:1": true, "[fd7a:115c:a1e0::1]:1": true, "[fe80::1]:1": true,
		"8.8.8.8:1": false, "[2001:4860::1]:1": false, "127.0.0.1:1": false, "[::1]:1": false,
	} {
		if got := s.pairingAllowedFrom(addr); got != want {
			t.Errorf("pairingAllowedFrom(%s) = %v, want %v", addr, got, want)
		}
	}
}

func TestInterfaceRankPrefersRealNetworks(t *testing.T) {
	for name, want := range map[string]int{
		"en0": 0, "eth0": 0, "wlan0": 0, "Wi-Fi": 0, "Ethernet 2": 0,
		"bridge100": 2, "vmnet8": 2, "docker0": 2, "utun3": 2, "tailscale0": 2,
		"vEthernet (WSL)": 2, "VirtualBox Host-Only Network": 2, "llw0": 2,
	} {
		if got := interfaceRank(name); got != want {
			t.Errorf("interfaceRank(%q) = %d, want %d", name, got, want)
		}
	}
}

func TestNormalizeRemote(t *testing.T) {
	for in, want := range map[string]string{
		"":                                     "",
		"  ":                                   "",
		"100.101.102.103":                      "http://100.101.102.103:7732",
		"my-mac":                               "http://my-mac:7732",
		"my-mac:9000":                          "http://my-mac:9000",
		"http://my-mac":                        "http://my-mac:7732",
		"https://my-mac.tail1234.ts.net/":      "https://my-mac.tail1234.ts.net",
		" HTTPS://my-mac.tail1234.ts.net:8443": "https://my-mac.tail1234.ts.net:8443",
	} {
		if got := NormalizeRemote(in, 7732); got != want {
			t.Errorf("NormalizeRemote(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestAskRemote(t *testing.T) {
	var out strings.Builder
	got := AskRemote(strings.NewReader("100.101.102.103\n"), &out, 7732, []string{"100.101.102.103"}, "")
	if got != "http://100.101.102.103:7732" || !strings.Contains(out.String(), "Tailscale is running here") {
		t.Fatalf("got %q, output %q", got, out.String())
	}
	out.Reset()
	if got := AskRemote(strings.NewReader("\n"), &out, 7732, nil, ""); got != "" || !strings.Contains(out.String(), "Skipped") {
		t.Fatalf("Return should skip, got %q", got)
	}
}

func TestAskRemoteOffersFunnel(t *testing.T) {
	var out strings.Builder
	f := "https://ghostmac.tail1234.ts.net"
	if got := AskRemote(strings.NewReader("\n"), &out, 7732, []string{"100.1.2.3"}, f); got != f {
		t.Fatalf("Return should accept Funnel, got %q", got)
	}
	if got := AskRemote(strings.NewReader("none\n"), &out, 7732, nil, f); got != "" {
		t.Fatalf("none should skip, got %q", got)
	}
	if got := AskRemote(strings.NewReader("100.1.2.3\n"), &out, 7732, nil, f); got != "http://100.1.2.3:7732" {
		t.Fatalf("typed address should win, got %q", got)
	}
}

func TestParseFunnel(t *testing.T) {
	status := `{"TCP":{"443":{"HTTPS":true}},
	  "Web":{"ghostmac.tail1234.ts.net:443":{"Handlers":{"/":{"Proxy":"http://127.0.0.1:7732"}}}},
	  "AllowFunnel":{"ghostmac.tail1234.ts.net:443":true}}`
	if got := parseFunnel([]byte(status), 7732); got != "https://ghostmac.tail1234.ts.net" {
		t.Fatalf("got %q", got)
	}
	if got := parseFunnel([]byte(status), 8080); got != "" {
		t.Fatalf("other port should not match, got %q", got)
	}
	served := strings.Replace(status, `"AllowFunnel":{"ghostmac.tail1234.ts.net:443":true}`, `"AllowFunnel":{}`, 1)
	if got := parseFunnel([]byte(served), 7732); got != "" {
		t.Fatalf("Serve without Funnel is tailnet-only, got %q", got)
	}
	alt := strings.Replace(strings.Replace(status, ":443", ":8443", -1), "127.0.0.1:7732", "localhost:7732", 1)
	if got := parseFunnel([]byte(alt), 7732); got != "https://ghostmac.tail1234.ts.net:8443" {
		t.Fatalf("got %q", got)
	}
	for _, bad := range []string{"", "not json", "{}"} {
		if got := parseFunnel([]byte(bad), 7732); got != "" {
			t.Fatalf("%q gave %q", bad, got)
		}
	}
}

func TestCoverSearchMatching(t *testing.T) {
	c := covers(t)
	// All caps with a stray full stop, an accented author: found on Google Books.
	got := c.Find("HIS BLACK TONGUE.", []string{"Mitchell Lüthi"}, "")
	if !strings.Contains(got, "books.google.com") || !strings.Contains(got, "https%3A%2F%2F") || strings.Contains(got, "edge") {
		t.Fatalf("expected the Google Books cover over https without the curl effect, got %q", got)
	}
	// More than one author: the first one is searched, not a joined list.
	if got := c.Find("Between Two Fires", []string{"Christopher Buehlman", "An Illustrator"}, ""); !strings.Contains(got, "%2Fb%2Fid%2F42-L.jpg") {
		t.Fatalf("first author should be used, got %q", got)
	}
	// A same-titled book by someone else is not used.
	if got := c.Find("Starving Saints", []string{"Caitlin Starling"}, ""); got != "" {
		t.Fatalf("must not use another author's cover, got %q", got)
	}
}

func TestFoldAndMatch(t *testing.T) {
	if fold("HIS BLACK TONGUE.") != fold("His Black Tongue") || fold("Lüthi") != "luthi" {
		t.Fatal("folding failed")
	}
	for _, c := range []struct {
		found, wanted string
		want          bool
	}{
		{"His Black Tongue", "HIS BLACK TONGUE.", true},
		{"The Devils: A Novel", "The Devils", true},
		{"Devils", "The Devils", true},
		{"The Devil Wears Prada", "The Devils", false},
		{"Xenos", "Malleus", false},
	} {
		if got := titleMatches(c.found, c.wanted); got != c.want {
			t.Errorf("titleMatches(%q, %q) = %v", c.found, c.wanted, got)
		}
	}
	if !authorMatches([]string{"Mitchell Luthi"}, "Mitchell Lüthi") || authorMatches([]string{"Someone Else"}, "Mitchell Lüthi") {
		t.Fatal("author matching failed")
	}
}

func testPNG(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.Set(x, y, color.RGBA{200, 30, 30, 255})
		}
	}
	var buf bytes.Buffer
	png.Encode(&buf, img)
	return buf.Bytes()
}

func TestBookCoverThroughFunnel(t *testing.T) {
	fake, s, ts, code := setup(t) // setup gives the helper an https:// away address
	token := pair(t, ts, *code)
	body := PresenceRequest{Book: "hbt", Title: "HIS BLACK TONGUE.", Authors: []string{"Mitchell Lüthi"}}

	status, out := post(t, ts.URL+"/presence", token, body)
	if status != 202 || out["want_cover"] != true {
		t.Fatalf("the helper should ask for the cover, got %d %v", status, out)
	}
	fake.last(t, 1)

	req, _ := http.NewRequest("POST", ts.URL+"/cover?book=hbt", bytes.NewReader(testPNG(t, 300, 450)))
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := http.DefaultClient.Do(req)
	if err != nil || resp.StatusCode != 200 {
		t.Fatalf("cover upload: %v %v", resp.StatusCode, err)
	}
	resp.Body.Close()

	// The status is redrawn with the book's own cover, at a random address.
	a := fake.last(t, 2)
	img := a["assets"].(map[string]any)["large_image"].(string)
	if !strings.HasPrefix(img, "https://reader-mac.tail1234.ts.net/c/") || !strings.HasSuffix(img, ".png") {
		t.Fatalf("expected the book's cover on the Funnel address, got %q", img)
	}
	path := strings.TrimPrefix(img, "https://reader-mac.tail1234.ts.net")
	resp, err = http.Get(ts.URL + path)
	if err != nil || resp.StatusCode != 200 || resp.Header.Get("Content-Type") != "image/png" {
		t.Fatalf("serving the cover failed: %v", err)
	}
	served, _, _ := image.Decode(resp.Body)
	resp.Body.Close()
	if b := served.Bounds(); b.Dx() != 600 || b.Dy() != 600 {
		t.Fatalf("cover should be padded to 600x600, got %v", b)
	}
	if _, _, _, alpha := served.At(10, 300).RGBA(); alpha != 0 {
		t.Fatal("the padding beside a portrait cover should be transparent")
	}
	if r, _, _, _ := served.At(300, 300).RGBA(); r>>8 < 190 {
		t.Fatal("the cover itself should be in the middle")
	}

	// Asked once per book; a guessed address finds nothing; titles hidden never ask.
	if _, out := post(t, ts.URL+"/presence", token, body); out["want_cover"] != false {
		t.Fatal("the cover must not be asked for twice")
	}
	if resp, _ := http.Get(ts.URL + "/c/0123456789abcdef0123456789abcdef.png"); resp.StatusCode != 404 {
		t.Fatal("unknown covers must 404")
	}
	if _, out := post(t, ts.URL+"/presence", token, PresenceRequest{Book: "other", Title: "x", HideTitle: true}); out["want_cover"] != false {
		t.Fatal("a hidden title must never ask for the cover")
	}

	// Without a public https address, covers are never asked for.
	s.mu.Lock()
	s.cfg.Remote = "http://100.101.102.103:7732"
	s.mu.Unlock()
	if _, out := post(t, ts.URL+"/presence", token, PresenceRequest{Book: "new", Title: "y"}); out["want_cover"] != false {
		t.Fatal("covers need a public https address")
	}
}

func TestPrepareCoverRejectsBadInput(t *testing.T) {
	if _, err := PrepareCover([]byte("<svg/>")); err == nil {
		t.Fatal("non-images must be rejected")
	}
	if _, err := PrepareCover(testPNG(t, 9000, 10)); err == nil {
		t.Fatal("oversized images must be rejected")
	}
	out, err := PrepareCover(testPNG(t, 1200, 800)) // landscape is padded top and bottom
	if err != nil {
		t.Fatal(err)
	}
	img, _ := png.Decode(bytes.NewReader(out))
	if _, _, _, a := img.At(300, 10).RGBA(); a != 0 {
		t.Fatal("expected transparent padding above a landscape cover")
	}
}
