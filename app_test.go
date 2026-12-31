package main

import (
	"bufio"
	"math"
	"net"
	"sync"
	"time"
	"unicode/utf8"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/QIANQIAN-QIU/writerobot-core/engine"
)

func newTestApp(t *testing.T) *App {
	t.Helper()
	tmp := t.TempDir()
	t.Setenv("WR_APP_DIR", tmp)
	t.Setenv("APPDATA", tmp)
	t.Setenv("USERPROFILE", tmp)
	t.Setenv("HOME", tmp)
	// Seed one font into the portable <app>/font folder for tests.
	src := os.Getenv("WR_TEST_FONT")
	if src == "" {
		src, _ = filepath.Abs(filepath.Join("..", "gfont", "blood8_kvenjoy_blood8.gfont"))
	}
	if src != "" {
		_ = os.MkdirAll(engine.FontsDir(), 0755)
		if data, err := os.ReadFile(src); err == nil {
			_ = os.WriteFile(filepath.Join(engine.FontsDir(), filepath.Base(src)), data, 0644)
		}
	}
	a := NewApp()
	if a.store != nil {
		t.Cleanup(func() { _ = a.store.Close() })
	}
	return a
}

func TestAppLinedFlowAndTemplates(t *testing.T) {
	a := newTestApp(t)
	if a.font == nil {
		t.Fatal("expected a font to be loaded from repo gfont dir")
	}
	// Default template = 横线本 10mm -> 26 lines -> 25 rows between lines.
	pv := a.SetText("写字机器人")
	if pv.Mode != "lined" {
		t.Fatalf("mode = %s", pv.Mode)
	}
	if len(pv.RowDefs) != 25 || pv.RowDefs[0][0] != 20 || pv.RowDefs[0][1] != 30 {
		t.Fatalf("row_defs wrong: %v", pv.RowDefs[:2])
	}
	g, err := a.GenerateGCode(0)
	if err != nil {
		t.Fatal(err)
	}
	if g.LineCount < 50 || !strings.Contains(g.GCode, "G1 X") || !strings.Contains(g.GCode, "M2") {
		t.Fatalf("gcode suspicious: lines=%d", g.LineCount)
	}
	if g.OutsideCount != 0 || g.MaxDeviation > 0.01 {
		t.Fatalf("simulation check failed: outside=%d dev=%f", g.OutsideCount, g.MaxDeviation)
	}
	// Create a 10-row lined template and apply it.
	list, err := a.CreateLinedTemplate("测试横线", 210, 297, 20, 20, 25, 25, 10, 0)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, tpl := range list {
		if tpl.Name == "测试横线" {
			found = true
			if len(tpl.Lines) != 11 {
				t.Fatalf("expected 11 lines for 10 rows, got %d", len(tpl.Lines))
			}
		}
	}
	if !found {
		t.Fatal("new template not listed")
	}
	pv, err = a.SetTemplate("测试横线")
	if err != nil {
		t.Fatal(err)
	}
	if len(pv.RowDefs) != 10 {
		t.Fatalf("expected 10 rows, got %d", len(pv.RowDefs))
	}
}

func TestAppTableTemplateFlow(t *testing.T) {
	a := newTestApp(t)
	td := engine.DefaultTableTemplateData()
	td.Rows = []float64{20, 20, 20}
	td.Cols = []float64{60, 60}
	td.MergeCells(0, 0, 1, 2)
	if _, err := a.SaveTableTemplate("测试表格", td, 210, 297, 20, 20, 25, 25); err != nil {
		t.Fatal(err)
	}
	pv, err := a.SetTemplate("测试表格")
	if err != nil {
		t.Fatal(err)
	}
	if pv.Mode != "table" || pv.TableData == nil || len(pv.CustomLines) == 0 {
		t.Fatalf("table preview wrong: mode=%s td=%v custom=%d", pv.Mode, pv.TableData != nil, len(pv.CustomLines))
	}
	pv = a.SetText("标题\n字A\t字B\n字C\t字D")
	if pv.Mode != "table" || pv.VisibleChars == 0 {
		t.Fatalf("table text layout failed: mode=%s chars=%d", pv.Mode, pv.VisibleChars)
	}
	if len(pv.Segments) == 0 {
		t.Fatal("table preview has no segments")
	}
	g, err := a.GenerateGCode(0)
	if err != nil {
		t.Fatal(err)
	}
	if g.LineCount < 10 || g.InkLength <= 0 || g.MaxDeviation > 0.01 {
		t.Fatalf("table gcode/simulation failed: lines=%d ink=%.2f dev=%.4f", g.LineCount, g.InkLength, g.MaxDeviation)
	}
}

