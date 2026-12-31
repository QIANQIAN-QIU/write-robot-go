//go:build windows

// Package vserial locates com0com (a free virtual serial port driver for
// Windows), creates COM port pairs and lists existing pairs. A pair like
// COM20 <-> COM21 lets the bridge occupy one end while any serial-only
// application talks to the other end.
package vserial

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"golang.org/x/sys/windows/registry"
)

// Pair is one com0com null-modem pair.
type Pair struct {
	Index string `json:"index"`
	PortA string `json:"port_a"`
	PortB string `json:"port_b"`
}

// Info is the detection result reported to the UI.
type Info struct {
	Installed bool   `json:"installed"`
	Setupc    string `json:"setupc"`
	Pairs     []Pair `json:"pairs"`
	Err       string `json:"err,omitempty"`
}

// FindSetupc returns the path of com0com's setupc.exe or "" if not found.
func FindSetupc() string {
	var cands []string
	for _, env := range []string{"ProgramFiles(x86)", "ProgramFiles"} {
		if root := os.Getenv(env); root != "" {
			cands = append(cands,
				filepath.Join(root, "com0com", "setupc.exe"),
				filepath.Join(root, "com0com", "x64", "setupc.exe"),
			)
		}
	}
	// Uninstall registry record (if any).
	for _, key := range []string{
		`SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall\com0com`,
		`SOFTWARE\WOW6432Node\Microsoft\Windows\CurrentVersion\Uninstall\com0com`,
	} {
		func() {
			k, err := registry.OpenKey(registry.LOCAL_MACHINE, key, registry.QUERY_VALUE)
			if err != nil {
				return
			}
			defer k.Close()
			if loc, _, err := k.GetStringValue("InstallLocation"); err == nil && loc != "" {
				cands = append(cands, filepath.Join(loc, "setupc.exe"))
			}
			if un, _, err := k.GetStringValue("UninstallString"); err == nil && un != "" {
				d := filepath.Dir(strings.Trim(un, `"`))
				cands = append(cands, filepath.Join(d, "setupc.exe"))
			}
		}()
	}
	if p, err := exec.LookPath("setupc.exe"); err == nil {
		cands = append(cands, p)
	}
	for _, c := range cands {
		if st, err := os.Stat(c); err == nil && !st.IsDir() {
			return c
		}
	}
	return ""
}

var (
	reCNC   = regexp.MustCompile(`(?i)^(CNC[AB])(\d+)$`)
	rePortN = regexp.MustCompile(`(?i)^PortName=(.*)$`)
	reAnyPn = regexp.MustCompile(`(?i)PortName=([^\s-]+)`)
)

// ParseListOutput parses the text produced by `setupc list`.
// Typical output:
//
//	CNCA0 PortName=COM20
//	CNCB0 PortName=COM21
//
// (a one-line form "CNCA0 PortName=COM20 - PortName=COM21" is also accepted).
func ParseListOutput(out string) []Pair {
	type slot struct{ a, b string }
	slots := map[string]*slot{}
	var order []string
	get := func(idx string) *slot {
		s := slots[idx]
		if s == nil {
			s = &slot{}
			slots[idx] = s
			order = append(order, idx)
		}
		return s
	}
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, ";") {
			continue
		}
		fields := strings.Fields(line)
		idx, kind := "", ""
		for _, f := range fields {
			if m := reCNC.FindStringSubmatch(f); m != nil {
				kind = strings.ToUpper(m[1])
				idx = m[2]
				break
			}
		}
		if idx == "" {
			continue
		}
		var ports []string
		for _, f := range fields {
			if m := rePortN.FindStringSubmatch(f); m != nil {
				v := strings.Trim(strings.TrimSpace(m[1]), `"`)
				if v != "" {
					ports = append(ports, v)
				}
			}
		}
		if len(ports) == 0 {
			// One-line combined form: "CNCA0 PortName=COM20 - PortName=COM21".
			for _, m := range reAnyPn.FindAllStringSubmatch(line, -1) {
				ports = append(ports, strings.TrimSpace(m[1]))
			}
		}
		if len(ports) == 0 {
			continue
		}
		s := get(idx)
		switch {
		case kind == "CNCA":
			s.a = ports[0]
			if len(ports) > 1 && s.b == "" {
				s.b = ports[1]
			}
		case kind == "CNCB":
			s.b = ports[0]
		default:
			if len(ports) > 1 {
				s.a, s.b = ports[0], ports[1]
			} else if s.a == "" {
				s.a = ports[0]
			} else {
				s.b = ports[0]
			}
		}
	}
	sort.SliceStable(order, func(i, j int) bool {
		ai, _ := strconv.Atoi(order[i])
		aj, _ := strconv.Atoi(order[j])
		return ai < aj
	})
	var pairs []Pair
	for _, idx := range order {
		s := slots[idx]
		if s.a == "" && s.b == "" {
			continue
		}
		if strings.EqualFold(s.a, "COM#") {
			s.a = ""
		}
		if strings.EqualFold(s.b, "COM#") {
			s.b = ""
		}
		if s.a == "" && s.b == "" {
			continue
		}
		pairs = append(pairs, Pair{Index: idx, PortA: s.a, PortB: s.b})
	}
	return pairs
}

