// Command verify renders a .gfont through the Go engine and emits G-code,
// allowing byte-for-byte parity checks against the original Python pipeline.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"strings"

	"github.com/QIANQIAN-QIU/writerobot-core/engine"
)

func main() {
	fontPath := flag.String("font", "", "path to .gfont")
	text := flag.String("text", "写字机器人", "text to lay out")
	lineSpacing := flag.Float64("spacing", 10, "row spacing in mm")
	pageHeight := flag.Float64("height", 297, "paper height in mm")
	pageWidth := flag.Float64("width", 210, "paper width in mm")
	rows := flag.Int("rows", 20, "number of rows")
	fontSize := flag.Float64("font-size", 10, "glyph size in mm")
	axisUp := flag.String("axis-up", "Y+", "machine up axis")
	axisRight := flag.String("axis-right", "X+", "machine right axis")
	refresh := flag.Int("refresh", 0, "refresh seed")
	rotate := flag.Int("rotate", 0, "rotate mode 0..3")
	pathMode := flag.String("path-mode", "bow", "bow / zigzag / smart")
	out := flag.String("out", "", "write G-code to file")
	showSegments := flag.Bool("segments", false, "print layout summary")
	segmentsJSON := flag.String("segments-json", "", "write expected paper-frame segments JSON for serialsim")
	flag.Parse()
	if *fontPath == "" {
		fmt.Fprintln(os.Stderr, "missing -font")
		os.Exit(2)
	}
	fd, err := engine.LoadFont(*fontPath)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	// Same contract as LayoutService._build_row_defs: rows live BETWEEN adjacent lines.
	var hLines []float64
	for i := 0; i < *rows; i++ {
		y := 20.0 + float64(i)**lineSpacing
		if y > *pageHeight-20 {
			break
		}
		hLines = append(hLines, y)
	}
	var rowDefs [][4]float64
	for i := 0; i+1 < len(hLines); i++ {
		rowDefs = append(rowDefs, [4]float64{hLines[i], hLines[i+1], 25.0, *pageWidth - 25.0})
	}
	params := engine.DefaultWriteParams()
	params.FontSize = *fontSize
	params.RotateMode = *rotate
	params.Rotate180 = *rotate == 1
	params.RotateOddPages = *rotate == 2
	params.RotateEvenPages = *rotate == 3
	params.Layout.PathMode = *pathMode
	p := engine.NewPipeline()
	p.Font = fd
	p.Rules = ptrRules(params.ToWritingRules(rowDefs, *pageHeight, len(rowDefs)))
	p.RefreshSeed = *refresh
	p.Axis = engine.AxisConfig{Up: *axisUp, Right: *axisRight}
	p.HasAxis = true
	p.ComputePositions(*text)
	idx := 0
	machine := p.GetMachineData(&idx)
	tmpl := engine.LinedPaper(*lineSpacing, *pageWidth, *pageHeight, 0)
	doRotate := params.Rotate180 || params.RotateOddPages || params.RotateEvenPages
	gcode := engine.GenerateGCode(machine, params, &tmpl, &p.Axis, &idx, 0, -1, doRotate, fd.Name)
	content := strings.Join(gcode, "\n") + "\n"
	if *out != "" {
		if err := os.WriteFile(*out, []byte(content), 0644); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
	} else {
		fmt.Print(content)
	}
	if *segmentsJSON != "" {
		type seg struct {
			X1, Y1, X2, Y2, Draw float64
		}
		var outSegs []seg
		for _, c := range machine {
			for _, s := range c.Segments {
				if s.Draw == 0 {
					continue
				}
				x1, y1 := engine.MapPoint(s.X1, s.Y1, p.Axis)
				x2, y2 := engine.MapPoint(s.X2, s.Y2, p.Axis)
				outSegs = append(outSegs, seg{x1, y1, x2, y2, s.Draw})
			}
		}
		b, err := json.Marshal(outSegs)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		if err := os.WriteFile(*segmentsJSON, b, 0644); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
	}
	if *showSegments {
		segCount := 0
		for _, c := range machine {
			segCount += len(c.Segments)
		}
		fmt.Fprintf(os.Stderr, "chars=%d segments=%d gcode_lines=%d font=%s em=%.1f\n",
			len(machine), segCount, len(gcode), fd.Name, fd.EmSize)
	}
}

func ptrRules(r engine.WritingRules) *engine.WritingRules { return &r }
