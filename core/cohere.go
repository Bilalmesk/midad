package main

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
)

// cohere.go runs Cohere Transcribe 2.0 nano through transcribe-cli. It is a
// second engine beside whisper, and only for Arabic: on the same clips it makes
// no word errors where whisper base makes one in three, and it is faster.

const cohereModelFile = "cohere-transcribe-2.0-nano-Q8_0.gguf"

func cohereModelPath() string {
	for _, dir := range modelDirs() {
		p := dir + "/" + cohereModelFile
		if st, err := os.Stat(p); err == nil && st.Size() > 0 {
			return p
		}
	}
	return ""
}

func transcribeCLIPath() string { return toolPath("transcribe-cli") }

// The CLI prints its result for a person; the words block is the part the cue
// builder needs. Lines look like:  [   0.19 ->    0.69] شكرا
var cohereWordLine = regexp.MustCompile(`^\s*\[\s*([0-9]+(?:\.[0-9]+)?)\s*->\s*([0-9]+(?:\.[0-9]+)?)\]\s*(.+?)\s*$`)

func runCohere(ctx context.Context, wav, lang, model string, onProgress func(percent int)) (Transcript, error) {
	bin := transcribeCLIPath()
	if bin == "" {
		return Transcript{}, errText("the Cohere engine is not in this build")
	}
	if model == "" {
		return Transcript{}, errText("the Cohere model is not downloaded")
	}
	args := []string{"-m", model, "--timestamps", "word", "--threads", strconv.Itoa(threads()), "-q"}
	if lang != "" && lang != "auto" {
		args = append(args, "-l", lang)
	}
	args = append(args, wav)
	cmd := hide(exec.CommandContext(ctx, bin, args...))
	stderr, err := cmd.StderrPipe()
	if err != nil {
		return Transcript{}, err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return Transcript{}, err
	}
	if err := cmd.Start(); err != nil {
		return Transcript{}, fmt.Errorf("the Cohere engine could not start: %w", err)
	}
	var log strings.Builder
	go func() {
		sc := bufio.NewScanner(stderr)
		for sc.Scan() {
			if log.Len() < 4000 {
				log.WriteString(sc.Text())
				log.WriteString("\n")
			}
		}
	}()

	onProgress(5)
	tr := Transcript{Engine: "cohere-transcribe-2.0-nano", Lang: lang}
	var text string
	inWords := false
	sc := bufio.NewScanner(stdout)
	sc.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
	for sc.Scan() {
		line := sc.Text()
		trimmed := strings.TrimSpace(line)
		switch {
		case strings.HasPrefix(trimmed, "text:"):
			text = strings.TrimSpace(strings.TrimPrefix(trimmed, "text:"))
			onProgress(70)
		case strings.HasPrefix(trimmed, "words:"):
			inWords = true
			onProgress(85)
		case strings.HasPrefix(trimmed, "segments:") || strings.HasPrefix(trimmed, "speakers:"):
			inWords = false
		default:
			if inWords {
				if m := cohereWordLine.FindStringSubmatch(line); m != nil {
					from, _ := strconv.ParseFloat(m[1], 64)
					to, _ := strconv.ParseFloat(m[2], 64)
					tr.Segments = appendWord(tr.Segments, Word{From: int(from * 1000), To: int(to * 1000), Text: m[3]})
				}
			}
		}
	}
	if err := cmd.Wait(); err != nil {
		if ctx.Err() != nil {
			return Transcript{}, errText("cancelled")
		}
		return Transcript{}, fmt.Errorf("the Cohere engine failed: %w (%s)", err, firstLine(strings.TrimSpace(log.String())))
	}
	onProgress(100)
	tr.Text = text
	if len(tr.Segments) == 0 {
		return Transcript{}, errText("the Cohere engine returned no words")
	}
	if tr.Text == "" {
		var parts []string
		for _, s := range tr.Segments {
			for _, w := range s.Words {
				parts = append(parts, w.Text)
			}
		}
		tr.Text = strings.Join(parts, " ")
	}
	tr.DurationMs = tr.Segments[len(tr.Segments)-1].To
	return tr, nil
}

// appendWord puts each word in the segment whose time it falls in, so the cue
// builder sees the same shape whichever engine produced it. Cohere returns one
// stream of words with no sentence structure of its own.
func appendWord(segments []Segment, w Word) []Segment {
	const window = 12000 // ms per segment; the cue builder re-splits inside it
	idx := w.From / window
	for len(segments) <= idx {
		start := len(segments) * window
		segments = append(segments, Segment{From: start, To: start})
	}
	seg := &segments[idx]
	seg.Words = append(seg.Words, w)
	if w.To > seg.To {
		seg.To = w.To
	}
	if seg.From > w.From {
		seg.From = w.From
	}
	parts := make([]string, 0, len(seg.Words))
	for _, x := range seg.Words {
		parts = append(parts, x.Text)
	}
	seg.Text = strings.Join(parts, " ")
	return segments
}
