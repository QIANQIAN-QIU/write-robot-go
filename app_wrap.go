package main

import (
	"fmt"
	"math"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/QIANQIAN-QIU/writerobot-core/engine"
)

var reHardNewline = regexp.MustCompile(`\r\n|\r|\n`)

// wrapInfo is the soft-wrapped (physical) row decomposition of the document.
type wrapInfo struct {
	rows        []string
	breaks      []string // "\n" soft, "\r" hard, "" last
	aligns      []int
	paraOfRow   []int // source paragraph index per row
	origStarts  []int // rune offset in a.text where each row starts
	joinedStarts []int // rune offset in strings.Join(rows, "\n") where each row starts
	rowsPerPage int
	pages       int
	single      [][4]float64
}

// wrapTextLocked mirrors NotebookEditor._do_recalculate_soft_breaks + compute_line_breaks:
// each user paragraph is wrapped with the same per-line RNG and glyph metrics as
// layout, and soft breaks become additional rows. Custom templates are never split
// (Python marks overflow instead).
func (a *App) wrapTextLocked(tmpl engine.PaperTemplate, single [][4]float64) wrapInfo {
	info := wrapInfo{rowsPerPage: len(single), single: single}
	pages := tmpl.PageCount
	if pages < 1 {
		pages = 1
	}
	info.pages = pages
	params := a.settings.WriteParams
	if len(single) == 0 {
		info.rows = []string{""}
		info.breaks = []string{""}
		info.aligns = []int{0}
		info.paraOfRow = []int{0}
		info.origStarts = []int{0}
		info.joinedStarts = []int{0}
		return info
	}
	// Wrapper pipeline uses the same font/mix/adjustments as layout so metrics match.
	rules := engine.DefaultWritingRules(tmpl, params, nil, nil)
	rules.RowDefs = single
	rules.PageCount = 1
	rules.LinesPerPage = len(single)
	wrapPipe := engine.NewPipeline()
	wrapPipe.Font = a.font
	wrapPipe.Rules = &rules
	wrapPipe.RefreshSeed = a.refreshSeed
	wrapPipe.CharAdjustments = engine.AdjustmentsForEngine(a.charAdjustments, a.loadedFonts, params.UnifiedFontSize)
	wrapPipe.FontsByName = a.loadedFonts
	wrapPipe.FontMix = a.fontMixEntries
	wrapPipe.CharSizes = a.charSizes
	wrapPipe.CharVAligns = a.charAlign.VAligns
	wrapPipe.DistributeRanges = a.charAlign.Distribute

	// Split hard newlines (\r\n, \r, \n) while recording each paragraph's
	// exact rune offset in the original user text.
	locs := reHardNewline.FindAllStringIndex(a.text, -1)
	var paras []string
	var paraStarts []int
	pos := 0
	for _, loc := range locs {
		paras = append(paras, a.text[pos:loc[0]])
		paraStarts = append(paraStarts, utf8.RuneCountInString(a.text[:pos]))
		pos = loc[1]
	}
	paras = append(paras, a.text[pos:])
	paraStarts = append(paraStarts, utf8.RuneCountInString(a.text[:pos]))
	allowWrap := tmpl.TemplateType != "custom"
	rowIdx := 0
	joinedRune := 0
	for pi, para := range paras {
		parts := []string{para}
		if allowWrap && para != "" {
			row := single[rowIdx%len(single)]
			avail := row[3] - row[2]
			indent := 0.0
			if params.Layout.FirstLineIndentEnabled {
				indent = params.Layout.FirstLineIndent
			}
			parts = wrapPipe.ComputeLineBreaks(para, avail, indent, rowIdx)
			if len(parts) == 0 {
				parts = []string{para}
			}
		}
		paraRune := 0
		for j, part := range parts {
			// Alignments are stored per physical row so every row of a paragraph
			// can be aligned independently (not just the first row).
			align := 0
			if rowIdx < len(a.lineAlignments) {
				align = a.lineAlignments[rowIdx]
			} else if pi < len(a.lineAlignments) {
				align = a.lineAlignments[pi]
			}
			info.rows = append(info.rows, part)
			info.paraOfRow = append(info.paraOfRow, pi)
			info.aligns = append(info.aligns, align)
			info.origStarts = append(info.origStarts, paraStarts[pi]+paraRune)
			info.joinedStarts = append(info.joinedStarts, joinedRune)
			paraRune += utf8.RuneCountInString(part)
			joinedRune += utf8.RuneCountInString(part) + 1 // synthetic "\n" between rows
			if j < len(parts)-1 {
				info.breaks = append(info.breaks, "\n")
			} else if pi < len(paras)-1 {
				info.breaks = append(info.breaks, "\r")
			} else {
				info.breaks = append(info.breaks, "")
			}
			rowIdx++
		}
	}

	// Auto page growth: text rows beyond the current page count create more pages.
	needed := int(math.Ceil(float64(len(info.rows)) / float64(len(single))))
	if needed > info.pages {
		info.pages = needed
	}
	if info.pages < 1 {
		info.pages = 1
	}
	return info
}

