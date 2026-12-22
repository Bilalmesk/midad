package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// bench runs the whole path on one file and reports where the time went, in
// seconds and as a multiple of the audio's length. It exists so a speed claim
// can be made on the machine it matters on, which is the user's, not the
// builder's: `midad-shell.exe --bench <file>` prints this table.
type benchStage struct {
	Stage   string  `json:"stage"`
	Seconds float64 `json:"seconds"`
}

func runBench(path, lang, model string, fast bool) (map[string]any, error) {
	started := time.Now()
	media, err := probe(path)
	if err != nil {
		return nil, err
	}
	tmp, err := os.MkdirTemp("", "midad-bench-*")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tmp)
	wav := filepath.Join(tmp, "audio.wav")

	extractStart := time.Now()
	if err := extractAudio(context.Background(), path, wav, media.Duration, func(int) {}); err != nil {
		return nil, err
	}
	extractSeconds := time.Since(extractStart).Seconds()

	// Detection is part of what a file costs, and on a slow machine it is the
	// part a user notices on a short file. It is measured as its own stage
	// against the audio's length, never folded into the engine's time.
	detectSeconds := 0.0
	listens := 0
	if lang == "" || lang == "auto" {
		if r, n, secs, derr := detectRoute(context.Background(), path, tmp, media.Duration); derr == nil {
			lang, listens, detectSeconds = r.Lang, n, secs
			if r.Lang == "auto" {
				lang = "auto"
			}
		}
	}

	engine := engineFor(lang)
	engineStart := time.Now()
	var tr Transcript
	if engine == "cohere" && cohereModelPath() != "" {
		tr, err = runCohere(context.Background(), wav, lang, cohereModelPath(), func(int) {})
	} else {
		engine = "whisper"
		tr, err = runWhisper(context.Background(), wav, modelPath(model), lang, filepath.Join(tmp, "out"), fast, func(int, string) {})
	}
	if err != nil {
		return nil, err
	}
	engineSeconds := time.Since(engineStart).Seconds()
	total := time.Since(started).Seconds()
	audio := media.Duration / 1000
	if audio <= 0 {
		audio = 1
	}
	return map[string]any{
		"file":    filepath.Base(path),
		"audioS":  round2(audio),
		"engine":  tr.Engine,
		"model":   tr.Model,
		"threads": threads(),
		// Which backend and how many threads actually ran. No GPU build ships
		// today, so this says cpu and means it; the day a GPU build exists, this
		// is the one place that has to learn to tell the difference.
		"backend":  "cpu",
		"fast":     fast,
		"totalS":   round2(total),
		"realTime": round2(total / audio),
		"stages": []benchStage{
			{"probe", 0},
			{"extract", round2(extractSeconds)},
			{"detect", round2(detectSeconds)},
			{"engine", round2(engineSeconds)},
		},
		// Deciding the language, said plainly: seconds spent, listens taken,
		// and that time as a share of the audio.
		"detectS":        round2(detectSeconds),
		"listens":        listens,
		"detectPerAudio": round2(detectSeconds / audio),
		"words":          countWords(tr),
		"firstLine":      firstLine(tr.Text),
		"note":           tr.Note,
		// A speed number without these is not comparable to anything, including
		// a later version of itself.
		"app":   appVersion,
		"os":    runtime.GOOS + "/" + runtime.GOARCH,
		"cores": runtime.NumCPU(),
		"quant": quantOf(tr.Model),
	}, nil
}

// quantOf names the weight format from the file it came from, so a report says
// which quant produced the number.
func quantOf(model string) string {
	if model == "" {
		return "unknown"
	}
	for _, q := range []string{"Q8_0", "Q6_K", "Q5_K_M", "Q4_K_M", "F16"} {
		if strings.Contains(strings.ToUpper(model), q) {
			return q
		}
	}
	if strings.HasPrefix(model, "ggml-") {
		return "whisper f16"
	}
	return "unknown"
}

func countWords(tr Transcript) int {
	n := 0
	for _, seg := range tr.Segments {
		if len(seg.Words) > 0 {
			n += len(seg.Words)
			continue
		}
		n += len(strings.Fields(seg.Text))
	}
	return n
}

func round2(f float64) float64 { return float64(int(f*100+0.5)) / 100 }

func benchText(r map[string]any) string {
	return fmt.Sprintf("%v: %v s of audio in %v s (%vx real time), engine %v on %v threads, %v words",
		r["file"], r["audioS"], r["totalS"], r["realTime"], r["engine"], r["threads"], r["words"])
}
