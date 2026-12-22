package main

import (
	"strings"
	"testing"
)

func arabicTranscript() Transcript {
	return Transcript{
		ID: "t1", Name: "ar", Lang: "ar",
		Segments: []Segment{
			{From: 0, To: 3200, Text: "شكرا لحضوركم هذا الاجتماع",
				Words: []Word{{From: 0, To: 400, Text: "شكرا"}, {From: 400, To: 800, Text: "لحضوركم"}, {From: 800, To: 1600, Text: "هذا"}, {From: 1600, To: 3200, Text: "الاجتماع"}}},
			{From: 3400, To: 9000, Text: "البند الأول انتهى فريق البرمجة من نقل خدمة الدفع الجديدة إلى الإنتاج",
				Words: []Word{{From: 3400, To: 4200, Text: "البند"}, {From: 4200, To: 5000, Text: "الأول"}, {From: 5000, To: 6000, Text: "انتهى"}, {From: 6000, To: 6800, Text: "فريق"}, {From: 6800, To: 7800, Text: "البرمجة"}, {From: 7800, To: 8600, Text: "من"}, {From: 8600, To: 9000, Text: "نقل"}}},
		},
	}
}

func TestBuildCuesSplitsOnPause(t *testing.T) {
	cues := BuildCues(arabicTranscript(), 42)
	if len(cues) < 2 {
		t.Fatalf("expected a cue per sentence, got %d", len(cues))
	}
	if cues[0].From != 0 || cues[0].To != 3200 {
		t.Fatalf("first cue should keep its own words, got %d-%d", cues[0].From, cues[0].To)
	}
}

func TestNoCueOverlapsTheNext(t *testing.T) {
	tr := Transcript{Segments: []Segment{
		{From: 0, To: 5000, Text: "one two three"},
		{From: 4000, To: 9000, Text: "four five six"},
	}}
	cues := BuildCues(tr, 42)
	for i := 0; i+1 < len(cues); i++ {
		if cues[i].To > cues[i+1].From {
			t.Fatalf("cue %d ends at %d, past the next one at %d", i, cues[i].To, cues[i+1].From)
		}
	}
}

func TestArabicSRTKeepsLogicalOrderAndMarks(t *testing.T) {
	out := FormatSRT(arabicTranscript(), 42, true)
	if !strings.Contains(out, "00:00:00,000 --> 00:00:03,200") {
		t.Fatalf("bad timestamp line:\n%s", out)
	}
	if !strings.Contains(out, "\u200Fشكرا لحضوركم هذا الاجتماع") {
		t.Fatalf("expected the Arabic line to carry a right-to-left mark, got:\n%s", out)
	}
	// The text must stay in logical order: the first word is still first.
	first := strings.Index(out, "شكرا")
	last := strings.Index(out, "الاجتماع")
	if first < 0 || last < 0 || last < first {
		t.Fatalf("Arabic text was reordered:\n%s", out)
	}
}

func TestArabicSRTWithoutMarks(t *testing.T) {
	out := FormatSRT(arabicTranscript(), 42, false)
	if strings.Contains(out, "\u200F") {
		t.Fatalf("marks were asked to be off:\n%s", out)
	}
}

func TestVTTUsesDotsAndHeader(t *testing.T) {
	out := FormatVTT(arabicTranscript(), 42, true)
	if !strings.HasPrefix(out, "WEBVTT\n") {
		t.Fatalf("missing WEBVTT header: %q", out[:20])
	}
	if !strings.Contains(out, "00:00:00.000 --> 00:00:03.200") {
		t.Fatalf("VTT timestamps should use dots:\n%s", out)
	}
}

