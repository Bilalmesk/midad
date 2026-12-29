//go:build windows

package main

import (
	"os/exec"
	"syscall"
)

// CREATE_NO_WINDOW. Every tool this app runs - ffmpeg, ffprobe, whisper-cli,
// transcribe-cli - is a console program, and the core that starts them has no
// console of its own. Windows gives a console program started that way a brand
// new console window, so without this flag a black window sits on the screen for
// as long as the transcription runs. That was the second half of the window he
// reported: the app had one, and the work opened more.
const createNoWindow = 0x08000000

func hide(cmd *exec.Cmd) *exec.Cmd {
	cmd.SysProcAttr = &syscall.SysProcAttr{
		HideWindow:    true,
		CreationFlags: createNoWindow,
	}
	return cmd
}
