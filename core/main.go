package main

import (
	"bufio"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

// Request is one line of JSON on stdin.
type Request struct {
	ID           int      `json:"id"`
	Cmd          string   `json:"cmd"`
	Path         string   `json:"path,omitempty"`
	Lang         string   `json:"lang,omitempty"`
	Model        string   `json:"model,omitempty"`
	OutDir       string   `json:"outDir,omitempty"`
	Formats      []string `json:"formats,omitempty"`
	TranscriptID string   `json:"transcriptId,omitempty"`
	JobID        string   `json:"jobId,omitempty"`
	MaxChars     int      `json:"maxChars,omitempty"`
	Text         string   `json:"text,omitempty"`
	RTLMarks     *bool    `json:"rtlMarks,omitempty"`
	// Fast asks whisper for the cheap decode: one candidate instead of five.
	// Measured 19% faster on a 30 s clip and one word plus one web address
	// wrong there, so it is an option a person turns on, never the default.
	Fast bool `json:"fast,omitempty"`
}

// Response is one line of JSON on stdout: an event, a result or an error.
type Response struct {
	ID      int    `json:"id"`
	Event   string `json:"event"` // progress | result | error | ready | quit
	Job     string `json:"job,omitempty"`
	Stage   string `json:"stage,omitempty"`
	Percent int    `json:"percent,omitempty"`
	Detail  string `json:"detail,omitempty"`
	Result  any    `json:"result,omitempty"`
	Error   string `json:"error,omitempty"`
}

var (
	outMu  sync.Mutex
	writer = bufio.NewWriter(os.Stdout)
)

func emit(r Response) {
	outMu.Lock()
	defer outMu.Unlock()
	b, err := json.Marshal(r)
	if err != nil {
		return
	}
	writer.Write(b)
	writer.WriteByte('\n')
	writer.Flush()
}

func main() {
	logf("core", "start version=%s exe=%s data=%s", appVersion, exeDir(), dataDir())
	if err := os.MkdirAll(transcriptsDir(), 0o755); err != nil {
		logf("core", "transcript folder: %v", err)
		emit(Response{Event: "error", Error: err.Error()})
	}
	jobs := newJobQueue()
	emit(Response{Event: "ready", Result: envInfo()})
	in := bufio.NewScanner(os.Stdin)
	in.Buffer(make([]byte, 0, 64*1024), 8*1024*1024)
	for in.Scan() {
		line := strings.TrimSpace(in.Text())
		if line == "" {
			continue
		}
		var req Request
		if err := json.Unmarshal([]byte(line), &req); err != nil {
			emit(Response{Event: "error", Error: "bad request: " + err.Error()})
			continue
		}
		go handle(req, jobs)
	}
	jobs.stop()
	logf("core", "exit")
	closeLog()
}

func handle(req Request, jobs *jobQueue) {
	logf("cmd", "id=%d %s", req.ID, req.Cmd)
	reply := func(result any) { emit(Response{ID: req.ID, Event: "result", Result: result}) }
	fail := func(err error) { emit(Response{ID: req.ID, Event: "error", Error: err.Error()}) }

	switch req.Cmd {
	case "ping":
		reply(map[string]any{"ok": true})

	case "env":
		reply(envInfo())

	case "probe":
		m, err := probe(req.Path)
		if err != nil {
			fail(err)
			return
		}
		reply(m)

	case "transcribe":
		job, err := jobs.enqueueTranscribe(req)
		if err != nil {
			fail(err)
			return
		}
		reply(map[string]any{"job": job.ID, "queued": jobs.positionOf(job.ID)})

	case "cancel":
		if !jobs.cancel(req.JobID) {
			fail(errText("no such job"))
			return
		}
		reply(map[string]any{"cancelled": req.JobID})

	case "jobs":
		reply(jobs.snapshot())

	case "export":
		tr, err := loadTranscript(req.TranscriptID)
		if err != nil {
			fail(err)
			return
		}
		files, err := exportTranscript(tr, req.Formats, req.OutDir, req.MaxChars, req.RTLMarks)
		if err != nil {
			fail(err)
			return
		}
		reply(map[string]any{"files": files})

	case "transcripts":
		list, err := listTranscripts()
		if err != nil {
			fail(err)
			return
		}
		reply(map[string]any{"transcripts": list})

	case "get":
		tr, err := loadTranscript(req.TranscriptID)
		if err != nil {
			fail(err)
			return
		}
		reply(tr)

	case "delete":
		reply(map[string]any{"deleted": deleteTranscript(req.TranscriptID) == nil})

	case "detect":
		// Detection only, along the same path a transcription takes: this is what
		// the detection benchmark measures, so the number is the app's own.
		tmp, err := os.MkdirTemp("", "midad-detect-*")
		if err != nil {
			fail(err)
			return
		}
		defer os.RemoveAll(tmp)
		media, err := probe(req.Path)
		if err != nil {
			fail(err)
			return
		}
		r, listens, seconds, err := detectRoute(context.Background(), req.Path, tmp, media.Duration)
		if err != nil {
			fail(err)
			return
		}
		reply(map[string]any{
			"lang": r.Lang, "engine": r.Engine, "unsure": r.Unsure,
			"note": r.Note, "listens": listens, "seconds": round2(seconds),
			"noteKind": r.NoteKind, "noteLang": r.NoteLang, "noteConf": r.NoteConf,
		})

	case "bench":
		r, err := runBench(req.Path, req.Lang, req.Model, req.Fast)
		if err != nil {
			fail(err)
			return
		}
		reply(r)

	case "save-text":
		dir := req.OutDir
		if dir == "" {
			dir = dataDir()
		}
		if err := os.MkdirAll(dir, 0o755); err != nil {
			fail(err)
			return
		}
		name := req.Model
		if name == "" {
			name = "midad-speed.txt"
		}
		full := filepath.Join(dir, name)
		if err := os.WriteFile(full, []byte(req.Text), 0o644); err != nil {
			fail(err)
			return
		}
		reply(map[string]any{"path": full})

	case "models":
		reply(modelStatus())

	case "download-model":
		job, err := jobs.enqueueModel(req.Model)
		if err != nil {
			fail(err)
			return
		}
		reply(map[string]any{"job": job.ID, "queued": jobs.positionOf(job.ID)})

	case "remove-model":
		if err := removeModel(req.Model); err != nil {
			fail(err)
			return
		}
		reply(modelStatus())

	case "quit":
		emit(Response{ID: req.ID, Event: "quit"})
		jobs.stop()
		os.Exit(0)

	default:
		fail(errText("unknown command: " + req.Cmd))
	}
}

type textErr string

func (e textErr) Error() string { return string(e) }

func errText(s string) error { return textErr(s) }
