package main

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/wailsapp/wails/v2/pkg/runtime"
	"github.com/QIANQIAN-QIU/writerobot-core/engine"
)

func writeFileString(path, content string) error {
	return os.WriteFile(path, []byte(content), 0644)
}

// GetSettingsPath exposes the INI path for diagnostics.
func (a *App) GetSettingsPath() string { return engine.SettingsPath() }

// PickFontFile opens a native file dialog to choose a .gfont file.
func (a *App) PickFontFile() (string, error) {
	return runtime.OpenFileDialog(a.ctx, runtime.OpenDialogOptions{
		Title:            "选择 gfont 字体",
		DefaultDirectory: a.fontsDir,
		Filters:          []runtime.FileFilter{{DisplayName: "gfont 字体 (*.gfont)", Pattern: "*.gfont"}},
	})
}

// PickGCodeSavePath opens a native save dialog for G-code export.
func (a *App) PickGCodeSavePath() (string, error) { return a.PickExportGCodePath() }

// PickDiagnosticsSavePath picks a path for the layout diagnostics export.
func (a *App) PickDiagnosticsSavePath() (string, error) {
	return runtime.SaveFileDialog(a.ctx, runtime.SaveDialogOptions{
		Title:           "诊断导出",
		DefaultFilename: fmt.Sprintf("line_diag_%s.txt", time.Now().Format("20060102_150405")),
		Filters:         []runtime.FileFilter{{DisplayName: "文本文件 (*.txt)", Pattern: "*.txt"}, {DisplayName: "所有文件 (*)", Pattern: "*"}},
	})
}

// OpenDocResult is returned after opening a .wrd / .json / .txt file.
type OpenDocResult struct {
	Path    string        `json:"path"`
	Kind    string        `json:"kind"`
	Text    string        `json:"text"`
	Preview PreviewResult `json:"preview"`
}

// PickOpenDocumentPath opens the native open dialog for documents.
func (a *App) PickOpenDocumentPath() (string, error) {
	return runtime.OpenFileDialog(a.ctx, runtime.OpenDialogOptions{
		Title: "打开文档",
		Filters: []runtime.FileFilter{
			{DisplayName: "写字机器人文档 (*.wrd)", Pattern: "*.wrd"},
			{DisplayName: "JSON项目文件 (*.json)", Pattern: "*.json"},
			{DisplayName: "文本文件 (*.txt)", Pattern: "*.txt"},
			{DisplayName: "所有文件 (*)", Pattern: "*"},
		},
	})
}

// PickSaveDocumentPath opens the native save dialog for documents.
func (a *App) PickSaveDocumentPath() (string, error) {
	return runtime.SaveFileDialog(a.ctx, runtime.SaveDialogOptions{
		Title:           "另存为",
		DefaultFilename: "write_robot_doc.wrd",
		Filters: []runtime.FileFilter{
			{DisplayName: "写字机器人文档 (*.wrd)", Pattern: "*.wrd"},
			{DisplayName: "JSON项目文件 (*.json)", Pattern: "*.json"},
			{DisplayName: "文本文件 (*.txt)", Pattern: "*.txt"},
		},
	})
}

// PickExportGCodePath opens the native save dialog for G-code export.
func (a *App) PickExportGCodePath() (string, error) {
	return runtime.SaveFileDialog(a.ctx, runtime.SaveDialogOptions{
		Title:           "导出GCode",
		DefaultFilename: "write_robot.nc",
		Filters: []runtime.FileFilter{
			{DisplayName: "GCode文件 (*.nc *.gcode *.txt)", Pattern: "*.nc;*.gcode;*.txt"},
			{DisplayName: "所有文件 (*)", Pattern: "*"},
		},
	})
}

// PickTrajectorySavePath opens the native save dialog for the trajectory comparison JSON.
func (a *App) PickTrajectorySavePath() (string, error) {
	return runtime.SaveFileDialog(a.ctx, runtime.SaveDialogOptions{
		Title:           "导出轨迹坐标文件",
		DefaultFilename: "trajectory.json",
		Filters: []runtime.FileFilter{
			{DisplayName: "JSON文件 (*.json)", Pattern: "*.json"},
		},
	})
}

// PickLogSavePath opens the native save dialog for the diagnostics log.
func (a *App) PickLogSavePath() (string, error) {
	return runtime.SaveFileDialog(a.ctx, runtime.SaveDialogOptions{
		Title:           "导出日志",
		DefaultDirectory: engine.AppDir(),
		DefaultFilename: fmt.Sprintf("write_robot_log_%s.txt", time.Now().Format("20060102_150405")),
		Filters: []runtime.FileFilter{
			{DisplayName: "文本文件 (*.txt)", Pattern: "*.txt"},
			{DisplayName: "所有文件 (*)", Pattern: "*"},
		},
	})
}

