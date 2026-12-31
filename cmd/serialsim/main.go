// Command serialsim is a GRBL-compatible serial/TCP simulator that receives
// every line sent by WriteRobotGo, answers "ok" for flow control, replays the
// pen trajectory onto a virtual sheet, and renders a PNG for verification.
package main

import (
	"bufio"
	"encoding/json"
	"flag"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"net"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/QIANQIAN-QIU/writerobot-core/engine"
)

type Segment struct {
	X1   float64 `json:"x1"`
	Y1   float64 `json:"y1"`
	X2   float64 `json:"x2"`
	Y2   float64 `json:"y2"`
	Draw float64 `json:"draw"`
}

type Sim struct {
	penDownZ, penUpZ  float64
	axis              engine.AxisConfig
	paperW, paperH    float64
	pos               [3]float64
	relative          bool
	penDown           bool
	lines             []string
	segs              []Segment
	outside           int
	g0Count, g1Count  int
}

var (
	reXYZ = regexp.MustCompile(`([XYZ])([-+]?\d*\.?\d+)`)
	reG   = regexp.MustCompile(`G(\d+)`)
)

func NewSim(penDownZ, penUpZ, paperW, paperH float64, axis engine.AxisConfig) *Sim {
	return &Sim{
		penDownZ: penDownZ, penUpZ: penUpZ,
		paperW: paperW, paperH: paperH, axis: axis,
	}
}

func (s *Sim) paperPoint(mx, my float64) (float64, float64) {
	return engine.MapPoint(mx, my, s.axis)
}

func (s *Sim) Feed(line string) (reply string) {
	raw := strings.TrimSpace(line)
	if raw == "" {
		return "ok"
	}
	s.lines = append(s.lines, raw)
	up := strings.ToUpper(raw)
	if i := strings.IndexByte(up, ';'); i >= 0 {
		up = strings.TrimSpace(up[:i])
	}
	if up == "" {
		return "ok"
	}
	if up == "?" {
		px, py := s.paperPoint(s.pos[0], s.pos[1])
		return fmt.Sprintf("<Idle|MPos:%.3f,%.3f,%.3f|Paper:%.3f,%.3f>", s.pos[0], s.pos[1], s.pos[2], px, py)
	}
	if strings.HasPrefix(up, "$") {
		return "ok"
	}
	gs := reG.FindAllStringSubmatch(up, -1)
	for _, m := range gs {
		switch m[1] {
		case "20":
			return "error:20" // inches unsupported
		case "21":
			return "ok"
		case "90":
			s.relative = false
		case "91":
			s.relative = true
		case "92":
			for _, p := range reXYZ.FindAllStringSubmatch(up, -1) {
				v, _ := strconv.ParseFloat(p[2], 64)
				switch p[1] {
				case "X":
					s.pos[0] = v
				case "Y":
					s.pos[1] = v
				case "Z":
					s.pos[2] = v
				}
			}
			return "ok"
		case "28":
			s.moveTo(0, 0, 0, false)
			return "ok"
		}
	}
	isG0, isG1 := strings.HasPrefix(up, "G0"), strings.HasPrefix(up, "G1")
	if !isG0 && !isG1 {
		return "ok"
	}
	if isG0 {
		s.g0Count++
	} else {
		s.g1Count++
	}
	prevX, prevY, prevZ := s.pos[0], s.pos[1], s.pos[2]
	hasZ := false
	for _, p := range reXYZ.FindAllStringSubmatch(up, -1) {
		v, err := strconv.ParseFloat(p[2], 64)
		if err != nil {
			continue
		}
		if s.relative {
			v = s.pos[idxAxis(p[1])] + v
		}
		s.pos[idxAxis(p[1])] = v
		if p[1] == "Z" {
			hasZ = true
		}
	}
	if hasZ {
		s.penDown = math.Abs(s.pos[2]-s.penDownZ) < math.Abs(s.pos[2]-s.penUpZ)
	}
	if (math.Abs(s.pos[0]-prevX) > 1e-6 || math.Abs(s.pos[1]-prevY) > 1e-6) && s.penDown {
		px1, py1 := s.paperPoint(prevX, prevY)
		px2, py2 := s.paperPoint(s.pos[0], s.pos[1])
		s.segs = append(s.segs, Segment{X1: px1, Y1: py1, X2: px2, Y2: py2, Draw: 1})
		for _, pt := range [][2]float64{{px1, py1}, {px2, py2}} {
			if pt[0] < -0.01 || pt[0] > s.paperW+0.01 || pt[1] < -0.01 || pt[1] > s.paperH+0.01 {
				s.outside++
			}
		}
	}
	_ = prevZ
	return "ok"
}

