//go:build !windows

package acp

import "os/exec"

func configureCmd(_ *exec.Cmd) {}
