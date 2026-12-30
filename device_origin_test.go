package main

import (
	"bufio"
	"math"
	"net"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// miniGrbl is a tiny GRBL state machine: it understands G90/G91, G92 (work
// coordinate offset) and G0/G1 absolute/relative moves, enough to tell whether
// the physical pen returns to the same spot after 收笔归位 and 回设备原点.
type miniGrbl struct {
	mu         sync.Mutex
	wcoX, wcoY float64
	mx, my     float64
	log        []string
	rel        bool
}

var (
	emuX = regexp.MustCompile(`X([-\d.]+)`)
	emuY = regexp.MustCompile(`Y([-\d.]+)`)
)

func (g *miniGrbl) handle(line string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	s := strings.TrimSpace(line)
	if s == "" || strings.HasPrefix(s, ";") {
		return
	}
	g.log = append(g.log, s)
	switch {
	case strings.HasPrefix(s, "G91"):
		g.rel = true
	case strings.HasPrefix(s, "G90"):
		g.rel = false
	case strings.HasPrefix(s, "G92"):
		if m := emuX.FindStringSubmatch(s); m != nil {
			v, _ := strconv.ParseFloat(m[1], 64)
			g.wcoX = g.mx - v
		}
		if m := emuY.FindStringSubmatch(s); m != nil {
			v, _ := strconv.ParseFloat(m[1], 64)
			g.wcoY = g.my - v
		}
	case strings.HasPrefix(s, "G0"), strings.HasPrefix(s, "G1"):
		dx, hasX := axisWord(emuX, s)
		dy, hasY := axisWord(emuY, s)
		if g.rel {
			if hasX {
				g.mx += dx
			}
			if hasY {
				g.my += dy
			}
			return
		}
		if hasX {
			g.mx = g.wcoX + dx
		}
		if hasY {
			g.my = g.wcoY + dy
		}
	}
}

func axisWord(re *regexp.Regexp, s string) (float64, bool) {
	m := re.FindStringSubmatch(s)
	if m == nil {
		return 0, false
	}
	v, _ := strconv.ParseFloat(m[1], 64)
	return v, true
}

func (g *miniGrbl) machine() (float64, float64) {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.mx, g.my
}

func (g *miniGrbl) commands() []string {
	g.mu.Lock()
	defer g.mu.Unlock()
	return append([]string(nil), g.log...)
}

// TestWriteThenHomeStaysOnDeviceOrigin guards the regression where starting a
// write sent `G92 X25 Y-20` (page margin baked into the work frame), so
// 收笔归位 came back to the pen spot but 「回设备原点」 jumped one page margin
// up-left. The work origin must stay at the pen position across writes.
func TestWriteThenHomeStaysOnDeviceOrigin(t *testing.T) {
	a := newTestApp(t)
	if a.font == nil {
		t.Fatal("font missing")
	}
	const startX, startY = 7.0, -3.0
	emu := &miniGrbl{mx: startX, my: startY}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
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
					emu.handle(sc.Text())
					_, _ = c.Write([]byte("ok\n"))
				}
			}(c)
		}
	}()
	if err := a.ConnectDevice("tcp://"+ln.Addr().String(), 115200); err != nil {
		t.Fatal(err)
	}
	defer a.grbl.Disconnect()
	a.SetText("发")

	waitIdle := func() {
		deadline := time.Now().Add(5 * time.Second)
		for time.Now().Before(deadline) && a.grbl.IsSending() {
			time.Sleep(5 * time.Millisecond)
		}
		if a.grbl.IsSending() {
			t.Fatal("writing did not finish")
		}
		time.Sleep(120 * time.Millisecond) // let finish-home commands land
	}

	for round := 1; round <= 2; round++ {
		before := len(emu.commands())
		if err := a.StartWriting(0); err != nil {
			t.Fatal(err)
		}
		waitIdle()
		mx, my := emu.machine()
		if math.Abs(mx-startX) > 0.02 || math.Abs(my-startY) > 0.02 {
			t.Fatalf("round %d: pen ended at (%.2f,%.2f), want start (%.2f,%.2f)", round, mx, my, startX, startY)
		}
		// 回设备原点 after a job must also land on the same physical spot.
		a.Home()
		mx, my = emu.machine()
		if math.Abs(mx-startX) > 0.02 || math.Abs(my-startY) > 0.02 {
			t.Fatalf("round %d: 回设备原点 landed at (%.2f,%.2f), want start (%.2f,%.2f)", round, mx, my, startX, startY)
		}
		// The job stream must anchor work (0,0) at the pen and never bake the
		// page margin into G92.
		cmds := emu.commands()[before:]
		g92 := -1
		motionCount := 0
		for i, c := range cmds {
			if strings.HasPrefix(c, "G92 ") {
				if g92 < 0 {
					g92 = i
				}
				if c != "G92 X0 Y0 Z0" {
					t.Fatalf("round %d: unexpected work frame %q (page margin must not enter G92)", round, c)
				}
			}
			if strings.HasPrefix(c, "G1 ") {
				motionCount++
			}
		}
		if g92 < 0 {
			t.Fatalf("round %d: no G92 before motion", round)
		}
		if motionCount == 0 {
			t.Fatalf("round %d: no G1 drawing moves", round)
		}
		for i := 0; i < g92; i++ {
			if strings.HasPrefix(cmds[i], "G0 ") || strings.HasPrefix(cmds[i], "G1 ") {
				t.Fatalf("round %d: motion %q sent before G92", round, cmds[i])
			}
		}
	}
}
