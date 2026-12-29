//go:build windows

package main

import (
	"os/exec"
	"testing"
)

// The console window he reported is only half of it: with the app itself
// console-free, a tool started without CREATE_NO_WINDOW gets a console of its
// own and one appears in the middle of a transcription. This asserts the flag
// that stops that, on the platform where it means something.
func TestEveryChildIsStartedWithoutAConsole(t *testing.T) {
	cmd := hide(exec.Command("cmd", "/c", "echo"))
	if cmd.SysProcAttr == nil {
		t.Fatal("hide left SysProcAttr nil, so Windows gives the child a console window")
	}
	if cmd.SysProcAttr.CreationFlags&createNoWindow == 0 {
		t.Errorf("CreationFlags = %#x, missing CREATE_NO_WINDOW", cmd.SysProcAttr.CreationFlags)
	}
	if !cmd.SysProcAttr.HideWindow {
		t.Error("HideWindow is false")
	}
}
