//go:build windows

package engine

import (
	"strings"
	"testing"

	"golang.org/x/sys/windows"
)

func TestOpenSerialDCBLayout(t *testing.T) {
	var port string
	for _, p := range ListPorts() {
		dev := portDevicePath(p)
		if dev == "" || strings.Contains(strings.ToLower(dev), "bth") {
			continue
		}
		port = p
		break
	}
	if port == "" {
		t.Skip("no non-bluetooth COM port available")
	}
	conn, err := OpenSerial(port, 115200)
	if err != nil {
		t.Skipf("cannot open %s: %v", port, err)
	}
	defer conn.Close()
	var dcb windows.DCB
	dcb.DCBlength = sizeofDCB
	if err := windows.GetCommState(conn.(*WinSerial).handle, &dcb); err != nil {
		t.Fatal(err)
	}
	if dcb.BaudRate != 115200 || dcb.ByteSize != 8 || dcb.Parity != 0 || dcb.StopBits != 0 {
		t.Fatalf("bad DCB on %s: baud=%d bytesize=%d parity=%d stopbits=%d flags=0x%x",
			port, dcb.BaudRate, dcb.ByteSize, dcb.Parity, dcb.StopBits, dcb.Flags)
	}
	const wantFlags = 0x00000001 | 0x00000010 | 0x00001000
	if dcb.Flags&wantFlags != wantFlags {
		t.Fatalf("DTR/RTS/binary flags not set on %s: 0x%x", port, dcb.Flags)
	}
}
