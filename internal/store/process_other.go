//go:build !windows

package store

import "os/exec"

func startParser(cmd *exec.Cmd) (func(), error) { return func() {}, cmd.Start() }
