//go:build !windows

package vserial

import "os/exec"

func hideWindow(*exec.Cmd) {}
