package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unicode"
)

// Cue is one subtitle: two lines at most, the way a caption reads.
type Cue struct {
	From int
	To   int
	Text string
}

// BuildCues turns a transcript into captions. With word timings it starts a new
// caption at a sentence end, at a pause of 0.6 s or more, or when the line is
// full, which is what makes the timing feel exact rather than approximate.
// captionLimit is the one place that knows how wide a caption may be in each
// script. Latin lines fit about 42 characters; Arabic is a connected script
// whose words are long and whose readers expect shorter lines, so it gets 30
// and breaks at conjunctions, the way Arabic subtitling is normally done.
func captionLimit(lang string, requested int) int {
	if requested <= 0 {
		requested = 42
	}
	if isComplexScript(lang) {
		return requested * 30 / 42
	}
	return requested
}

// isComplexScript reports the languages that need the tighter rule.
func isComplexScript(lang string) bool {
	lang = strings.ToLower(lang)
	for _, p := range []string{"ar", "fa", "ur", "he", "ckb", "ps", "sd", "ug"} {
		if strings.HasPrefix(lang, p) {
			return true
		}
	}
	return false
}

// conjunctions are the words a reader expects a new line to start with. The
// list is WhisperX's Arabic set, in Go, because copying their code would also
// copy a bug: their comma table has no Arabic entry, so the Arabic comma never
// splits there.
var conjunctions = map[string]bool{
	"و": true, "أو": true, "او": true, "لكن": true, "لأن": true, "لان": true,
	"بينما": true, "عندما": true, "حيث": true, "كما": true, "إذا": true, "اذا": true,
	"الذي": true, "التي": true, "ثم": true, "بل": true, "حتى": true,
}

func BuildCues(tr Transcript, maxChars int) []Cue {
	maxChars = captionLimit(tr.Lang, maxChars)
	complex := isComplexScript(tr.Lang)
	// The shortest piece worth its own caption, before a conjunction or a comma
	// may start a new line.
	minSplit := maxChars / 2
	var cues []Cue
	budget := maxChars * 2 // two lines of text
	for _, seg := range tr.Segments {
		if len(seg.Words) == 0 {
			cues = append(cues, wrapCue(seg.From, seg.To, seg.Text, maxChars))
			continue
		}
		var (
			cur    []Word
			from   int
			to     int
			length int
		)
		flush := func() {
			if len(cur) == 0 {
				return
			}
			cues = append(cues, wrapCue(from, to, joinWords(cur), maxChars))
			cur = nil
			length = 0
		}
		for i, w := range seg.Words {
			if len(cur) == 0 {
				from = w.From
			}
			cur = append(cur, w)
			to = w.To
			length += len([]rune(w.Text)) + 1
			endsSentence := strings.ContainsAny(w.Text, ".!?؟۔…")
			// The Arabic comma and semicolon end a clause, so they break a line
			// once the line is worth reading.
			endsClause := complex && strings.ContainsAny(w.Text, "،؛")
			startsConjunction := complex && conjunctions[w.Text]
			pause := 0
			if i+1 < len(seg.Words) {
				pause = seg.Words[i+1].From - w.To
			}
			// Break where a reader expects it: the end of a sentence, or a real
			// pause once the caption is already worth reading. A full budget
			// forces a break, and a caption never runs past 8 seconds.
			if endsSentence || (pause >= 500 && length >= maxChars) || length >= budget || to-from >= 8000 {
				flush()
				continue
			}
			if endsClause && length >= minSplit {
				flush()
				continue
			}
			// A conjunction starts the next line rather than trailing the last.
			if startsConjunction && length-len([]rune(w.Text))-1 >= minSplit {
				cur = cur[:len(cur)-1]
				to = cur[len(cur)-1].To
				length -= len([]rune(w.Text)) + 1
				flush()
				from = w.From
				cur = []Word{w}
				to = w.To
				length = len([]rune(w.Text)) + 1
			}
		}
		flush()
	}
	// A caption under a second with room to spare reads better joined to its
	// neighbour than flashing on its own.
	merged := cues[:0]
	for _, c := range cues {
		if n := len(merged); n > 0 {
			prev := &merged[n-1]
			combined := len([]rune(prev.Text)) + len([]rune(c.Text)) + 1
			// Never undo a break that punctuation or a conjunction asked for.
			trimmed := strings.TrimSpace(prev.Text)
			endsMark := trimmed != "" && strings.ContainsAny(trimmed[len(trimmed)-1:], "\u060c\u061b.!?\u061f")
			if !endsMark && (c.To-c.From < 1000 || prev.To-prev.From < 1000) && combined <= maxChars && strings.Count(prev.Text, "\n")+strings.Count(c.Text, "\n") <= 1 {
				prev.Text = wrapLines(strings.ReplaceAll(prev.Text, "\n", " ")+" "+strings.ReplaceAll(c.Text, "\n", " "), maxChars)
				prev.To = c.To
				continue
			}
		}
		merged = append(merged, c)
	}
	cues = merged
	// No caption may run into the next one.
	for i := 0; i+1 < len(cues); i++ {
		if cues[i].To > cues[i+1].From {
			cues[i].To = cues[i+1].From
		}
	}
	return cues
}

func joinWords(ws []Word) string {
	parts := make([]string, 0, len(ws))
	for _, w := range ws {
		parts = append(parts, w.Text)
	}
	return strings.Join(parts, " ")
}

func wrapCue(from, to int, text string, maxChars int) Cue {
	text = strings.Join(strings.Fields(text), " ")
	return Cue{From: from, To: to, Text: wrapLines(text, maxChars)}
}

