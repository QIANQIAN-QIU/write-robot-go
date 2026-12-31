//go:build windows

package vserial

import (
	_ "embed"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// embeddedInstaller is the signed com0com 3.0.0 driver setup bundled into the
// executable so a machine without com0com can install it with one click.
//
//go:embed assets/com0com-3.0.0-setup-signed.exe
var embeddedInstaller []byte

// HasEmbeddedInstaller reports whether this build carries the com0com setup.
func HasEmbeddedInstaller() bool { return len(embeddedInstaller) > 0 }

// launchElevated starts exe with args via the "runas" verb. If the current
// process is not elevated Windows shows a UAC prompt; the call returns once
// the installer process has started.
func launchElevated(exe, args string) error {
	verb, err := windows.UTF16PtrFromString("runas")
	if err != nil {
		return err
	}
	file, err := windows.UTF16PtrFromString(exe)
	if err != nil {
		return err
	}
	var params *uint16
	if strings.TrimSpace(args) != "" {
		params, err = windows.UTF16PtrFromString(args)
		if err != nil {
			return err
		}
	}
	if err := windows.ShellExecute(0, verb, file, params, nil, windows.SW_HIDE); err != nil {
		if errors.Is(err, windows.ERROR_CANCELLED) {
			return fmt.Errorf("已取消管理员授权（UAC 窗口）")
		}
		return fmt.Errorf("无法启动安装程序: %v", err)
	}
	return nil
}

// processRunning reports whether an executable with this image name is still
// running. Used to wait until the elevated setup process has fully finished
// (files may appear before driver preinstall and device enumeration end).
func processRunning(image string) bool {
	snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return false
	}
	defer windows.CloseHandle(snap)
	var pe windows.ProcessEntry32
	pe.Size = uint32(unsafe.Sizeof(pe))
	for err = windows.Process32First(snap, &pe); err == nil; err = windows.Process32Next(snap, &pe) {
		if strings.EqualFold(windows.UTF16ToString(pe.ExeFile[:]), image) {
			return true
		}
	}
	return false
}

// InstallDriver installs com0com from the installer embedded in this binary
// when it is not already present. It prompts for elevation through UAC if
// needed and waits until setupc.exe becomes available.
func InstallDriver(timeout time.Duration) error {
	if Detect().Installed {
		return nil
	}
	if len(embeddedInstaller) == 0 {
		return fmt.Errorf("此程序未内置 com0com 安装包")
	}
	if timeout <= 0 {
		timeout = 2 * time.Minute
	}
	tmpDir, err := os.MkdirTemp("", "wr-com0com-")
	if err != nil {
		return fmt.Errorf("创建临时目录失败: %v", err)
	}
	defer os.RemoveAll(tmpDir)
	setup := filepath.Join(tmpDir, "com0com-setup.exe")
	if err := os.WriteFile(setup, embeddedInstaller, 0o700); err != nil {
		return fmt.Errorf("写出内置 com0com 安装包失败: %v", err)
	}
	if err := launchElevated(setup, "/S"); err != nil {
		return fmt.Errorf("安装 com0com 驱动失败: %v", err)
	}
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if FindSetupc() != "" && !processRunning("com0com-setup.exe") {
			if Detect().Installed {
				return nil
			}
		}
		time.Sleep(400 * time.Millisecond)
	}
	return fmt.Errorf("com0com 安装超时（等待 %s）：请确认已在 UAC 窗口点击「是」，并检查安全软件是否拦截了驱动安装",
		timeout.Round(time.Second))
}

// UninstallDriver silently removes com0com through its own uninstaller. It
// prompts for elevation through UAC if needed and waits until the driver is
// gone. Callers should stop the bridge before calling this.
func UninstallDriver(timeout time.Duration) error {
	info := Detect()
	if !info.Installed {
		return nil
	}
	if timeout <= 0 {
		timeout = 2 * time.Minute
	}
	uninstaller := filepath.Join(filepath.Dir(info.Setupc), "uninstall.exe")
	if st, err := os.Stat(uninstaller); err != nil || st.IsDir() {
		return fmt.Errorf("未找到 com0com 卸载程序: %s", uninstaller)
	}
	if err := launchElevated(uninstaller, "/S"); err != nil {
		return fmt.Errorf("卸载 com0com 驱动失败: %v", err)
	}
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if !Detect().Installed {
			return nil
		}
		time.Sleep(400 * time.Millisecond)
	}
	return fmt.Errorf("com0com 卸载超时（等待 %s）：请确认已在 UAC 窗口点击「是」",
		timeout.Round(time.Second))
}
