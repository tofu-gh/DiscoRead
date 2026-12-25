// DiscoRead shows what you are reading in KOReader as your Discord status.
// Run it on any computer where Discord is open, on the same network as the
// e-reader. It answers the discoread.koplugin plugin and talks to Discord.
package main

import (
	"bufio"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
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
	covers := flag.String("covers", "", `"off" stops looking up covers online; "on" turns it back on`)
	install := flag.Bool("install", false, "run DiscoRead in the background, starting at login")
	uninstall := flag.Bool("uninstall", false, "stop running DiscoRead in the background")
	showCode := flag.Bool("code", false, "show the pairing code of the DiscoRead running in the background")
	background := flag.Bool("background", false, "run without a window (used by -install)")
	flag.Parse()
	log.SetFlags(log.Ltime)

	if *uninstall {
		if err := Uninstall(os.Stdout); err != nil {
			fmt.Printf("Couldn't stop background running: %v\n", err)
			os.Exit(1)
		}
		return
	}
	if *showCode {
		if err := ShowCode(*port, os.Stdout); err != nil {
			fmt.Println(err)
			os.Exit(1)
		}
		return
	}
	if *background {
		runningInBackground = true
		startBackground()
	}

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
	case !*noUpdateCheck && *background:
		go autoUpdate(updater)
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
	switch strings.ToLower(*covers) {
	case "off":
		cfg.NoCovers, changed = true, true
	case "on":
		cfg.NoCovers, changed = false, true
	}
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

	if *install {
		fmt.Printf("Setting up DiscoRead %s to run in the background.\n", Version)
	} else {
		fmt.Printf("DiscoRead %s — keep this window open while you read.\n", Version)
	}

	// In a terminal, ask for the optional away-from-home address: on first
	// run, with -setup, and once when Funnel newly passes to this helper.
	// With Tailscale running and no Funnel yet, first offer to turn it on;
	// rerunning -install offers it again, as the README's Step 4b says.
	if isInteractive() {
		funnel := FunnelAddress(*port)
		newFunnel := funnel != "" && funnel != cfg.Remote && funnel != cfg.Offered
		ask := *setup || (!cfg.Asked && cfg.Remote == "") || newFunnel
		stdin := bufio.NewReader(os.Stdin)
		if funnel == "" && (ask || *install) && !strings.HasPrefix(cfg.Remote, "https://") && tailscaleRunning() {
			if funnel = OfferFunnel(stdin, os.Stdout, *port); funnel != "" {
				ask = true
			}
		}
		if ask {
			cfg.Remote = AskRemote(stdin, os.Stdout, *port, TailscaleAddresses(), funnel)
			cfg.Asked = true
			if funnel != "" {
				cfg.Offered = funnel
			}
			_ = cfg.save(cfgPath)
		}
	}

	if *install {
		if err := Install(*port, os.Stdout); err != nil {
			fmt.Printf("\nCouldn't set up background running: %v\n", err)
			waitBeforeExit()
			os.Exit(1)
		}
		return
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

	addresses := LANAddresses()
	printCode := func(code string) {
		saveCode(code) // for discoread -code
		fmt.Println()
		fmt.Println("  ┌──────────────────────────────────────────────┐")
		fmt.Printf("  │  Pairing code: %-30s│\n", code)
		fmt.Println("  └──────────────────────────────────────────────┘")
		fmt.Println("  Pairing is open for 10 minutes. To reopen it later, run DiscoRead with -code.")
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
	server := NewServer(discord, NewCoverFinder(), cfgPath, cfg, printCode)
	server.AllowLocalPairing = *localPairing
	if !*background {
		server.OpenPairing() // a person just opened this window
	}
	if len(cfg.Devices) > 0 {
		fmt.Printf("Paired e-readers: %d\n", len(cfg.Devices))
	}

	go server.ServeDiscovery(*port)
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

// startBackground runs without a window: on Windows the console closes, and
// output goes to the log file (launchd on macOS already sends it there).
func startBackground() {
	detachConsole()
	if runtime.GOOS == "darwin" {
		return
	}
	path := logPath(runtime.GOOS)
	_ = os.MkdirAll(filepath.Dir(path), 0o700)
	if info, err := os.Stat(path); err == nil && info.Size() > 5<<20 {
		_ = os.Rename(path, path+".1") // keep the log small
	}
	if f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600); err == nil {
		os.Stdout, os.Stderr = f, f
		log.SetOutput(f)
	}
}

// autoUpdate installs new releases by itself while running in the background,
// where nobody is there to answer "Update now?".
func autoUpdate(u *Updater) {
	time.Sleep(time.Minute)
	for {
		if r, err := u.Latest(); err == nil && NewerVersion(r.Tag, Version) {
			log.Printf("Installing DiscoRead %s…", strings.TrimPrefix(r.Tag, "v"))
			if err := u.Install(r); err != nil {
				log.Printf("Update failed: %v", err)
			} else if err := restart(u.Exe); err != nil {
				log.Printf("Updated; restarting failed (%v). Exiting so the system restarts DiscoRead.", err)
				os.Exit(0)
			}
		}
		time.Sleep(24 * time.Hour)
	}
}
