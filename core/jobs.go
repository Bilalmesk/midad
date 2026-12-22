package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const appVersion = "0.1.0"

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
	mu      sync.Mutex
}

func (j *Job) set(stage string, percent int, detail string) {
	if percent > 99 {
		percent = 99
	}
	if percent < 0 {
		percent = 0
	}
	j.mu.Lock()
	j.stage, j.percent, j.detail = stage, percent, detail
	j.mu.Unlock()
	emit(Response{Event: "progress", Job: j.ID, Stage: stage, Percent: percent, Detail: detail})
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
	emit(Response{Event: "needs-model", Job: j.ID, Result: map[string]any{
		"lang": lang, "model": model, "sizeMb": sizeMb,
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

func (q *jobQueue) enqueueSummary(req Request) (*Job, error) {
	if _, err := loadTranscript(req.TranscriptID); err != nil {
		return nil, err
	}
	job := q.newJob("summary", req)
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
		out = append(out, map[string]any{"id": j.ID, "kind": j.Kind, "state": j.state,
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
	case "summary":
		q.runSummary(ctx, job)
	case "model":
		q.runModel(ctx, job)
	}
}

func (q *jobQueue) runTranscribe(ctx context.Context, job *Job) {
	req := job.Req
	job.set("probe", 1, "reading the file")
	media, err := probe(req.Path)
	if err != nil {
		job.fail(err)
		return
	}
	tmp, err := os.MkdirTemp("", "sard-*")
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
	detectedNote := ""
	// Which language is this? Detection reads the first thirty seconds, not the
	// whole file, so a two-hour recording does not wait to learn that it needs a
	// different engine.
	if req.Lang == "" || req.Lang == "auto" {
		probe := filepath.Join(tmp, "probe.wav")
		if err := firstSeconds(ctx, req.Path, probe, 30); err == nil {
			if lang, prob, err := detectLanguage(ctx, probe); err == nil {
				// A guess is not a language until it has confidence behind it.
				// Measured on the 50LANGUAGES course: real Arabic scores 0.97,
				// but Persian scores 0.64 and Hebrew 0.68 AS ARABIC, because
				// they share the script. A silent wrong pick is the worst
				// failure this app can have, so the bar for pinning a language
				// is 0.75 and the bar for sending audio to the Arabic engine is
				// 0.90.
				switch {
				case prob >= pinThreshold && (lang != "ar" || prob >= cohereThreshold):
					job.set("detect", 19, fmt.Sprintf("detected %s (%.0f%%)", lang, prob*100))
					req.Lang = lang
				case lang == "ar":
					job.set("detect", 19, fmt.Sprintf("sounds Arabic but only %.0f%% sure; using whisper", prob*100))
					detectedNote = fmt.Sprintf("This sounded Arabic with only %.0f%% confidence, so whisper transcribed it instead of the Arabic engine. If the text looks wrong, set the language by hand.", prob*100)
					req.Lang = "auto"
				default:
					job.set("detect", 19, fmt.Sprintf("not sure this is %s (%.0f%%); letting the model decide", lang, prob*100))
					detectedNote = fmt.Sprintf("The language was not clear: the closest guess was %s at %.0f%% confidence. Check the text, and set the language if it looks wrong.", lang, prob*100)
					req.Lang = "auto"
				}
			}
		}
	}

	started := time.Now()
	var tr Transcript
	if isArabic(req.Lang) {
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
			tr, runErr = runWhisper(ctx, wav, modelPath(req.Model), req.Lang, filepath.Join(tmp, "out"), func(p int, detail string) {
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
		tr, err = runWhisper(ctx, wav, model, req.Lang, filepath.Join(tmp, "out"), func(p int, detail string) {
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
	if isArabic(req.Lang) && tr.Engine != "whisper.cpp (fallback)" {
		tr.Model = "cohere-nano"
	}
	if detectedNote != "" {
		tr.Note = detectedNote
	}
	// The output itself can contradict the label: Persian or Hebrew written in
	// Arabic letters is the failure this app must never ship quietly.
	if note := scriptMismatch(tr.Lang, tr.Text); note != "" {
		if tr.Note != "" {
			tr.Note += " " + note
		} else {
			tr.Note = note
		}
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

// The two bars a language guess has to clear: one to be believed, a higher one
// to send audio to the Arabic engine, because Arabic is what Persian and Hebrew
// are mistaken for.
const (
	pinThreshold    = 0.75
	cohereThreshold = 0.90
)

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

func (q *jobQueue) runSummary(ctx context.Context, job *Job) {
	tr, err := loadTranscript(job.Req.TranscriptID)
	if err != nil {
		job.fail(err)
		return
	}
	job.set("summary", 10, "asking publik for a summary")
	text, err := summarize(ctx, tr.Text, tr.Lang)
	if err != nil {
		if ctx.Err() != nil {
			job.fail(errText("cancelled"))
			return
		}
		job.fail(err)
		return
	}
	tr.Summary = text
	if err := saveTranscript(&tr); err != nil {
		job.fail(err)
		return
	}
	job.finish(tr)
}

func (q *jobQueue) runModel(ctx context.Context, job *Job) {
	name := job.Req.Model
	job.set("download", 0, "downloading the "+name+" model")
	err := downloadModel(ctx, name, func(p int, detail string) {
		job.set("download", p, detail)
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