// layoutCharsAndRowsLocked computes processed chars for lined/custom templates using wrapped rows.
func (a *App) linedLayoutLocked() (engine.PaperTemplate, []engine.ProcessedChar, wrapInfo) {
	tmpl := a.template
	if tmpl.PageCount < 1 {
		tmpl.PageCount = 1
	}
	engine.NormalizeTableTemplate(&tmpl)
	params := a.settings.WriteParams
	single := engine.BuildRowDefs(&tmpl, params.FontSize)
	wi := a.wrapTextLocked(tmpl, single)
	tmpl.PageCount = wi.pages
	rules := engine.DefaultWritingRules(tmpl, params, wi.aligns, wi.breaks)
	rules.RowDefs = engine.BuildMultiPageRowDefs(single, wi.pages, tmpl.PaperHeight, 10.0)
	rules.LinesPerPage = len(single)
	if rules.LinesPerPage < 1 {
		rules.LinesPerPage = 1
	}
	p := engine.NewPipeline()
	p.Font = a.font
	p.Rules = &rules
	p.RefreshSeed = a.refreshSeed
	p.CharAdjustments = engine.AdjustmentsForEngine(a.charAdjustments, a.loadedFonts, params.UnifiedFontSize)
	p.FontsByName = a.loadedFonts
	p.FontMix = a.fontMixEntries
	p.CharSizes = a.remapSizesToJoined(a.charSizes, wi)
	p.CharVAligns = map[int]int{}
	for off, va := range a.charAlign.VAligns {
		p.CharVAligns[a.remapOffset(off, wi)] = va
	}
	for _, r := range a.charAlign.Distribute {
		p.DistributeRanges = append(p.DistributeRanges, [2]int{a.remapOffset(r[0], wi), a.remapOffset(r[1], wi)})
	}
	p.ComputePositions(strings.Join(wi.rows, "\n"))
	chars := p.LastChars()
	// ComputePositions counts the synthetic "\n" between rows, including soft
	// wraps that do not exist in a.text. Remap every char index back to the
	// original text so the frontend caret/selection stays in sync after wrapping.
	for i := range chars {
		line := chars[i].LineIdx
		if line >= 0 && line < len(wi.origStarts) && line < len(wi.joinedStarts) {
			chars[i].CharIndex = wi.origStarts[line] + (chars[i].CharIndex - wi.joinedStarts[line])
		}
	}
	return tmpl, chars, wi
}

