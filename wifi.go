package main

import (
	"fmt"
	"net"
	"strconv"
	"time"

	"github.com/QIANQIAN-QIU/writerobot-core/wifidev"
)

// WifiDevice is one LAN host that answered the GRBL status query on TCP 23.
type WifiDevice struct {
	IP     string `json:"ip"`
	Port   int    `json:"port"`
	Status string `json:"status"`
}

// normalizeWifiTarget keeps the original helper name for tests.
func normalizeWifiTarget(raw string, port int) (string, int, error) {
	return wifidev.NormalizeTarget(raw, port)
}

func lanScanTargets() []string { return wifidev.ScanTargets() }

func probeGRBLWifi(ip string, port int, timeout time.Duration) (string, bool) {
	return wifidev.Probe(ip, port, timeout)
}

// ConnectWifi connects to a WiFi-enabled writer over GRBL's raw TCP port
// (default 23). The rest of the pipeline (writing, jogging, firmware params,
// manual G-code) uses the same GRBLWorker stream as the USB serial port.
func (a *App) ConnectWifi(host string, port int) error {
	h, p, err := wifidev.NormalizeTarget(host, port)
	if err != nil {
		return err
	}
	if a.grbl.IsSending() {
		return fmt.Errorf("正在书写中，请先停止书写再切换连接")
	}
	// The firmware accepts a single TCP client; drop any existing link first.
	if a.grbl.IsConnected() {
		_ = a.grbl.Disconnect()
	}
	if err := a.ConnectDevice("tcp://"+net.JoinHostPort(h, strconv.Itoa(p)), 115200); err != nil {
		return fmt.Errorf("无法连接 WiFi 设备 %s:%d（请确认电脑已连接热点 GRBL_ESP 或与写字机在同一路由器，且 IP 正确）: %w", h, p, err)
	}
	return nil
}

// ScanWifiDevices scans the local /24 subnet(s) for GRBL devices listening on
// TCP 23 and returns the ones that answered the GRBL status query.
func (a *App) ScanWifiDevices() []WifiDevice {
	devs := wifidev.Scan(0)
	res := make([]WifiDevice, 0, len(devs))
	for _, d := range devs {
		res = append(res, WifiDevice{IP: d.IP, Port: d.Port, Status: d.Status})
	}
	return res
}
