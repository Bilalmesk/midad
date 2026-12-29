//go:build !windows

package main

import "os/exec"

// hide is the Windows rule in exec_windows.go. On the machines the tests run on
// there is no console window to suppress, so this keeps the call sites the same
// shape everywhere instead of wrapping each one in a build tag.
func hide(cmd *exec.Cmd) *exec.Cmd { return cmd }
