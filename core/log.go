package main

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// The window is a Windows-subsystem program, so there is no console for the
// core's stderr to land in. Everything worth knowing after the fact goes to one
// file instead: the version, where it started, what was asked of it, and what
// failed. It is capped, because a log that can grow without limit is a disk
// filling up quietly.

const logMaxBytes = 1 << 20 // 1 MB, then it rotates once and the old one goes

var (
	logMu sync.Mutex
	// logFile is nil in normal use: each line is opened, written and closed. It
	// is here so closeLog has something to close if that ever changes.
	logFile *os.File
)

func logPath() string { return filepath.Join(dataDir(), "midad.log") }

// logf writes one line with a time and a tag. It never fails loudly: a log that
// cannot be written is not a reason to stop transcribing.
func logf(tag, format string, args ...any) {
	logMu.Lock()
	defer logMu.Unlock()
	// The file is opened, written and closed for each line rather than held
	// open. A held handle is a file the user cannot delete while the app runs,
	// and on Windows it is a file a test cannot clean up either.
	f, err := openLog()
	if err != nil {
		return
	}
	line := fmt.Sprintf("%s %-5s %s\n", time.Now().Format("2006-01-02 15:04:05"), tag, fmt.Sprintf(format, args...))
	f.WriteString(line)
	f.Close()
}

// closeLog is the exit path's one place to say the log is finished. Nothing is
// held open between lines, so today it has nothing to close; it exists so a
// future implementation that batches lines has somewhere to flush, and so the
// process has one line to call on the way out rather than none.
func closeLog() {
	logMu.Lock()
	defer logMu.Unlock()
	if logFile != nil {
		logFile.Close()
		logFile = nil
	}
}

func openLog() (*os.File, error) {
	if err := os.MkdirAll(dataDir(), 0o755); err != nil {
		return nil, err
	}
	p := logPath()
	// Rotate by size before opening: the previous run's file becomes .1 and the
	// run before that is gone, so the folder never holds more than two.
	if st, err := os.Stat(p); err == nil && st.Size() > logMaxBytes {
		os.Remove(p + ".1")
		os.Rename(p, p+".1")
	}
	return os.OpenFile(p, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
}
