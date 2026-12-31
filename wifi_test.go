package main

import (
	"bufio"
	"fmt"
	"net"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestNormalizeWifiTarget(t *testing.T) {
	cases := []struct {
		in       string
		port     int
		wantHost string
		wantPort int
		wantErr  bool
	}{
		{"192.168.0.1", 0, "192.168.0.1", 23, false},
		{" 192.168.1.50 ", 0, "192.168.1.50", 23, false},
		{"192.168.1.50:2323", 0, "192.168.1.50", 2323, false},
		{"tcp://192.168.1.50:23", 0, "192.168.1.50", 23, false},
		{"http://grblesp.local/", 0, "grblesp.local", 23, false},
		{"192.168.0.1", 9999, "192.168.0.1", 9999, false},
		{"192.168.0.1", 70000, "192.168.0.1", 23, false},
		{"", 0, "", 0, true},
		{"   ", 0, "", 0, true},
		{"192.168.0.1/24", 0, "", 0, true},
	}
	for _, c := range cases {
		h, p, err := normalizeWifiTarget(c.in, c.port)
		if c.wantErr {
			if err == nil {
				t.Errorf("%q: expected error, got host=%q port=%d", c.in, h, p)
			}
			continue
		}
		if err != nil {
			t.Errorf("%q: unexpected error %v", c.in, err)
			continue
		}
		if h != c.wantHost || p != c.wantPort {
			t.Errorf("%q -> (%q,%d), want (%q,%d)", c.in, h, p, c.wantHost, c.wantPort)
		}
	}
}

// fakeWifiGrbl mimics the BtWriter WiFi telnet port: lines get "ok", "?" gets a
// GRBL status report, everything is recorded.
func fakeWifiGrbl(t *testing.T) (port int, cmds func() []string, closeFn func()) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	var log []string
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func(c net.Conn) {
				defer c.Close()
				sc := bufio.NewScanner(c)
				for sc.Scan() {
					line := strings.TrimSpace(sc.Text())
					mu.Lock()
					log = append(log, line)
					mu.Unlock()
					if line == "?" {
						_, _ = c.Write([]byte("<Idle|MPos:0.000,0.000,0.000|FS:0,0>\n"))
					} else {
						_, _ = c.Write([]byte("ok\n"))
					}
				}
			}(c)
		}
	}()
	port = ln.Addr().(*net.TCPAddr).Port
	return port, func() []string {
			mu.Lock()
			defer mu.Unlock()
			return append([]string(nil), log...)
		}, func() { _ = ln.Close() }
}

func TestProbeGRBLWifi(t *testing.T) {
	port, _, done := fakeWifiGrbl(t)
	defer done()
	state, ok := probeGRBLWifi("127.0.0.1", port, 400*time.Millisecond)
	if !ok || state != "Idle" {
		t.Fatalf("probe = (%q,%v), want (\"Idle\",true)", state, ok)
	}
	// A closed port must not be reported as a writer.
	ln, _ := net.Listen("tcp", "127.0.0.1:0")
	dead := ln.Addr().(*net.TCPAddr).Port
	_ = ln.Close()
	if _, ok := probeGRBLWifi("127.0.0.1", dead, 200*time.Millisecond); ok {
		t.Fatal("closed port reported as GRBL device")
	}
}

func TestConnectWifiAndStream(t *testing.T) {
	a := newTestApp(t)
	port, cmds, done := fakeWifiGrbl(t)
	defer done()
	// Accepts scheme + embedded port form, like a pasted tcp:// address.
	if err := a.ConnectWifi(fmt.Sprintf("tcp://127.0.0.1:%d", port), 0); err != nil {
		t.Fatal(err)
	}
	defer a.DisconnectDevice()
	if !a.grbl.IsConnected() {
		t.Fatal("not connected after ConnectWifi")
	}
	got := strings.Join(cmds(), "\n")
	for _, want := range []string{"G21", "G90", "G92 X0 Y0 Z0"} {
		if !strings.Contains(got, want) {
			t.Fatalf("handshake missing %q; got:\n%s", want, got)
		}
	}
	if _, err := a.SendGCode("G0 X1 Y2"); err != nil {
		t.Fatal(err)
	}
	if st := a.grbl.RequestStatus(); st != "Idle" {
		t.Fatalf("status over wifi = %q", st)
	}
	if !strings.Contains(strings.Join(cmds(), "\n"), "G0 X1 Y2") {
		t.Fatal("G-code not received by wifi device")
	}
}

func TestLanScanTargetsIncludesHotspot(t *testing.T) {
	targets := lanScanTargets()
	seenHotspot := false
	for _, s := range targets {
		if net.ParseIP(s) == nil {
			t.Fatalf("invalid scan target %q", s)
		}
		if s == "192.168.0.1" {
			seenHotspot = true
		}
	}
	if !seenHotspot {
		t.Fatal("factory hotspot 192.168.0.1 missing from scan targets")
	}
}
