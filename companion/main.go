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
	setup := flag.Bool("setup", false, "ask for the away-from-home address again")
	update := flag.Bool("update", false, "install the newest DiscoRead, if there is one")
	noUpdateCheck := flag.Bool("no-update-check", false, "don't check GitHub for a newer DiscoRead at startup")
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

	updater := NewUpdater()
	switch {
	case *update:
		r, err := updater.Latest()
		if err != nil {
			fmt.Printf("Couldn't check for updates: %v\n", err)
		} else if !NewerVersion(r.Tag, Version) {
			fmt.Printf("DiscoRead %s is the newest version.\n", Version)
		} else if installAndReport(updater, r, os.Stdout) {
			restartOrExit(updater.Exe)
		}
	case !*noUpdateCheck && isInteractive():
		if r, err := updater.LatestWithin(5 * time.Second); err == nil && OfferUpdate(updater, r, true, os.Stdin, os.Stdout) {
			restartOrExit(updater.Exe)
		}
	case !*noUpdateCheck:
		// Started by the system (a login item or service): mention updates in the log.
		go func() {
			if r, err := updater.Latest(); err == nil {
				OfferUpdate(updater, r, false, nil, os.Stdout)
			}
		}()
	}

	id := firstNonEmpty(*clientID, os.Getenv("DISCOREAD_CLIENT_ID"), cfg.ClientID, DefaultClientID)
	if id == "" {
		fmt.Println("This build has no Discord application ID.")
		fmt.Println("Run it with -client-id <your application ID> once; it is remembered after that.")
		waitBeforeExit()
		os.Exit(1)
	}
	changed := id != cfg.ClientID
	cfg.ClientID = id
	if *remote != "" {
		cfg.Remote = NormalizeRemote(*remote, *port)
		if strings.EqualFold(strings.TrimSpace(*remote), "none") {
			cfg.Remote = ""
		}
		cfg.Asked = true
		changed = true
	}
	if changed {
		_ = cfg.save(cfgPath)
	}

	// Claim the port first: a pairing code is useless if the helper can't run.
	listener, err := net.Listen("tcp4", fmt.Sprintf(":%d", *port))
	if err != nil {
		fmt.Printf("\nDiscoRead can't start: port %d is already in use.\n", *port)
		fmt.Println("Another copy of DiscoRead, or another program, is using it. Close it and open DiscoRead again.")
		fmt.Println("(Or start DiscoRead with -port and a different number.)")
		waitBeforeExit()
		os.Exit(1)
	}

	fmt.Printf("DiscoRead %s — keep this window open while you read.\n", Version)

	// First run in a terminal: ask once for the optional away-from-home address.
	if (*setup || (!cfg.Asked && cfg.Remote == "")) && isInteractive() {
		cfg.Remote = AskRemote(os.Stdin, os.Stdout, *port, TailscaleAddresses())
		cfg.Asked = true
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
			address := addresses[0]
			if *port != 7732 {
				address = fmt.Sprintf("%s:%d", address, *port)
			}
			fmt.Printf("  If it is not found automatically, enter: %s\n", address)
		}
		if cfg.Remote != "" {
			fmt.Printf("  Away from home, e-readers paired here will use: %s\n", cfg.Remote)
		}
		fmt.Println()
	}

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

// waitBeforeExit keeps a double-clicked window open long enough to read the
// error, instead of closing it the moment the helper exits.
func waitBeforeExit() {
	fmt.Println("\nPress Return to close.")
	_, _ = fmt.Scanln()
}

func restartOrExit(exe string) {
	fmt.Println("  Restarting…")
	if err := restart(exe); err != nil {
		fmt.Printf("  Couldn't restart (%v). Open DiscoRead again.\n", err)
		waitBeforeExit()
		os.Exit(0)
	}
}
