package main

import (
	"fmt"
	"math"
	"sort"
	"strings"

	"writerobot/internal/engine"
)

// ListPorts returns available COM ports.
func (a *App) ListPorts() []string { return engine.ListPorts() }

// ConnectDevice opens a serial connection and initialises GRBL.
func (a *App) ConnectDevice(port string, baud int) error {
	if err := a.grbl.Connect(port, baud); err != nil {
		return err
	}
	a.mu.Lock()
	a.writingOriginSet = false
	a.mu.Unlock()
	return nil
}

// DisconnectDevice closes the serial connection and resets the writing origin flag.
func (a *App) DisconnectDevice() error {
	a.mu.Lock()
	a.writingOriginSet = false
	a.mu.Unlock()
	return a.grbl.Disconnect()
}

// GetDeviceStatus returns connection/sending status.
func (a *App) GetDeviceStatus() engine.GRBLStatus { return a.grbl.GetStatus() }

// SendGCode sends one manual command.
func (a *App) SendGCode(line string) (string, error) { return a.grbl.SendLine(line) }

// RequestStatus queries GRBL and returns the machine state.
func (a *App) RequestStatus() string { return a.grbl.RequestStatus() }

/* ───────────────────────── manual control ───────────────────────── */

// Jog moves the pen by relative steps using software-tracked absolute coordinates.
func (a *App) Jog(dx, dy, dz, feed float64) engine.GRBLStatus {
	a.grbl.Jog(dx, dy, dz, feed)
	return a.grbl.GetStatus()
}

// PenUp lifts the pen to the configured up Z.
func (a *App) PenUp() engine.GRBLStatus {
	a.mu.Lock()
	z := a.settings.WriteParams.PenUpZ
	a.mu.Unlock()
	a.grbl.PenUp(z)
	return a.grbl.GetStatus()
}

// PenDown lowers the pen to the configured down Z.
func (a *App) PenDown() engine.GRBLStatus {
	a.mu.Lock()
	z := a.settings.WriteParams.PenDownZ
	a.mu.Unlock()
	a.grbl.PenDown(z)
	return a.grbl.GetStatus()
}

// Home returns to device (0,0,0): lift Z then move X0 Y0 at F3000.
func (a *App) Home() engine.GRBLStatus {
	a.grbl.Home()
	return a.grbl.GetStatus()
}

// SetDeviceOrigin zeroes the device origin with G92 X0 Y0 Z0.
func (a *App) SetDeviceOrigin() engine.GRBLStatus {
	a.grbl.SetOrigin()
	return a.grbl.GetStatus()
}

// EmergencyStop sends feed hold + soft reset and invalidates the writing origin.
func (a *App) EmergencyStop() engine.GRBLStatus {
	a.grbl.EmergencyStop()
	a.mu.Lock()
	a.writingOriginSet = false
	a.mu.Unlock()
	return a.grbl.GetStatus()
}

// ResetAlarm sends $X and resets the writing origin flag.
func (a *App) ResetAlarm() engine.GRBLStatus {
	_, _ = a.grbl.SendLine("$X")
	a.mu.Lock()
	a.writingOriginSet = false
	a.mu.Unlock()
	return a.grbl.GetStatus()
}

/* ───────────────────────── firmware params ───────────────────────── */

// ReadFirmwareParams sends `$$` and returns parsed key→value params.
func (a *App) ReadFirmwareParams() (map[int]float64, error) {
	params, err := a.grbl.ReadFirmwareParams()
	if err != nil {
		return nil, err
	}
	if a.store != nil {
		for k, v := range params {
			_ = a.store.FirmwareParamSet(k, fmt.Sprintf("%g", v), "default")
		}
	}
	return params, nil
}

// WriteFirmwareParams sends changed params ($key=value) sorted by key.
func (a *App) WriteFirmwareParams(params map[int]float64) error {
	if len(params) == 0 {
		return nil
	}
	if !a.grbl.IsConnected() {
		return fmt.Errorf("设备未连接")
	}
	a.grbl.WriteFirmwareParams(params)
	if a.store != nil {
		for k, v := range params {
			_ = a.store.FirmwareParamSet(k, fmt.Sprintf("%g", v), "default")
		}
	}
	return nil
}

