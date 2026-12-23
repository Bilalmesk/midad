package main

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
)

type Media struct {
	Path      string  `json:"path"`
	Duration  float64 `json:"durationMs"`
	HasVideo  bool    `json:"hasVideo"`
	HasAudio  bool    `json:"hasAudio"`
	Format    string  `json:"format"`
	Container string  `json:"container"`
}

type Word struct {
	From int     `json:"from"` // ms
	To   int     `json:"to"`
	Text string  `json:"text"`
	P    float64 `json:"p,omitempty"`
}

type Segment struct {
	From  int    `json:"from"`
	To    int    `json:"to"`
	Text  string `json:"text"`
	Words []Word `json:"words,omitempty"`
}

type Transcript struct {
	ID         string    `json:"id"`
	Name       string    `json:"name"`
	SourcePath string    `json:"sourcePath"`
	Lang       string    `json:"lang"`
	Model      string    `json:"model"`
	DurationMs int       `json:"durationMs"`
	CreatedAt  string    `json:"createdAt"`
	ElapsedMs  int       `json:"elapsedMs"`
	Text       string    `json:"text"`
	Segments   []Segment `json:"segments"`
	Summary    string    `json:"summary,omitempty"`
	Note       string    `json:"note,omitempty"`
	// The note as facts, so the window can say it in the interface language
	// without the routing rules being copied into the page: what the note is
	// about, which language, and the confidence as a percentage.
	NoteKind string `json:"noteKind,omitempty"`
	NoteLang string `json:"noteLang,omitempty"`
	NoteConf string `json:"noteConf,omitempty"`
	// NoteExtra is a sentence the note carries that is not about detection, the
	// script mismatch today. It stays as written, after the translated sentence.
	NoteExtra  string    `json:"noteExtra,omitempty"`
	Engine     string    `json:"engine"`
}

func ffmpegPath() string { return toolPath("ffmpeg") }
func ffprobePath() string {
	if p := toolPath("ffprobe"); p != "" {
		return p
	}
	// ffmpeg's folder usually holds ffprobe too.
	if ff := ffmpegPath(); ff != "" {
		p := filepath.Join(filepath.Dir(ff), "ffprobe")
		if runtime.GOOS == "windows" {
			p += ".exe"
		}
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			return p
		}
	}
	return ""
}
func whisperPath() string { return toolPath("whisper-cli") }

func envInfo() map[string]any {
	models := []map[string]any{}
	for _, name := range modelOrder {
		p := modelPath(name)
		models = append(models, map[string]any{
			"name":       name,
			"path":       p,
			"downloaded": p != "",
			"bundled":    p != "" && strings.HasPrefix(p, filepath.Join(exeDir(), "models")),
			"sizeMb":     modelCatalog[name].SizeMb,
			"langs":      modelCatalog[name].Langs,
			"note":       modelCatalog[name].Note,
		})
	}
	return map[string]any{
		"cohereEngine": transcribeCLIPath(),
		"ffmpeg":       ffmpegPath(),
		"ffprobe":      ffprobePath(),
		"whisper":      whisperPath(),
		"threads":      threads(),
		"models":       models,
		"dataDir":      dataDir(),
		"version":      appVersion,
	}
}

func threads() int {
	n := runtime.NumCPU()
	if n < 1 {
		n = 1
	}
	if n > 8 {
		n = 8
	}
	return n
}

