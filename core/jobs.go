package main

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// appVersion is the version this build carries. It is a var, not a const, so a
// release build stamps it from the tag (-X main.appVersion) and the core cannot
// disagree with the installer it was shipped in.
var appVersion = "0.1.0"

type Job struct {
	ID      string
	Kind    string
	Req     Request
	state   string
	percent int
	detail  string
	stage   string
	err     string
	cancel  context.CancelFunc
	// How the language was decided, kept so a slow guess is visible rather
	// than buried in the total.
	listens   int
	detectSec float64
	mu        sync.Mutex
}

func (j *Job) set(stage string, percent int, detail string) {
	if percent > 99 {
		percent = 99
	}
	j.emitProgress(stage, percent, detail)
}

// setFinal is for a stage that can honestly reach a hundred before the result:
// a finished download has nothing left to do, unlike a transcription whose last
// step is still saving. The cap in set is there so a job never reads 100 per
// cent while it is still working, and a download that has renamed its file into
// place is not still working.
func (j *Job) setFinal(stage string, percent int, detail string) {
	if percent > 100 {
		percent = 100
	}
	j.emitProgress(stage, percent, detail)
}

func (j *Job) emitProgress(stage string, percent int, detail string) {
	if percent < 0 {
		percent = 0
	}
	j.mu.Lock()
	j.stage, j.percent, j.detail = stage, percent, detail
	j.mu.Unlock()
	emit(Response{Event: "progress", Job: j.ID, Stage: stage, Percent: percent, Detail: detail})
}

// detected records how long the language decision took, and how many listens
// it needed.
func (j *Job) detected(listens int, seconds float64) {
	j.mu.Lock()
	j.listens, j.detectSec = listens, seconds
	j.mu.Unlock()
}

func (j *Job) finish(result any) {
	j.mu.Lock()
	j.state = "done"
	j.percent = 100
	j.mu.Unlock()
	emit(Response{Event: "result", Job: j.ID, Result: result})
}

// needsModel stops the job before any transcription and tells the window what
// this file needs, so nothing silently produces bad subtitles.
func (j *Job) needsModel(lang, model string, sizeMb int) {
	j.mu.Lock()
	j.state = "waiting"
	j.mu.Unlock()
	// Nothing is downloaded: the answer is which file is missing and where it
	// goes, so the window can say it in words a person can act on.
	file := model + ".bin"
	folder := filepath.Join(dataDir(), "models")
	if info, ok := modelCatalog[model]; ok {
		if info.File != "" {
			file = info.File
		} else {
			file = "ggml-" + model + ".bin"
		}
	}
	emit(Response{Event: "needs-model", Job: j.ID, Result: map[string]any{
		"lang": lang, "model": model, "sizeMb": sizeMb, "file": file, "folder": folder,
	}})
}

func (j *Job) fail(err error) {
	msg := err.Error()
	j.mu.Lock()
	j.state = "failed"
	j.err = msg
	j.mu.Unlock()
	emit(Response{Event: "error", Job: j.ID, Error: msg})
}

type jobQueue struct {
	mu     sync.Mutex
	jobs   map[string]*Job
	order  []string
	ch     chan *Job
	seq    int
	closed bool
}

func newJobQueue() *jobQueue {
	q := &jobQueue{jobs: map[string]*Job{}, ch: make(chan *Job, 32)}
	go func() {
		for job := range q.ch {
			q.run(job)
		}
	}()
	return q
}

func (q *jobQueue) newJob(kind string, req Request) *Job {
	q.mu.Lock()
	q.seq++
	id := "j" + itoa(q.seq)
	job := &Job{ID: id, Kind: kind, Req: req, state: "queued"}
	q.jobs[id] = job
	q.order = append(q.order, id)
	q.mu.Unlock()
	return job
}

func (q *jobQueue) push(job *Job) {
	q.ch <- job
}

func (q *jobQueue) enqueueTranscribe(req Request) (*Job, error) {
	st, err := os.Stat(req.Path)
	if err != nil || st.IsDir() {
		return nil, errText("cannot open that file")
	}
	if req.Model == "" {
		req.Model = "base"
	}
	if req.Lang == "" {
		req.Lang = "auto"
	}
	job := q.newJob("transcribe", req)
	q.push(job)
	return job, nil
}

