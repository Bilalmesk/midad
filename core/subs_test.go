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