// probe reads the container and the duration with ffprobe.
func probe(path string) (Media, error) {
	m := Media{Path: path}
	pp := ffprobePath()
	if pp == "" {
		return m, errText("ffprobe is missing from this build")
	}
	cmd := exec.Command(pp, "-v", "error", "-print_format", "json",
		"-show_format", "-show_streams", path)
	raw, err := cmd.Output()
	if err != nil {
		return m, fmt.Errorf("cannot read %s: %w", filepath.Base(path), err)
	}
	var parsed struct {
		Format struct {
			Duration   string `json:"duration"`
			FormatName string `json:"format_name"`
		} `json:"format"`
		Streams []struct {
			CodecType string `json:"codec_type"`
		} `json:"streams"`
	}
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return m, fmt.Errorf("cannot read %s: %w", filepath.Base(path), err)
	}
	m.Format = parsed.Format.FormatName
	m.Container = parsed.Format.FormatName
	if d, err := strconv.ParseFloat(parsed.Format.Duration, 64); err == nil {
		m.Duration = d * 1000
	}
	for _, s := range parsed.Streams {
		switch s.CodecType {
		case "video":
			m.HasVideo = true
		case "audio":
			m.HasAudio = true
		}
	}
	if !m.HasAudio {
		return m, errText("this file has no audio track")
	}
	return m, nil
}

// extractAudio turns any input into the 16 kHz mono WAV whisper wants, and
// reports the position in the file so the window can show real progress.
func extractAudio(ctx context.Context, src, dst string, totalMs float64, onProgress func(percent int)) error {
	ff := ffmpegPath()
	if ff == "" {
		return errText("ffmpeg is missing from this build")
	}
	cmd := exec.CommandContext(ctx, ff, "-hide_banner", "-nostdin", "-y",
		"-i", src, "-vn", "-map", "0:a:0", "-ac", "1", "-ar", "16000",
		"-c:a", "pcm_s16le", "-progress", "pipe:1", "-loglevel", "error", dst)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	var stderr strings.Builder
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		return err
	}
	sc := bufio.NewScanner(stdout)
	for sc.Scan() {
		line := sc.Text()
		if v, ok := strings.CutPrefix(line, "out_time_ms="); ok {
			if us, err := strconv.ParseFloat(v, 64); err == nil && totalMs > 0 {
				pct := int(us / 1000 / totalMs * 100)
				if pct > 100 {
					pct = 100
				}
				onProgress(pct)
			}
		}
	}
	if err := cmd.Wait(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = err.Error()
		}
		return fmt.Errorf("ffmpeg could not read the audio: %s", firstLine(msg))
	}
	onProgress(100)
	return nil
}

// runWhisper runs the bundled whisper-cli and turns its JSON into segments.
func runWhisper(ctx context.Context, wav, model, lang, prefix string, fast bool, onProgress func(percent int, detail string)) (Transcript, error) {
	wp := whisperPath()
	if wp == "" {
		return Transcript{}, errText("whisper-cli is missing from this build")
	}
	if model == "" {
		return Transcript{}, errText("no model is available: download one in Settings")
	}
	args := []string{
		"-m", model,
		"-f", wav,
		"-t", strconv.Itoa(threads()),
		"-oj", "-ojf",
		"-of", prefix,
		"--print-progress",
	}
	// Word times from attention alignment rather than from whisper's own
	// probability guess. It needs flash attention off, which costs about one
	// per cent of the run and is worth it: the guess starts a word late.
	if preset := dtwPreset(filepath.Base(model)); preset != "" {
		args = append(args, "-nfa", "-dtw", preset)
	}
	if lang != "" && lang != "auto" {
		args = append(args, "-l", lang)
	}
	// The cheap decode: one beam and one candidate instead of five of each.
	if fast {
		args = append(args, "-bs", "1", "-bo", "1")
	}
	cmd := exec.CommandContext(ctx, wp, args...)
	stderr, err := cmd.StderrPipe()
	if err != nil {
		return Transcript{}, err
	}
	var tail strings.Builder
	if err := cmd.Start(); err != nil {
		return Transcript{}, fmt.Errorf("whisper could not start: %w", err)
	}
	sc := bufio.NewScanner(stderr)
	sc.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for sc.Scan() {
		line := sc.Text()
		if strings.Contains(line, "progress =") {
			// whisper_print_progress_callback: progress =  42%
			if i := strings.Index(line, "progress ="); i >= 0 {
				rest := strings.TrimSpace(line[i+len("progress ="):])
				rest = strings.TrimSuffix(rest, "%")
				if p, err := strconv.Atoi(strings.TrimSpace(rest)); err == nil {
					onProgress(p, "")
				}
			}
		}
		if strings.Contains(line, "whisper_print_timings: total time") {
			tail.WriteString(line)
		}
	}
	if err := cmd.Wait(); err != nil {
		if ctx.Err() != nil {
			return Transcript{}, errText("cancelled")
		}
		return Transcript{}, fmt.Errorf("whisper failed: %w", err)
	}
	onProgress(100, "")
	return readWhisperJSON(prefix + ".json")
}