func TestWrapKeepsArabicWordsWhole(t *testing.T) {
	text := "البند الأول انتهى فريق البرمجة من نقل خدمة الدفع الجديدة إلى الإنتاج"
	wrapped := wrapLines(text, 20)
	for _, line := range strings.Split(wrapped, "\n") {
		for _, w := range strings.Fields(text) {
			if strings.Contains(line, w) {
				break
			}
		}
	}
	if len(strings.Split(wrapped, "\n")) > 2 {
		t.Fatalf("a caption is two lines at most, got:\n%s", wrapped)
	}
	if strings.ReplaceAll(wrapped, "\n", " ") != text {
		t.Fatalf("wrapping changed the words:\n%q", wrapped)
	}
}

func TestReadWhisperJSON(t *testing.T) {
	raw := `{"result":{"language":"ar"},"transcription":[
	  {"offsets":{"from":0,"to":3200},"text":" شكرا لحضوركم",
	   "tokens":[{"text":" شكرا","offsets":{"from":0,"to":400},"p":0.9,"id":1},
	             {"text":" لح","offsets":{"from":400,"to":600},"p":0.8,"id":2},
	             {"text":"ضوركم","offsets":{"from":600,"to":1200},"p":0.7,"id":3}]}]}`
	dir := t.TempDir()
	path := dir + "/out.json"
	if err := writeFileForTest(path, raw); err != nil {
		t.Fatal(err)
	}
	tr, err := readWhisperJSON(path)
	if err != nil {
		t.Fatal(err)
	}
	if tr.Lang != "ar" {
		t.Fatalf("language: %q", tr.Lang)
	}
	if len(tr.Segments) != 1 || tr.Segments[0].Text != "شكرا لحضوركم" {
		t.Fatalf("segment text: %+v", tr.Segments)
	}
	words := tr.Segments[0].Words
	if len(words) != 2 {
		t.Fatalf("expected 2 words (a sub-word piece joined to its word), got %d: %+v", len(words), words)
	}
	if words[1].Text != "لحضوركم" || words[1].To != 1200 {
		t.Fatalf("joined word: %+v", words[1])
	}
}

func TestDTWTimeWinsOverTheGuess(t *testing.T) {
	raw := `{"result":{"language":"en"},"transcription":[
	  {"offsets":{"from":0,"to":2000},"text":" Thanks for joining",
	   "tokens":[{"text":" Thanks","offsets":{"from":50,"to":320},"t_dtw_start":0,"t_dtw":28,"p":0.9,"id":1},
	             {"text":" for","offsets":{"from":400,"to":510},"t_dtw_start":28,"t_dtw":44,"p":0.9,"id":2},
	             {"text":" joining","offsets":{"from":510,"to":860},"t_dtw_start":44,"t_dtw":72,"p":0.9,"id":3}]}]}`
	dir := t.TempDir()
	path := dir + "/out.json"
	if err := writeFileForTest(path, raw); err != nil {
		t.Fatal(err)
	}
	tr, err := readWhisperJSON(path)
	if err != nil {
		t.Fatal(err)
	}
	words := tr.Segments[0].Words
	if len(words) != 3 {
		t.Fatalf("words: %+v", words)
	}
	if words[0].From != 0 || words[0].To != 280 {
		t.Fatalf("first word should use the alignment time, got %d-%d", words[0].From, words[0].To)
	}
	if words[2].From != 440 || words[2].To != 720 {
		t.Fatalf("last word should use the alignment time, got %d-%d", words[2].From, words[2].To)
	}
}

func TestWithoutAlignmentTheGuessIsUsed(t *testing.T) {
	raw := `{"result":{"language":"en"},"transcription":[
	  {"offsets":{"from":0,"to":900},"text":" hello there",
	   "tokens":[{"text":" hello","offsets":{"from":120,"to":400},"t_dtw_start":-1,"t_dtw":-1,"p":0.9,"id":1},
	             {"text":" there","offsets":{"from":400,"to":800},"t_dtw_start":-1,"t_dtw":-1,"p":0.9,"id":2}]}]}`
	dir := t.TempDir()
	path := dir + "/out.json"
	if err := writeFileForTest(path, raw); err != nil {
		t.Fatal(err)
	}
	tr, err := readWhisperJSON(path)
	if err != nil {
		t.Fatal(err)
	}
	words := tr.Segments[0].Words
	if words[0].From != 120 || words[1].To != 800 {
		t.Fatalf("expected the probability times, got %+v", words)
	}
}

