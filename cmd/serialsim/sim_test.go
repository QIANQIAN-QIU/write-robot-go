package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"math"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/QIANQIAN-QIU/writerobot-core/engine"
)

// TestGRBLWorkerToSimulatorEndToEnd feeds G-code produced by the app's own
// engine through GRBLWorker.StartSend over tcp:// into the simulator's parser,
// checking every line, "ok" flow control, rendered PNG and preview deviation.
func TestGRBLWorkerToSimulatorEndToEnd(t *testing.T) {
	fontPath := filepath.Join("..", "..", "..", "gfont", "blood8_kvenjoy_blood8.gfont")
	fd, err := engine.LoadFont(fontPath)
	if err != nil {
		t.Skipf("font missing: %v", err)
	}
	params := engine.DefaultWriteParams()
	rows := [][4]float64{}
	for i := 0; i < 20; i++ {
		y := 20.0 + float64(i)*10
		rows = append(rows, [4]float64{y, y + 10, 25, 185})
	}
	p := engine.NewPipeline()
	p.Font = fd
	p.Rules = ptrRules(params.ToWritingRules(rows, 297, len(rows)))
	p.Axis = engine.AxisConfig{Up: "Y+", Right: "X+"}
	p.HasAxis = true
	p.ComputePositions("写字机器人ABC")
	idx := 0
	machine := p.GetMachineData(&idx)
	tmpl := engine.LinedPaper(10, 210, 297, 0)
	gcode := engine.GenerateGCode(machine, params, &tmpl, &p.Axis, &idx, 0, -1, false, fd.Name)

	var want []Segment
	for _, c := range machine {
		for _, s := range c.Segments {
			if s.Draw == 0 {
				continue
			}
			x1, y1 := engine.MapPoint(s.X1, s.Y1, p.Axis)
			x2, y2 := engine.MapPoint(s.X2, s.Y2, p.Axis)
			want = append(want, Segment{x1, y1, x2, y2, s.Draw})
		}
	}

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	sim := NewSim(params.PenDownZ, params.PenUpZ, 210, 297, p.Axis)
	done := make(chan int, 1)
	go func() {
		conn, err := ln.Accept()
		if err != nil {
			done <- -1
			return
		}
		defer conn.Close()
		_, _ = conn.Write([]byte("Grbl 1.1h ['$' for help]\r\n"))
		sc := bufio.NewScanner(conn)
		for sc.Scan() {
			resp := sim.Feed(sc.Text())
			if _, err := conn.Write([]byte(resp + "\n")); err != nil {
				break
			}
		}
		done <- len(sim.lines)
	}()

	finished := make(chan bool, 1)
	var lastErr string
	worker := engine.NewGRBLWorker(func(event string, data interface{}) {
		if event == "grbl:finished" {
			select {
			case finished <- true:
			default:
			}
		} else if event == "grbl:error" {
			lastErr = fmt.Sprint(data)
		}
	})
	if err := worker.Connect("tcp://"+ln.Addr().String(), 115200); err != nil {
		t.Fatal(err)
	}
	if err := worker.StartSend(gcode); err != nil {
		t.Fatal(err)
	}
	select {
	case <-finished:
	case <-time.After(8 * time.Second):
		st := worker.GetStatus()
		t.Fatalf("timeout waiting for grbl:finished: status=%+v lastErr=%q simLines=%d", st, lastErr, len(sim.lines))
	}
	_ = worker.Disconnect()
	gotLines := <-done
	wantLines := 0
	for _, ln := range gcode {
		tr := strings.TrimSpace(ln)
		if tr != "" && !strings.HasPrefix(tr, ";") {
			wantLines++
		}
	}
	wantLines += 3 // handshake G21 / G90 / G92 X0 Y0 Z0
	if gotLines != wantLines {
		t.Fatalf("simulator received %d lines, want exactly %d (incl. 3 handshake)", gotLines, wantLines)
	}
	dev := maxDeviation(sim.segs, want)
	if math.IsInf(dev, 1) || dev > 0.01 {
		t.Fatalf("preview deviation = %v mm, want <= 0.01", dev)
	}
	if sim.outside != 0 {
		t.Fatalf("outside points = %d", sim.outside)
	}
	out := t.TempDir()
	if err := renderPNG(filepath.Join(out, "drawing.png"), sim.segs, want, 210, 297, 2); err != nil {
		t.Fatal(err)
	}
	if err := writeJSON(filepath.Join(out, "segments.json"), sim.segs); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(out, "drawing.png")); err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(sim.segs)
	if len(b) < 100 {
		t.Fatalf("segments JSON too short: %d", len(b))
	}
	t.Logf("lines=%d g1=%d ink=%.1fmm deviation=%.4fmm outside=%d",
		gotLines, sim.g1Count, inkLength(sim.segs), dev, sim.outside)
}

func ptrRules(r engine.WritingRules) *engine.WritingRules { return &r }
var _ = fmt.Sprintf
var _ = strings.TrimSpace