// DeleteCurrentPage removes all wrapped rows on pageIdx and rebuilds user text.
func (a *App) DeleteCurrentPage(pageIdx int) (PreviewResult, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.previewLocked(a.currentPageIdx).Mode == "table" {
		return a.deleteTablePageLocked(pageIdx)
	}
	tmpl := a.template
	if tmpl.PageCount < 1 {
		tmpl.PageCount = 1
	}
	single := engine.BuildRowDefs(&tmpl, a.settings.WriteParams.FontSize)
	wi := a.wrapTextLocked(tmpl, single)
	totalPages := wi.pages
	if totalPages <= 1 {
		return a.previewLocked(a.currentPageIdx), fmt.Errorf("至少保留一页")
	}
	if pageIdx < 0 {
		pageIdx = 0
	}
	if pageIdx >= totalPages {
		pageIdx = totalPages - 1
	}
	start := pageIdx * wi.rowsPerPage
	end := start + wi.rowsPerPage
	if end > len(wi.rows) {
		end = len(wi.rows)
	}
	// Rebuild paragraphs from remaining rows: a paragraph ends where break != "\n".
	remRows := append([]string{}, wi.rows[:start]...)
	remRows = append(remRows, wi.rows[end:]...)
	remBreaks := append([]string{}, wi.breaks[:start]...)
	remBreaks = append(remBreaks, wi.breaks[end:]...)
	var paras []string
	var cur strings.Builder
	for i, r := range remRows {
		cur.WriteString(r)
		if i >= len(remBreaks) || remBreaks[i] != "\n" {
			paras = append(paras, cur.String())
			cur.Reset()
		}
	}
	if cur.Len() > 0 || len(paras) == 0 {
		paras = append(paras, cur.String())
	}
	a.text = strings.Join(paras, "\n")
	newAligns := make([]int, len(paras))
	copy(newAligns, a.lineAlignments)
	a.lineAlignments = newAligns
	// Shrink the page count by one (explicit user page deletion).
	newPages := totalPages - 1
	if newPages < 1 {
		newPages = 1
	}
	a.template.PageCount = newPages
	if pageIdx >= newPages {
		a.currentPageIdx = newPages - 1
	}
	return a.previewLocked(a.currentPageIdx), nil
}

// deleteTablePageLocked removes a table page's rows from the tab-delimited text.
func (a *App) deleteTablePageLocked(pageIdx int) (PreviewResult, error) {
	b := a.buildLayoutLocked()
	pages := b.tmpl.PageCount
	if pages <= 1 {
		return a.previewLocked(a.currentPageIdx), fmt.Errorf("至少保留一页")
	}
	td := b.table
	if td == nil {
		return a.previewLocked(a.currentPageIdx), fmt.Errorf("无效表格")
	}
	rowsPerPage := td.RowCount()
	lines := strings.Split(a.text, "\n")
	start := pageIdx * rowsPerPage
	end := start + rowsPerPage
	if start > len(lines) {
		start = len(lines)
	}
	if end > len(lines) {
		end = len(lines)
	}
	lines = append(lines[:start], lines[end:]...)
	a.text = strings.Join(lines, "\n")
	a.template.PageCount = pages - 1
	if a.currentPageIdx >= pages-1 {
		a.currentPageIdx = pages - 2
		a.currentPageIdx = maxInt(0, a.currentPageIdx)
	}
	return a.previewLocked(a.currentPageIdx), nil
}

// ClearBlankPages removes pages whose rows contain no non-whitespace text (keeps >=1).
func (a *App) ClearBlankPages() (PreviewResult, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.previewLocked(a.currentPageIdx).Mode == "table" {
		return a.clearBlankTablePagesLocked()
	}
	tmpl := a.template
	if tmpl.PageCount < 1 {
		tmpl.PageCount = 1
	}
	single := engine.BuildRowDefs(&tmpl, a.settings.WriteParams.FontSize)
	wi := a.wrapTextLocked(tmpl, single)
	pages := wi.pages
	if pages <= 1 {
		return a.previewLocked(a.currentPageIdx), fmt.Errorf("仅有一页")
	}
	removed := 0
	var paras []string
	// Group rows by page; keep rows of pages that have visible text.
	var keptRows, keptBreaks []string
	for pg := 0; pg < pages; pg++ {
		start := pg * wi.rowsPerPage
		end := start + wi.rowsPerPage
		if end > len(wi.rows) {
			end = len(wi.rows)
		}
		blank := true
		for i := start; i < end; i++ {
			if strings.TrimSpace(wi.rows[i]) != "" {
				blank = false
				break
			}
		}
		if blank {
			removed++
			continue
		}
		keptRows = append(keptRows, wi.rows[start:end]...)
		if end <= len(wi.breaks) {
			keptBreaks = append(keptBreaks, wi.breaks[start:end]...)
		}
	}
	if removed == 0 {
		return a.previewLocked(a.currentPageIdx), fmt.Errorf("没有空白页")
	}
	// Rebuild paragraphs from kept rows.
	var cur strings.Builder
	for i, r := range keptRows {
		cur.WriteString(r)
		if i >= len(keptBreaks) || keptBreaks[i] != "\n" {
			paras = append(paras, cur.String())
			cur.Reset()
		}
	}
	if cur.Len() > 0 || len(paras) == 0 {
		paras = append(paras, cur.String())
	}
	a.text = strings.Join(paras, "\n")
	newAligns := make([]int, len(paras))
	copy(newAligns, a.lineAlignments)
	a.lineAlignments = newAligns
	newPages := pages - removed
	if newPages < 1 {
		newPages = 1
	}
	a.template.PageCount = newPages
	if a.currentPageIdx >= newPages {
		a.currentPageIdx = newPages - 1
	}
	return a.previewLocked(a.currentPageIdx), nil
}

