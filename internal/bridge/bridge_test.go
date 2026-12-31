package bridge

import (
	"net"
	"strings"
	"testing"
	"time"
)

func TestPumpBidirectionalAndStopOnTCPDrop(t *testing.T) {
	tcpPump, tcpOther := net.Pipe()
	serPump, serOther := net.Pipe() // net.Conn satisfies SerialConn
	p := &Pump{}
	p.Start(tcpPump, serPump, "10.0.0.5:23", "COM21")
	defer p.Stop()

	// WiFi/software -> bridge -> serial peer (status query from the other software)
	go func() { _, _ = tcpOther.Write([]byte("?\n")) }()
	_ = serOther.SetReadDeadline(time.Now().Add(2 * time.Second))
	buf := make([]byte, 16)
	n, err := serOther.Read(buf)
	if err != nil || string(buf[:n]) != "?\n" {
		t.Fatalf("tcp->serial got %q err=%v", string(buf[:n]), err)
	}

	// serial peer -> bridge -> WiFi/software
	go func() { _, _ = serOther.Write([]byte("ok\n")) }()
	_ = tcpOther.SetReadDeadline(time.Now().Add(2 * time.Second))
	n, err = tcpOther.Read(buf)
	if err != nil || string(buf[:n]) != "ok\n" {
		t.Fatalf("serial->tcp got %q err=%v", string(buf[:n]), err)
	}

	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		s := p.Snapshot()
		if s.ToSerial == 2 && s.ToWifi == 3 && s.Running && s.WifiAddr == "10.0.0.5:23" && s.SerialPort == "COM21" {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	s := p.Snapshot()
	if s.ToSerial != 2 || s.ToWifi != 3 {
		t.Fatalf("counters toSerial=%d toWifi=%d, want 2/3", s.ToSerial, s.ToWifi)
	}

	// Dropping the TCP side must stop the pump and record why.
	_ = tcpOther.Close()
	deadline = time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) && p.Snapshot().Running {
		time.Sleep(10 * time.Millisecond)
	}
	s = p.Snapshot()
	if s.Running {
		t.Fatal("pump still running after TCP side closed")
	}
	if !strings.Contains(s.LastError, "WiFi 连接已断开") {
		t.Fatalf("lastErr = %q, want WiFi disconnected", s.LastError)
	}
	// Stop after stop must be a safe no-op.
	p.Stop()
	p.Stop()
}

func TestPumpExplicitStopClean(t *testing.T) {
	tcpPump, tcpOther := net.Pipe()
	serPump, serOther := net.Pipe()
	defer tcpOther.Close()
	defer serOther.Close()
	p := &Pump{}
	p.Start(tcpPump, serPump, "a:23", "COM30")
	time.Sleep(30 * time.Millisecond)
	p.Stop()
	s := p.Snapshot()
	if s.Running {
		t.Fatal("still running after Stop")
	}
	if s.LastError != "" {
		t.Fatalf("explicit Stop set lastErr = %q", s.LastError)
	}
}
