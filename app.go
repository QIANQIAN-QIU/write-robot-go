package main

import (
	"unicode/utf8"
	"io"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"

	"github.com/wailsapp/wails/v2/pkg/runtime"
	"github.com/QIANQIAN-QIU/writerobot-core/engine"
	"writerobot/internal/store"
)

// PreviewResult carries everything the canvas needs for one page.
type PreviewResult struct {
	Mode          string                    `json:"mode"`
	PaperWidth    float64                   `json:"paper_width"`
	PaperHeight   float64                   `json:"paper_height"`
	TemplateLines []engine.TemplateLine     `json:"template_lines"`
	CustomLines   []engine.CustomLine       `json:"custom_lines"`
	TableData     *engine.TableTemplateData `json:"table_data"`
	Segments      []engine.Segment          `json:"segments"`
	Bounds        [4]float64                `json:"bounds"`
	CharCount     int                       `json:"char_count"`
	VisibleChars  int                       `json:"visible_chars"`
	LineCount     int                       `json:"line_count"`
	RowsPerPage   int                       `json:"rows_per_page"`
	PageCount     int                       `json:"page_count"`
	Text          string                    `json:"text"`
	RowDefs       [][4]float64              `json:"row_defs"`
	Chars         []PreviewChar             `json:"chars"`
	RowStarts     []PreviewRowStart         `json:"row_starts"`
}

// PreviewRowStart gives the original-text rune offset and paper coordinate of
// each row start, so the frontend can place a caret on empty lines too.
type PreviewRowStart struct {
	Line      int     `json:"line"`
	PageIdx   int     `json:"page_idx"`
	LocalLine int     `json:"local_line"`
	Offset    int     `json:"offset"`
	X         float64 `json:"x"`
	Y         float64 `json:"y"`
}

// PreviewChar carries one laid-out character's page-local position so the
// frontend can place a Word-style caret directly on the paper.
type PreviewChar struct {
	Char  string  `json:"char"`
	Index int     `json:"index"`
	X     float64 `json:"x"`
	Y     float64 `json:"y"`
	Width float64 `json:"width"`
	Line  int     `json:"line"`
	Type  string  `json:"type"`
}

// GCodeResult holds G-code plus offline simulation diagnostics.
type GCodeResult struct {
	GCode        string           `json:"gcode"`
	LineCount    int              `json:"line_count"`
	InkLength    float64          `json:"ink_length"`
	Lifts        int              `json:"lifts"`
	OutsideCount int              `json:"outside_count"`
	MaxDeviation float64          `json:"max_deviation"`
	InkSegments  []engine.Segment `json:"ink_segments"`
	Bounds       [4]float64       `json:"bounds"`
}

// PresetRow is a lightweight preset descriptor for the UI.
type PresetRow struct {
	Name      string `json:"name"`
	Category  string `json:"category"`
	IsBuiltin bool   `json:"is_builtin"`
}

// Bootstrap is the initial state delivered to the Wails frontend.
type Bootstrap struct {
	Settings              engine.Settings             `json:"settings"`
	Fonts                 []engine.FontInfo           `json:"fonts"`
	FontMap               map[string]string           `json:"font_map"`
	FontMix               []engine.FontMixConfig      `json:"font_mix"`
	Templates             []engine.PaperTemplate      `json:"templates"`
	TemplateRows          []store.TemplateRow         `json:"template_rows"`
	Presets               []PresetRow                 `json:"presets"`
	Ports                 []string                    `json:"ports"`
	Text                  string                      `json:"text"`
	Preview               PreviewResult               `json:"preview"`
	Device                engine.GRBLStatus           `json:"device"`
	DataDirs              map[string]string           `json:"data_dirs"`
	CharAdjustments       map[string]*engine.CharAdjustment `json:"char_adjustments"`
	CharSizes             map[int]float64                   `json:"char_sizes"`
	CharVAligns           map[int]int                       `json:"char_valigns"`
	DistributeRanges      [][2]int                          `json:"distribute_ranges"`
	FirmwareDefs          []engine.FirmwareParamDef   `json:"firmware_defs"`
	FirmwareGroups        []string                    `json:"firmware_groups"`
	FirmwareValues        map[int]string              `json:"firmware_values"`
	MissingChars          []engine.MissingChar        `json:"missing_chars"`
	WritingOriginSet      bool                        `json:"writing_origin_set"`
	AutoSetOrigin         bool                        `json:"auto_set_origin"`
	SameOriginForRotation bool                        `json:"same_origin_for_rotation"`
	PageCount             int                         `json:"page_count"`
	TemplateTables        map[string]string           `json:"template_tables"`
}

// App is the Wails-bound application controller.
type App struct {
	ctx context.Context
	mu  sync.Mutex

	settings         engine.Settings
	font             *engine.FontData
	loadedFonts      map[string]*engine.FontData
	fontCache        map[string]*engine.FontData
	fontInfoCache    map[string]engine.FontInfo
	fontMap          map[string]string
	fontMixEntries   []engine.FontMixEntry
	template         engine.PaperTemplate
	text             string
	lineAlignments   []int
	lineBreakTypes   []string
	charAdjustments  map[string]*engine.CharAdjustment
	charSizes        map[int]float64
	charAlign        engine.CharAlignState
	refreshSeed      int
	lastChars        []engine.ProcessedChar
	lastGCode        []string
	grbl             *engine.GRBLWorker
	fontsDir         string
	store            *store.Store
	writingOriginSet bool
	currentPageIdx   int
	currentFilePath  string
	currentFileKind  string
}