func (a *App) clearBlankTablePagesLocked() (PreviewResult, error) {
	b := a.buildLayoutLocked()
	td := b.table
	if td == nil || b.tmpl.PageCount <= 1 {
		return a.previewLocked(a.currentPageIdx), fmt.Errorf("仅有一页")
	}
	rowsPerPage := td.RowCount()
	lines := strings.Split(a.text, "\n")
	pages := b.tmpl.PageCount
	var kept []string
	removed := 0
	for pg := 0; pg < pages; pg++ {
		start := pg * rowsPerPage
		end := start + rowsPerPage
		blank := true
		for i := start; i < end; i++ {
			if i < len(lines) && strings.TrimSpace(strings.ReplaceAll(lines[i], "\t", "")) != "" {
				blank = false
				break
			}
		}
		if blank {
			removed++
			continue
		}
		for i := start; i < end && i < len(lines); i++ {
			kept = append(kept, lines[i])
		}
	}
	if removed == 0 {
		return a.previewLocked(a.currentPageIdx), fmt.Errorf("没有空白页")
	}
	a.text = strings.Join(kept, "\n")
	newPages := pages - removed
	if newPages < 1 {
		newPages = 1
	}
	a.template.PageCount = newPages
	if a.currentPageIdx >= newPages {
		a.currentPageIdx = newPages - 1
	}
	return a.previewLocked(a.currentPageIdx), nil
}

// InsertFormFeed appends newlines until the next row lands at the start of a new page.
func (a *App) InsertFormFeed() PreviewResult {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.previewLocked(a.currentPageIdx).Mode == "table" {
		// Table: pad rows to next page boundary.
		b := a.buildLayoutLocked()
		rowsPerPage := b.table.RowCount()
		lines := strings.Split(a.text, "\n")
		rem := len(lines) % rowsPerPage
		pad := rowsPerPage - rem
		if rem == 0 {
			pad = rowsPerPage
		}
		a.text += strings.Repeat("\n", pad)
		a.template.PageCount = b.tmpl.PageCount + 1
		return a.previewLocked(a.currentPageIdx)
	}
	tmpl := a.template
	if tmpl.PageCount < 1 {
		tmpl.PageCount = 1
	}
	single := engine.BuildRowDefs(&tmpl, a.settings.WriteParams.FontSize)
	wi := a.wrapTextLocked(tmpl, single)
	if wi.rowsPerPage <= 0 {
		return a.previewLocked(a.currentPageIdx)
	}
	rem := len(wi.rows) % wi.rowsPerPage
	pad := wi.rowsPerPage - rem
	if rem == 0 {
		pad = wi.rowsPerPage
	}
	if pad < 1 {
		pad = 1
	}
	a.text += strings.Repeat("\n", pad)
	a.template.PageCount = wi.pages + 1
	return a.previewLocked(a.currentPageIdx)
}

