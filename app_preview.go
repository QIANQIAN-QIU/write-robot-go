package main

import (
	"unicode/utf8"
	"fmt"
	"strings"

	"github.com/QIANQIAN-QIU/writerobot-core/engine"
)

// layoutBundle is the shared result of one layout pass (lined or table mode).
type layoutBundle struct {
	mode     string // "lined" | "table"
	tmpl     engine.PaperTemplate
	chars    []engine.ProcessedChar // global multi-page mm
	table    *engine.TableTemplateData
	pageStep   float64 // global y offset per page
	rows       [][4]float64
	origStarts []int // rune offset in a.text for each global row (all pages)
}

// buildLayoutLocked performs the single layout pass used by preview and G-code.
func (a *App) buildLayoutLocked() layoutBundle {
	tmpl := a.template
	if tmpl.PageCount < 1 {
		tmpl.PageCount = 1
	}
	engine.NormalizeTableTemplate(&tmpl)
	params := a.settings.WriteParams
	fontSize := params.FontSize

	if engine.IsTablePaper(&tmpl) {
		td, ok := engine.TableDataFromMap(tmpl.TableData)
		if !ok {
			td, _ = engine.TableDataFromCustomLines(tmpl.CustomLinesData)
		}
		if td != nil {
			lines := engine.TableTextLines(a.text, td, tmpl.PageCount)
			origStarts := make([]int, len(lines))
			off := 0
			for i, ln := range lines {
				origStarts[i] = off
				off += utf8.RuneCountInString(ln) + 1
			}
			chars := engine.ComputeTableLayout(engine.TableLayoutInput{
				Table: td, Lines: lines, Font: a.font, FontSize: fontSize,
				Params: params, FontMix: a.fontMixEntries, Seed: a.refreshSeed,
				VAlign: a.settings.VerticalAlignment,
				TiltMin: params.TiltAngleMin, TiltMax: params.TiltAngleMax,
				Punct: params.PunctSettings.Rules,
			})
			return layoutBundle{
				mode: "table", tmpl: tmpl, chars: chars, table: td,
				pageStep:   td.TotalHeight() + 10.0,
				rows:       engine.BuildRowDefs(&tmpl, fontSize),
				origStarts: origStarts,
			}
		}
	}

	linedTmpl, chars, wi := a.linedLayoutLocked()
	return layoutBundle{
		mode: "lined", tmpl: linedTmpl, chars: chars,
		pageStep: linedTmpl.PaperHeight + 10.0,
		rows:     wi.single, origStarts: wi.origStarts,
	}
}

// pageChars returns characters of one page with segments in page-local paper mm.
func pageCharsLocal(chars []engine.ProcessedChar, pageIdx int, pageStep float64) []engine.ProcessedChar {
	dy := float64(pageIdx) * pageStep
	var out []engine.ProcessedChar
	for _, c := range chars {
		if c.PageIdx != pageIdx {
			continue
		}
		cp := c
		cp.Y -= dy
		segs := make([]engine.Segment, 0, len(c.Segments))
		for _, s := range c.Segments {
			s.Y1 -= dy
			s.Y2 -= dy
			segs = append(segs, s)
		}
		cp.Segments = segs
		if c.HasBBox {
			cp.BBox[1] -= dy
			cp.BBox[3] -= dy
		}
		out = append(out, cp)
	}
	return out
}

// previewLocked returns page-local screen coordinates (paper frame, no axis inversion).
func (a *App) previewLocked(pageIdx int) PreviewResult {
	b := a.buildLayoutLocked()
	pageCount := b.tmpl.PageCount
	if pageCount < 1 {
		pageCount = 1
	}
	if pageIdx < 0 {
		pageIdx = 0
	}
	if pageIdx >= pageCount {
		pageIdx = pageCount - 1
	}
	res := PreviewResult{
		Mode: b.mode, PaperWidth: b.tmpl.PaperWidth, PaperHeight: b.tmpl.PaperHeight,
		TemplateLines: b.tmpl.Lines, Text: a.text,
		LineCount: len(b.rows), RowsPerPage: len(b.rows), PageCount: pageCount, RowDefs: b.rows,
		TableData: b.table,
	}
	// origStarts has one entry per actual physical row across all pages; the
	// last page may be partially filled, so never pad with zero offsets.
	for li := 0; li < len(b.origStarts) && len(b.rows) > 0; li++ {
		local := li % len(b.rows)
		row := b.rows[local]
		res.RowStarts = append(res.RowStarts, PreviewRowStart{
			Line: li, PageIdx: li / len(b.rows), LocalLine: local,
			Offset: b.origStarts[li], X: row[2], Y: (row[0] + row[1]) / 2,
		})
	}
	if len(b.tmpl.CustomLinesData) > 0 {
		res.CustomLines = engine.CustomLinesFromRaw(b.tmpl.CustomLinesData)
	}
	chars := pageCharsLocal(b.chars, pageIdx, b.pageStep)
	for _, ch := range chars {
		res.Chars = append(res.Chars, PreviewChar{
			Char: ch.Char, Index: ch.CharIndex, X: ch.X, Y: ch.Y,
			Width: ch.CharWidth, Line: ch.LineIdx, Type: ch.CharType,
		})
	}
	minX, minY, maxX, maxY := 1e18, 1e18, -1e18, -1e18
	for _, ch := range chars {
		switch ch.CharType {
		case "char", "space", "tab":
			res.CharCount++
		}
		if ch.CharType != "char" {
			continue
		}
		res.VisibleChars++
		for _, s := range ch.Segments {
			if s.Draw == 0 {
				continue // pen-up travel markers are not ink
			}
			res.Segments = append(res.Segments, s)
			for _, pt := range [][2]float64{{s.X1, s.Y1}, {s.X2, s.Y2}} {
				if pt[0] < minX {
					minX = pt[0]
				}
				if pt[0] > maxX {
					maxX = pt[0]
				}
				if pt[1] < minY {
					minY = pt[1]
				}
				if pt[1] > maxY {
					maxY = pt[1]
				}
			}
		}
	}
	if minX < 1e17 {
		res.Bounds = [4]float64{minX, minY, maxX, maxY}
	}
	return res
}