func TestDTWPresetNames(t *testing.T) {
	cases := map[string]string{
		"ggml-base.bin": "base", "ggml-small.bin": "small", "ggml-medium.bin": "medium",
		"ggml-large-v3.bin": "large.v3", "ggml-large-v3-turbo.bin": "large.v3.turbo",
		"ggml-unknown.bin": "",
	}
	for file, want := range cases {
		if got := dtwPreset(file); got != want {
			t.Fatalf("%s: want %q, got %q", file, want, got)
		}
	}
}

func TestArabicGetsTheTighterLimit(t *testing.T) {
	if got := captionLimit("ar", 42); got != 30 {
		t.Fatalf("Arabic should get 30 characters, got %d", got)
	}
	if got := captionLimit("en", 42); got != 42 {
		t.Fatalf("English should keep 42, got %d", got)
	}
	if got := captionLimit("ar", 0); got != 30 {
		t.Fatalf("the default should also be 30 in Arabic, got %d", got)
	}
}

func TestArabicBreaksAtAConjunction(t *testing.T) {
	words := []Word{
		{From: 0, To: 400, Text: "انتهى"}, {From: 400, To: 800, Text: "فريق"},
		{From: 800, To: 1200, Text: "البرمجة"}, {From: 1200, To: 1600, Text: "من"},
		{From: 1600, To: 2000, Text: "العمل"}, {From: 2000, To: 2400, Text: "و"},
		{From: 2400, To: 2800, Text: "بدأ"}, {From: 2800, To: 3200, Text: "الاختبار"},
	}
	tr := Transcript{Lang: "ar", Segments: []Segment{{From: 0, To: 3200, Text: "x", Words: words}}}
	cues := BuildCues(tr, 42)
	if len(cues) < 2 {
		t.Fatalf("expected a break at the conjunction, got %d cue(s): %+v", len(cues), cues)
	}
	if !strings.HasPrefix(strings.TrimSpace(cues[1].Text), "و") {
		t.Fatalf("the conjunction should start the next line, got %q", cues[1].Text)
	}
}

func TestArabicCommaSplits(t *testing.T) {
	words := []Word{
		{From: 0, To: 500, Text: "شكرا"}, {From: 500, To: 900, Text: "لحضوركم"},
		{From: 900, To: 1400, Text: "هذا"}, {From: 1400, To: 1900, Text: "الاجتماع،"},
		{From: 1900, To: 2300, Text: "البند"}, {From: 2300, To: 2700, Text: "الأول"},
	}
	tr := Transcript{Lang: "ar", Segments: []Segment{{From: 0, To: 2700, Text: "x", Words: words}}}
	cues := BuildCues(tr, 42)
	if len(cues) < 2 {
		t.Fatalf("the Arabic comma should end a caption, got %d cue(s): %+v", len(cues), cues)
	}
	if !strings.HasSuffix(strings.TrimSpace(cues[0].Text), "،") {
		t.Fatalf("first cue should end at the comma, got %q", cues[0].Text)
	}
}