// OpenDocument loads a .wrd / .json / .txt document into the app state.
func (a *App) OpenDocument(path string) (OpenDocResult, error) {
	ext := strings.ToLower(filepath.Ext(path))
	a.mu.Lock()
	defer a.mu.Unlock()
	switch ext {
	case ".wrd":
		doc, tmpl, err := engine.LoadWRD(path)
		if err != nil {
			return OpenDocResult{}, err
		}
		if doc.PageCount < 1 {
			doc.PageCount = 1
		}
		tmpl.PageCount = doc.PageCount
		a.template = tmpl
		engine.NormalizeTableTemplate(&a.template)
		a.text = strings.Join(doc.Lines, "\n")
		a.lineBreakTypes = doc.LineBreakTypes
		a.lineAlignments = doc.LineAlignments
		a.currentFilePath = path
		a.currentFileKind = "wrd"
		a.settings.TemplateName = tmpl.Name
	case ".json":
		text, params, tmpl, err := engine.LoadProjectJSON(path)
		if err != nil {
			return OpenDocResult{}, err
		}
		a.text = text
		a.settings.WriteParams = params
		tmpl.PageCount = a.template.PageCount
		if tmpl.PageCount < 1 {
			tmpl.PageCount = 1
		}
		a.template = tmpl
		a.currentFilePath = path
		a.currentFileKind = "json"
	default:
		data, err := os.ReadFile(path)
		if err != nil {
			return OpenDocResult{}, err
		}
		a.text = string(data)
		a.currentFilePath = path
		a.currentFileKind = "txt"
	}
	return OpenDocResult{
		Path: path, Kind: a.currentFileKind, Text: a.text, Preview: a.previewLocked(a.currentPageIdx),
	}, nil
}

// SaveDocument writes to the current file, or asks for a path via SaveDocumentAs.
func (a *App) SaveDocument(path string) (string, error) {
	a.mu.Lock()
	text := a.text
	params := a.settings.WriteParams
	tmpl := a.template
	aligns := append([]int(nil), a.lineAlignments...)
	breaks := append([]string(nil), a.lineBreakTypes...)
	a.mu.Unlock()

	ext := strings.ToLower(filepath.Ext(path))
	switch ext {
	case ".json":
		if err := engine.SaveProjectJSON(path, text, params, tmpl); err != nil {
			return "", err
		}
		kind := "json"
		if !strings.EqualFold(filepath.Ext(path), ".json") {
			kind = "txt"
		}
		a.mu.Lock()
		a.currentFilePath = path
		a.currentFileKind = kind
		a.mu.Unlock()
	case ".wrd":
		lines := strings.Split(text, "\n")
		if len(lines) == 0 {
			lines = []string{""}
		}
		pageCount := tmpl.PageCount
		if pageCount < 1 {
			pageCount = 1
		}
		if err := engine.SaveWRD(path, lines, breaks, aligns, pageCount, tmpl); err != nil {
			return "", err
		}
		a.mu.Lock()
		a.currentFilePath = path
		a.currentFileKind = "wrd"
		a.mu.Unlock()
	default:
		if err := writeFileString(path, text); err != nil {
			return "", err
		}
		a.mu.Lock()
		a.currentFilePath = path
		a.currentFileKind = "txt"
		a.mu.Unlock()
	}
	return path, nil
}

// ExportDocument exports the document as .wrd.
func (a *App) ExportDocument(path string) error {
	if !strings.HasSuffix(strings.ToLower(path), ".wrd") {
		path += ".wrd"
	}
	_, err := a.SaveDocument(path)
	return err
}

// PickWRDExportPath picks a .wrd export path.
func (a *App) PickWRDExportPath() (string, error) {
	return runtime.SaveFileDialog(a.ctx, runtime.SaveDialogOptions{
		Title:           "导出文档",
		DefaultFilename: "write_robot_doc.wrd",
		Filters: []runtime.FileFilter{
			{DisplayName: "写字机器人文档 (*.wrd)", Pattern: "*.wrd"},
		},
	})
}