// GeneratePreview returns layout geometry for a specific page (0-based).
func (a *App) GeneratePreview(pageIdx int) PreviewResult {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.previewLocked(pageIdx)
}

// generateGCodeLocked builds machine G-code for one page and verifies it against preview.
func (a *App) generateGCodeLocked(pageIdx, startChar, endChar int) (GCodeResult, error) {
	if a.font == nil {
		return GCodeResult{}, fmt.Errorf("请先加载字体")
	}
	b := a.buildLayoutLocked()
	pageCount := b.tmpl.PageCount
	if pageCount < 1 {
		pageCount = 1
	}
	if pageIdx < 0 {
		pageIdx = 0
	}
	if pageIdx >= pageCount {
		pageIdx = pageCount - 1
	}
	params := a.settings.WriteParams
	axis := a.settings.Axis
	tmpl := b.tmpl
	doRotate := params.Rotate180 || params.RotateOddPages || params.RotateEvenPages

	var machine []engine.ProcessedChar
	if b.mode == "table" && b.table != nil {
		machine = engine.TableMachineData(b.chars, b.table, pageIdx, &axis)
	} else {
		// Shift page to paper frame and apply axis mapping, matching Pipeline.GetMachineData.
		dy := float64(pageIdx) * (tmpl.PaperHeight + 10.0)
		for _, c := range b.chars {
			if c.PageIdx != pageIdx {
				continue
			}
			cp := c
			cp.Y -= dy
			segs := make([]engine.Segment, len(c.Segments))
			for i, s := range c.Segments {
				s.Y1 -= dy
				s.Y2 -= dy
				segs[i] = s
			}
			cp.Segments = segs
			cp.X, cp.Y = engine.MapPoint(cp.X, cp.Y, axis)
			for i := range segs {
				segs[i].X1, segs[i].Y1 = engine.MapPoint(segs[i].X1, segs[i].Y1, axis)
				segs[i].X2, segs[i].Y2 = engine.MapPoint(segs[i].X2, segs[i].Y2, axis)
			}
			cp.Segments = segs
			machine = append(machine, cp)
		}
	}
	fontName := a.font.Name
	lines := engine.GenerateGCode(machine, params, &tmpl, &axis, &pageIdx, startChar, endChar, doRotate, fontName)
	a.lastGCode = lines

	// Screen preview segments in page-local paper mm.
	pageChars := pageCharsLocal(b.chars, pageIdx, b.pageStep)
	var previewSegs []engine.Segment
	for _, ch := range pageChars {
		if ch.CharType != "char" {
			continue
		}
		for _, s := range ch.Segments {
			if s.Draw != 0 {
				previewSegs = append(previewSegs, s)
			}
		}
	}
	if engine.ShouldRotatePage(pageIdx, params.RotateMode, params.Rotate180, params.RotateOddPages, params.RotateEvenPages) {
		previewSegs = engine.RotateSegments(previewSegs, tmpl.PaperWidth/2, tmpl.PaperHeight/2)
	}

	trace := engine.Simulate(lines, params.PenUpZ, params.PenDownZ)
	paperTrace := engine.RemapToPaper(trace, axis)
	dev := engine.MaxDeviation(previewSegs, paperTrace.Draw)
	outside := engine.PointsOutside(paperTrace.Points, tmpl.PaperWidth, tmpl.PaperHeight)
	return GCodeResult{
		GCode: strings.Join(lines, "\n"), LineCount: len(lines),
		InkLength: trace.InkLength(), Lifts: trace.Lifts,
		OutsideCount: len(outside), MaxDeviation: dev,
		InkSegments: paperTrace.Draw, Bounds: paperTrace.Bounds(),
	}, nil
}

// GenerateGCode produces machine G-code for the given page and verifies it via simulator.
func (a *App) GenerateGCode(pageIdx int) (GCodeResult, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.generateGCodeLocked(pageIdx, 0, -1)
}

// GenerateGCodeRange produces G-code for a [startChar, endChar) character range.
func (a *App) GenerateGCodeRange(pageIdx, startChar, endChar int) (GCodeResult, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.generateGCodeLocked(pageIdx, startChar, endChar)
}

// SaveGCode writes the generated program to a file.
func (a *App) SaveGCode(path string) error {
	a.mu.Lock()
	lines := append([]string(nil), a.lastGCode...)
	a.mu.Unlock()
	if len(lines) == 0 {
		return fmt.Errorf("尚无 G-code，请先生成")
	}
	return writeFileString(path, strings.Join(lines, "\n")+"\n")
}