func (q *jobQueue) enqueueModel(name string) (*Job, error) {
	if _, ok := modelCatalog[name]; !ok {
		return nil, errText("unknown model: " + name)
	}
	job := q.newJob("model", Request{Model: name})
	q.push(job)
	return job, nil
}

func (q *jobQueue) positionOf(id string) int {
	q.mu.Lock()
	defer q.mu.Unlock()
	pos := 0
	for _, jid := range q.order {
		j := q.jobs[jid]
		if j == nil {
			continue
		}
		j.mu.Lock()
		state := j.state
		j.mu.Unlock()
		if state == "queued" {
			if jid == id {
				return pos
			}
			pos++
		}
	}
	return pos
}

func (q *jobQueue) cancel(id string) bool {
	q.mu.Lock()
	job, ok := q.jobs[id]
	q.mu.Unlock()
	if !ok {
		return false
	}
	job.mu.Lock()
	cancel := job.cancel
	state := job.state
	job.state = "cancelled"
	job.mu.Unlock()
	if cancel != nil && (state == "running" || state == "queued") {
		cancel()
	}
	return true
}

func (q *jobQueue) snapshot() []map[string]any {
	q.mu.Lock()
	defer q.mu.Unlock()
	out := make([]map[string]any, 0, len(q.jobs))
	for _, id := range q.order {
		j := q.jobs[id]
		j.mu.Lock()
		out = append(out, map[string]any{"id": j.ID, "kind": j.Kind, "model": j.Req.Model, "state": j.state,
			"percent": j.percent, "stage": j.stage, "error": j.err})
		j.mu.Unlock()
	}
	return out
}

func (q *jobQueue) stop() {
	q.mu.Lock()
	if q.closed {
		q.mu.Unlock()
		return
	}
	q.closed = true
	q.mu.Unlock()
	close(q.ch)
}

func (q *jobQueue) run(job *Job) {
	job.mu.Lock()
	if job.state == "cancelled" {
		job.mu.Unlock()
		return
	}
	job.state = "running"
	ctx, cancel := context.WithCancel(context.Background())
	job.cancel = cancel
	job.mu.Unlock()
	defer cancel()

	switch job.Kind {
	case "transcribe":
		q.runTranscribe(ctx, job)
	case "model":
		q.runModel(ctx, job)
	}
}