func TestAppCustomTemplateFlow(t *testing.T) {
	a := newTestApp(t)
	lines := []engine.CustomLine{
		{LineType: "horizontal", Writable: false, StartX: 25, StartY: 20, EndX: 185, EndY: 20, Style: "solid"},
		{LineType: "horizontal", Writable: true, StartX: 25, StartY: 40, EndX: 185, EndY: 40, Style: "solid"},
		{LineType: "horizontal", Writable: true, StartX: 25, StartY: 55, EndX: 100, EndY: 55, Style: "solid"},
		{LineType: "vertical", Writable: false, StartX: 100, StartY: 55, EndX: 100, EndY: 70, Style: "solid"},
	}
	if _, err := a.SaveCustomTemplate("测试自绘", lines, 210, 297, 20, 20, 25, 25); err != nil {
		t.Fatal(err)
	}
	pv, err := a.SetTemplate("测试自绘")
	if err != nil {
		t.Fatal(err)
	}
	// Rows: [20-40], [40-55] and split not needed for first two -> 2 rows; actually 3 hlines => 2 rows.
	if pv.Mode != "lined" || len(pv.RowDefs) != 2 {
		t.Fatalf("custom rows wrong: mode=%s rows=%d", pv.Mode, len(pv.RowDefs))
	}
	// Validation: no writable horizontal line must fail.
	if _, err := a.SaveCustomTemplate("非法", []engine.CustomLine{{LineType: "horizontal", Writable: false, StartX: 0, StartY: 0, EndX: 10, EndY: 0}}, 210, 297, 20, 20, 25, 25); err == nil {
		t.Fatal("expected error for template without writable line")
	}
}

func TestAppFontMixAdjustMissingPresetsFiles(t *testing.T) {
	a := newTestApp(t)
	// Font mix: add a second available font.
	fonts := a.ScanFonts("")
	if len(fonts) < 2 {
		t.Skip("need at least two gfont files for mix test")
	}
	mix := []engine.FontMixConfig{
		{FontName: fonts[0].Name, FontPath: fonts[0].Path, Ratio: 60},
		{FontName: fonts[1].Name, FontPath: fonts[1].Path, Ratio: 40, IndividualSize: 8},
	}
	if _, err := a.SetFontMix(mix); err != nil {
		t.Fatal(err)
	}
	if len(a.settings.FontMix) != 2 {
		t.Fatalf("font mix not stored")
	}
	// Character adjustment persisted to font.json.
	a.SetText("写")
	a.SetCharAdjustment("写", &engine.CharAdjustment{Char: "写", Rotation: 5, OffsetX: 0.5, ScaleX: 1, ScaleY: 1})
	if _, err := os.Stat(a.charAdjustPath()); err != nil {
		t.Fatalf("font.json not written: %v", err)
	}
	if got := a.GetCharAdjustments(); got["写"] == nil || got["写"].Rotation != 5 {
		t.Fatalf("adjustment not stored: %+v", got)
	}
	// Missing chars scan on a char absent from every font.
	miss := a.ScanMissingChars("写\U00020000")
	if len(miss) != 1 || miss[0].Char != "\U00020000" {
		t.Fatalf("missing scan wrong: %+v", miss)
	}
	// Presets.
	presets, err := a.SavePreset("测试预设")
	if err != nil {
		t.Fatal(err)
	}
	if len(presets) < 6 {
		t.Fatalf("preset not saved: %d", len(presets))
	}
	if _, err := a.ApplyPreset("快速书写"); err != nil {
		t.Fatal(err)
	}
	if a.settings.WriteParams.Speed != 2500 {
		t.Fatalf("preset apply speed = %d", a.settings.WriteParams.Speed)
	}
	// App settings.
	if err := a.SetAppSetting("auto_set_origin", true); err != nil || !a.settings.AutoSetOrigin {
		t.Fatalf("SetAppSetting failed: %v", err)
	}
	// File exports.
	dir := t.TempDir()
	nc := filepath.Join(dir, "out.nc")
	if err := a.ExportGCodeTo(nc, "marlin"); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(nc)
	if !strings.HasPrefix(string(data), "; Marlin GCode\nG28 ; Home all axes\n") {
		t.Fatalf("marlin export prefix wrong: %q", string(data[:40]))
	}
	wrd := filepath.Join(dir, "doc.wrd")
	if err := a.ExportDocument(wrd); err != nil {
		t.Fatal(err)
	}
	if _, err := a.OpenDocument(wrd); err != nil {
		t.Fatalf("open wrd: %v", err)
	}
	traj := filepath.Join(dir, "traj.json")
	if err := a.ExportTrajectoryJSON(traj); err != nil {
		t.Fatal(err)
	}
	logPath := filepath.Join(dir, "log.txt")
	if err := a.ExportLog(logPath); err != nil {
		t.Fatal(err)
	}
	// Settings roundtrip through INI.
	if err := a.SaveSettings(); err != nil {
		t.Fatal(err)
	}
	if _, err := a.ReloadSettings(); err != nil {
		t.Fatal(err)
	}
}