// readWhisperJSON parses the full JSON: segments with their tokens, which is
// where the word timings come from.
func readWhisperJSON(path string) (Transcript, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return Transcript{}, fmt.Errorf("whisper wrote no transcript: %w", err)
	}
	var parsed struct {
		Result struct {
			Language string `json:"language"`
		} `json:"result"`
		Transcription []struct {
			Offsets struct {
				From int `json:"from"`
				To   int `json:"to"`
			} `json:"offsets"`
			Text   string         `json:"text"`
			Tokens []whisperToken `json:"tokens"`
		} `json:"transcription"`
	}
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return Transcript{}, fmt.Errorf("cannot read whisper's transcript: %w", err)
	}
	tr := Transcript{Lang: parsed.Result.Language, Engine: "whisper.cpp"}
	var all strings.Builder
	for _, s := range parsed.Transcription {
		seg := Segment{From: s.Offsets.From, To: s.Offsets.To, Text: strings.TrimSpace(s.Text)}
		if seg.Text == "" {
			continue
		}
		seg.Words = wordsFromTokens(s.Tokens)
		tr.Segments = append(tr.Segments, seg)
		all.WriteString(seg.Text)
		all.WriteString(" ")
	}
	tr.Text = strings.TrimSpace(all.String())
	if len(tr.Segments) > 0 {
		tr.DurationMs = tr.Segments[len(tr.Segments)-1].To
	}
	return tr, nil
}

// wordsFromTokens joins the sub-word tokens into words, keeping each word's
// own start and end.
type whisperToken struct {
	Text    string `json:"text"`
	Offsets struct {
		From int `json:"from"`
		To   int `json:"to"`
	} `json:"offsets"`
	TDTWStart *int    `json:"t_dtw_start"`
	TDTW      *int    `json:"t_dtw"`
	P         float64 `json:"p"`
}

// tokenStart and tokenEnd prefer the alignment time whenever whisper gives one;
// t_dtw is in the same 10 ms frames as the offsets.
func tokenStart(t whisperToken) int {
	if t.TDTWStart != nil && *t.TDTWStart >= 0 {
		return *t.TDTWStart * 10
	}
	return t.Offsets.From
}

func tokenEnd(t whisperToken) int {
	if t.TDTW != nil && *t.TDTW >= 0 {
		return *t.TDTW * 10
	}
	return t.Offsets.To
}

func wordsFromTokens(tokens []whisperToken) []Word {
	var words []Word
	for _, t := range tokens {
		if strings.HasPrefix(t.Text, "[_") || strings.HasPrefix(t.Text, "<|") {
			continue
		}
		piece := t.Text
		lead := strings.HasPrefix(piece, " ")
		piece = strings.TrimSpace(piece)
		if piece == "" {
			continue
		}
		if lead || len(words) == 0 {
			words = append(words, Word{From: tokenStart(t), To: tokenEnd(t), Text: piece, P: t.P})
		} else {
			w := &words[len(words)-1]
			w.Text += piece
			w.To = tokenEnd(t)
			if t.P < w.P || w.P == 0 {
				w.P = t.P
			}
		}
	}
	return words
}

// dtwPreset maps a model file to the alignment preset whisper-cli knows. The
// file name is ggml-<name>.bin, and the presets are the same words.
func dtwPreset(file string) string {
	name := strings.TrimSuffix(strings.TrimPrefix(file, "ggml-"), ".bin")
	switch name {
	case "tiny", "tiny.en", "base", "base.en", "small", "small.en", "medium", "medium.en":
		return name
	case "large-v1":
		return "large.v1"
	case "large-v2":
		return "large.v2"
	case "large-v3":
		return "large.v3"
	case "large-v3-turbo":
		return "large.v3.turbo"
	}
	return ""
}

