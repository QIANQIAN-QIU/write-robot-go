package main

import (
	"context"
	"fmt"
	"net"
	"strconv"
	"strings"
	"sync"
	"time"

	"writerobot/internal/bridge"
	"writerobot/internal/engine"
	"writerobot/internal/vserial"
	"writerobot/internal/wifidev"
)

// BridgeApp exposes the WiFi-to-virtual-serial bridge to the Wails UI.
type BridgeApp struct {
	ctx  context.Context
	mu   sync.Mutex
	pump *bridge.Pump
}

func NewBridgeApp() *BridgeApp { return &BridgeApp{pump: &bridge.Pump{}} }

func (a *BridgeApp) startup(ctx context.Context) { a.ctx = ctx }

func (a *BridgeApp) shutdown(ctx context.Context) { a.pump.Stop() }

// BridgeState is polled by the frontend every ~500 ms.
type BridgeState struct {
	Running    bool   `json:"running"`
	WifiAddr   string `json:"wifi_addr"`
	SerialPort string `json:"serial_port"`
	ToSerial   int64  `json:"to_serial"`
	ToWifi     int64  `json:"to_wifi"`
	LastError  string `json:"last_error"`
	UptimeSec  int    `json:"uptime_sec"`
}

func (a *BridgeApp) GetState() BridgeState {
	s := a.pump.Snapshot()
	return BridgeState{
		Running: s.Running, WifiAddr: s.WifiAddr, SerialPort: s.SerialPort,
		ToSerial: s.ToSerial, ToWifi: s.ToWifi, LastError: s.LastError,
		UptimeSec: int(s.Uptime.Seconds()),
	}
}

// ListPorts lists COM ports currently registered on this PC.
func (a *BridgeApp) ListPorts() []string { return engine.ListPorts() }

// ScanWifi scans the LAN for GRBL devices answering on TCP 23.
func (a *BridgeApp) ScanWifi() []wifidev.Device { return wifidev.Scan(0) }

// VSerialInfo reports whether com0com is installed and lists its pairs.
func (a *BridgeApp) VSerialInfo() vserial.Info { return vserial.Detect() }

// CreatePairResult reports the new pair created by com0com.
type CreatePairResult struct {
	Info  vserial.Info `json:"info"`
	PortA string       `json:"port_a"`
	PortB string       `json:"port_b"`
}

// CreateVirtualPair creates a new com0com null-modem pair with free COM names.
func (a *BridgeApp) CreateVirtualPair() (CreatePairResult, error) {
	info := vserial.Detect()
	if !info.Installed {
		return CreatePairResult{Info: info}, fmt.Errorf("未检测到 com0com 虚拟串口驱动：请先安装 com0com，安装后点击「重新检测」")
	}
	portA, portB := vserial.SuggestPair(info.Pairs)
	if portA == "" || portB == "" {
		return CreatePairResult{Info: info}, fmt.Errorf("没有可用的空闲 COM 号（COM10~COM80 已占满）")
	}
	if _, err := vserial.CreatePair(info.Setupc, portA, portB); err != nil {
		return CreatePairResult{Info: info}, err
	}
	return CreatePairResult{Info: vserial.Detect(), PortA: portA, PortB: portB}, nil
}

// StartBridge dials the WiFi writer and opens the serial port, then pumps bytes.
func (a *BridgeApp) StartBridge(ip string, port int, serialPort string, baud int) error {
	h, p, err := wifidev.NormalizeTarget(ip, port)
	if err != nil {
		return err
	}
	sp := strings.TrimSpace(serialPort)
	if sp == "" {
		return fmt.Errorf("请先选择或创建虚拟串口")
	}
	if baud <= 0 {
		baud = 115200
	}
	if a.pump.Snapshot().Running {
		return fmt.Errorf("桥接已经在运行，请先停止")
	}
	addr := net.JoinHostPort(h, strconv.Itoa(p))
	tcp, err := net.DialTimeout("tcp", addr, 4*time.Second)
	if err != nil {
		return fmt.Errorf("无法连接 WiFi 写字机 %s：%v（请确认电脑已连接热点 GRBL_ESP 或与写字机在同一路由器，且 IP 正确）", addr, err)
	}
	ser, err := engine.OpenSerial(sp, baud)
	if err != nil {
		_ = tcp.Close()
		return fmt.Errorf("打开串口 %s 失败：%v（该端口可能正被其它程序占用）", sp, err)
	}
	a.pump.Start(tcp, ser, addr, sp)
	return nil
}

// StopBridge stops the pump and releases both the TCP and serial handles.
func (a *BridgeApp) StopBridge() { a.pump.Stop() }