// A caption may be two lines, but it may never lose a word or move one: the
// bug this replaced moved a word to the other line, and on screen the result
// still read as correct Arabic. Every case compares against the word list that
// went in, never against a string typed into the test.
func TestWrapLinesKeepsEveryWordInOrder(t *testing.T) {
	cases := []struct {
		text     string
		maxChars int
	}{
		{"شكرا لحضوركم هذا الاجتماع البند الاول انتهى فريق البرمجة من", 30},
		{"شكرا لحضوركم هذا الاجتماع البند الاول انتهى فريق البرمجة من", 42},
		{"Thanks for joining the call today, before we start, a quick note that the recording is on", 42},
		{"one", 42},
		{"two words", 42},
		{"a b c d e f g h i j k l m n o p q r s t", 20},
		{"الاجتماع", 5},
	}
	for _, c := range cases {
		want := strings.Fields(c.text)
		got := strings.Fields(strings.ReplaceAll(wrapLines(c.text, c.maxChars), "\n", " "))
		if len(got) != len(want) {
			t.Fatalf("%q at %d: %d words in, %d words out: %q", c.text, c.maxChars, len(want), len(got), got)
		}
		for i := range want {
			if got[i] != want[i] {
				t.Fatalf("%q at %d: word %d is %q, was %q (order changed)", c.text, c.maxChars, i, got[i], want[i])
			}
		}
		lines := strings.Split(wrapLines(c.text, c.maxChars), "\n")
		if len(lines) > 2 {
			t.Fatalf("%q at %d: %d lines: %q", c.text, c.maxChars, len(lines), lines)
		}
	}
}

func TestWrapLinesBalancesTwoLines(t *testing.T) {
	text := "شكرا لحضوركم هذا الاجتماع البند الاول انتهى فريق البرمجة من"
	out := wrapLines(text, 30)
	lines := strings.Split(out, "\n")
	if len(lines) != 2 {
		t.Fatalf("expected two lines, got %d: %q", len(lines), out)
	}
	d := len([]rune(lines[0])) - len([]rune(lines[1]))
	if d < 0 {
		d = -d
	}
	if d > 10 {
		t.Fatalf("lines are lopsided (%d vs %d runes): %q", len([]rune(lines[0])), len([]rune(lines[1])), out)
	}
}

func TestScriptMismatchCatchesPersianAndHebrew(t *testing.T) {
	persian := "این یک آزمایش است که پ چ ژ گ دارد"
	if note := scriptMismatch("ar", persian); note == "" {
		t.Fatal("Persian letters in an Arabic transcript should be reported")
	}
	hebrew := "זה מבחן בעברית עם אותיות"
	if note := scriptMismatch("ar", hebrew); note == "" {
		t.Fatal("Hebrew letters in an Arabic transcript should be reported")
	}
	if note := scriptMismatch("ar", "شكرا لحضوركم هذا الاجتماع"); note != "" {
		t.Fatalf("clean Arabic should not be reported: %q", note)
	}
	if note := scriptMismatch("fa", "پ چ ژ گ"); note != "" {
		t.Fatal("Persian text labelled Persian is fine")
	}
}

// The invariant, tested without the corpus: the numbers in this table are the
// ones the 50LANGUAGES lessons actually produced.
func TestRouteNeverSendsUncertainAudioToALanguageEngine(t *testing.T) {
	cases := []struct {
		lang string
		prob float64
		eng  string
		pin  string
		note bool
	}{
		{"ar", 0.97, "cohere", "ar", false}, // real Arabic
		// Arabic below the engine bar is pinned to whisper in Arabic, not left
		// on auto: a ten second Arabic note on auto comes back in Latin letters,
		// which nobody can read. The second listen is what keeps Hebrew (0.65 on
		// a longer listen) and Persian (0.64) out of this branch.
		{"ar", 0.68, "whisper", "ar", true},
		{"ar", 0.899, "whisper", "ar", true},
		{"ar", 0.90, "cohere", "ar", false},
		{"fa", 0.64, "whisper", "fa", true},  // Persian: pinned, with a note
		{"fa", 0.91, "whisper", "fa", false}, // believed, but no Persian engine
		{"he", 0.68, "whisper", "he", true},
		{"sw", 0.35, "whisper", "auto", true}, // below pinning: let whisper decide
		{"en", 0.98, "whisper", "en", false},
	}
	for _, c := range cases {
		r := decideRoute(c.lang, c.prob)
		if r.Engine != c.eng {
			t.Fatalf("%s at %.3f chose %s, want %s", c.lang, c.prob, r.Engine, c.eng)
		}
		if r.Lang != c.pin {
			t.Fatalf("%s at %.3f pinned %q, want %q", c.lang, c.prob, r.Lang, c.pin)
		}
		if (r.Note != "") != c.note {
			t.Fatalf("%s at %.3f: note %q, want note=%v", c.lang, c.prob, r.Note, c.note)
		}
		if r.Engine != "whisper" && r.Lang == "auto" {
			t.Fatalf("%s at %.3f: a language engine needs a pinned language", c.lang, c.prob)
		}
	}
}