// exportGCodeLocked builds the all-pages G-code (page_idx=None semantics) for export.
func (a *App) exportGCodeLinesLocked() ([]string, error) {
	if a.font == nil {
		return nil, fmt.Errorf("请先加载笔画字体")
	}
	if strings.TrimSpace(a.text) == "" {
		return nil, fmt.Errorf("请先输入要书写的文字")
	}
	b := a.buildLayoutLocked()
	params := a.settings.WriteParams
	axis := a.settings.Axis
	tmpl := b.tmpl
	doRotate := params.Rotate180 || params.RotateOddPages || params.RotateEvenPages
	var machine []engine.ProcessedChar
	if b.mode == "table" && b.table != nil {
		// All pages, page offsets kept (global multi-page export like Python page_idx=None).
		for _, c := range b.chars {
			cp := c
			segs := make([]engine.Segment, len(c.Segments))
			copy(segs, c.Segments)
			cp.X, cp.Y = engine.MapPoint(cp.X, cp.Y, axis)
			for i := range segs {
				segs[i].X1, segs[i].Y1 = engine.MapPoint(segs[i].X1, segs[i].Y1, axis)
				segs[i].X2, segs[i].Y2 = engine.MapPoint(segs[i].X2, segs[i].Y2, axis)
			}
			cp.Segments = segs
			machine = append(machine, cp)
		}
	} else {
		for _, c := range b.chars {
			cp := c
			segs := make([]engine.Segment, len(c.Segments))
			copy(segs, c.Segments)
			cp.X, cp.Y = engine.MapPoint(cp.X, cp.Y, axis)
			for i := range segs {
				segs[i].X1, segs[i].Y1 = engine.MapPoint(segs[i].X1, segs[i].Y1, axis)
				segs[i].X2, segs[i].Y2 = engine.MapPoint(segs[i].X2, segs[i].Y2, axis)
			}
			cp.Segments = segs
			machine = append(machine, cp)
		}
	}
	return engine.GenerateGCode(machine, params, &tmpl, &axis, nil, 0, -1, doRotate, a.font.Name), nil
}

// ExportGCodeTo writes all-pages G-code in grbl or marlin wrapper format.
func (a *App) ExportGCodeTo(path, format string) error {
	a.mu.Lock()
	lines, err := a.exportGCodeLinesLocked()
	a.mu.Unlock()
	if err != nil {
		return err
	}
	content := engine.FormatGCodeFile(lines, format)
	return writeFileString(path, content)
}

// ExportTrajectoryJSON writes per-character render vs machine coordinates.
func (a *App) ExportTrajectoryJSON(path string) error {
	if !strings.HasSuffix(strings.ToLower(path), ".json") {
		path += ".json"
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.font == nil {
		return fmt.Errorf("请先加载笔画字体")
	}
	b := a.buildLayoutLocked()
	params := a.settings.WriteParams
	axis := a.settings.Axis
	type xy struct {
		XMM float64 `json:"x_mm"`
		YMM float64 `json:"y_mm"`
	}
	type renderInfo struct {
		XMM      float64 `json:"x_mm"`
		YMM      float64 `json:"y_mm"`
		FontSize float64 `json:"font_size"`
		LineIdx  int     `json:"line_idx"`
		PageIdx  int     `json:"page_idx"`
	}
	type charEntry struct {
		Char      string     `json:"char"`
		CharIndex int        `json:"char_index"`
		Render    renderInfo `json:"render"`
		Machine   xy         `json:"machine"`
	}
	total := 0
	chars := make([]charEntry, 0, len(b.chars))
	for _, c := range b.chars {
		switch c.CharType {
		case "space", "tab", "newline":
			continue
		}
		total = len(b.chars)
		mx, my := engine.MapPoint(c.X, c.Y, axis)
		chars = append(chars, charEntry{
			Char: c.Char, CharIndex: c.CharIndex,
			Render: renderInfo{
				XMM: round3(c.X), YMM: round3(c.Y), FontSize: round3(c.EffectiveFontSize),
				LineIdx: c.LineIdx, PageIdx: c.PageIdx,
			},
			Machine: xy{XMM: round3(mx), YMM: round3(my)},
		})
	}
	_ = total
	output := map[string]interface{}{
		"summary": map[string]interface{}{
			"total_chars": len(b.chars),
			"template":    b.tmpl.Name,
			"font_size":   params.FontSize,
		},
		"characters": chars,
	}
	data, err := json.MarshalIndent(output, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0644)
}

func round3(v float64) float64 {
	return math.Round(v*1000) / 1000
}

// ExportLog writes a session diagnostics log.
func (a *App) ExportLog(path string) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	st := a.grbl.GetStatus()
	var b strings.Builder
	fmt.Fprintf(&b, "=== 写字机器人日志导出 %s ===\n", time.Now().Format("20060102_150405"))
	fmt.Fprintf(&b, "当前模板: %s\n", a.template.Name)
	fontName := "未加载"
	if a.font != nil {
		fontName = a.font.Name
	}
	fmt.Fprintf(&b, "字体: %s\n", fontName)
	fmt.Fprintf(&b, "参数: speed=%d, font_size=%g\n", a.settings.WriteParams.Speed, a.settings.WriteParams.FontSize)
	fmt.Fprintf(&b, "设备连接: %v\n", st.Connected)
	if st.Connected {
		fmt.Fprintf(&b, "当前位置: (%.2f, %.2f, %.2f)\n", st.X, st.Y, st.Z)
	}
	return writeFileString(path, b.String())
}