/* ───────────────────────── writing origin ───────────────────────── */

// SetCurrentPage stores the active page index (used by rotation-aware origin math).
func (a *App) SetCurrentPage(pageIdx int) {
	a.mu.Lock()
	a.currentPageIdx = pageIdx
	a.mu.Unlock()
}

func (a *App) needRotationLocked(pageIdx int) bool {
	mode := a.settings.WriteParams.RotateMode
	switch mode {
	case 1:
		return true
	case 2:
		return pageIdx%2 == 0
	case 3:
		return pageIdx%2 == 1
	}
	return a.settings.WriteParams.Rotate180
}

// writingOriginLocked computes the mapped G92 target for the current page.
func (a *App) writingOriginLocked(pageIdx int) (float64, float64) {
	tmpl := a.template
	if tmpl.PageCount < 1 {
		tmpl.PageCount = 1
	}
	engine.NormalizeTableTemplate(&tmpl)
	needRot := a.needRotationLocked(pageIdx)
	var normalX, normalY, rotatedX, rotatedY float64
	if engine.IsTablePaper(&tmpl) {
		td, ok := engine.TableDataFromMap(tmpl.TableData)
		if ok && td != nil {
			normalX, normalY = td.MarginLeft, td.MarginTop
			rotatedX, rotatedY = td.MarginLeft+td.TotalWidth(), td.MarginTop+td.TotalHeight()
		} else {
			normalX, normalY = tmpl.MarginLeft, tmpl.MarginTop
			rotatedX, rotatedY = normalX, normalY
		}
	} else {
		var hLines []engine.TemplateLine
		for _, l := range tmpl.Lines {
			if l.LineType == "solid" || l.LineType == "dashed" || l.LineType == "dotted" {
				hLines = append(hLines, l)
			}
		}
		sort.SliceStable(hLines, func(i, j int) bool { return hLines[i].Y < hLines[j].Y })
		if len(hLines) > 0 {
			normalX, normalY = hLines[0].XStart, hLines[0].Y
			rotatedX, rotatedY = hLines[len(hLines)-1].XEnd, hLines[len(hLines)-1].Y
		} else {
			normalX, normalY = tmpl.MarginLeft, tmpl.MarginTop
			rotatedX, rotatedY = tmpl.MarginLeft, tmpl.MarginTop
		}
	}
	x, y := normalX, normalY
	if !a.settings.SameOriginForRotation && needRot {
		// Rotate the bottom-right origin 180° around the paper centre.
		cx, cy := tmpl.PaperWidth/2.0, tmpl.PaperHeight/2.0
		x, y = 2*cx-rotatedX, 2*cy-rotatedY
	}
	return engine.MapPoint(x, y, a.settings.Axis)
}

// GetWritingOrigin returns the mapped writing origin coordinates for the current page.
func (a *App) GetWritingOrigin() map[string]float64 {
	a.mu.Lock()
	defer a.mu.Unlock()
	x, y := a.writingOriginLocked(a.currentPageIdx)
	return map[string]float64{"x": x, "y": y}
}

// SetWritingOrigin sets the current pen position as the writing origin via G92.
func (a *App) SetWritingOrigin() (map[string]float64, error) {
	if !a.grbl.IsConnected() {
		return nil, fmt.Errorf("设备未连接，无法设置书写原点")
	}
	if a.grbl.IsSending() {
		return nil, fmt.Errorf("正在书写中，请先停止书写再设置书写原点")
	}
	x, y := a.setWritingOriginInternal()
	return map[string]float64{"x": x, "y": y}, nil
}

func (a *App) setWritingOriginInternal() (float64, float64) {
	a.mu.Lock()
	x, y := a.writingOriginLocked(a.currentPageIdx)
	a.writingOriginSet = true
	a.mu.Unlock()
	a.grbl.SetOriginAt(x, y, 0.0)
	return x, y
}

