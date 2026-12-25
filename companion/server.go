package main

import (
	"bytes"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"math/big"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	Version         = "0.1.7"
	IdleTimeout     = 10 * time.Minute
	maxPairFailures = 5
	PairingWindow   = 10 * time.Minute
	signatureWindow = 5 * time.Minute
)

// ── Saved pairings ──────────────────────────────────────────────────────────

type Config struct {
	ClientID string            `json:"client_id,omitempty"`
	NoCovers bool              `json:"no_covers,omitempty"`      // don't look up covers online
	Remote   string            `json:"remote,omitempty"`         // address for when the e-reader is away from home
	Asked    bool              `json:"asked_remote,omitempty"`   // the first-run question was answered
	Offered  string            `json:"offered_funnel,omitempty"` // Funnel address already offered once
	Devices  map[string]string `json:"devices"`                  // sha256(token) -> device name
}

func configPath() string {
	dir, err := os.UserConfigDir()
	if err != nil {
		dir = "."
	}
	return filepath.Join(dir, "DiscoRead", "config.json")
}

func loadConfig(path string) *Config {
	cfg := &Config{Devices: map[string]string{}}
	if data, err := os.ReadFile(path); err == nil {
		_ = json.Unmarshal(data, cfg)
	}
	if cfg.Devices == nil {
		cfg.Devices = map[string]string{}
	}
	return cfg
}

func (c *Config) save(path string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	data, _ := json.MarshalIndent(c, "", "  ")
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func hashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

// ── Server ──────────────────────────────────────────────────────────────────

type PresenceRequest struct {
	Book      string   `json:"book"`
	Title     string   `json:"title"`
	Authors   []string `json:"authors"`
	Percent   *float64 `json:"percent"`
	ISBN      string   `json:"isbn"`
	HideTitle bool     `json:"hide_title"`
	Device    string   `json:"device"`
}

type Server struct {
	Discord    *Discord
	Covers     *CoverFinder
	Local      *CoverStore // covers sent from the book itself
	ConfigPath string
	OnCode     func(code string) // shows a new pairing code to the user
	// AllowLocalPairing accepts pairing from this computer itself. Off by
	// default, because Tailscale Funnel and Serve also arrive from localhost.
	AllowLocalPairing bool

	mu           sync.Mutex
	cfg          *Config
	code         string
	failures     int
	pairingUntil time.Time // pairing is refused outside this window
	currentBook  string
	sessionStart int64
	lastUpdate   time.Time
	pending      *PresenceRequest
	lastShown    *PresenceRequest // to redraw the status when a cover arrives
	clearPending bool
	wake         chan struct{}
}

func NewServer(d *Discord, covers *CoverFinder, cfgPath string, cfg *Config, onCode func(string)) *Server {
	s := &Server{Discord: d, Covers: covers, Local: NewCoverStore(), ConfigPath: cfgPath, cfg: cfg, OnCode: onCode,
		wake: make(chan struct{}, 1)}
	s.newCodeLocked()
	go s.worker()
	go s.idleWatcher()
	return s
}

func (s *Server) newCodeLocked() {
	n, _ := rand.Int(rand.Reader, big.NewInt(10000))
	s.code = fmt.Sprintf("%04d", n.Int64())
	s.failures = 0
	if s.OnCode != nil {
		s.OnCode(s.code)
	}
}

// OpenPairing accepts pairing for PairingWindow. It's opened by a person:
// starting the helper in a window, -install, or -code.
func (s *Server) OpenPairing() {
	s.mu.Lock()
	s.pairingUntil = time.Now().Add(PairingWindow)
	s.mu.Unlock()
}

// PairingOpen reports whether pairing is open, here or through -code.
func (s *Server) PairingOpen() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.pairingOpenLocked()
}

func (s *Server) pairingOpenLocked() bool {
	if until := readPairingRequest(); until.After(s.pairingUntil) {
		s.pairingUntil = until
	}
	return time.Now().Before(s.pairingUntil)
}

func (s *Server) closePairingLocked() {
	s.pairingUntil = time.Time{}
	clearPairingRequest()
}