func (q *jobQueue) runTranscribe(ctx context.Context, job *Job) {
	req := job.Req
	logf("job", "%s transcribe %s lang=%s model=%s", job.ID, filepath.Base(req.Path), req.Lang, req.Model)
	job.set("probe", 1, "reading the file")
	media, err := probe(req.Path)
	if err != nil {
		job.fail(err)
		return
	}
	tmp, err := os.MkdirTemp("", "midad-*")
	if err != nil {
		job.fail(err)
		return
	}
	defer os.RemoveAll(tmp)
	wav := filepath.Join(tmp, "audio.wav")

	job.set("extract", 2, "extracting the audio track")
	err = extractAudio(ctx, req.Path, wav, media.Duration, func(p int) {
		// Extraction is the first fifth of the bar.
		job.set("extract", 2+p*18/100, "extracting the audio track")
	})
	if err != nil {
		if ctx.Err() != nil {
			job.fail(errText("cancelled"))
			return
		}
		job.fail(err)
		return
	}

	model := modelPath(req.Model)
	if model == "" {
		job.fail(errText("the " + req.Model + " model is not downloaded yet"))
		return
	}
	// A language the person chose is stated as theirs, not as a guess: the
	// transcript should never read as if the app decided something they did.
	detectedNote := ""
	detectedNote = chosenNote(req.Lang)
	// The same note as facts, so the window can say it in the interface
	// language instead of showing an English sentence to an Arabic reader.
	noteKind, noteLang, noteConf := "", "", ""
	if req.Lang != "" && req.Lang != "auto" {
		noteKind, noteLang = "chosen", req.Lang
	}
	// Which engine runs is the route's decision, not the language's: Arabic
	// guessed with low confidence is pinned to whisper, and only a confident
	// Arabic guess reaches the engine that can do nothing else.
	engine := ""
	// Which language is this? Detection reads the first thirty seconds, not the
	// whole file, so a two-hour recording does not wait to learn that it needs a
	// different engine.
	if req.Lang == "" || req.Lang == "auto" {
		// The rule lives in route.go: high confidence to a language-specific
		// engine, and the output's script is checked against the language
		// claimed.
		if r, listens, seconds, err := detectRoute(ctx, req.Path, tmp, media.Duration); err == nil {
			job.set("detect", 19, r.Progress)
			req.Lang = r.Lang
			engine = r.Engine
			detectedNote = r.Note
			noteKind, noteLang, noteConf = r.NoteKind, r.NoteLang, r.NoteConf
			job.detected(listens, seconds)
		}
	}

	if engine == "" {
		engine = engineFor(req.Lang)
	}
	started := time.Now()
	var tr Transcript
	if engine == "cohere" {
		// Arabic runs on Cohere, which on our own clips makes no word errors
		// where whisper base makes one in three, and is faster than base.
		if cohereModelPath() == "" || transcribeCLIPath() == "" {
			job.needsModel("ar", "cohere-nano", modelCatalog["cohere-nano"].SizeMb)
			return
		}
		job.set("load", 21, "loading the Arabic engine")
		var runErr error
		tr, runErr = runCohere(ctx, wav, req.Lang, cohereModelPath(), func(p int) {
			job.set("transcribe", 22+p*72/100, "transcribing with Cohere")
		})
		if runErr != nil {
			if ctx.Err() != nil {
				job.fail(errText("cancelled"))
				return
			}
			// A machine where Cohere cannot load still gets a transcript, and
			// says which engine ran, so a worse result is attributable.
			job.set("load", 21, "Cohere did not load, using whisper: "+runErr.Error())
			req.Model = whisperFallbackModel()
			tr, runErr = runWhisper(ctx, wav, modelPath(req.Model), req.Lang, filepath.Join(tmp, "out"), req.Fast, func(p int, detail string) {
				job.set("transcribe", 22+p*72/100, "transcribing with whisper")
			})
			if runErr != nil {
				if ctx.Err() != nil {
					job.fail(errText("cancelled"))
					return
				}
				job.fail(runErr)
				return
			}
			tr.Engine = "whisper.cpp (fallback)"
		}
	} else {
		model := modelPath(req.Model)
		if model == "" {
			job.fail(errText("the " + req.Model + " model is not downloaded yet"))
			return
		}
		job.set("load", 21, "loading the "+req.Model+" model")
		var err error
		tr, err = runWhisper(ctx, wav, model, req.Lang, filepath.Join(tmp, "out"), req.Fast, func(p int, detail string) {
			job.set("transcribe", 22+p*72/100, "transcribing with whisper")
		})
		if err != nil {
			if ctx.Err() != nil {
				job.fail(errText("cancelled"))
				return
			}
			job.fail(err)
			return
		}
	}
	tr.ID = newID()
	tr.Name = strings.TrimSuffix(filepath.Base(req.Path), filepath.Ext(req.Path))
	tr.SourcePath = req.Path
	if tr.Model == "" {
		tr.Model = req.Model
	}
	if tr.Engine == "cohere-transcribe-2.0-nano" {
		tr.Model = "cohere-nano"
	}
	if detectedNote != "" {
		tr.Note = detectedNote
		tr.NoteKind, tr.NoteLang, tr.NoteConf = noteKind, noteLang, noteConf
	}
	// The output itself can contradict the label: Persian or Hebrew written in
	// Arabic letters is the failure this app must never ship quietly.
	if note := scriptMismatch(tr.Lang, tr.Text); note != "" {
		if tr.Note != "" {
			tr.Note += " " + note
		} else {
			tr.Note = note
		}
		// Kept apart as well: the translated sentence covers detection, and this
		// one is about the text itself, so the window shows both rather than
		// dropping one to translate the other.
		tr.NoteExtra = note
	}
	tr.CreatedAt = time.Now().UTC().Format(time.RFC3339)
	tr.ElapsedMs = int(time.Since(started).Milliseconds())
	if media.Duration > 0 {
		tr.DurationMs = int(media.Duration)
	}
	job.set("save", 96, "saving the transcript")
	if err := saveTranscript(&tr); err != nil {
		job.fail(err)
		return
	}
	job.finish(tr)
}