// GotoWritingOrigin lifts the pen and moves back to the writing origin.
func (a *App) GotoWritingOrigin() (map[string]float64, error) {
	if !a.grbl.IsConnected() {
		return nil, fmt.Errorf("设备未连接，无法回书写原点")
	}
	if a.grbl.IsSending() {
		return nil, fmt.Errorf("正在书写中，请先停止书写再回书写原点")
	}
	a.mu.Lock()
	x, y := a.writingOriginLocked(a.currentPageIdx)
	a.mu.Unlock()
	_, _ = a.grbl.SendLine("G0 Z0.0")
	_, _ = a.grbl.SendLine(fmt.Sprintf("G0 X%.2f Y%.2f", x, y))
	a.grbl.SetPos(x, y, 0.0)
	return map[string]float64{"x": x, "y": y}, nil
}

// IsWritingOriginSet reports whether the writing origin has been set this session.
func (a *App) IsWritingOriginSet() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.writingOriginSet
}

func (a *App) checkWriteReadyLocked() error {
	if !a.grbl.IsConnected() {
		return fmt.Errorf("设备未连接，请先连接设备")
	}
	if a.font == nil {
		return fmt.Errorf("请先加载笔画字体")
	}
	if strings.TrimSpace(a.text) == "" {
		return fmt.Errorf("请先输入要书写的文字")
	}
	if a.grbl.IsSending() {
		return fmt.Errorf("正在书写中，请先停止当前书写")
	}
	// Writing starts directly from the device origin (G92 X0 Y0 Z0 set when
	// connecting / "设设备原点"): no separate writing-origin step is required.
	return nil
}

// StartWriting generates the current page's G-code and streams it to GRBL.
func (a *App) StartWriting(pageIdx int) error {
	a.mu.Lock()
	a.currentPageIdx = pageIdx
	if err := a.checkWriteReadyLocked(); err != nil {
		a.mu.Unlock()
		return err
	}
	res, err := a.generateGCodeLocked(pageIdx, 0, -1)
	a.mu.Unlock()
	if err != nil {
		return err
	}
	// Map the current pen position (device origin) to the page start so the
	// job begins right under the pen head instead of being shifted by one
	// page margin (previously first row landed two rows lower).
	a.setWritingOriginInternal()
	return a.grbl.StartSend(strings.Split(res.GCode, "\n"))
}

// StartWritingRange streams G-code for [startChar, endChar) on a page (continuation).
func (a *App) StartWritingRange(pageIdx, startChar, endChar int) error {
	a.mu.Lock()
	a.currentPageIdx = pageIdx
	if err := a.checkWriteReadyLocked(); err != nil {
		a.mu.Unlock()
		return err
	}
	res, err := a.generateGCodeLocked(pageIdx, startChar, endChar)
	a.mu.Unlock()
	if err != nil {
		return err
	}
	a.setWritingOriginInternal()
	return a.grbl.StartSend(strings.Split(res.GCode, "\n"))
}

// PauseWriting pauses the active stream.
func (a *App) PauseWriting() { a.grbl.Pause() }

// ResumeWriting resumes the active stream.
func (a *App) ResumeWriting() { a.grbl.Resume() }

// StopWriting stops the active stream and invalidates the writing origin.
func (a *App) StopWriting() {
	a.grbl.Stop()
	a.mu.Lock()
	a.writingOriginSet = false
	a.mu.Unlock()
	a.grbl.SetPos(a.grbl.GetStatus().X, a.grbl.GetStatus().Y, a.grbl.GetStatus().Z)
}

// returnToOriginAfterWrite lifts the pen and returns to the page start (the
// physical spot where the pen head was placed = device origin). G92 aligned
// that spot to writingOriginLocked(), so moving to (0,0) would land one page
// margin away from where writing actually began.
func (a *App) returnToOriginAfterWrite() {
	if !a.grbl.IsConnected() || a.grbl.IsSending() {
		return
	}
	a.mu.Lock()
	x, y := a.writingOriginLocked(a.currentPageIdx)
	a.mu.Unlock()
	_, _ = a.grbl.SendLine("G0 Z0.0")
	_, _ = a.grbl.SendLine(fmt.Sprintf("G0 X%.2f Y%.2f", x, y))
	a.grbl.SetPos(x, y, 0)
}

/* ───────────────────────── helpers ───────────────────────── */

// FloatEqual compares two floats within 1e-9 (exposed for diagnostics).
func FloatEqual(a, b float64) bool { return math.Abs(a-b) < 1e-9 }
