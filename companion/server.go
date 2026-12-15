package main

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log"
	"math/big"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
)

const (
	Version         = "0.1.3"
	IdleTimeout     = 10 * time.Minute
	maxPairFailures = 5
)

// ── Saved pairings ──────────────────────────────────────────────────────────

type Config struct {
	ClientID string            `json:"client_id,omitempty"`
	Remote   string            `json:"remote,omitempty"`       // address for when the e-reader is away from home
	Asked    bool              `json:"asked_remote,omitempty"` // the first-run question was answered
	Devices  map[string]string `json:"devices"`                // sha256(token) -> device name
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
	ConfigPath string
	OnCode     func(code string) // shows a new pairing code to the user
	// AllowLocalPairing accepts pairing from this computer itself. Off by
	// default, because Tailscale Funnel and Serve also arrive from localhost.
	AllowLocalPairing bool

	mu           sync.Mutex
	cfg          *Config
	code         string
	failures     int
	currentBook  string
	sessionStart int64
	lastUpdate   time.Time
	pending      *PresenceRequest
	clearPending bool
	wake         chan struct{}
}

func NewServer(d *Discord, covers *CoverFinder, cfgPath string, cfg *Config, onCode func(string)) *Server {
	s := &Server{Discord: d, Covers: covers, ConfigPath: cfgPath, cfg: cfg, OnCode: onCode,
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
	return http.MaxBytesHandler(mux, 16<<10)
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
	if s.pairingAllowedFrom(r.RemoteAddr) {
		reply["name"] = hostname() // not shown to the public internet through Funnel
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
	if subtle.ConstantTimeCompare([]byte(strings.TrimSpace(body.Code)), []byte(s.code)) != 1 {
		s.failures++
		if s.failures >= maxPairFailures {
			log.Printf("Too many wrong pairing codes; made a new one.")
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
	log.Printf("Paired with %s.", device)
	s.newCodeLocked()
	writeJSON(w, 200, map[string]string{"token": token, "name": hostname(), "remote": s.cfg.Remote})
}

func (s *Server) authorized(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		token := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		s.mu.Lock()
		_, ok := s.cfg.Devices[hashToken(token)]
		s.mu.Unlock()
		if token == "" || !ok {
			writeJSON(w, 401, map[string]string{"error": "not paired"})
			return
		}
		next(w, r)
	}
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
	writeJSON(w, 202, map[string]string{"status": "accepted"})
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

	activity := BuildActivity(req, start, s.Covers)
	if err := s.Discord.SetActivity(activity); err != nil {
		log.Printf("Discord status not updated: %v", err)
		return
	}
	log.Printf("Discord: %s | %s", activity.Details, activity.State)
}

func BuildActivity(req *PresenceRequest, start int64, covers *CoverFinder) *Activity {
	author := strings.Join(req.Authors, ", ")
	activity := &Activity{
		Details:    "Reading a book",
		Timestamps: &Timestamps{Start: start},
		Assets:     &Assets{LargeImage: "koreader", LargeText: "KOReader"},
	}
	if !req.HideTitle && req.Title != "" {
		activity.Details = req.Title
		activity.Assets.LargeText = req.Title
		if covers != nil {
			if cover := covers.Find(req.Title, author, req.ISBN); cover != "" {
				activity.Assets.LargeImage = cover
				activity.Assets.SmallImage = "koreader"
				activity.Assets.SmallText = "KOReader"
			}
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
func ServeDiscovery(port int) {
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
		if strings.TrimSpace(string(buf[:n])) == "DISCOREAD?" {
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