// chosenNote is what the transcript says when the person set the language
// themselves. It names it as theirs: the app should never read as if it decided
// something they decided.
func chosenNote(lang string) string {
	if lang == "" || lang == "auto" {
		return ""
	}
	return langName(lang) + ", set by you."
}

// isArabic is the engine switch: Arabic runs on Cohere, everything else on
// whisper.
func isArabic(lang string) bool { return strings.HasPrefix(strings.ToLower(lang), "ar") }

// whisperFallbackModel is what Arabic falls back to when Cohere cannot load:
// the best whisper model on this machine.
func whisperFallbackModel() string {
	for _, name := range []string{"small", "medium", "base", "tiny"} {
		if modelPath(name) != "" {
			return name
		}
	}
	return "base"
}

func (q *jobQueue) runModel(ctx context.Context, job *Job) {
	name := job.Req.Model
	logf("job", "%s download %s", job.ID, name)
	job.set("download", 0, "downloading the "+name+" model")
	err := downloadModel(ctx, name, func(p int, detail string) {
		job.setFinal("download", p, detail)
	})
	if err != nil {
		if ctx.Err() != nil {
			job.fail(errText("cancelled"))
			return
		}
		job.fail(err)
		return
	}
	job.finish(modelStatus())
}

func saveTranscript(tr *Transcript) error {
	if err := os.MkdirAll(transcriptsDir(), 0o755); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(tr, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(transcriptsDir(), tr.ID+".json"), raw, 0o644)
}

func loadTranscript(id string) (Transcript, error) {
	var tr Transcript
	if id == "" {
		return tr, errText("no transcript chosen")
	}
	raw, err := os.ReadFile(filepath.Join(transcriptsDir(), id+".json"))
	if err != nil {
		return tr, errText("that transcript is gone")
	}
	if err := json.Unmarshal(raw, &tr); err != nil {
		return tr, errText("that transcript cannot be read")
	}
	return tr, nil
}

type TranscriptSummary struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Lang       string `json:"lang"`
	Model      string `json:"model"`
	CreatedAt  string `json:"createdAt"`
	DurationMs int    `json:"durationMs"`
	Preview    string `json:"preview"`
	HasSummary bool   `json:"hasSummary"`
}

func listTranscripts() ([]TranscriptSummary, error) {
	entries, err := os.ReadDir(transcriptsDir())
	if err != nil {
		if os.IsNotExist(err) {
			return []TranscriptSummary{}, nil
		}
		return nil, err
	}
	out := []TranscriptSummary{}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		tr, err := loadTranscript(strings.TrimSuffix(e.Name(), ".json"))
		if err != nil {
			continue
		}
		preview := tr.Text
		if r := []rune(preview); len(r) > 160 {
			preview = string(r[:160]) + "…"
		}
		out = append(out, TranscriptSummary{
			ID: tr.ID, Name: tr.Name, Lang: tr.Lang, Model: tr.Model,
			CreatedAt: tr.CreatedAt, DurationMs: tr.DurationMs,
			Preview: preview, HasSummary: tr.Summary != "",
		})
	}
	return out, nil
}

func deleteTranscript(id string) error {
	return os.Remove(filepath.Join(transcriptsDir(), id+".json"))
}

func newID() string {
	return time.Now().UTC().Format("20060102-150405") + "-" + itoa(int(time.Now().UnixNano()%1000))
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b [20]byte
	i := len(b)
	neg := n < 0
	if neg {
		n = -n
	}
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		b[i] = '-'
	}
	return string(b[i:])
}