func (s *Server) Code() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.code
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthcheck", s.health)
	mux.HandleFunc("POST /pair", s.pair)
	mux.HandleFunc("POST /presence", s.authorized(s.presence))
	mux.HandleFunc("POST /presence/clear", s.authorized(s.clear))
	mux.HandleFunc("POST /cover", s.authorized(s.uploadCover))
	mux.HandleFunc("GET /c/{file}", s.serveCover)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		limit := int64(16 << 10)
		if r.URL.Path == "/cover" {
			limit = maxCoverUpload
		}
		r.Body = http.MaxBytesReader(w, r.Body, limit)
		mux.ServeHTTP(w, r)
	})
}

// publicBase is the helper's public https:// address (Tailscale Funnel), or
// "" when Discord has no way to reach it.
func (s *Server) publicBase() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if strings.HasPrefix(s.cfg.Remote, "https://") {
		return strings.TrimRight(s.cfg.Remote, "/")
	}
	return ""
}

// wantsCover says whether the plugin should send this book's own cover.
func (s *Server) wantsCover(req *PresenceRequest) bool {
	return !req.HideTitle && req.Book != "" && s.publicBase() != "" && !s.Local.Has(req.Book)
}

func (s *Server) uploadCover(w http.ResponseWriter, r *http.Request) {
	book := cleanText(r.URL.Query().Get("book"), 64)
	if book == "" || s.publicBase() == "" {
		writeJSON(w, 400, map[string]string{"error": "no public address for covers"})
		return
	}
	data, err := io.ReadAll(r.Body)
	if err != nil {
		writeJSON(w, 413, map[string]string{"error": "cover too large"})
		return
	}
	img, err := PrepareCover(data)
	if err != nil {
		writeJSON(w, 400, map[string]string{"error": err.Error()})
		return
	}
	s.Local.Put(book, img)
	s.mu.Lock()
	if s.currentBook == book && s.lastShown != nil && s.pending == nil && !s.clearPending {
		again := *s.lastShown
		s.pending = &again
	}
	s.mu.Unlock()
	s.signal()
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func (s *Server) serveCover(w http.ResponseWriter, r *http.Request) {
	token, ok := strings.CutSuffix(r.PathValue("file"), ".png")
	data := s.Local.Get(token)
	if !ok || data == nil {
		http.NotFound(w, r)
		return
	}
	h := w.Header()
	h.Set("Content-Type", "image/png")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Content-Security-Policy", "default-src 'none'")
	h.Set("Cache-Control", "public, max-age=86400")
	_, _ = w.Write(data)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func hostname() string {
	name, err := os.Hostname()
	if err != nil || name == "" {
		return "computer"
	}
	return strings.TrimSuffix(strings.TrimSuffix(name, ".local"), ".localdomain")
}

func (s *Server) health(w http.ResponseWriter, r *http.Request) {
	reply := map[string]any{"app": "discoread", "version": Version}
	// The computer's name is shown only while pairing, and never through Funnel.
	if s.pairingAllowedFrom(r.RemoteAddr) && s.PairingOpen() {
		reply["name"] = hostname()
	}
	writeJSON(w, 200, reply)
}

// pairingAllowedFrom accepts the home network and direct Tailscale
// connections, but not the public internet. Funnel relays requests through
// tailscaled on this computer, so they arrive from localhost and are refused.
func (s *Server) pairingAllowedFrom(remoteAddr string) bool {
	host, _, err := net.SplitHostPort(remoteAddr)
	if err != nil {
		return false
	}
	ip := net.ParseIP(host)
	if ip == nil {
		return false
	}
	if ip.IsLoopback() {
		return s.AllowLocalPairing
	}
	_, tailnet, _ := net.ParseCIDR("100.64.0.0/10")
	_, tailnet6, _ := net.ParseCIDR("fd7a:115c:a1e0::/48")
	return ip.IsPrivate() || ip.IsLinkLocalUnicast() || tailnet.Contains(ip) || tailnet6.Contains(ip)
}

func (s *Server) pair(w http.ResponseWriter, r *http.Request) {
	if !s.pairingAllowedFrom(r.RemoteAddr) {
		writeJSON(w, 403, map[string]string{"error": "home_network_only"})
		return
	}
	var body struct{ Code, Device string }
	if json.NewDecoder(r.Body).Decode(&body) != nil {
		writeJSON(w, 400, map[string]string{"error": "bad request"})
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.pairingOpenLocked() {
		writeJSON(w, 403, map[string]string{"error": "pairing_closed"})
		return
	}
	if subtle.ConstantTimeCompare([]byte(strings.TrimSpace(body.Code)), []byte(s.code)) != 1 {
		s.failures++
		if s.failures >= maxPairFailures {
			// Stop guessing: pairing stays closed until a person reopens it.
			log.Printf("Too many wrong pairing codes. Pairing is closed; run DiscoRead with -code to reopen it.")
			s.closePairingLocked()
			s.newCodeLocked()
		}
		writeJSON(w, 403, map[string]string{"error": "wrong code"})
		return
	}
	tokenBytes := make([]byte, 24)
	_, _ = rand.Read(tokenBytes)
	token := hex.EncodeToString(tokenBytes)
	device := cleanText(body.Device, 40)
	if device == "" {
		device = "e-reader"
	}
	s.cfg.Devices[hashToken(token)] = device
	if err := s.cfg.save(s.ConfigPath); err != nil {
		log.Printf("Could not save the pairing: %v", err)
	}
	log.Printf("Paired with %s. Pairing is closed again.", device)
	s.closePairingLocked()
	s.newCodeLocked()
	writeJSON(w, 200, map[string]string{"token": token, "name": hostname(), "remote": s.cfg.Remote})
}

func (s *Server) authorized(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			writeJSON(w, 400, map[string]string{"error": "bad request"})
			return
		}
		r.Body = io.NopCloser(bytes.NewReader(body))
		if !s.verify(r, body) {
			// The time lets an e-reader with a wrong clock correct its signature.
			writeJSON(w, 401, map[string]any{"error": "not paired", "time": time.Now().Unix()})
			return
		}
		next(w, r)
	}
}

// verify accepts either form of proof from a paired e-reader:
//
//   - Authorization: DiscoRead-HMAC ts=<unix seconds>,sig=<hex>, where sig is
//     HMAC-SHA256 keyed with sha256(token), over ts, method, path and body.
//     The token never crosses the network, so someone on the same Wi‑Fi
//     can't copy it.
//   - Authorization: Bearer <token>, for KOReader builds without ffi/sha2.
func (s *Server) verify(r *http.Request, body []byte) bool {
	header := r.Header.Get("Authorization")
	s.mu.Lock()
	defer s.mu.Unlock()
	if token, ok := strings.CutPrefix(header, "Bearer "); ok {
		_, known := s.cfg.Devices[hashToken(token)]
		return token != "" && known
	}
	params, ok := strings.CutPrefix(header, "DiscoRead-HMAC ")
	if !ok {
		return false
	}
	var ts, sig string
	for _, part := range strings.Split(params, ",") {
		k, v, _ := strings.Cut(strings.TrimSpace(part), "=")
		switch k {
		case "ts":
			ts = v
		case "sig":
			sig = v
		}
	}
	when, err := strconv.ParseInt(ts, 10, 64)
	if err != nil || sig == "" {
		return false
	}
	if d := time.Since(time.Unix(when, 0)); d > signatureWindow || d < -signatureWindow {
		return false
	}
	given, err := hex.DecodeString(sig)
	if err != nil {
		return false
	}
	message := ts + "\n" + r.Method + "\n" + r.URL.Path + "\n" + string(body)
	for key := range s.cfg.Devices {
		mac := hmac.New(sha256.New, []byte(key))
		mac.Write([]byte(message))
		if hmac.Equal(mac.Sum(nil), given) {
			return true
		}
	}
	return false
}

var controlChars = regexp.MustCompile(`[\x00-\x1f\x7f]+`)

func cleanText(s string, limit int) string {
	s = strings.TrimSpace(controlChars.ReplaceAllString(s, " "))
	if r := []rune(s); len(r) > limit {
		s = string(r[:limit])
	}
	return s
}

func (s *Server) presence(w http.ResponseWriter, r *http.Request) {
	var req PresenceRequest
	if json.NewDecoder(r.Body).Decode(&req) != nil {
		writeJSON(w, 400, map[string]string{"error": "bad request"})
		return
	}
	if req.Percent != nil && (*req.Percent < 0 || *req.Percent > 1) {
		writeJSON(w, 400, map[string]string{"error": "percent must be between 0 and 1"})
		return
	}
	req.Book = cleanText(req.Book, 64)
	req.Title = cleanText(req.Title, 128)
	req.ISBN = cleanText(req.ISBN, 13)
	for i, a := range req.Authors {
		req.Authors[i] = cleanText(a, 64)
	}
	s.mu.Lock()
	s.pending, s.clearPending = &req, false
	s.lastUpdate = time.Now()
	s.mu.Unlock()
	s.signal()
	// Answer at once: the e-reader should never wait for Discord or a cover.
	writeJSON(w, 202, map[string]any{"status": "accepted", "want_cover": s.wantsCover(&req)})
}

func (s *Server) clear(w http.ResponseWriter, r *http.Request) {
	var body struct{ Book string }
	_ = json.NewDecoder(r.Body).Decode(&body)
	s.mu.Lock()
	cleared := body.Book == "" || s.currentBook == "" || body.Book == s.currentBook
	if cleared {
		s.pending, s.clearPending = nil, true
	}
	s.mu.Unlock()
	if cleared {
		s.signal()
	}
	writeJSON(w, 200, map[string]bool{"cleared": cleared})
}

func (s *Server) signal() {
	select {
	case s.wake <- struct{}{}:
	default:
	}
}

// worker applies only the newest request, so a slow cover lookup never queues
// a backlog of stale page turns.
func (s *Server) worker() {
	for range s.wake {
		s.mu.Lock()
		req, clear := s.pending, s.clearPending
		s.pending, s.clearPending = nil, false
		s.mu.Unlock()
		switch {
		case clear:
			s.mu.Lock()
			s.currentBook, s.sessionStart = "", 0
			s.mu.Unlock()
			if err := s.Discord.SetActivity(nil); err != nil {
				log.Printf("Could not clear the Discord status: %v", err)
			} else {
				log.Printf("Cleared the Discord status.")
			}
		case req != nil:
			s.show(req)
		}
	}
}

func (s *Server) show(req *PresenceRequest) {
	s.mu.Lock()
	if req.Book != s.currentBook || s.sessionStart == 0 {
		s.currentBook, s.sessionStart = req.Book, time.Now().Unix()
	}
	start := s.sessionStart
	s.mu.Unlock()

	covers := s.Covers
	s.mu.Lock()
	if s.cfg.NoCovers {
		covers = nil
	}
	s.lastShown = req
	s.mu.Unlock()
	local := ""
	if base := s.publicBase(); base != "" {
		if token := s.Local.Token(req.Book); token != "" {
			local = base + "/c/" + token + ".png"
		}
	}
	activity := BuildActivity(req, start, covers, local)
	if err := s.Discord.SetActivity(activity); err != nil {
		log.Printf("Discord status not updated: %v", err)
		return
	}
	log.Printf("Discord status updated.") // titles stay out of the log
}

// BuildActivity makes the Discord status. The book's own cover (local) comes
// first, then an online lookup, then the app's own image.
func BuildActivity(req *PresenceRequest, start int64, covers *CoverFinder, local string) *Activity {
	author := strings.Join(req.Authors, ", ")
	activity := &Activity{
		Details:    "Reading a book",
		Timestamps: &Timestamps{Start: start},
		Assets:     &Assets{LargeImage: "koreader", LargeText: "KOReader"},
	}
	if !req.HideTitle && req.Title != "" {
		activity.Details = req.Title
		activity.Assets.LargeText = req.Title
		cover := local
		if cover == "" && covers != nil {
			cover = covers.Find(req.Title, req.Authors, req.ISBN)
		}
		if cover != "" {
			activity.Assets.LargeImage = cover
			activity.Assets.SmallImage = "koreader"
			activity.Assets.SmallText = "KOReader"
		}
	}
	var parts []string
	if !req.HideTitle && author != "" {
		parts = append(parts, "by "+author)
	}
	if req.Percent != nil {
		parts = append(parts, fmt.Sprintf("%.1f%%", *req.Percent*100))
	}
	activity.State = strings.Join(parts, " • ")
	if len(activity.State) < 2 { // Discord needs at least two characters
		activity.State = ""
	}
	return activity
}

func (s *Server) idleWatcher() {
	for range time.Tick(30 * time.Second) {
		s.mu.Lock()
		idle := s.currentBook != "" && time.Since(s.lastUpdate) > IdleTimeout
		if idle {
			s.pending, s.clearPending = nil, true
		}
		s.mu.Unlock()
		if idle {
			log.Printf("No reading for %v; clearing the status.", IdleTimeout)
			s.signal()
		}
	}
}

// ── LAN discovery ───────────────────────────────────────────────────────────

const DiscoveryPort = 7733

// ServeDiscovery answers "DISCOREAD?" broadcasts so e-readers find this
// computer without anyone typing an address.
func (s *Server) ServeDiscovery(port int) {
	conn, err := net.ListenUDP("udp4", &net.UDPAddr{Port: DiscoveryPort})
	if err != nil {
		log.Printf("Automatic discovery is off (%v). Enter the address by hand instead.", err)
		return
	}
	buf := make([]byte, 64)
	reply := []byte(fmt.Sprintf("DISCOREAD 1 %d %s", port, hostname()))
	for {
		n, addr, err := conn.ReadFromUDP(buf)
		if err != nil {
			continue
		}
		// Answer only while pairing, so the computer stays quiet on shared
		// networks the rest of the time.
		if strings.TrimSpace(string(buf[:n])) == "DISCOREAD?" && s.PairingOpen() {
			_, _ = conn.WriteToUDP(reply, addr)
		}
	}
}

// LANAddresses lists this computer's private IPv4 addresses, best first: the
// one on the default route, then Wi‑Fi and Ethernet, and virtual networks
// (VMs, Docker, VPNs) last.
func LANAddresses() []string {
	type candidate struct {
		ip   string
		rank int
	}
	var found []candidate
	primary := outboundIP()
	ifaces, _ := net.Interfaces()
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, _ := iface.Addrs()
		for _, a := range addrs {
			ipnet, ok := a.(*net.IPNet)
			if !ok {
				continue
			}
			ip := ipnet.IP.To4()
			if ip == nil || !ip.IsPrivate() {
				continue
			}
			rank := interfaceRank(iface.Name)
			if primary != nil && ip.Equal(primary) {
				rank = -1
			}
			found = append(found, candidate{ip.String(), rank})
		}
	}
	sort.SliceStable(found, func(i, j int) bool { return found[i].rank < found[j].rank })
	out := make([]string, len(found))
	for i, c := range found {
		out[i] = c.ip
	}
	return out
}

// outboundIP is the local address used to reach the internet. Dialling UDP
// sends nothing; it only asks the system which route it would use.
func outboundIP() net.IP {
	conn, err := net.Dial("udp4", "192.0.2.1:9")
	if err != nil {
		return nil
	}
	defer conn.Close()
	return conn.LocalAddr().(*net.UDPAddr).IP
}

func interfaceRank(name string) int {
	name = strings.ToLower(name)
	virtual := []string{"bridge", "vmnet", "vboxnet", "docker", "br-", "veth", "utun", "tun", "tap", "tailscale", "zt", "vethernet", "virtualbox", "vmware", "hyper-v", "awdl", "llw"}
	for _, prefix := range virtual {
		if strings.HasPrefix(name, prefix) || strings.Contains(name, prefix) {
			return 2
		}
	}
	physical := []string{"en", "eth", "wl", "wi-fi", "wifi", "wireless", "ethernet"}
	for _, prefix := range physical {
		if strings.HasPrefix(name, prefix) {
			return 0
		}
	}
	return 1
}
