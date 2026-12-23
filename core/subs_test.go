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

// The vote over windows, tested without a model: the three measured cases that
// decided the rule, plus the boundary that a unanimous but weak vote is not
// believed.
func TestTallyVotes(t *testing.T) {
	cases := []struct {
		name      string
		votes     []vote
		winner    string
		meanConf  float64
		unanimous bool
	}{
		{"all agree", []vote{{"fa", 0.90}, {"fa", 0.88}, {"fa", 0.91}}, "fa", 0.8967, true},
		{"persian split", []vote{{"en", 0.80}, {"fa", 0.57}, {"fa", 0.83}}, "fa", 0.70, false},
		{"hebrew split", []vote{{"ar", 0.60}, {"he", 0.81}, {"he", 0.84}}, "he", 0.825, false},
		{"dutch split", []vote{{"en", 0.50}, {"en", 0.39}, {"nl", 0.74}}, "en", 0.445, false},
		{"empty", nil, "", 0, false},
	}
	for _, c := range cases {
		w, m, u := tallyVotes(c.votes)
		if w != c.winner || u != c.unanimous {
			t.Fatalf("%s: got %q %v, want %q %v", c.name, w, u, c.winner, c.unanimous)
		}
		if c.winner != "" && (m < c.meanConf-0.001 || m > c.meanConf+0.001) {
			t.Fatalf("%s: mean %.3f, want %.3f", c.name, m, c.meanConf)
		}
	}
}