// NewApp initialises engine state and loads persisted settings.
func NewApp() *App {
	_ = os.MkdirAll(engine.FontsDir(), 0755)
	a := &App{
		loadedFonts:     map[string]*engine.FontData{},
		fontCache:       map[string]*engine.FontData{},
		fontInfoCache:   map[string]engine.FontInfo{},
		fontMap:         map[string]string{},
		charAdjustments: map[string]*engine.CharAdjustment{},
		charSizes:       engine.LoadCharSizes(engine.CharSizesPath()),
		charAlign:       engine.LoadCharAlign(engine.CharAlignPath()),
		fontsDir:        engine.FontsDir(),
		lineAlignments:  []int{},
		lineBreakTypes:  []string{},
	}
	a.settings = engine.DefaultSettings()
	if s, err := engine.LoadSettings(engine.SettingsPath()); err == nil {
		a.settings = s
	}
	a.charAdjustments = engine.LoadCharAdjustments(a.charAdjustPath())
	if st, err := store.Open(engine.StorePath()); err == nil {
		a.store = st
		_ = st.InitBuiltinTemplates()
		_ = st.InitPresets()
	}
	a.template = engine.LinedPaper(10, 210, 297, 0)
	if a.store != nil {
		if t, err := a.store.GetTemplate(a.settings.TemplateName); err == nil && t != nil {
			a.template = *t
		} else if t, err := a.store.GetTemplate("横线本 10mm"); err == nil && t != nil {
			a.template = *t
		}
	}
	a.grbl = engine.NewGRBLWorker(func(event string, data interface{}) {
		if event == "grbl:finished" {
			a.mu.Lock()
			action := a.settings.FinishAction
			a.mu.Unlock()
			if action != "stay" {
				a.returnToOriginAfterWrite()
			}
		}
		if a.ctx != nil {
			runtime.EventsEmit(a.ctx, event, data)
		}
	})
	a.scanFontsLocked()
	_ = a.loadInitialFonts()
	return a
}

func (a *App) startup(ctx context.Context) {
	a.ctx = ctx
}

func (a *App) charAdjustPath() string {
	return engine.CharAdjustPath()
}

/* ───────────────────────── fonts ───────────────────────── */

// fontDirs returns the single portable font directory (<exe>/font).
func fontDirs() []string {
	return []string{engine.FontsDir()}
}

func (a *App) scanFontsLocked() []engine.FontInfo {
	var out []engine.FontInfo
	seenPath := map[string]bool{}
	for _, dir := range fontDirs() {
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, e := range entries {
			if e.IsDir() || !strings.EqualFold(filepath.Ext(e.Name()), ".gfont") {
				continue
			}
			p := filepath.Join(dir, e.Name())
			if seenPath[p] {
				continue
			}
			seenPath[p] = true
			key := fontCacheKey(p)
			info, ok := a.fontInfoCache[key]
			if !ok {
				info = engine.GetFontInfoFast(p)
				a.fontInfoCache[key] = info
			}
			if info.Valid {
				name := info.Name
				if name == "" {
					name = strings.TrimSuffix(e.Name(), filepath.Ext(e.Name()))
					info.Name = name
				}
				a.fontMap[name] = p
				if a.store != nil {
					_ = a.store.FontRegister(name, p, info.EmSize, info.EmSize*0.2, info.NumChars)
				}
			}
			out = append(out, info)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Path < out[j].Path })
	return out
}

func (a *App) loadFontByNameLocked(name string) *engine.FontData {
	if fd, ok := a.loadedFonts[name]; ok && fd != nil {
		return fd
	}
	p := a.fontMap[name]
	if p == "" {
		for n, path := range a.fontMap {
			if strings.EqualFold(n, name) {
				p = path
				name = n
				break
			}
		}
	}
	if p == "" {
		return nil
	}
	fd := a.loadFontByPathLocked(p)
	if fd != nil {
		a.loadedFonts[name] = fd
	}
	return fd
}

// loadFontByPathLocked reuses a parsed FontData per file path, so switching
// between fonts never re-decodes the same .gfont twice.
func (a *App) loadFontByPathLocked(path string) *engine.FontData {
	if fd, ok := a.fontCache[path]; ok && fd != nil {
		return fd
	}
	fd, err := engine.LoadFont(path)
	if err != nil {
		return nil
	}
	a.fontCache[path] = fd
	return fd
}

func fontCacheKey(path string) string {
	st, err := os.Stat(path)
	if err != nil {
		return path
	}
	return fmt.Sprintf("%s|%d|%d", path, st.Size(), st.ModTime().UnixNano())
}

// loadInitialFonts configures font mix entries from settings (or first available font).
func (a *App) loadInitialFonts() error {
	if len(a.settings.FontMix) == 0 {
		for _, p := range a.settings.FontPaths {
			if info := engine.GetFontInfo(p); info.Valid {
				name := info.Name
				if name == "" {
					name = strings.TrimSuffix(filepath.Base(p), filepath.Ext(p))
				}
				a.fontMap[name] = p
				a.settings.FontMix = append(a.settings.FontMix, engine.FontMixConfig{
					FontName: name, FontPath: p, Ratio: 100 / maxInt(1, len(a.settings.FontPaths)),
				})
			}
		}
	}
	var entries []engine.FontMixEntry
	for _, cfg := range a.settings.FontMix {
		fd := a.loadFontByNameLocked(cfg.FontName)
		if fd == nil {
			continue
		}
		entries = append(entries, engine.FontMixEntry{Font: fd, Ratio: cfg.Ratio, FontSize: cfg.IndividualSize})
	}
	if len(entries) == 0 {
		infos := a.scanFontsLocked()
		for _, info := range infos {
			if !info.Valid {
				continue
			}
			if fd := a.loadFontByNameLocked(info.Name); fd != nil {
				entries = append(entries, engine.FontMixEntry{Font: fd, Ratio: 100})
				a.settings.FontMix = []engine.FontMixConfig{{FontName: info.Name, FontPath: info.Path, Ratio: 100}}
				break
			}
		}
	}
	a.applyFontMixLocked(entries)
	if a.font == nil {
		return fmt.Errorf("未找到可用字体")
	}
	return nil
}