func (s *Sim) moveTo(x, y, z float64, penDown bool) {
	prevX, prevY := s.pos[0], s.pos[1]
	s.pos = [3]float64{x, y, z}
	s.penDown = penDown
	if penDown && (math.Abs(x-prevX) > 1e-6 || math.Abs(y-prevY) > 1e-6) {
		px1, py1 := s.paperPoint(prevX, prevY)
		px2, py2 := s.paperPoint(x, y)
		s.segs = append(s.segs, Segment{X1: px1, Y1: py1, X2: px2, Y2: py2, Draw: 1})
	}
}

func idxAxis(a string) int {
	switch a {
	case "X":
		return 0
	case "Y":
		return 1
	default:
		return 2
	}
}

func pointSegDist(px, py float64, s Segment) float64 {
	dx, dy := s.X2-s.X1, s.Y2-s.Y1
	l2 := dx*dx + dy*dy
	if l2 < 1e-12 {
		return math.Hypot(px-s.X1, py-s.Y1)
	}
	t := ((px-s.X1)*dx + (py-s.Y1)*dy) / l2
	if t < 0 {
		t = 0
	} else if t > 1 {
		t = 1
	}
	return math.Hypot(px-(s.X1+t*dx), py-(s.Y1+t*dy))
}

func maxDeviation(got, want []Segment) float64 {
	if len(got) == 0 || len(want) == 0 {
		return math.Inf(1)
	}
	maxD := 0.0
	measure := func(a, b []Segment) {
		for _, s := range a {
			length := math.Hypot(s.X2-s.X1, s.Y2-s.Y1)
			steps := int(math.Ceil(length / 0.5))
			if steps < 1 {
				steps = 1
			}
			for i := 0; i <= steps; i++ {
				t := float64(i) / float64(steps)
				px, py := s.X1+t*(s.X2-s.X1), s.Y1+t*(s.Y2-s.Y1)
				best := math.Inf(1)
				for _, w := range b {
					if d := pointSegDist(px, py, w); d < best {
						best = d
					}
				}
				if best > maxD {
					maxD = best
				}
			}
		}
	}
	measure(got, want)
	measure(want, got)
	return maxD
}

func inkLength(segs []Segment) float64 {
	total := 0.0
	for _, s := range segs {
		total += math.Hypot(s.X2-s.X1, s.Y2-s.Y1)
	}
	return total
}

func bounds(segs []Segment) (float64, float64, float64, float64) {
	if len(segs) == 0 {
		return 0, 0, 0, 0
	}
	minX, minY, maxX, maxY := math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
	for _, s := range segs {
		for _, p := range [][2]float64{{s.X1, s.Y1}, {s.X2, s.Y2}} {
			if p[0] < minX { minX = p[0] }
			if p[0] > maxX { maxX = p[0] }
			if p[1] < minY { minY = p[1] }
			if p[1] > maxY { maxY = p[1] }
		}
	}
	return minX, minY, maxX, maxY
}

func drawLine(img *image.RGBA, x1, y1, x2, y2 float64, c color.RGBA, radius int) {
	dx := x2 - x1
	dy := y2 - y1
	steps := int(math.Ceil(math.Max(math.Abs(dx), math.Abs(dy))))
	if steps < 1 {
		steps = 1
	}
	for i := 0; i <= steps; i++ {
		t := float64(i) / float64(steps)
		cx, cy := int(math.Round(x1+t*dx)), int(math.Round(y1+t*dy))
		for oy := -radius; oy <= radius; oy++ {
			for ox := -radius; ox <= radius; ox++ {
				px, py := cx+ox, cy+oy
				if px >= 0 && px < img.Bounds().Dx() && py >= 0 && py < img.Bounds().Dy() {
					img.Set(px, py, c)
				}
			}
		}
	}
}

func renderPNG(path string, got, want []Segment, paperW, paperH float64, ppm float64) error {
	w, h := int(math.Round(paperW*ppm)), int(math.Round(paperH*ppm))
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	white := color.RGBA{255, 255, 255, 255}
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.Set(x, y, white)
		}
	}
	grid := color.RGBA{228, 233, 240, 255}
	for mm := 10.0; mm < paperW; mm += 10 {
		x := int(math.Round(mm * ppm))
		drawLine(img, float64(x), 0, float64(x), float64(h), grid, 0)
	}
	for mm := 10.0; mm < paperH; mm += 10 {
		y := int(math.Round(mm * ppm))
		drawLine(img, 0, float64(y), float64(w), float64(y), grid, 0)
	}
	// Expected preview in red (thin), received ink in black (thick).
	red := color.RGBA{239, 68, 68, 140}
	black := color.RGBA{20, 20, 20, 255}
	for _, s := range want {
		drawLine(img, s.X1*ppm, s.Y1*ppm, s.X2*ppm, s.Y2*ppm, red, 0)
	}
	for _, s := range got {
		drawLine(img, s.X1*ppm, s.Y1*ppm, s.X2*ppm, s.Y2*ppm, black, 1)
	}
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	return png.Encode(f, img)
}

func writeJSON(path string, v interface{}) error {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, b, 0644)
}

