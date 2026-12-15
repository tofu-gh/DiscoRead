package main

import (
	"encoding/xml"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLaunchdPlistIsValidXML(t *testing.T) {
	plist := launchdPlist("/Users/a b/Library/Application Support/DiscoRead/discoread", []string{"-background", "-port", "8000"}, "/Users/a b/Library/Logs/DiscoRead.log")
	if err := xml.Unmarshal([]byte(plist), new(any)); err != nil {
		t.Fatalf("plist is not valid XML: %v", err)
	}
	for _, want := range []string{serviceLabel, "<string>-background</string>", "<string>8000</string>", "KeepAlive", "RunAtLoad", "Application Support/DiscoRead/discoread"} {
		if !strings.Contains(plist, want) {
			t.Errorf("plist lacks %q", want)
		}
	}
}

func TestSystemdUnitQuotesPaths(t *testing.T) {
	unit := systemdUnit("/home/a b/.local/bin/discoread", []string{"-background"})
	if !strings.Contains(unit, `ExecStart="/home/a b/.local/bin/discoread" -background`) || !strings.Contains(unit, "Restart=always") {
		t.Fatalf("bad unit:\n%s", unit)
	}
}

func TestWindowsRunValue(t *testing.T) {
	got := windowsRunValue(`C:\Users\A B\AppData\Local\DiscoRead\discoread.exe`, serviceArgs(7732))
	if got != `"C:\Users\A B\AppData\Local\DiscoRead\discoread.exe" -background` {
		t.Fatal(got)
	}
}

func TestServiceArgs(t *testing.T) {
	if got := strings.Join(serviceArgs(7732), " "); got != "-background" {
		t.Fatal(got)
	}
	if got := strings.Join(serviceArgs(9000), " "); got != "-background -port 9000" {
		t.Fatal(got)
	}
}

func TestCopyExecutable(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "src")
	dst := filepath.Join(dir, "sub", "discoread")
	os.WriteFile(src, []byte("v1"), 0o755)
	if err := copyExecutable(src, dst); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(src, []byte("v2"), 0o755)
	if err := copyExecutable(src, dst); err != nil { // replacing an existing install
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(dst); string(got) != "v2" {
		t.Fatalf("got %q", got)
	}
	if err := copyExecutable(dst, dst); err != nil {
		t.Fatal("copying onto itself should be a no-op")
	}
}
