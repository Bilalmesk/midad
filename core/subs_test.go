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
