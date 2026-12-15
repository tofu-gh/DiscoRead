// DiscoRead shows what you are reading in KOReader as your Discord status.
// Run it on any computer where Discord is open, on the same network as the
// e-reader. It answers the discoread.koplugin plugin and talks to Discord.
package main

import (
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"strings"
	"time"
)

// DefaultClientID is the Discord application that names the status
// ("Playing KOReader"). Release builds set it with -ldflags.
var DefaultClientID = ""

func main() {
	port := flag.Int("port", 7732, "port the e-reader connects to")
	clientID := flag.String("client-id", "", "Discord application ID (optional)")
	forget := flag.Bool("forget-devices", false, "unpair every e-reader, then exit")
	remote := flag.String("remote", "", `address for when away from home, such as https://my-mac.tail1234.ts.net ("none" to remove)`)
	localPairing := flag.Bool("allow-local-pairing", false, "allow pairing KOReader running on this same computer")
	flag.Parse()
	log.SetFlags(log.Ltime)

	cfgPath := configPath()
	cfg := loadConfig(cfgPath)
	if *forget {
		cfg.Devices = map[string]string{}
		if err := cfg.save(cfgPath); err != nil {
			log.Fatal(err)
		}
		fmt.Println("All e-readers have been unpaired.")
		return
	}

	id := firstNonEmpty(*clientID, os.Getenv("DISCOREAD_CLIENT_ID"), cfg.ClientID, DefaultClientID)
	if id == "" {
		fmt.Println("This build has no Discord application ID.")
		fmt.Println("Run it with -client-id <your application ID> once; it is remembered after that.")
		os.Exit(1)
	}
	changed := id != cfg.ClientID
	cfg.ClientID = id
	if *remote != "" {
		cfg.Remote = strings.TrimRight(strings.TrimSpace(*remote), "/")
		if strings.EqualFold(cfg.Remote, "none") {
			cfg.Remote = ""
		}
		changed = true
	}
	if changed {
		_ = cfg.save(cfgPath)
	}

	addresses := LANAddresses()
	showCode := func(code string) {
		fmt.Println()
		fmt.Println("  ┌──────────────────────────────────────────────┐")
		fmt.Printf("  │  Pairing code: %-30s│\n", code)
		fmt.Println("  └──────────────────────────────────────────────┘")
		fmt.Println("  On your e-reader: Tools ▸ Discord status ▸ Connect to computer")
		if len(addresses) > 0 {
			fmt.Printf("  If it is not found automatically, enter: %s\n", addresses[0])
		}
		if cfg.Remote != "" {
			fmt.Printf("  Away from home, e-readers paired here will use: %s\n", cfg.Remote)
		}
		fmt.Println()
	}

	fmt.Printf("DiscoRead %s — keep this window open while you read.\n", Version)
	discord := NewDiscord(id)
	server := NewServer(discord, NewCoverFinder(), cfgPath, cfg, showCode)
	server.AllowLocalPairing = *localPairing
	if len(cfg.Devices) > 0 {
		fmt.Printf("Paired e-readers: %d\n", len(cfg.Devices))
	}

	go ServeDiscovery(*port)
	go func() {
		// Say early if Discord is missing, rather than at the first page turn.
		if conn, err := discord.dial(); err != nil {
			log.Printf("Waiting for Discord: %v", err)
		} else {
			conn.Close()
		}
	}()

	listener, err := net.Listen("tcp4", fmt.Sprintf(":%d", *port))
	if err != nil {
		log.Fatalf("Port %d is busy. Is DiscoRead already running? (%v)", *port, err)
	}
	srv := &http.Server{
		Handler:           server.Handler(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      10 * time.Second,
	}
	log.Fatal(srv.Serve(listener))
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if v = strings.TrimSpace(v); v != "" {
			return v
		}
	}
	return ""
}