func TestAppSoftWrapAutoPagesAndSelectionMapping(t *testing.T) {
	a := newTestApp(t)
	// One long paragraph far wider than the 160mm writing row -> wraps across many rows/pages.
	long := strings.Repeat("写字机器人排版测试", 80)
	pv := a.SetText(long)
	if len(pv.RowDefs) != 25 {
		t.Fatalf("single-page rows = %d, want 25", len(pv.RowDefs))
	}
	if pv.PageCount <= 1 {
		t.Fatalf("expected wrapped text to grow pages, got %d", pv.PageCount)
	}
	totalVisible := 0
	for pg := 0; pg < pv.PageCount; pg++ {
		totalVisible += a.GeneratePreview(pg).VisibleChars
	}
	if totalVisible != len([]rune(long)) {
		t.Fatalf("wrapped layout dropped chars: visible=%d want=%d", totalVisible, len([]rune(long)))
	}
	g, err := a.GenerateGCode(0)
	if err != nil {
		t.Fatal(err)
	}
	if g.OutSideCheck() != 0 || g.MaxDeviation > 0.01 {
		t.Fatalf("wrapped page 0 check failed: out=%d dev=%f", g.OutsideCount, g.MaxDeviation)
	}
	// Selection mapping across a soft break: paragraph split into rows ABC | DEFG.
	wi := wrapInfo{
		rows: []string{"ABC", "DEFG"}, breaks: []string{"\n", ""},
		paraOfRow: []int{0, 0}, rowsPerPage: 2, pages: 1,
	}
	paras := []string{"ABCDEFG"}
	s, e := mapOffsetsToCharIndex([]rune("ABCDEFG"), paras, wi, 0, 3)
	if s != 0 || e != 4 {
		t.Fatalf("offset mapping start/end = %d/%d, want 0/4", s, e)
	}
	s, e = mapOffsetsToCharIndex([]rune("ABCDEFG"), paras, wi, 5, 7)
	if s != 6 || e != -1 {
		t.Fatalf("offset mapping tail = %d/%d, want 6/-1", s, e)
	}
	// Manual add-page then clear blank pages should shrink back.
	a.SetText("第一页")
	pv = a.SetPageCount(3)
	pv, err = a.ClearBlankPages()
	if err != nil {
		t.Fatal(err)
	}
	if pv.PageCount != 1 {
		t.Fatalf("clear blank pages left %d pages", pv.PageCount)
	}
	// Form feed: moves to next page.
	a.SetText("第一页")
	pv = a.InsertFormFeed()
	if pv.PageCount < 2 {
		t.Fatalf("form feed did not add page: %d", pv.PageCount)
	}
}

// OutSideCheck is a tiny helper for test readability.
func (g GCodeResult) OutSideCheck() int { return g.OutsideCount }