func (a *App) applyFontMixLocked(entries []engine.FontMixEntry) {
	a.fontMixEntries = entries
	if len(entries) > 0 {
		a.font = entries[0].Font
	} else {
		a.font = nil
	}
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

// ScanFonts lists .gfont files in dir (or the default font directories).
func (a *App) ScanFonts(dir string) []engine.FontInfo {
	a.mu.Lock()
	defer a.mu.Unlock()
	if dir == "" {
		return a.scanFontsLocked()
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var out []engine.FontInfo
	for _, e := range entries {
		if !e.IsDir() && strings.EqualFold(filepath.Ext(e.Name()), ".gfont") {
			p := filepath.Join(dir, e.Name())
			info := engine.GetFontInfo(p)
			if info.Valid {
				a.fontMap[info.Name] = p
			}
			out = append(out, info)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Path < out[j].Path })
	return out
}

// LoadFont loads a .gfont, registers it and makes it the primary font.
// ImportFontToLocalDir copies a .gfont chosen from any location into <exe>/font
// and returns the local path. Paths already inside <exe>/font are kept as-is.
func ImportFontToLocalDir(path string) (string, error) {
	if _, err := os.Stat(path); err != nil {
		return "", fmt.Errorf("字体文件不存在: %s", path)
	}
	dir := engine.FontsDir()
	if err := os.MkdirAll(dir, 0755); err != nil {
		return "", err
	}
	dest := filepath.Join(dir, filepath.Base(path))
	srcAbs, err1 := filepath.Abs(path)
	dstAbs, err2 := filepath.Abs(dest)
	if err1 == nil && err2 == nil && strings.EqualFold(srcAbs, dstAbs) {
		return dest, nil
	}
	src, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer src.Close()
	tmp := dest + ".tmp"
	out, err := os.Create(tmp)
	if err != nil {
		return "", err
	}
	if _, err := io.Copy(out, src); err != nil {
		_ = out.Close()
		_ = os.Remove(tmp)
		return "", err
	}
	if err := out.Close(); err != nil {
		_ = os.Remove(tmp)
		return "", err
	}
	if err := os.Rename(tmp, dest); err != nil {
		_ = os.Remove(tmp)
		return "", err
	}
	return dest, nil
}

func (a *App) LoadFont(path string) (PreviewResult, error) {
	local, err := ImportFontToLocalDir(path)
	if err != nil {
		return PreviewResult{}, err
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	delete(a.fontInfoCache, fontCacheKey(local))
	fd := a.loadFontByPathLocked(local)
	if fd == nil {
		return PreviewResult{}, fmt.Errorf("字体加载失败: %s", local)
	}
	name := fd.Name
	a.loadedFonts[name] = fd
	a.fontMap[name] = local
	for n, p := range a.fontMap {
		if strings.EqualFold(p, local) {
			delete(a.fontInfoCache, fontCacheKey(p))
			delete(a.fontCache, p)
			delete(a.loadedFonts, n)
			delete(a.fontMap, n)
		}
	}
	a.fontMap[name] = local
	a.loadedFonts[name] = fd
	a.settings.FontMix = []engine.FontMixConfig{{FontName: name, FontPath: local, Ratio: 100}}
	a.settings.FontPaths = []string{local}
	a.applyFontMixLocked([]engine.FontMixEntry{{Font: fd, Ratio: 100}})
	_ = engine.SaveSettings(engine.SettingsPath(), a.settings)
	return a.previewLocked(a.currentPageIdx), nil
}

// DeleteFont removes a font file from <exe>/font and refreshes the active font.
func (a *App) DeleteFont(name string) (PreviewResult, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	path := a.fontMap[name]
	dir := engine.FontsDir()
	if path == "" {
		return PreviewResult{}, fmt.Errorf("字体不存在: %s", name)
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return PreviewResult{}, err
	}
	dirAbs, err := filepath.Abs(dir)
	if err != nil || !strings.HasPrefix(strings.ToLower(abs), strings.ToLower(dirAbs)+string(os.PathSeparator)) {
		return PreviewResult{}, fmt.Errorf("只能删除 %s 目录内的字体", dir)
	}
	if err := os.Remove(abs); err != nil {
		return PreviewResult{}, err
	}
	delete(a.fontCache, abs)
	delete(a.fontInfoCache, fontCacheKey(abs))
	delete(a.loadedFonts, name)
	delete(a.fontMap, name)
	a.fontInfoCache = map[string]engine.FontInfo{}
	a.scanFontsLocked()
	if a.settings.FontMix[0].FontName == name || len(a.settings.FontMix) == 0 {
		var nextName, nextPath string
		for n, p := range a.fontMap {
			nextName, nextPath = n, p
			break
		}
		if nextName != "" {
			fd := a.loadFontByPathLocked(nextPath)
			if fd != nil {
				a.loadedFonts[nextName] = fd
				a.settings.FontMix = []engine.FontMixConfig{{FontName: nextName, FontPath: nextPath, Ratio: 100}}
				a.settings.FontPaths = []string{nextPath}
				a.applyFontMixLocked([]engine.FontMixEntry{{Font: fd, Ratio: 100}})
			}
		} else {
			a.font = nil
			a.fontMixEntries = nil
			a.settings.FontMix = nil
			a.settings.FontPaths = nil
		}
	}
	_ = engine.SaveSettings(engine.SettingsPath(), a.settings)
	return a.previewLocked(a.currentPageIdx), nil
}

// SetFontMix replaces the font-mix configuration (font names/paths, ratio, individual size).
func (a *App) SetFontMix(entries []engine.FontMixConfig) (PreviewResult, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if len(entries) == 0 {
		return PreviewResult{}, fmt.Errorf("至少需要一个字体")
	}
	var runtimeEntries []engine.FontMixEntry
	var cfg []engine.FontMixConfig
	var paths []string
	for _, e := range entries {
		if e.FontPath != "" {
			if a.fontMap[e.FontName] != "" && !strings.EqualFold(a.fontMap[e.FontName], e.FontPath) {
				delete(a.loadedFonts, e.FontName)
			}
			a.fontMap[e.FontName] = e.FontPath
		}
		fd := a.loadFontByNameLocked(e.FontName)
		if fd == nil {
			return PreviewResult{}, fmt.Errorf("字体加载失败: %s", e.FontName)
		}
		if e.Ratio <= 0 {
			e.Ratio = 100 / len(entries)
		}
		runtimeEntries = append(runtimeEntries, engine.FontMixEntry{Font: fd, Ratio: e.Ratio, FontSize: e.IndividualSize})
		cfg = append(cfg, e)
		if e.FontPath != "" {
			paths = append(paths, e.FontPath)
		}
	}
	a.settings.FontMix = cfg
	a.settings.FontPaths = paths
	a.applyFontMixLocked(runtimeEntries)
	return a.previewLocked(a.currentPageIdx), nil
}

/* ───────────────────────── templates ───────────────────────── */

func (a *App) templateRowsLocked() []store.TemplateRow {
	if a.store != nil {
		if rows, err := a.store.TemplateNames(); err == nil {
			return rows
		}
	}
	var rows []store.TemplateRow
	for _, t := range engine.BuiltinTemplates() {
		rows = append(rows, store.TemplateRow{Name: t.Name, Type: t.TemplateType, IsBuiltin: true, CellSize: t.ColSpacing})
	}
	return rows
}

func (a *App) allTemplatesLocked() []engine.PaperTemplate {
	if a.store != nil {
		if list, err := a.store.AllTemplates(); err == nil && len(list) > 0 {
			return list
		}
	}
	return engine.BuiltinTemplates()
}

// DeleteTemplate removes a custom template from the database.
func (a *App) DeleteTemplate(name string) ([]engine.PaperTemplate, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.store != nil {
		if err := a.store.DeleteCustomTemplate(name); err != nil {
			return nil, err
		}
	}
	return a.allTemplatesLocked(), nil
}

// SaveCurrentTemplate persists the active template into the database.
func (a *App) SaveCurrentTemplate(name string) ([]engine.PaperTemplate, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if name != "" {
		a.template.Name = name
	}
	engine.NormalizeTableTemplate(&a.template)
	if a.template.PageCount < 1 {
		a.template.PageCount = 1
	}
	if a.store != nil {
		if err := a.store.SaveTemplate(a.template, false); err != nil {
			return nil, err
		}
	}
	a.settings.TemplateName = a.template.Name
	return a.allTemplatesLocked(), nil
}

// CreateLinedTemplate mirrors TemplateEditWidgetLogicMixin._build_template:
// line_count writing rows => line_count+1 horizontal lines; optional vertical columns.
func (a *App) CreateLinedTemplate(name string, pw, ph, mt, mb, ml, mr float64, lineCount int, colSpacing float64) ([]engine.PaperTemplate, error) {
	if strings.TrimSpace(name) == "" {
		name = "未命名模板"
	}
	if lineCount < 2 {
		lineCount = 2
	}
	t := engine.PaperTemplate{
		Name: name, PaperWidth: pw, PaperHeight: ph,
		MarginTop: mt, MarginBottom: mb, MarginLeft: ml, MarginRight: mr,
		TemplateType: "lined", ColSpacing: colSpacing, PageCount: 1,
	}
	xStart, xEnd := ml, pw-mr
	writingH := ph - mt - mb
	lineSpacing := writingH / float64(lineCount)
	for i := 0; i <= lineCount; i++ {
		y := mt + float64(i)*lineSpacing
		t.Lines = append(t.Lines, engine.TemplateLine{Y: y, XStart: xStart, XEnd: xEnd, LineType: "solid"})
	}
	if colSpacing > 0 {
		for x := ml; x <= pw-mr+0.01; x += colSpacing {
			t.Lines = append(t.Lines, engine.TemplateLine{Y: x, XStart: mt, XEnd: ph - mb, LineType: "vertical"})
		}
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.store != nil {
		if err := a.store.SaveTemplate(t, false); err != nil {
			return nil, err
		}
	}
	return a.allTemplatesLocked(), nil
}

// SaveTableTemplate creates or updates a table template (type "custom", table_data + custom lines).
func (a *App) SaveTableTemplate(name string, td *engine.TableTemplateData, pw, ph, mt, mb, ml, mr float64) ([]engine.PaperTemplate, error) {
	if td == nil {
		return nil, fmt.Errorf("缺少表格数据")
	}
	if strings.TrimSpace(name) == "" {
		name = "未命名表格"
	}
	t := engine.PaperTemplate{
		Name: name, PaperWidth: pw, PaperHeight: ph,
		MarginTop: mt, MarginBottom: mb, MarginLeft: ml, MarginRight: mr,
		TemplateType: "custom", TableData: td.ToMap(),
		CustomLinesData: engine.TableToCustomLines(td), PageCount: 1,
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.store != nil {
		if err := a.store.SaveTemplate(t, false); err != nil {
			return nil, err
		}
	}
	return a.allTemplatesLocked(), nil
}

// SaveCustomTemplate stores a free-form line template (requires >=1 writable horizontal line).
func (a *App) SaveCustomTemplate(name string, lines []engine.CustomLine, pw, ph, mt, mb, ml, mr float64) ([]engine.PaperTemplate, error) {
	writable := 0
	for _, cl := range lines {
		if cl.LineType == "horizontal" && cl.Writable {
			writable++
		}
	}
	if writable == 0 {
		return nil, fmt.Errorf("至少需要一条可书写的横线")
	}
	if strings.TrimSpace(name) == "" {
		name = "未命名模板"
	}
	t := engine.PaperTemplate{
		Name: name, PaperWidth: pw, PaperHeight: ph,
		MarginTop: mt, MarginBottom: mb, MarginLeft: ml, MarginRight: mr,
		TemplateType: "custom", CustomLinesData: engine.CustomLinesToRaw(lines), PageCount: 1,
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.store != nil {
		if err := a.store.SaveTemplate(t, false); err != nil {
			return nil, err
		}
	}
	return a.allTemplatesLocked(), nil
}

// GetTemplate returns one template (for editors/dialogs).
func (a *App) GetTemplate(name string) (*engine.PaperTemplate, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.template.Name == name {
		cp := a.template
		cp.PageCount = 1
		return &cp, nil
	}
	if a.store != nil {
		if t, err := a.store.GetTemplate(name); err == nil && t != nil {
			return t, nil
		}
	}
	for _, t := range engine.BuiltinTemplates() {
		if t.Name == name {
			cp := t
			return &cp, nil
		}
	}
	return nil, fmt.Errorf("模板不存在: %s", name)
}

// SetTemplate selects a template by name from the database/builtins.
func (a *App) SetTemplate(name string) (PreviewResult, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	var found *engine.PaperTemplate
	if a.store != nil {
		if t, err := a.store.GetTemplate(name); err == nil && t != nil {
			found = t
		}
	}
	if found == nil {
		for _, t := range engine.BuiltinTemplates() {
			if t.Name == name {
				cp := t
				found = &cp
				break
			}
		}
	}
	if found == nil {
		return PreviewResult{}, fmt.Errorf("模板不存在: %s", name)
	}
	found.PageCount = a.template.PageCount
	if found.PageCount < 1 {
		found.PageCount = 1
	}
	a.template = *found
	engine.NormalizeTableTemplate(&a.template)
	a.settings.TemplateName = name
	return a.previewLocked(a.currentPageIdx), nil
}

// SetCustomTemplate installs a custom PaperTemplate directly (not persisted).
func (a *App) SetCustomTemplate(t engine.PaperTemplate) (PreviewResult, error) {
	if t.PageCount < 1 {
		t.PageCount = 1
	}
	engine.NormalizeTableTemplate(&t)
	a.mu.Lock()
	a.template = t
	a.settings.TemplateName = t.Name
	res := a.previewLocked(a.currentPageIdx)
	a.mu.Unlock()
	return res, nil
}

/* ───────────────────────── document / settings ───────────────────────── */

// SetText updates the document text and recomputes layout.
func (a *App) SetText(text string) PreviewResult {
	a.mu.Lock()
	a.text = text
	res := a.previewLocked(a.currentPageIdx)
	a.mu.Unlock()
	return res
}

// SetWriteParams updates pen/layout/deform parameters.
func (a *App) SetWriteParams(params engine.WriteParams) PreviewResult {
	a.mu.Lock()
	a.settings.WriteParams = params
	res := a.previewLocked(a.currentPageIdx)
	a.mu.Unlock()
	return res
}

// SetAxisConfig updates machine axis directions.
func (a *App) SetAxisConfig(axis engine.AxisConfig) PreviewResult {
	a.mu.Lock()
	a.settings.Axis = axis
	res := a.previewLocked(a.currentPageIdx)
	a.mu.Unlock()
	return res
}

// SetPageCount sets the number of sheets in the document.
func (a *App) SetPageCount(n int) PreviewResult {
	if n < 1 {
		n = 1
	}
	a.mu.Lock()
	a.template.PageCount = n
	if a.currentPageIdx >= n {
		a.currentPageIdx = n - 1
	}
	res := a.previewLocked(a.currentPageIdx)
	a.mu.Unlock()
	return res
}

// SetLineAlignment sets alignment for a line (0=left, 1=center, 2=right).
func (a *App) SetLineAlignment(lineIdx, align int) PreviewResult {
	a.mu.Lock()
	for len(a.lineAlignments) <= lineIdx {
		a.lineAlignments = append(a.lineAlignments, 0)
	}
	a.lineAlignments[lineIdx] = align
	res := a.previewLocked(a.currentPageIdx)
	a.mu.Unlock()
	return res
}

// BumpRefreshSeed re-rolls the per-line random handwriting variation.
func (a *App) BumpRefreshSeed() PreviewResult {
	a.mu.Lock()
	a.refreshSeed++
	res := a.previewLocked(a.currentPageIdx)
	a.mu.Unlock()
	return res
}

// SetCharAdjustment sets or clears a per-character tweak and persists font.json.
func (a *App) SetCharAdjustment(char string, adj *engine.CharAdjustment) PreviewResult {
	a.mu.Lock()
	if adj == nil {
		delete(a.charAdjustments, char)
	} else {
		if adj.Char == "" {
			adj.Char = char
		}
		if adj.ScaleX == 0 {
			adj.ScaleX = 1
		}
		if adj.ScaleY == 0 {
			adj.ScaleY = 1
		}
		a.charAdjustments[char] = adj
	}
	_ = engine.SaveCharAdjustments(a.charAdjustPath(), a.charAdjustments)
	res := a.previewLocked(a.currentPageIdx)
	a.mu.Unlock()
	return res
}

// GetCharAdjustments returns all active per-character tweaks.
func (a *App) GetCharAdjustments() map[string]*engine.CharAdjustment {
	a.mu.Lock()
	defer a.mu.Unlock()
	out := make(map[string]*engine.CharAdjustment, len(a.charAdjustments))
	for k, v := range a.charAdjustments {
		cp := *v
		out[k] = &cp
	}
	return out
}

// ClearCharAdjustments removes every per-character tweak.
func (a *App) ClearCharAdjustments() PreviewResult {
	a.mu.Lock()
	a.charAdjustments = map[string]*engine.CharAdjustment{}
	_ = engine.SaveCharAdjustments(a.charAdjustPath(), a.charAdjustments)
	res := a.previewLocked(a.currentPageIdx)
	a.mu.Unlock()
	return res
}

// GetBootstrap returns the full initial UI state.
func (a *App) GetBootstrap() Bootstrap {
	a.mu.Lock()
	defer a.mu.Unlock()
	fonts := a.scanFontsLocked()
	fontMap := make(map[string]string, len(a.fontMap))
	for k, v := range a.fontMap {
		fontMap[k] = v
	}
	fwVals := map[int]string{}
	if a.store != nil {
		if m, err := a.store.FirmwareParamGetAll("default"); err == nil {
			fwVals = m
		}
	}
	tableTables := map[string]string{}
	for _, t := range a.allTemplatesLocked() {
		if t.TableData != nil {
			if b, err := json.Marshal(t.TableData); err == nil {
				tableTables[t.Name] = string(b)
			}
		}
	}
	pageCount := a.template.PageCount
	if pageCount < 1 {
		pageCount = 1
	}
	return Bootstrap{
		Settings:        a.settings,
		Fonts:           fonts,
		FontMap:         fontMap,
		FontMix:         a.settings.FontMix,
		Templates:       a.allTemplatesLocked(),
		TemplateRows:    a.templateRowsLocked(),
		Presets:         a.presetRowsLocked(),
		Ports:           engine.ListPorts(),
		Text:            a.text,
		Preview:         a.previewLocked(a.currentPageIdx),
		Device:          a.grbl.GetStatus(),
		DataDirs: map[string]string{
			"fonts":       a.fontsDir,
			"settings":    engine.SettingsPath(),
			"char_adjust": a.charAdjustPath(),
			"database":    engine.StorePath(),
			"cwd":         func() string { wd, _ := os.Getwd(); return wd }(),
		},
		CharAdjustments:       a.charAdjustments,
		CharSizes:             a.charSizes,
		CharVAligns:           a.charAlign.VAligns,
		DistributeRanges:      a.charAlign.Distribute,
		FirmwareDefs:          engine.FirmwareParamDefs,
		FirmwareGroups:        engine.FirmwareParamGroups(),
		FirmwareValues:        fwVals,
		MissingChars:          engine.ScanMissingChars(a.text, a.font, a.loadedFonts),
		WritingOriginSet:      a.writingOriginSet,
		AutoSetOrigin:         a.settings.AutoSetOrigin,
		SameOriginForRotation: a.settings.SameOriginForRotation,
		PageCount:             pageCount,
		TemplateTables:        tableTables,
	}
}

func (a *App) presetRowsLocked() []PresetRow {
	var out []PresetRow
	if a.store != nil {
		if list, err := a.store.PresetList(); err == nil {
			for _, p := range list {
				out = append(out, PresetRow{Name: p.Name, Category: p.Category, IsBuiltin: p.IsBuiltin})
			}
			return out
		}
	}
	for name := range store.BuiltinPresets() {
		out = append(out, PresetRow{Name: name, Category: "内置", IsBuiltin: true})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// SetAppSetting updates one app-level option exposed in the settings UI.
func (a *App) SetAppSetting(key string, value interface{}) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	toBool := func(v interface{}) bool {
		b, _ := v.(bool)
		return b
	}
	toInt := func(v interface{}) int {
		if f, ok := v.(float64); ok {
			return int(f)
		}
		if i, ok := v.(int); ok {
			return i
		}
		return 0
	}
	switch key {
	case "vertical_alignment":
		a.settings.VerticalAlignment = toInt(value)
	case "auto_delete_blank_pages":
		a.settings.AutoDeleteBlankPages = toBool(value)
	case "auto_set_origin":
		a.settings.AutoSetOrigin = toBool(value)
	case "same_origin_for_rotation":
		a.settings.SameOriginForRotation = toBool(value)
	case "finish_action":
		act, ok := value.(string)
		if !ok || (act != "home" && act != "stay") {
			return fmt.Errorf("无效的书写完成动作: %v", value)
		}
		a.settings.FinishAction = act
	case "rendering_log":
		a.settings.RenderLog = toBool(value)
	case "auto_save_log":
		a.settings.AutoSaveLog = toBool(value)
	default:
		return fmt.Errorf("未知设置项: %s", key)
	}
	return nil
}

// SaveSettings persists the current configuration to setting.ini.
func (a *App) SaveSettings() error {
	a.mu.Lock()
	s := a.settings
	a.mu.Unlock()
	return engine.SaveSettings(engine.SettingsPath(), s)
}

// ReloadSettings re-reads setting.ini and reapplies font mix.
func (a *App) ReloadSettings() (engine.Settings, error) {
	s, err := engine.LoadSettings(engine.SettingsPath())
	if err != nil {
		return s, err
	}
	a.mu.Lock()
	a.settings = s
	_ = a.loadInitialFonts()
	a.mu.Unlock()
	return s, nil
}

/* ───────────────────────── presets ───────────────────────── */

// SavePreset stores current write params under a name.
func (a *App) SavePreset(name string) ([]PresetRow, error) {
	if strings.TrimSpace(name) == "" {
		return nil, fmt.Errorf("预设名称不能为空")
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.store != nil {
		if err := a.store.SetPreset(name, a.settings.WriteParams, "自定义", false); err != nil {
			return nil, err
		}
	}
	a.settings.PresetName = name
	return a.presetRowsLocked(), nil
}

// ApplyPreset loads a preset's write params.
func (a *App) ApplyPreset(name string) (PreviewResult, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.store == nil {
		return PreviewResult{}, fmt.Errorf("预设存储不可用")
	}
	p, err := a.store.GetPreset(name)
	if err != nil || p == nil {
		return PreviewResult{}, fmt.Errorf("预设不存在: %s", name)
	}
	a.settings.WriteParams = *p
	a.settings.PresetName = name
	return a.previewLocked(a.currentPageIdx), nil
}

// DeletePreset removes a custom preset.
func (a *App) DeletePreset(name string) ([]PresetRow, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.store != nil {
		if err := a.store.DeletePreset(name); err != nil {
			return nil, err
		}
	}
	return a.presetRowsLocked(), nil
}

/* ───────────────────────── missing chars ───────────────────────── */

// preloadAllFontsLocked mirrors MainWindow._preload_all_fonts: every font in the
// catalog is loaded so missing-char fallbacks can be offered by font name.
func (a *App) preloadAllFontsLocked() {
	for name := range a.fontMap {
		if _, ok := a.loadedFonts[name]; !ok {
			_ = a.loadFontByNameLocked(name)
		}
	}
}

// ScanMissingChars scans the current text against all available fonts.
func (a *App) ScanMissingChars(text string) []engine.MissingChar {
	a.mu.Lock()
	defer a.mu.Unlock()
	if text == "" {
		text = a.text
	}
	a.preloadAllFontsLocked()
	return engine.ScanMissingChars(text, a.font, a.loadedFonts)
}

// ExportDiagnostics writes per-line / per-character layout diagnostics.
func (a *App) ExportDiagnostics(path string) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.font == nil {
		return fmt.Errorf("请先加载字体")
	}
	b := a.buildLayoutLocked()
	var sb strings.Builder
	fmt.Fprintf(&sb, "# Write Robot Go diagnostics\n# template=%s mode=%s pages=%d rows_per_page=%d\n",
		b.tmpl.Name, b.mode, b.tmpl.PageCount, len(b.rows))
	for _, r := range b.rows {
		fmt.Fprintf(&sb, "ROW y_top=%.3f y_bottom=%.3f x_start=%.3f x_end=%.3f\n", r[0], r[1], r[2], r[3])
	}
	for _, c := range b.chars {
		if c.CharType != "char" {
			continue
		}
		fmt.Fprintf(&sb, "CHAR %q idx=%d line=%d page=%d x=%.3f y=%.3f size=%.3f width=%.3f spacing=%.3f yoff=%.4f tilt=%.3f font=%s segs=%d\n",
			c.Char, c.CharIndex, c.LineIdx, c.PageIdx, c.X, c.Y, c.EffectiveFontSize, c.CharWidth, c.CharSpacing,
			c.VerticalOffset, c.TiltAngle, c.FontName, len(c.Segments))
	}
	return writeFileString(path, sb.String())
}

// MissingApplyResult is returned after applying substitutions/font switches.
type MissingApplyResult struct {
	Preview PreviewResult `json:"preview"`
	Text    string        `json:"text"`
}

// ApplyMissingChars replaces punctuation and switches fonts for missing chars.
func (a *App) ApplyMissingChars(subs map[string]string, fontOverrides map[string]string) MissingApplyResult {
	a.mu.Lock()
	defer a.mu.Unlock()
	if len(subs) > 0 {
		a.text = engine.ApplySubstitutions(a.text, subs)
	}
	for ch, fontName := range fontOverrides {
		if fontName == "" {
			continue
		}
		path := a.fontMap[fontName]
		if path == "" {
			continue
		}
		existing := a.charAdjustments[ch]
		entry := &engine.CharAdjustment{Char: ch, FontName: fontName, FontPath: path, ScaleX: 1, ScaleY: 1}
		if existing != nil {
			entry.FontSize = existing.FontSize
			entry.ScaleX, entry.ScaleY = existing.ScaleX, existing.ScaleY
			entry.Rotation, entry.OffsetX, entry.OffsetY = existing.Rotation, existing.OffsetX, existing.OffsetY
		}
		a.charAdjustments[ch] = entry
	}
	_ = engine.SaveCharAdjustments(a.charAdjustPath(), a.charAdjustments)
	return MissingApplyResult{Preview: a.previewLocked(a.currentPageIdx), Text: a.text}
}

// CharSizeEntry sets a per-character font size (mm) at a rune offset in the
// original text; size <= 0 removes the override at that offset.
type CharSizeEntry struct {
	Offset int     `json:"offset"`
	Size   float64 `json:"size"`
}

// SetCharSizes applies Word-style per-selection font size overrides.
func (a *App) SetCharSizes(entries []CharSizeEntry) (PreviewResult, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.charSizes == nil {
		a.charSizes = map[int]float64{}
	}
	for _, e := range entries {
		if e.Offset < 0 {
			continue
		}
		if e.Size <= 0 {
			delete(a.charSizes, e.Offset)
		} else {
			a.charSizes[e.Offset] = e.Size
		}
	}
	_ = engine.SaveCharSizes(engine.CharSizesPath(), a.charSizes)
	return a.previewLocked(a.currentPageIdx), nil
}

// remapSizesToJoined converts original-text rune offsets into offsets of the
// soft-wrap joined layout string used by Pipeline.ComputePositions.
func (a *App) remapSizesToJoined(orig map[int]float64, wi wrapInfo) map[int]float64 {
	if len(orig) == 0 || len(wi.origStarts) == 0 {
		return nil
	}
	endText := utf8.RuneCountInString(a.text) + 1
	out := map[int]float64{}
	for off, sz := range orig {
		for li, start := range wi.origStarts {
			end := endText
			if li+1 < len(wi.origStarts) {
				end = wi.origStarts[li+1]
			}
			if off >= start && off < end && li < len(wi.joinedStarts) {
				out[wi.joinedStarts[li]+(off-start)] = sz
				break
			}
		}
	}
	return out
}

// SetRowsPerPage generates a lined paper with the requested number of writable
// rows per page (arbitrary row count, Word-like freedom) and activates it.
func (a *App) SetRowsPerPage(rows int) (PreviewResult, error) {
	if rows < 1 || rows > 200 {
		return PreviewResult{}, fmt.Errorf("行数需在 1..200 之间")
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	base := a.template
	w, h := base.PaperWidth, base.PaperHeight
	if w <= 0 { w = 210 }
	if h <= 0 { h = 297 }
	ml, mr, mt, mb := base.MarginLeft, base.MarginRight, base.MarginTop, base.MarginBottom
	if ml <= 0 { ml = 25 }
	if mr <= 0 { mr = 25 }
	if mt <= 0 { mt = 20 }
	if mb <= 0 { mb = 20 }
	step := (h - mt - mb) / float64(rows)
	tmpl := engine.PaperTemplate{
		Name: "自定义行数", PaperWidth: w, PaperHeight: h,
		MarginTop: mt, MarginBottom: mb, MarginLeft: ml, MarginRight: mr,
		TemplateType: "lined", ColSpacing: base.ColSpacing, PageCount: 1,
	}
	for i := 0; i <= rows; i++ {
		y := mt + float64(i)*step
		tmpl.Lines = append(tmpl.Lines, engine.TemplateLine{Y: y, XStart: ml, XEnd: w - mr, LineType: "solid"})
	}
	if base.ColSpacing > 0 {
		for x := ml; x <= w-mr+0.01; x += base.ColSpacing {
			tmpl.Lines = append(tmpl.Lines, engine.TemplateLine{Y: x, XStart: mt, XEnd: h - mb, LineType: "vertical"})
		}
	}
	if a.store != nil {
		_ = a.store.SaveTemplate(tmpl, false)
	}
	a.template = tmpl
	a.settings.TemplateName = tmpl.Name
	a.settings.WriteParams.LineSpacing = step
	_ = engine.SaveSettings(engine.SettingsPath(), a.settings)
	a.currentPageIdx = 0
	return a.previewLocked(a.currentPageIdx), nil
}

// CharVAlignEntry sets vertical alignment for one rune offset in the original
// text: 0=bottom, 1=center, 2=top; v_align < 0 clears the override.
type CharVAlignEntry struct {
	Offset  int `json:"offset"`
	VAlign  int `json:"v_align"`
}

func (a *App) SetCharVAlign(entries []CharVAlignEntry) (PreviewResult, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	for _, e := range entries {
		if e.Offset < 0 { continue }
		if e.VAlign < 0 {
			delete(a.charAlign.VAligns, e.Offset)
		} else {
			a.charAlign.VAligns[e.Offset] = e.VAlign
		}
	}
	_ = engine.SaveCharAlign(engine.CharAlignPath(), a.charAlign)
	return a.previewLocked(a.currentPageIdx), nil
}

// SetDistributeRange marks a [lo, hi) rune range in the original text to be
// distributed evenly across its row. lo < 0 clears all ranges.
func (a *App) SetDistributeRange(lo, hi int) (PreviewResult, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if lo < 0 {
		a.charAlign.Distribute = nil
	} else if hi > lo {
		var kept [][2]int
		for _, r := range a.charAlign.Distribute {
			if r[1] <= lo || r[0] >= hi { kept = append(kept, r) }
		}
		kept = append(kept, [2]int{lo, hi})
		a.charAlign.Distribute = kept
	}
	_ = engine.SaveCharAlign(engine.CharAlignPath(), a.charAlign)
	return a.previewLocked(a.currentPageIdx), nil
}

// remapOffset converts an original-text rune offset into the corresponding
// offset of the soft-wrap joined layout string.
func (a *App) remapOffset(off int, wi wrapInfo) int {
	if len(wi.origStarts) == 0 { return off }
	endText := utf8.RuneCountInString(a.text) + 1
	for li, start := range wi.origStarts {
		end := endText
		if li+1 < len(wi.origStarts) { end = wi.origStarts[li+1] }
		if off >= start && off < end && li < len(wi.joinedStarts) {
			return wi.joinedStarts[li] + (off - start)
		}
	}
	return off
}