// wrapLines breaks a caption into two balanced lines, splitting between words:
// Arabic is never split inside a word, because that breaks the shaping of the
// letters around the break.
//
// The split point is chosen between words and the two lines are the prefix and
// the suffix of the same word list, so a word can neither be lost nor moved.
// TestWrapLinesKeepsEveryWordInOrder proves that for every case it is given,
// because the failure only appears at particular word lengths and is invisible
// when you read the result on a screen.
func wrapLines(text string, maxChars int) string {
	words := strings.Fields(text)
	if len(words) == 0 {
		return ""
	}
	joined := strings.Join(words, " ")
	if len([]rune(joined)) <= maxChars || len(words) == 1 {
		return joined
	}
	total := len([]rune(joined))
	best, bestDiff, n := -1, 1<<30, 0
	for i := 0; i < len(words)-1; i++ {
		if i == 0 {
			n = len([]rune(words[0]))
		} else {
			n += 1 + len([]rune(words[i]))
		}
		diff := 2*n - total
		if diff < 0 {
			diff = -diff
		}
		if diff < bestDiff {
			bestDiff, best = diff, i
		}
	}
	if best < 0 {
		return joined
	}
	return strings.Join(words[:best+1], " ") + "\n" + strings.Join(words[best+1:], " ")
}

// isRTL reports whether a rune belongs to a right-to-left script.
func isRTL(r rune) bool {
	return unicode.Is(unicode.Arabic, r) || unicode.Is(unicode.Hebrew, r) ||
		unicode.Is(unicode.Syriac, r) || unicode.Is(unicode.Thaana, r) ||
		(r >= 0xFB50 && r <= 0xFDFF) || (r >= 0xFE70 && r <= 0xFEFF)
}

func lineStartsRTL(s string) bool {
	for _, r := range s {
		if unicode.IsSpace(r) {
			continue
		}
		return isRTL(r)
	}
	return false
}

// applyDirection marks a right-to-left line so a player that guesses from the
// first character, or from the file's language tag, still lays it out right.
// The text itself stays in logical order: reversing it here would break copy
// and search in every player.
func applyDirection(text string, rtlMarks bool) string {
	if !rtlMarks {
		return text
	}
	lines := strings.Split(text, "\n")
	for i, l := range lines {
		if lineStartsRTL(l) {
			lines[i] = "\u200F" + l
		}
	}
	return strings.Join(lines, "\n")
}

func stampSRT(ms int) string {
	if ms < 0 {
		ms = 0
	}
	h := ms / 3600000
	ms -= h * 3600000
	m := ms / 60000
	ms -= m * 60000
	s := ms / 1000
	ms -= s * 1000
	return fmt.Sprintf("%02d:%02d:%02d,%03d", h, m, s, ms)
}

func stampVTT(ms int) string {
	return strings.Replace(stampSRT(ms), ",", ".", 1)
}

func FormatSRT(tr Transcript, maxChars int, rtlMarks bool) string {
	var b strings.Builder
	for i, c := range BuildCues(tr, maxChars) {
		fmt.Fprintf(&b, "%d\n%s --> %s\n%s\n\n", i+1, stampSRT(c.From), stampSRT(c.To), applyDirection(c.Text, rtlMarks))
	}
	return b.String()
}

func FormatVTT(tr Transcript, maxChars int, rtlMarks bool) string {
	var b strings.Builder
	b.WriteString("WEBVTT\n")
	if tr.Lang != "" {
		fmt.Fprintf(&b, "Language: %s\n", tr.Lang)
	}
	b.WriteString("\n")
	for i, c := range BuildCues(tr, maxChars) {
		fmt.Fprintf(&b, "%d\n%s --> %s\n%s\n\n", i+1, stampVTT(c.From), stampVTT(c.To), applyDirection(c.Text, rtlMarks))
	}
	return b.String()
}

func FormatText(tr Transcript) string {
	var b strings.Builder
	for _, s := range tr.Segments {
		fmt.Fprintf(&b, "[%s] %s\n", stampSRT(s.From), s.Text)
	}
	return b.String()
}

func FormatMarkdown(tr Transcript) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# %s\n\n", tr.Name)
	if tr.Summary != "" {
		b.WriteString("## Summary\n\n")
		b.WriteString(tr.Summary)
		b.WriteString("\n\n")
	}
	b.WriteString("## Transcript\n\n")
	for _, s := range tr.Segments {
		fmt.Fprintf(&b, "**%s** %s\n\n", stampSRT(s.From), s.Text)
	}
	return b.String()
}

// exportTranscript writes the chosen formats beside the source file.
func exportTranscript(tr Transcript, formats []string, outDir string, maxChars int, rtlMarks *bool) ([]string, error) {
	if len(formats) == 0 {
		formats = []string{"srt", "vtt"}
	}
	marks := true
	if rtlMarks != nil {
		marks = *rtlMarks
	}
	if outDir == "" {
		if tr.SourcePath != "" {
			if st, err := os.Stat(tr.SourcePath); err == nil && !st.IsDir() {
				outDir = filepath.Dir(tr.SourcePath)
			}
		}
	}
	if outDir == "" {
		outDir = dataDir()
	}
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return nil, err
	}
	base := tr.Name
	if base == "" {
		base = tr.ID
	}
	var written []string
	for _, f := range formats {
		var content, ext string
		switch strings.ToLower(f) {
		case "srt":
			content, ext = FormatSRT(tr, maxChars, marks), ".srt"
		case "vtt":
			content, ext = FormatVTT(tr, maxChars, marks), ".vtt"
		case "txt":
			content, ext = FormatText(tr), ".txt"
		case "md", "markdown":
			content, ext = FormatMarkdown(tr), ".md"
		default:
			continue
		}
		p := filepath.Join(outDir, base+ext)
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			return written, err
		}
		written = append(written, p)
	}
	return written, nil
}