// The three files the ladder got wrong, run through the rule with the measured
// confidences. Two are fixed by the vote, the third by the base step.
func TestVoteRuleFixesTheMeasuredFailures(t *testing.T) {
	fa, _, faU := tallyVotes([]vote{{"en", 0.80}, {"fa", 0.57}, {"fa", 0.83}})
	if faU {
		t.Fatal("persian vote must not be unanimous")
	}
	if r := decideRoute(fa, 0.70); r.Lang != "fa" || !r.Unsure {
		t.Fatalf("persian: %+v, want fa and unsure", r)
	}
	he, heConf, _ := tallyVotes([]vote{{"ar", 0.60}, {"he", 0.81}, {"he", 0.84}})
	if r := decideRoute(he, heConf); r.Lang != "he" || r.Unsure {
		t.Fatalf("hebrew: %+v, want pinned Hebrew", r)
	}
	nl, _, _ := tallyVotes([]vote{{"en", 0.50}, {"en", 0.39}, {"nl", 0.74}})
	if nl != "en" {
		t.Fatalf("dutch vote: %q, want en so that base decides", nl)
	}
	if r := decideRoute("nl", 0.944); r.Lang != "nl" || r.Unsure {
		t.Fatalf("dutch base: %+v, want pinned Dutch", r)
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

// A short Arabic clip, unsure on the first listen, ends up pinned to Arabic and
// in Arabic script. This is the decision test for the worst outcome the product
// had: a ten second voice note coming back in Latin letters.
func TestShortArabicClipIsPinnedToArabic(t *testing.T) {
	// A ten second file has one window, so the vote is that window.
	w, conf, unanimous := tallyVotes([]vote{{"ar", 0.68}})
	if !unanimous {
		t.Fatal("one window is unanimous with itself")
	}
	// Unanimous but under the pinning bar, so base gets its say; base unsure
	// leaves the vote's winner, which is still Arabic.
	r := decideRoute(w, conf)
	if r.Lang != "ar" || r.Engine != "whisper" {
		t.Fatalf("short Arabic pinned %q on %q, want ar on whisper", r.Lang, r.Engine)
	}
	if !strings.Contains(r.Note, "Arabic") {
		t.Fatalf("note does not name the language: %q", r.Note)
	}
	arabic := "مرحبا بكم في هذا التسجيل القصير"
	if note := scriptMismatch(r.Lang, arabic); note != "" {
		t.Fatalf("Arabic script rejected for a pinned Arabic route: %s", note)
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

// The three shapes the detector can take, asserted on the listen count as well
// as on the answer. A change that quietly starts paying three listens for every
// file, or that stops voting when it should, has to fail here rather than on
// somebody's laptop.
func TestDetectTakesOneListenWhenTheFirstWindowIsSure(t *testing.T) {
	reads := 0
	read := func(startSec, seconds int, model string) (string, float64, error) {
		reads++
		if startSec != 0 || seconds != 20 || model != "tiny" {
			t.Fatalf("first listen asked for %ds+%ds on %s", startSec, seconds, model)
		}
		return "de", 0.99, nil
	}
	r, listens, err := detectWith(read, 60000)
	if err != nil {
		t.Fatal(err)
	}
	if listens != 1 || reads != 1 {
		t.Fatalf("confident first window: %d listens (%d reads), want 1", listens, reads)
	}
	if r.Lang != "de" || r.Engine != "whisper" {
		t.Fatalf("confident first window: %+v, want de on whisper", r)
	}
}

// Arabic at 0.85 is not sure enough for the Arabic engine, but it is sure enough
// not to pay for a vote: one listen, pinned to whisper, and the note says why.
func TestArabicBelowTheEngineBarStillTakesOneListen(t *testing.T) {
	reads := 0
	read := func(startSec, seconds int, model string) (string, float64, error) {
		reads++
		return "ar", 0.85, nil
	}
	r, listens, err := detectWith(read, 60000)
	if err != nil {
		t.Fatal(err)
	}
	if listens != 1 || reads != 1 {
		t.Fatalf("arabic at 0.85: %d listens, want 1", listens)
	}
	if r.Lang != "ar" || r.Engine != "whisper" || !r.Unsure {
		t.Fatalf("arabic at 0.85: %+v, want ar on whisper and unsure", r)
	}
}

// An unsure first window buys two more windows and a vote, and a unanimous vote
// is believed without a base run: three listens, not four.
func TestDetectVotesWhenTheFirstWindowIsNotSure(t *testing.T) {
	calls := 0
	read := func(startSec, seconds int, model string) (string, float64, error) {
		calls++
		if model != "tiny" {
			t.Fatalf("vote ran %s; only tiny should run before a split", model)
		}
		switch calls {
		case 1:
			return "fa", 0.60, nil
		case 2:
			return "fa", 0.57, nil
		default:
			return "fa", 0.83, nil
		}
	}
	r, listens, err := detectWith(read, 60000)
	if err != nil {
		t.Fatal(err)
	}
	if listens != 3 || calls != 3 {
		t.Fatalf("unsure first window: %d listens (%d calls), want 3", listens, calls)
	}
	if r.Lang != "fa" {
		t.Fatalf("vote: %+v, want fa", r)
	}
}

// A split vote hands the decision to base on the long listen, and that is the
// only case that pays four listens.
func TestDetectFallsBackToBaseWhenTheVoteSplits(t *testing.T) {
	calls := 0
	read := func(startSec, seconds int, model string) (string, float64, error) {
		calls++
		switch calls {
		case 1:
			return "en", 0.50, nil
		case 2:
			return "en", 0.39, nil
		case 3:
			return "nl", 0.74, nil
		default:
			if model != "base" {
				t.Fatalf("the long listen ran %s, want base", model)
			}
			if seconds != 60 {
				t.Fatalf("long listen asked for %ds, want 60", seconds)
			}
			return "nl", 0.944, nil
		}
	}
	r, listens, err := detectWith(read, 600000)
	if err != nil {
		t.Fatal(err)
	}
	if listens != 4 || calls != 4 {
		t.Fatalf("split vote: %d listens (%d calls), want 4", listens, calls)
	}
	if r.Lang != "nl" || r.Unsure {
		t.Fatalf("split vote: %+v, want Dutch and believed", r)
	}
}

// A file shorter than the windows is never asked for audio it does not have.
func TestShortFileNeverAsksPastItsEnd(t *testing.T) {
	calls := 0
	read := func(startSec, seconds int, model string) (string, float64, error) {
		calls++
		if startSec*1000 >= 13000 {
			t.Fatalf("asked for a window at %ds in a 13 second file", startSec)
		}
		return "pl", 0.40, nil
	}
	_, listens, err := detectWith(read, 13000)
	if err != nil {
		t.Fatal(err)
	}
	// One window, and then base on the long listen because 0.40 is under the
	// pinning bar: two listens, and neither of them asks for audio past the end.
	if listens != 2 || calls != 2 {
		t.Fatalf("13 second file: %d listens (%d calls), want 2", listens, calls)
	}
}