func TestAppWrappedCharIndicesMatchOriginalText(t *testing.T) {
	a := newTestApp(t)
	// 10mm ruled paper, 160mm row width -> ~16 CJK chars per row: forces soft wrap.
	text := strings.Repeat("发", 20) + "\n" + strings.Repeat("1", 20)
	pv := a.SetText(text)
	runes := []rune(text)
	seen := map[int]bool{}
	for _, c := range pv.Chars {
		if c.Type != "char" {
			continue
		}
		if c.Index < 0 || c.Index >= len(runes) {
			t.Fatalf("char %q index %d out of range [0,%d)", c.Char, c.Index, len(runes))
		}
		if string(runes[c.Index]) != c.Char {
			t.Fatalf("char %q at index %d does not match original text rune %q", c.Char, c.Index, runes[c.Index])
		}
		seen[c.Index] = true
	}
	// First char of the second wrapped row must start right after row 0's runes
	// (no synthetic newline counted in the original text).
	wi := a.wrapTextLocked(a.template, engine.BuildRowDefs(&a.template, a.settings.WriteParams.FontSize))
	wantRow1 := utf8.RuneCountInString(wi.rows[0])
	var row1First *PreviewChar
	for i := range pv.Chars {
		if pv.Chars[i].Line == 1 && pv.Chars[i].Type == "char" {
			row1First = &pv.Chars[i]
			break
		}
	}
	if row1First == nil || row1First.Index != wantRow1 {
		t.Fatalf("second row first char index = %v, want %d", row1First, wantRow1)
	}
	// First char after the hard newline must have index 21 (20 + 1).
	found := false
	for _, c := range pv.Chars {
		if c.Index == 21 {
			if c.Char != "1" {
				t.Fatalf("char at index 21 = %q, want '1'", c.Char)
			}
			found = true
		}
	}
	if !found {
		t.Fatal("no char at index 21")
	}
	if len(seen) != len(runes)-strings.Count(text, "\n") {
		t.Fatalf("covered %d runes, want %d", len(seen), len(runes)-strings.Count(text, "\n"))
	}
}

func TestAppMultiPageRowStartsMonotonic(t *testing.T) {
	a := newTestApp(t)
	long := strings.Repeat("写字机器人测试，", 300)
	pv := a.SetText(long)
	if pv.PageCount < 3 {
		t.Fatalf("expected >=3 pages, got %d", pv.PageCount)
	}
	for pg := 0; pg < pv.PageCount; pg++ {
		p := a.GeneratePreview(pg)
		if len(p.RowStarts) == 0 {
			t.Fatalf("page %d has no row_starts", pg)
		}
		prev := -1
		for _, rs := range p.RowStarts {
			if rs.Offset <= prev {
				t.Fatalf("page %d row %d offset %d not increasing (prev %d)", pg, rs.Line, rs.Offset, prev)
			}
			prev = rs.Offset
		}
	}
	// RowStarts is the global row list (same for every page); offsets must
	// start at 0 and end before the end of the document.
	global := a.GeneratePreview(0).RowStarts
	if global[0].Offset != 0 || global[len(global)-1].Offset >= len([]rune(long)) {
		t.Fatalf("global row offsets out of range: first=%d last=%d textLen=%d",
			global[0].Offset, global[len(global)-1].Offset, len([]rune(long)))
	}
	// Every char's index must lie inside its own row's [offset, nextOffset).
	p := a.GeneratePreview(1)
	starts := map[int]int{}
	for i, rs := range p.RowStarts {
		end := len([]rune(long))
		if i+1 < len(p.RowStarts) {
			end = p.RowStarts[i+1].Offset
		}
		starts[rs.Line] = end
	}
	for _, c := range p.Chars {
		if c.Type != "char" {
			continue
		}
		rowStart := -1
		for _, rs := range p.RowStarts {
			if rs.Line == c.Line {
				rowStart = rs.Offset
				break
			}
		}
		if c.Index < rowStart || c.Index >= starts[c.Line] {
			t.Fatalf("char %q idx=%d outside row %d range [%d,%d)", c.Char, c.Index, c.Line, rowStart, starts[c.Line])
		}
	}
}

func TestPortableFontImportAndDelete(t *testing.T) {
	a := newTestApp(t)
	root := t.TempDir()
	t.Setenv("WR_APP_DIR", root)
	_ = os.MkdirAll(engine.FontsDir(), 0755)
	for _, p := range []string{engine.SettingsPath(), engine.CharAdjustPath(), engine.StorePath(), engine.FontsDir()} {
		if !strings.HasPrefix(filepath.Clean(p), filepath.Clean(root)) {
			t.Fatalf("path %q escapes app dir %q", p, root)
		}
	}
	src, err := filepath.Abs(filepath.Join("..", "gfont", "淘宝_kvenjoy_1.gfont"))
	if err != nil {
		t.Skip(err)
	}
	if _, err := os.Stat(src); err != nil {
		t.Skip(err)
	}
	// Import from an arbitrary external path.
	_, err = a.LoadFont(src)
	if err != nil {
		t.Fatal(err)
	}
	dest := filepath.Join(engine.FontsDir(), filepath.Base(src))
	if _, err := os.Stat(dest); err != nil {
		t.Fatalf("font was not copied into <app>/font: %v", err)
	}
	if a.font == nil || !strings.Contains(a.font.Name, "淘宝") {
		t.Fatalf("imported font not active: %+v", a.font)
	}
	if _, err := os.Stat(engine.SettingsPath()); err != nil {
		t.Fatalf("settings.ini not written to app dir: %v", err)
	}
	// Delete the imported font.
	if _, err := a.DeleteFont(a.font.Name); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(dest); !os.IsNotExist(err) {
		t.Fatalf("font file still exists after delete: %v", err)
	}
	if a.font == nil || strings.Contains(a.font.Name, "淘宝") {
		t.Fatalf("active font not switched after delete: %+v", a.font)
	}
}

