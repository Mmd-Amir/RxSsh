//go:build !windows

package localfs

import "os/exec"

func isHidden(string) bool { return false }

func hideWindow(*exec.Cmd) {}
