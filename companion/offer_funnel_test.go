package main

import (
	"bufio"
	"errors"
	"io"
	"strings"
	"testing"
)

func TestOfferFunnel(t *testing.T) {
	status := `{"Web":{"mac.tail1234.ts.net:443":{"Handlers":{"/":{"Proxy":"http://127.0.0.1:7732"}}}},
	  "AllowFunnel":{"mac.tail1234.ts.net:443":true}}`
	on := false
	calls := 0
	defer func(r func() []byte, f func(int, io.Writer) error) { readServeStatus, turnOnFunnel = r, f }(readServeStatus, turnOnFunnel)
	readServeStatus = func() []byte {
		if on {
			return []byte(status)
		}
		return nil
	}
	turnOnFunnel = func(port int, out io.Writer) error { calls++; on = true; return nil }

	for _, answer := range []string{"\n", "n\n", "maybe\n", ""} {
		var out strings.Builder
		if got := OfferFunnel(bufio.NewReader(strings.NewReader(answer)), &out, 7732); got != "" || calls != 0 {
			t.Fatalf("answer %q: got %q, %d calls; No must be the default", answer, got, calls)
		}
	}

	var out strings.Builder
	if got := OfferFunnel(bufio.NewReader(strings.NewReader("Y\n")), &out, 7732); got != "https://mac.tail1234.ts.net" || calls != 1 {
		t.Fatalf("yes: got %q, %d calls, output %s", got, calls, out.String())
	}

	on, calls = false, 0
	turnOnFunnel = func(int, io.Writer) error { calls++; return errors.New("exit status 1") }
	out.Reset()
	if got := OfferFunnel(bufio.NewReader(strings.NewReader("yes\n")), &out, 7732); got != "" || !strings.Contains(out.String(), "couldn't be turned on") {
		t.Fatalf("failure: got %q, output %s", got, out.String())
	}
}

// The Funnel answer and the address question share one reader, so the
// second answer isn't lost to buffering.
func TestOfferThenAsk(t *testing.T) {
	defer func(f func(int, io.Writer) error) { turnOnFunnel = f }(turnOnFunnel)
	turnOnFunnel = func(int, io.Writer) error { t.Fatal("should not run"); return nil }
	in := bufio.NewReader(strings.NewReader("n\n100.1.2.3\n"))
	var out strings.Builder
	f := OfferFunnel(in, &out, 7732)
	if got := AskRemote(in, &out, 7732, []string{"100.1.2.3"}, f); got != "http://100.1.2.3:7732" {
		t.Fatalf("got %q", got)
	}
}