func TestAppPerCharSizeAndArbitraryRows(t *testing.T) {
	a := newTestApp(t)
	a.SetText("写字机器人")
	base := a.GeneratePreview(0)
	// Override the second character ('字') to a much larger size.
	_, err := a.SetCharSizes([]CharSizeEntry{{Offset: 1, Size: 18}})
	if err != nil {
		t.Fatal(err)
	}
	big := a.GeneratePreview(0)
	if len(base.Chars) < 3 || len(big.Chars) < 3 {
		t.Fatal("missing preview chars")
	}
	if big.Chars[1].Width <= base.Chars[1].Width*1.3 {
		t.Fatalf("per-char size did not enlarge glyph: base=%.2f big=%.2f", base.Chars[1].Width, big.Chars[1].Width)
	}
	if math.Abs(big.Chars[0].Width-base.Chars[0].Width) > 1e-6 {
		t.Fatalf("other chars changed: base=%.2f now=%.2f", base.Chars[0].Width, big.Chars[0].Width)
	}
	// Arbitrary row count: 7 writable rows -> 7 row definitions on page 0.
	pv, err := a.SetRowsPerPage(7)
	if err != nil {
		t.Fatal(err)
	}
	if len(pv.RowDefs) != 7 {
		t.Fatalf("row_defs = %d, want 7", len(pv.RowDefs))
	}
	if _, err := a.SetRowsPerPage(0); err == nil {
		t.Fatal("expected error for 0 rows")
	}
}

func TestAppSelectionAlignments(t *testing.T) {
	a := newTestApp(t)
	_, _ = a.SetRowsPerPage(5) // ~51mm row height, plenty of room for valign
	a.SetText("写字机器人")
	base := a.GeneratePreview(0)
	// Vertical alignment: top should move the first glyph upward.
	_, err := a.SetCharVAlign([]CharVAlignEntry{{Offset: 0, VAlign: 2}})
	if err != nil {
		t.Fatal(err)
	}
	top := a.GeneratePreview(0)
	if top.Chars[0].Y >= base.Chars[0].Y-0.5 {
		t.Fatalf("top valign did not lift glyph: base=%.2f top=%.2f", base.Chars[0].Y, top.Chars[0].Y)
	}
	_, _ = a.SetCharVAlign([]CharVAlignEntry{{Offset: 0, VAlign: 0}})
	bot := a.GeneratePreview(0)
	if bot.Chars[0].Y <= base.Chars[0].Y+0.5 {
		t.Fatalf("bottom valign did not lower glyph: base=%.2f bot=%.2f", base.Chars[0].Y, bot.Chars[0].Y)
	}
	_, _ = a.SetCharVAlign([]CharVAlignEntry{{Offset: 0, VAlign: 2}})
	// Distributed alignment: spread 5 chars across the full row width.
	_, err = a.SetDistributeRange(0, 5)
	if err != nil {
		t.Fatal(err)
	}
	dist := a.GeneratePreview(0)
	row := dist.RowDefs[0]
	last := dist.Chars[len(dist.Chars)-1]
	if last.X+last.Width < row[3]-2 {
		t.Fatalf("distribute did not reach row end: last=%.2f end=%.2f", last.X+last.Width, row[3])
	}
	// Per-physical-row horizontal alignment on a soft-wrapped paragraph.
	a.SetCharVAlign([]CharVAlignEntry{{Offset: 0, VAlign: -1}})
	a.SetDistributeRange(-1, -1)
	long := strings.Repeat("写", 30)
	pv := a.SetText(long)
	if len(pv.RowDefs) < 2 {
		t.Fatal("expected wrapped rows")
	}
	r0 := a.GeneratePreview(0)
	var row0Last, row1Last float64
	for _, c := range r0.Chars {
		if c.Line == 0 { row0Last = c.X }
		if c.Line == 1 { row1Last = c.X }
	}
	a.SetLineAlignment(1, 2) // right-align physical row 1
	r1 := a.GeneratePreview(0)
	var row1Right float64
	for _, c := range r1.Chars {
		if c.Line == 1 { row1Right = c.X }
	}
	if row1Right <= row1Last+1 {
		t.Fatalf("row 1 right-align had no effect: %.2f -> %.2f", row1Last, row1Right)
	}
	_ = row0Last
}