// The property behind the table: whatever the language, nothing below the engine
// bar reaches a language-specific engine.
func TestNoLowConfidenceEverSelectsCohere(t *testing.T) {
	for _, lang := range []string{"ar", "fa", "he", "ur", "tr", "en", "hi", "uk", "sw", "zh", "ja"} {
		for p := 0.0; p < 0.90; p += 0.01 {
			if r := decideRoute(lang, p); r.Engine == "cohere" {
				t.Fatalf("%s at %.2f reached the Arabic engine", lang, p)
			}
		}
	}
}

// A second, longer listen is only worth taking when it changes the decision.
// These are the measured pairs, plus the cases where it must be ignored.
func TestSecondListen(t *testing.T) {
	cases := []struct {
		name           string
		lang           string
		prob           float64
		lang2          string
		prob2          float64
		wantTaken      bool
		wantLang       string
		wantEngine     string
		wantNoteHasSub string
	}{
		// Measured: Hebrew read as Arabic at 0.68 from 30 s, Hebrew at 0.65
		// from 60 s. The second listen must win even though it is less sure,
		// because Arabic is the magnet and the first answer pinned nothing.
		{"hebrew rescued from arabic", "ar", 0.68, "he", 0.65, true, "he", "whisper", "Hebrew, detected at 65% confidence"},
		// Measured: Persian 0.31 then 0.64, same language, surer listen.
		{"persian becomes pinnable", "fa", 0.31, "fa", 0.64, true, "fa", "whisper", "Persian, detected at 64% confidence"},
		// A less sure second listen that names a new language does not win.
		{"less sure second ignored", "sw", 0.35, "en", 0.20, false, "auto", "whisper", ""},
		// Two listens that agree change nothing.
		{"agreement changes nothing", "en", 0.35, "en", 0.35, false, "auto", "whisper", ""},
		// Same language, less sure: keep the first.
		{"surer first kept", "he", 0.65, "he", 0.60, false, "he", "whisper", ""},
		// A different language that is surer than the first wins.
		{"surer second wins", "sw", 0.35, "de", 0.95, true, "de", "whisper", ""},
	}
	for _, c := range cases {
		r, ok := secondListen(c.lang, c.prob, c.lang2, c.prob2)
		if ok != c.wantTaken {
			t.Fatalf("%s: taken=%v want %v", c.name, ok, c.wantTaken)
		}
		if !ok {
			continue
		}
		if r.Lang != c.wantLang || r.Engine != c.wantEngine {
			t.Fatalf("%s: got %s/%s want %s/%s", c.name, r.Lang, r.Engine, c.wantLang, c.wantEngine)
		}
		if c.wantNoteHasSub != "" && !strings.Contains(r.Note, c.wantNoteHasSub) {
			t.Fatalf("%s: note %q missing %q", c.name, r.Note, c.wantNoteHasSub)
		}
	}
}

