package vserial

import "testing"

func TestParseListOutputTwoLinePairs(t *testing.T) {
	out := "CNCA0 PortName=COM20\nCNCB0 PortName=COM21\nCNCA1 PortName=COM22 EmuBR=yes\nCNCB1 PortName=COM23\n"
	pairs := ParseListOutput(out)
	if len(pairs) != 2 {
		t.Fatalf("pairs = %+v, want 2", pairs)
	}
	if pairs[0].PortA != "COM20" || pairs[0].PortB != "COM21" {
		t.Fatalf("pair0 = %+v", pairs[0])
	}
	if pairs[1].PortA != "COM22" || pairs[1].PortB != "COM23" || pairs[1].Index != "1" {
		t.Fatalf("pair1 = %+v", pairs[1])
	}
}

func TestParseListOutputCombinedAndPlaceholder(t *testing.T) {
	pairs := ParseListOutput("CNCA0 PortName=COM30 - PortName=COM31\nCNCA1 PortName=COM# \nCNCB1 PortName=COM#\n")
	if len(pairs) != 1 || pairs[0].PortA != "COM30" || pairs[0].PortB != "COM31" {
		t.Fatalf("pairs = %+v", pairs)
	}
	if got := ParseListOutput(""); len(got) != 0 {
		t.Fatalf("empty output produced %+v", got)
	}
}

func TestNormPort(t *testing.T) {
	cases := map[string]string{
		"COM20": "COM20", "com7": "COM7", " 21 ": "COM21", "": "", "COM256": "", "abc": "", "COM0": "",
	}
	for in, want := range cases {
		if got := normPort(in); got != want {
			t.Errorf("normPort(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestSuggestPairAvoidsUsed(t *testing.T) {
	used := map[string]bool{}
	for _, p := range UsedPorts() {
		used[p] = true
	}
	a, b := SuggestPair(nil)
	if a == "" || b == "" {
		t.Skip("no free COM names in 10..80 on this machine")
	}
	if a == b || used[a] || used[b] {
		t.Fatalf("SuggestPair returned used/equal ports: %q %q (used=%v)", a, b, used)
	}
}

func TestEmbeddedInstallerPresent(t *testing.T) {
	if !HasEmbeddedInstaller() {
		t.Fatal("com0com installer is not embedded")
	}
	if len(embeddedInstaller) < 100*1024 {
		t.Fatalf("embedded installer suspiciously small: %d bytes", len(embeddedInstaller))
	}
	if string(embeddedInstaller[:2]) != "MZ" {
		t.Fatalf("embedded installer is not a PE executable (head=%q)", embeddedInstaller[:2])
	}
}