func TestPreviewRowStartsCaretMapping(t *testing.T) {
	a := newTestApp(t)
	if a.font == nil {
		t.Fatal("font missing")
	}
	text := "发送方发送方发顺丰答复发顺丰大"
	pv := a.SetText(text)
	totalRunes := utf8.RuneCountInString(text)
	if len(pv.RowStarts) < 2 {
		t.Fatalf("expected soft-wrapped rows, got %d row starts", len(pv.RowStarts))
	}
	prev := -1
	for _, rs := range pv.RowStarts {
		if rs.Offset <= prev || rs.Offset > totalRunes {
			t.Fatalf("row start offsets not monotonic/in-range: prev=%d cur=%d total=%d", prev, rs.Offset, totalRunes)
		}
		prev = rs.Offset
	}
	if len(pv.Chars) != totalRunes {
		t.Fatalf("char count = %d, want %d", len(pv.Chars), totalRunes)
	}
	for i, c := range pv.Chars {
		if c.Index != i {
			t.Fatalf("char[%d] index = %d, want %d", i, c.Index, i)
		}
	}
	// Appending blank rows (as the click-anywhere editor does) keeps offsets
	// monotonic and never reuses 0 for trailing empty rows.
	for n := 1; n <= 5; n++ {
		pv = a.SetText(text + strings.Repeat("\n", n))
		last := pv.RowStarts[len(pv.RowStarts)-1]
		if last.Offset != totalRunes+n {
			t.Fatalf("blank row %d offset = %d, want %d", n, last.Offset, totalRunes+n)
		}
	}
}

func TestSettersReturnCurrentPagePreview(t *testing.T) {
	a := newTestApp(t)
	if a.font == nil {
		t.Fatal("font missing")
	}
	if _, err := a.SetRowsPerPage(2); err != nil {
		t.Fatal(err)
	}
	a.SetPageCount(3)
	// 6 hard-newline-separated rows => 2 rows per page => 3 pages.
	a.SetText("甲\n甲\n乙\n乙\n丙\n丙")
	if pv := a.SetText(a.text); pv.PageCount < 3 || len(pv.Chars) != 2 || pv.Chars[0].Char != "甲" {
		t.Fatalf("unexpected multi-page layout: pages=%d chars=%d", pv.PageCount, len(pv.Chars))
	}
	a.SetCurrentPage(1)
	check := func(label string, pv PreviewResult) {
		t.Helper()
		if len(pv.Chars) == 0 {
			t.Fatalf("%s: page 1 preview has no chars", label)
		}
		for _, c := range pv.Chars {
			if c.Char != "乙" {
				t.Fatalf("%s: page 1 leaked char %q (want only 乙)", label, c.Char)
			}
			if c.Y < 0 || c.Y > pv.PaperHeight {
				t.Fatalf("%s: char y=%.2f outside page height %.2f", label, c.Y, pv.PaperHeight)
			}
		}
	}
	check("SetText", a.SetText(a.text))
	check("SetWriteParams", a.SetWriteParams(a.settings.WriteParams))
	check("SetLineAlignment", a.SetLineAlignment(0, 0))
	check("BumpRefreshSeed", a.BumpRefreshSeed())
	check("SetAxisConfig", a.SetAxisConfig(a.settings.Axis))
}

func TestRowStartsCarryPageIndex(t *testing.T) {
	a := newTestApp(t)
	if a.font == nil {
		t.Fatal("font missing")
	}
	if _, err := a.SetRowsPerPage(2); err != nil {
		t.Fatal(err)
	}
	a.SetPageCount(3)
	a.SetText("甲\n甲\n乙\n乙\n丙\n丙")
	a.SetCurrentPage(2)
	pv := a.SetText("甲\n甲\n乙\n乙\n丙发\n丙")
	if pv.PageCount < 3 || len(pv.RowStarts) < 6 {
		t.Fatalf("unexpected layout: pages=%d rowStarts=%d", pv.PageCount, len(pv.RowStarts))
	}
	for i, rs := range pv.RowStarts {
		wantPage := i / pv.RowsPerPage
		wantLocal := i % pv.RowsPerPage
		if rs.PageIdx != wantPage || rs.LocalLine != wantLocal {
			t.Fatalf("row %d: page=%d local=%d, want page=%d local=%d",
				i, rs.PageIdx, rs.LocalLine, wantPage, wantLocal)
		}
	}
	// Every char on the displayed page must match a row start of the same page.
	pageRows := map[int]bool{}
	for _, rs := range pv.RowStarts {
		if rs.PageIdx == 2 {
			pageRows[rs.Line] = true
		}
	}
	if len(pageRows) == 0 {
		t.Fatal("no row starts on page 2")
	}
	for _, c := range pv.Chars {
		if !pageRows[c.Line] {
			t.Fatalf("char %q line=%d has no row start on page 2", c.Char, c.Line)
		}
	}
	if len(pv.Chars) == 0 || pv.Chars[0].Char != "丙" {
		t.Fatalf("page 2 should start with 丙, got %v", pv.Chars)
	}
}

