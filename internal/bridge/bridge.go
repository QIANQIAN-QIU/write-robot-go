// Package bridge pumps bytes between a GRBL TCP link (WiFi writer) and a
// serial/COM port (normally one end of a com0com virtual serial pair).
package bridge

import (
	"errors"
	"net"
	"os"
	"sync"
	"sync/atomic"
	"time"
)

// SerialConn is the minimal serial interface the pump needs.
type SerialConn interface {
	Read([]byte) (int, error)
	Write([]byte) (int, error)
	Close() error
}

// Pump copies bytes in both directions until stopped or a side fails.
type Pump struct {
	mu         sync.Mutex
	running    bool
	stop       chan struct{}
	tcp        net.Conn
	ser        SerialConn
	lastErr    string
	started    time.Time
	wifiAddr   string
	serialPort string
	toSerial   atomic.Int64 // TCP -> serial (WiFi -> serial side)
	toWifi     atomic.Int64 // serial -> TCP (serial side -> WiFi)
}

// Snapshot is a point-in-time view of the pump for status display.
type Snapshot struct {
	Running    bool
	WifiAddr   string
	SerialPort string
	ToSerial   int64
	ToWifi     int64
	LastError  string
	Uptime     time.Duration
}

// Start launches the two copy loops. The pump owns closing tcp/ser from here on.
func (p *Pump) Start(tcp net.Conn, ser SerialConn, wifiAddr, serialPort string) {
	p.mu.Lock()
	if p.running {
		p.mu.Unlock()
		return
	}
	stop := make(chan struct{})
	p.running = true
	p.stop = stop
	p.tcp = tcp
	p.ser = ser
	p.lastErr = ""
	p.started = time.Now()
	p.wifiAddr = wifiAddr
	p.serialPort = serialPort
	p.toSerial.Store(0)
	p.toWifi.Store(0)
	p.mu.Unlock()

	go p.copySerialToTCP(ser, tcp, stop)
	go p.copyTCPToSerial(tcp, ser, stop)
}

func (p *Pump) copySerialToTCP(ser SerialConn, tcp net.Conn, stop chan struct{}) {
	buf := make([]byte, 4096)
	for {
		select {
		case <-stop:
			return
		default:
		}
		n, err := ser.Read(buf)
		if n > 0 {
			if _, werr := tcp.Write(buf[:n]); werr != nil {
				p.fail("WiFi 连接写入失败: " + werr.Error())
				return
			}
			p.toWifi.Add(int64(n))
		}
		if err != nil {
			if errors.Is(err, os.ErrDeadlineExceeded) {
				continue // idle line: keep waiting
			}
			select {
			case <-stop:
				return
			default:
			}
			p.fail("串口读取失败（端口可能已被关闭）: " + err.Error())
			return
		}
	}
}

func (p *Pump) copyTCPToSerial(tcp net.Conn, ser SerialConn, stop chan struct{}) {
	buf := make([]byte, 4096)
	for {
		n, err := tcp.Read(buf)
		if n > 0 {
			if _, werr := ser.Write(buf[:n]); werr != nil {
				p.fail("串口写入失败: " + werr.Error())
				return
			}
			p.toSerial.Add(int64(n))
		}
		if err != nil {
			select {
			case <-stop:
				return
			default:
			}
			p.fail("WiFi 连接已断开: " + err.Error())
			return
		}
	}
}

// fail stops the pump and records why, unless it was already stopped.
func (p *Pump) fail(msg string) {
	p.mu.Lock()
	if !p.running {
		p.mu.Unlock()
		return
	}
	p.lastErr = msg
	tcp, ser := p.shutdownLocked()
	p.mu.Unlock()
	if tcp != nil {
		_ = tcp.Close()
	}
	if ser != nil {
		_ = ser.Close()
	}
}

func (p *Pump) shutdownLocked() (net.Conn, SerialConn) {
	if p.stop != nil {
		close(p.stop)
		p.stop = nil
	}
	p.running = false
	tcp, ser := p.tcp, p.ser
	p.tcp, p.ser = nil, nil
	return tcp, ser
}

// Stop ends the bridge (idempotent).
func (p *Pump) Stop() {
	p.mu.Lock()
	tcp, ser := p.shutdownLocked()
	p.mu.Unlock()
	if tcp != nil {
		_ = tcp.Close()
	}
	if ser != nil {
		_ = ser.Close()
	}
}

// Snapshot returns the current state for polling from the UI.
func (p *Pump) Snapshot() Snapshot {
	p.mu.Lock()
	defer p.mu.Unlock()
	s := Snapshot{
		Running:    p.running,
		WifiAddr:   p.wifiAddr,
		SerialPort: p.serialPort,
		ToSerial:   p.toSerial.Load(),
		ToWifi:     p.toWifi.Load(),
		LastError:  p.lastErr,
	}
	if p.running {
		s.Uptime = time.Since(p.started)
	}
	return s
}