// StartWritingSelection handles continuation modes based on text offsets.
// mode: "selected" | "selected_after" | "cursor_after".
func (a *App) StartWritingSelection(pageIdx int, mode string, selStart, selEnd int) error {
	a.mu.Lock()
	a.currentPageIdx = pageIdx
	if err := a.checkWriteReadyLocked(); err != nil {
		a.mu.Unlock()
		return err
	}
	// Compute start/end offsets in raw text (runes).
	paras := strings.Split(strings.ReplaceAll(a.text, "\r\n", "\n"), "\n")
	rawRunes := []rune(strings.ReplaceAll(a.text, "\r\n", "\n"))
	if selStart < 0 {
		selStart = 0
	}
	if selEnd > len(rawRunes) {
		selEnd = len(rawRunes)
	}
	if selStart > len(rawRunes) {
		selStart = len(rawRunes)
	}
	startOff, endOff := selStart, selEnd
	switch mode {
	case "selected":
		if selEnd <= selStart {
			a.mu.Unlock()
			return fmt.Errorf("请先选中要续写的文字")
		}
		startOff, endOff = selStart, selEnd
	case "selected_after":
		if selEnd <= selStart {
			startOff = 0
		} else {
			startOff = selStart
		}
		endOff = len(rawRunes)
	case "cursor_after":
		startOff = selStart
		endOff = len(rawRunes)
	default:
		startOff, endOff = 0, len(rawRunes)
	}
	// Compute wrapped layout information to map offsets -> char_index.
	var wi wrapInfo
	isTable := false
	if a.previewLocked(pageIdx).Mode == "table" {
		isTable = true
	} else {
		tmpl := a.template
		if tmpl.PageCount < 1 {
			tmpl.PageCount = 1
		}
		single := engine.BuildRowDefs(&tmpl, a.settings.WriteParams.FontSize)
		wi = a.wrapTextLocked(tmpl, single)
	}
	var startChar, endChar int
	if isTable {
		// Table: char_index counts cells' chars including empty/hidden cell increments; approximate
		// by counting non-tab non-newline characters up to the offset.
		count := 0
		for i, r := range rawRunes {
			if i >= startOff {
				startChar = count
				break
			}
			if r != '\n' && r != '\t' && r != '\r' {
				count++
			}
		}
		if endOff >= len(rawRunes) {
			endChar = -1
		} else {
			count = 0
			for i, r := range rawRunes {
				if i >= endOff {
					endChar = count
					break
				}
				if r != '\n' && r != '\t' && r != '\r' {
					count++
				}
			}
		}
	} else {
		startChar, endChar = mapOffsetsToCharIndex(rawRunes, paras, wi, startOff, endOff)
	}
	res, err := a.generateGCodeLocked(pageIdx, startChar, endChar)
	a.mu.Unlock()
	if err != nil {
		return err
	}
	ox, oy := a.setWritingOriginInternal()
	return a.grbl.StartSend(shiftGCodeToOrigin(res.GCode, ox, oy))
}

// mapOffsetsToCharIndex converts rune offsets into pipeline char_index values
// (pipeline counts one +1 per wrapped row break).
func mapOffsetsToCharIndex(rawRunes []rune, paras []string, wi wrapInfo, startOff, endOff int) (int, int) {
	// Map each paragraph start offset.
	paraStart := make([]int, len(paras))
	pos := 0
	for i, p := range paras {
		paraStart[i] = pos
		pos += len([]rune(p)) + 1
	}
	// Rows of each paragraph in order; cursor offset maps inside the paragraph text.
	rowsByPara := make([][]int, len(paras))
	for ri, pi := range wi.paraOfRow {
		if pi < len(rowsByPara) {
			rowsByPara[pi] = append(rowsByPara[pi], ri)
		}
	}
	// Precompute char_index base per row: sum(len(row)+1) for previous rows.
	rowBase := make([]int, len(wi.rows))
	acc := 0
	for i, r := range wi.rows {
		rowBase[i] = acc
		acc += len([]rune(r)) + 1
	}
	locate := func(off int) int {
		if off < 0 {
			off = 0
		}
		if off >= len(rawRunes) {
			return acc // one past last char
		}
		// Find paragraph containing off.
		pi := 0
		for i := range paras {
			if off >= paraStart[i] {
				pi = i
			} else {
				break
			}
		}
		// Offset inside paragraph (rune index) — newline chars are skipped.
		col := off - paraStart[pi]
		if col < 0 {
			col = 0
		}
		// Advance through wrapped rows of this paragraph.
		accRows := rowsByPara[pi]
		remaining := col
		for _, ri := range accRows {
			l := len([]rune(wi.rows[ri]))
			if remaining < l {
				return rowBase[ri] + remaining
			}
			remaining -= l
		}
		// Past paragraph end -> next row base after this paragraph.
		if len(accRows) > 0 {
			last := accRows[len(accRows)-1]
			return rowBase[last] + len([]rune(wi.rows[last])) + 1
		}
		return acc
	}
	startChar := locate(startOff)
	endChar := locate(endOff)
	if endOff >= len(rawRunes) {
		endChar = -1
	}
	return startChar, endChar
}