func charInkY(c engine.ProcessedChar) (float64, float64, float64) {
	lo, hi := 1e18, -1e18
	for _, s := range c.Segments {
		for _, y := range []float64{s.Y1, s.Y2} {
			if y < lo { lo = y }
			if y > hi { hi = y }
		}
	}
	if lo > hi {
		return 0, 0, 0
	}
	return lo, hi, (lo + hi) / 2
}

func TestPunctRulesLinedGridAndPrecedence(t *testing.T) {
	a := newTestApp(t)
	if a.font == nil {
		t.Fatal("font missing")
	}
	setRules := func(scale float64, align int) {
		a.settings.WriteParams.PunctSettings.Rules = map[string]engine.PunctRule{
			"!": {Scale: scale, Alignment: align},
		}
	}
	layout := func() []engine.ProcessedChar {
		_, chars, _ := a.linedLayoutLocked()
		return chars
	}
	find := func(chars []engine.ProcessedChar, ch string) engine.ProcessedChar {
		for _, c := range chars {
			if c.Char == ch {
				return c
			}
		}
		t.Fatalf("char %q not found", ch)
		return engine.ProcessedChar{}
	}

	// 1) Lined: punctuation scale applies to glyph ink.
	a.SetText("发!发")
	setRules(1.0, 1)
	base := find(layout(), "!")
	_, _, baseMid := charInkY(base)
	baseH := base.EffectiveFontSize
	setRules(0.4, 1)
	scaled := find(layout(), "!")
	lo, hi, mid := charInkY(scaled)
	if math.Abs(scaled.EffectiveFontSize-baseH*0.4) > 0.01 {
		t.Fatalf("punct scale not applied: %.3f, want %.3f", scaled.EffectiveFontSize, baseH*0.4)
	}
	if hi-lo <= 0 {
		t.Fatal("punct glyph has no ink")
	}
	_ = baseMid

	// 2) Vertical alignment: top vs bottom moves the punctuation ink.
	// Use a font smaller than the row height so top/bottom differ from center.
	a.settings.WriteParams.FontSize = 6
	setRules(0.4, 2)
	topLo, _, topMid := charInkY(find(layout(), "!"))
	setRules(0.4, 0)
	botLo, _, botMid := charInkY(find(layout(), "!"))
	if botMid-topMid < 2 || botLo <= topLo {
		t.Fatalf("punct alignment ineffective: topMid=%.2f botMid=%.2f", topMid, botMid)
	}
	_ = mid

	// 3) Home selected align must NOT override punctuation alignment.
	setRules(0.4, 2)
	before := find(layout(), "!")
	if _, err := a.SetCharVAlign([]CharVAlignEntry{{Offset: 1, VAlign: 0}}); err != nil {
		t.Fatal(err)
	}
	after := find(layout(), "!")
	_, _, beforeMid := charInkY(before)
	_, _, afterMid := charInkY(after)
	if math.Abs(beforeMid-afterMid) > 0.01 {
		t.Fatalf("selected align overrode punct rule: %.3f -> %.3f", beforeMid, afterMid)
	}
	if _, err := a.SetDistributeRange(0, 3); err != nil {
		t.Fatal(err)
	}
	dist := find(layout(), "!")
	if math.Abs(dist.CharSpacing-after.CharSpacing) > 1e-6 {
		t.Fatalf("distribute align modified punct spacing: %.3f -> %.3f", after.CharSpacing, dist.CharSpacing)
	}
	_, _ = a.SetCharVAlign([]CharVAlignEntry{{Offset: -1, VAlign: -1}})
	_, _ = a.SetDistributeRange(-1, -1)

	// 4) Grid mode also applies punctuation scaling.
	a.template.ColSpacing = 10
	setRules(0.4, 2)
	gridScaled := find(layout(), "!")
	setRules(1.0, 2)
	gridFull := find(layout(), "!")
	if math.Abs(gridScaled.EffectiveFontSize-gridFull.EffectiveFontSize*0.4) > 0.01 {
		t.Fatalf("grid punct scale not applied: %.3f vs %.3f",
			gridScaled.EffectiveFontSize, gridFull.EffectiveFontSize)
	}
}