func main() {
	addr := flag.String("addr", "127.0.0.1:2323", "TCP listen address for the virtual GRBL device")
	com := flag.String("com", "", "optional real/virtual COM port to listen on instead of TCP")
	gcode := flag.String("gcode", "", "offline mode: read G-code lines from this file")
	out := flag.String("out", "./sim_output", "output directory for received data, PNG and report")
	expected := flag.String("expected", "", "expected preview segments JSON (paper mm, red overlay)")
	penDown := flag.Float64("pen-down", 5.0, "pen-down Z (larger than pen-up in this app)")
	penUp := flag.Float64("pen-up", 0.0, "pen-up Z")
	axisUp := flag.String("axis-up", "Y+", "axis up mapping")
	axisRight := flag.String("axis-right", "X+", "axis right mapping")
	paperW := flag.Float64("paper-w", 210, "paper width mm")
	paperH := flag.Float64("paper-h", 297, "paper height mm")
	ppm := flag.Float64("ppm", 4, "PNG pixels per mm")
	keep := flag.Bool("keep", false, "keep accepting connections after the first client disconnects")
	flag.Parse()

	sim := NewSim(*penDown, *penUp, *paperW, *paperH, engine.AxisConfig{Up: *axisUp, Right: *axisRight})
	var want []Segment
	if *expected != "" {
		b, err := os.ReadFile(*expected)
		if err != nil {
			fmt.Fprintln(os.Stderr, "read expected error:", err)
			os.Exit(1)
		}
		if err := json.Unmarshal(b, &want); err != nil {
			fmt.Fprintln(os.Stderr, "parse expected error:", err)
			os.Exit(1)
		}
	}

	if *gcode != "" {
		f, err := os.Open(*gcode)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		sc := bufio.NewScanner(f)
		for sc.Scan() {
			sim.Feed(sc.Text())
		}
		_ = f.Close()
	} else if *com != "" {
		conn, err := engine.OpenSerial(*com, 115200)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		sc := bufio.NewScanner(conn)
		for sc.Scan() {
			line := sc.Text()
			reply := sim.Feed(line)
			_, _ = conn.Write([]byte(reply + "\n"))
		}
		_ = conn.Close()
	} else {
		ln, err := net.Listen("tcp", *addr)
		if err != nil {
			fmt.Fprintln(os.Stderr, "listen error:", err)
			os.Exit(1)
		}
		fmt.Printf("GRBL模拟器已启动: %s（软件中连接 tcp://%s）\n", *addr, *addr)
		for {
			conn, err := ln.Accept()
			if err != nil {
				fmt.Fprintln(os.Stderr, "accept error:", err)
				break
			}
			fmt.Println("客户端已连接:", conn.RemoteAddr())
			_, _ = conn.Write([]byte("Grbl 1.1h ['$' for help]\r\n"))
			sc := bufio.NewScanner(conn)
			for sc.Scan() {
				line := sc.Text()
				reply := sim.Feed(line)
				if _, err := conn.Write([]byte(reply + "\n")); err != nil {
					break
				}
			}
			_ = conn.Close()
			fmt.Println("客户端已断开，共接收", len(sim.lines), "行")
			if !*keep {
				break
			}
		}
		_ = ln.Close()
	}

	if err := os.MkdirAll(*out, 0755); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	_ = os.WriteFile(filepath.Join(*out, "received.nc"), []byte(strings.Join(sim.lines, "\n")+"\n"), 0644)
	_ = writeJSON(filepath.Join(*out, "segments.json"), sim.segs)
	_ = renderPNG(filepath.Join(*out, "drawing.png"), sim.segs, want, *paperW, *paperH, *ppm)

	dev := math.Inf(1)
	if len(want) > 0 {
		dev = maxDeviation(sim.segs, want)
	}
	minX, minY, maxX, maxY := bounds(sim.segs)
	verdict := "PASS"
	if sim.outside > 0 || (len(want) > 0 && dev > 0.01) {
		verdict = "FAIL"
	}
	report := fmt.Sprintf(`WriteRobotGo 串口模拟器检验报告 (%s)
接收行数: %d
G0 抬笔行: %d | G1 落笔行: %d
落笔笔画段: %d | 墨迹长度: %.2f mm
纸面坐标范围: X %.2f..%.2f  Y %.2f..%.2f
超出纸面点数: %d
与预览最大偏差: %s mm
结论: %s
`, time.Now().Format("2006-01-02 15:04:05"), len(sim.lines), sim.g0Count, sim.g1Count,
		len(sim.segs), inkLength(sim.segs), minX, maxX, minY, maxY, sim.outside,
		func() string {
			if math.IsInf(dev, 1) {
				return "未提供预览"
			}
			return fmt.Sprintf("%.4f", dev)
		}(), verdict)
	_ = os.WriteFile(filepath.Join(*out, "report.txt"), []byte(report), 0644)
	fmt.Print(report)
	fmt.Println("输出目录:", *out)
}