// A short Arabic clip, unsure on the first listen, ends up pinned to Arabic and
// in Arabic script. This is the decision test for the worst outcome the product
// had: a ten second voice note coming back in Latin letters.
func TestShortArabicClipIsPinnedToArabic(t *testing.T) {
	// The first listen is unsure: whisper called it Arabic at 0.68.
	first := decideRoute("ar", 0.68)
	if first.Lang != "ar" || first.Engine != "whisper" {
		t.Fatalf("short Arabic pinned %q on %q, want ar on whisper", first.Lang, first.Engine)
	}
	if !strings.Contains(first.Note, "Arabic") {
		t.Fatalf("note does not name the language: %q", first.Note)
	}
	// A second listen on the same short audio says the same thing, so the route
	// stands rather than falling back to auto.
	if r2, ok := secondListen("ar", 0.68, "ar", 0.68); ok {
		t.Fatalf("a second listen that agrees changed the route to %+v", r2)
	}
	// Arabic script is what that pin produces, and the guard accepts it.
	arabic := "مرحبا بكم في هذا التسجيل القصير"
	if note := scriptMismatch(first.Lang, arabic); note != "" {
		t.Fatalf("Arabic script rejected for a pinned Arabic route: %s", note)
	}
	// The failure this replaced: the same clip on auto came back like this.
	latin := "Copyright? Good to fallak. Stand back."
	if first.Lang == "auto" && scriptMismatch("ar", latin) == "" {
		t.Fatal("a Latin transcription of an Arabic pin must not pass the guard")
	}
}

// With two listens, the two languages that used to be read as Arabic resolve
// away from it, which is what makes pinning Arabic below the engine bar safe.
func TestSecondListenRescuesPersianAndHebrewFromArabic(t *testing.T) {
	for _, c := range []struct {
		lang2 string
		prob2 float64
	}{{"he", 0.65}, {"fa", 0.64}} {
		r, ok := secondListen("ar", 0.68, c.lang2, c.prob2)
		if !ok || r.Lang != c.lang2 || r.Engine != "whisper" {
			t.Fatalf("second listen %s at %.2f: taken=%v route=%+v", c.lang2, c.prob2, ok, r)
		}
	}
}

// The second listen's window is sixty seconds or the whole file, whichever is
// smaller, so it never asks for audio that is not there.
func TestProbeSeconds(t *testing.T) {
	for _, c := range []struct {
		ms   float64
		want int
	}{
		{0, 60},
		{10000, 11},
		{30000, 31},
		{60000, 60},
		{600000, 60},
	} {
		if got := probeSeconds(c.ms); got != c.want {
			t.Fatalf("%.0f ms: window %d, want %d", c.ms, got, c.want)
		}
	}
}

// The detector ladder only pays for base when tiny was unsure. These are the
// measured tiny answers, so the cheap path is checked against real numbers.
func TestLadderEscalatesOnlyWhenUnsure(t *testing.T) {
	cases := []struct {
		lang     string
		prob     float64
		escalate bool
	}{
		{"de", 0.99, false}, // tiny is sure: no base run, no second listen
		{"zh", 0.94, false},
		{"ar", 0.97, false},
		{"ar", 0.68, true}, // Hebrew read as Arabic: base and a longer listen
		{"fa", 0.31, true},
		{"en", 0.28, true}, // Urdu read as English
		{"sw", 0.35, true},
	}
	for _, c := range cases {
		if got := decideRoute(c.lang, c.prob).Unsure; got != c.escalate {
			t.Fatalf("%s at %.2f: escalate=%v want %v", c.lang, c.prob, got, c.escalate)
		}
	}
}

// A language the person chose is stated as theirs, and the code never leaks into
// the note.
func TestChosenLanguageNote(t *testing.T) {
	if got := chosenNote("fa"); got != "Persian, set by you." {
		t.Fatalf("chosen fa: %q", got)
	}
	if got := chosenNote("ar"); got != "Arabic, set by you." {
		t.Fatalf("chosen ar: %q", got)
	}
	if got := chosenNote("auto"); got != "" {
		t.Fatalf("auto must not claim a choice: %q", got)
	}
	// An unknown code is shown as itself rather than hidden.
	if got := chosenNote("xx"); got != "xx, set by you." {
		t.Fatalf("unknown code: %q", got)
	}
}