func TestDefaultPunctScalesAreOne(t *testing.T) {
	for ch, rule := range engine.DefaultPunctRules() {
		if math.Abs(rule.Scale-1.0) > 1e-9 {
			t.Fatalf("punct %q default scale = %v, want 1.0", ch, rule.Scale)
		}
	}
}

func TestWriteReadyWithoutWritingOrigin(t *testing.T) {
	a := newTestApp(t)
	if a.font == nil {
		t.Fatal("font missing")
	}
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
					_, _ = c.Write([]byte("ok\n"))
				}
			}(c)
		}
	}()
	if err := a.grbl.Connect("tcp://"+ln.Addr().String(), 115200); err != nil {
		t.Fatal(err)
	}
	defer a.grbl.Disconnect()
	a.SetText("测试文字")
	a.writingOriginSet = false
	if err := a.checkWriteReadyLocked(); err != nil {
		t.Fatalf("writing should start from device origin without a separate writing origin: %v", err)
	}
}

func TestStartWritingAutoAlignsOrigin(t *testing.T) {
	a := newTestApp(t)
	if a.font == nil {
		t.Fatal("font missing")
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	var mu sync.Mutex
	var recv []string
	go func() {
		c, err := ln.Accept()
		if err != nil {
			return
		}
		defer c.Close()
		sc := bufio.NewScanner(c)
		for sc.Scan() {
			line := strings.TrimSpace(sc.Text())
			mu.Lock()
			recv = append(recv, line)
			mu.Unlock()
			_, _ = c.Write([]byte("ok\n"))
		}
	}()
	if err := a.ConnectDevice("tcp://"+ln.Addr().String(), 115200); err != nil {
		t.Fatal(err)
	}
	defer a.grbl.Disconnect()
	a.SetText("发")
	if err := a.StartWriting(0); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) && a.grbl.IsSending() {
		time.Sleep(10 * time.Millisecond)
	}
	if a.grbl.IsSending() {
		t.Fatal("writing did not finish")
	}
	mu.Lock()
	got := append([]string(nil), recv...)
	mu.Unlock()
	origin := a.GetWritingOrigin()
	// The work origin must stay on the pen spot: G92 zeroes the frame instead
	// of baking the page margin into it, otherwise 回设备原点 jumps one margin.
	const want = "G92 X0 Y0 Z0"
	idx := -1
	for i, l := range got {
		if l == want {
			idx = i
			break
		}
	}
	if idx < 0 {
		t.Fatalf("missing auto origin zeroing %q", want)
	}
	for i := 0; i < idx; i++ {
		if strings.HasPrefix(got[i], "G0 ") || strings.HasPrefix(got[i], "G1 ") {
			t.Fatalf("motion %q sent before origin alignment G92", got[i])
		}
	}
	// Motion coordinates are shifted by the writing origin (page margin).
	g0, err := a.GenerateGCode(0)
	if err != nil {
		t.Fatal(err)
	}
	rawFirst := ""
	for _, l := range strings.Split(g0.GCode, "\n") {
		if strings.HasPrefix(l, "G0 X") {
			rawFirst = l
			break
		}
	}
	if rawFirst == "" {
		t.Fatal("generated gcode has no G0 X move")
	}
	wantFirst := shiftGCodeToOrigin(rawFirst, origin["x"], origin["y"])[0]
	foundFirst := false
	for _, l := range got {
		if l == wantFirst {
			foundFirst = true
			break
		}
	}
	if !foundFirst {
		t.Fatalf("shifted motion %q not streamed", wantFirst)
	}
	// After finishing, "收笔归位" must return to work (0,0) — the pen start spot
	// and the device origin, not a page-margin offset away.
	const wantHome = "G0 X0 Y0"
	foundHome := false
	homeDeadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(homeDeadline) && !foundHome {
		mu.Lock()
		for _, l := range recv {
			if l == wantHome {
				foundHome = true
				break
			}
		}
		mu.Unlock()
		if !foundHome {
			time.Sleep(20 * time.Millisecond)
		}
	}
	if !foundHome {
		t.Fatalf("finished job did not return to the work origin %q", wantHome)
	}
}