// scriptMismatch reports text that is not in the script its language claims.
// Persian and Hebrew both come back as Arabic from the detector, so the text is
// the last place the mistake can be caught.
func scriptMismatch(lang, text string) string {
	if !strings.HasPrefix(strings.ToLower(lang), "ar") {
		return ""
	}
	persian, hebrew := 0, 0
	for _, r := range text {
		switch r {
		case '\u067e', '\u0686', '\u0698', '\u06af': // پ چ ژ گ
			persian++
		}
		if r >= '\u0590' && r <= '\u05FF' {
			hebrew++
		}
	}
	if persian >= 3 {
		return "The text uses Persian letters (پ چ ژ گ), so this is probably Persian read as Arabic. Set the language to Persian."
	}
	if hebrew >= 3 {
		return "The text uses Hebrew letters, so this is probably Hebrew read as Arabic. Set the language to Hebrew."
	}
	return ""
}

func firstLine(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return s[:i]
	}
	return s
}

// detectLanguage asks whisper what language it hears, and exits without
// transcribing. It is cheap on purpose: the caller hands it the first thirty
// seconds, so a two-hour file does not wait for a full pass to learn which
// model it needs.
// detectLanguage asks one model what language it hears. Which model is the
// caller's choice: detection runs as a ladder, tiny first and base only when
// tiny is unsure, so the cheap answer is paid for once and the expensive one
// only where it is needed.
func detectLanguage(ctx context.Context, wav, name string) (string, float64, error) {
	wp := whisperPath()
	if wp == "" {
		return "", 0, errText("whisper-cli is missing from this build")
	}
	model := modelPath(name)
	if model == "" {
		return "", 0, errText("no model is available: download one in Settings")
	}
	cmd := exec.CommandContext(ctx, wp, "-m", model, "-f", wav, "-t", strconv.Itoa(threads()), "-dl")
	stderr, err := cmd.StderrPipe()
	if err != nil {
		return "", 0, err
	}
	if err := cmd.Start(); err != nil {
		return "", 0, err
	}
	lang := ""
	var prob float64
	sc := bufio.NewScanner(stderr)
	for sc.Scan() {
		line := sc.Text()
		if i := strings.Index(line, "auto-detected language:"); i >= 0 {
			rest := strings.TrimSpace(line[i+len("auto-detected language:"):])
			if f := strings.Fields(rest); len(f) > 0 {
				lang = strings.ToLower(strings.Trim(f[0], ".,"))
			}
			// The guess comes with its own confidence, and it matters: Urdu is
			// detected as English at 0.28, which is a wrong answer, not a hint.
			if j := strings.Index(rest, "p = "); j >= 0 {
				if p, err := strconv.ParseFloat(strings.TrimRight(rest[j+4:], ")\n "), 64); err == nil {
					prob = p
				}
			}
		}
	}
	_ = cmd.Wait()
	if lang == "" {
		return "", 0, errText("the language could not be detected")
	}
	return lang, prob, nil
}

// window cuts a slice of the file, so detection reads a few seconds instead of
// the whole recording: the first window of the vote, the later ones, and the
// long listen that base gets when the vote splits.
func window(ctx context.Context, src, dst string, startSec, seconds int) error {
	ff := ffmpegPath()
	if ff == "" {
		return errText("ffmpeg is missing from this build")
	}
	cmd := exec.CommandContext(ctx, ff, "-hide_banner", "-nostdin", "-y",
		"-ss", strconv.Itoa(startSec), "-t", strconv.Itoa(seconds), "-i", src,
		"-vn", "-map", "0:a:0", "-ac", "1", "-ar", "16000", "-c:a", "pcm_s16le",
		"-loglevel", "error", dst)
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("the audio could not be read: %s", firstLine(strings.TrimSpace(string(out))))
	}
	return nil
}