func runSetupc(setupc string, timeout time.Duration, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, setupc, args...)
	// setupc loads com0com.inf from its own directory (via SetupAPI); running
	// it with the caller's cwd (e.g. the exe folder) fails with "SetupOpenInfFile
	// ... com0com.inf: The system cannot find the file specified".
	cmd.Dir = filepath.Dir(setupc)
	hideWindow(cmd)
	out, err := cmd.CombinedOutput()
	return string(out), err
}

// ListPairs asks com0com for its configured port pairs.
func ListPairs(setupc string) ([]Pair, error) {
	out, err := runSetupc(setupc, 8*time.Second, "list")
	pairs := ParseListOutput(out)
	if err != nil && len(pairs) == 0 {
		return nil, fmt.Errorf("读取 com0com 端口对失败: %v %s", err, strings.TrimSpace(out))
	}
	return pairs, nil
}

// CreatePair asks com0com to create a new null-modem pair. Port names may be
// given as "COM20" or "20".
func CreatePair(setupc, portA, portB string) (string, error) {
	a, b := normPort(portA), normPort(portB)
	if a == "" || b == "" {
		return "", fmt.Errorf("端口名无效")
	}
	if strings.EqualFold(a, b) {
		return "", fmt.Errorf("虚拟串口对的两个端口不能相同")
	}
	out, err := runSetupc(setupc, 25*time.Second, "install", "PortName="+a, "PortName="+b)
	time.Sleep(400 * time.Millisecond) // let Windows re-enumerate the new ports
	if err != nil {
		msg := strings.TrimSpace(out)
		if msg == "" {
			msg = err.Error()
		}
		return out, fmt.Errorf("创建虚拟串口对失败: %s", firstLine(msg))
	}
	return out, nil
}

func normPort(p string) string {
	p = strings.TrimSpace(strings.ToUpper(p))
	if p == "" {
		return ""
	}
	if strings.HasPrefix(p, "COM") {
		n, err := strconv.Atoi(p[3:])
		if err != nil || n <= 0 || n > 255 {
			return ""
		}
		return "COM" + strconv.Itoa(n)
	}
	n, err := strconv.Atoi(p)
	if err != nil || n <= 0 || n > 255 {
		return ""
	}
	return "COM" + strconv.Itoa(n)
}

func firstLine(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		s = s[:i]
	}
	return strings.TrimSpace(s)
}

// UsedPorts returns COM port names currently registered on the system.
func UsedPorts() []string {
	seen := map[string]bool{}
	var out []string
	if k, err := registry.OpenKey(registry.LOCAL_MACHINE, `HARDWARE\DEVICEMAP\SERIALCOMM`, registry.QUERY_VALUE); err == nil {
		if names, err := k.ReadValueNames(0); err == nil {
			for _, n := range names {
				if v, _, err := k.GetStringValue(n); err == nil && v != "" {
					v = strings.ToUpper(strings.TrimSpace(v))
					if !seen[v] {
						seen[v] = true
						out = append(out, v)
					}
				}
			}
		}
		_ = k.Close()
	}
	sort.Slice(out, func(i, j int) bool {
		pi := 0
		pj := 0
		if len(out[i]) > 3 {
			pi, _ = strconv.Atoi(out[i][3:])
		}
		if len(out[j]) > 3 {
			pj, _ = strconv.Atoi(out[j][3:])
		}
		return pi < pj
	})
	return out
}

// SuggestPair picks two free COM names for a new pair (e.g. COM20 / COM21).
func SuggestPair(pairs []Pair) (string, string) {
	used := map[string]bool{}
	for _, p := range UsedPorts() {
		used[p] = true
	}
	for _, pr := range pairs {
		if pr.PortA != "" {
			used[pr.PortA] = true
		}
		if pr.PortB != "" {
			used[pr.PortB] = true
		}
	}
	var free []string
	for n := 10; n <= 80 && len(free) < 2; n++ {
		name := "COM" + strconv.Itoa(n)
		if !used[name] {
			free = append(free, name)
		}
	}
	if len(free) < 2 {
		return "", ""
	}
	return free[0], free[1]
}

// Detect finds com0com and lists its pairs.
func Detect() Info {
	setupc := FindSetupc()
	if setupc == "" {
		return Info{Installed: false}
	}
	pairs, err := ListPairs(setupc)
	info := Info{Installed: true, Setupc: setupc, Pairs: pairs}
	if err != nil {
		info.Err = err.Error()
	}
	return info
}
