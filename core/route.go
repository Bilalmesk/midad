package main

import (
	"context"
	"path/filepath"
	"time"
)

// Which engine runs, and whether the app believes its own language guess.
//
// The invariant, and the reason this is a function rather than two `if`s in the
// job runner:
//
//	Audio may only go to a language-specific engine on high confidence, and the
//	output's script must be checked against the language claimed.
//
// The thresholds are tuning. The rule is not: a new language-specific engine
// inherits it, and so does a new language, without anyone inventing a number.
const (
	// pinThreshold is the confidence at which whisper is told the language
	// rather than left to guess. It is low on purpose: whisper on auto can
	// return Latin transliteration for a right-to-left language, and a wrong
	// script is worse than a wrong word, because a reader cannot even tell
	// whether the words are right. Measured: Persian at 0.64 came back as
	// "Yik Dorisotirai" on auto and as Persian script when told.
	pinThreshold = 0.50
	// confidentThreshold is where the app stops calling the guess unsure in the
	// note. Pinning and believing are different decisions.
	confidentThreshold = 0.75
	// engineThreshold is where audio may go to an engine that knows only one
	// language. Much higher than pinning, because that engine cannot fall back
	// and Arabic is what Persian (0.64) and Hebrew (0.68) are mistaken for.
	engineThreshold = 0.90
)

// langNames are the languages the app ships, by their own names in Latin
// letters. A note that says "fa" is a note nobody can read; the same note saying
// "Persian" is one a person can act on.
var langNames = map[string]string{
	"ar": "Arabic", "de": "German", "en": "English", "es": "Spanish",
	"fa": "Persian", "fr": "French", "he": "Hebrew", "hi": "Hindi",
	"it": "Italian", "ja": "Japanese", "nl": "Dutch", "pl": "Polish",
	"pt": "Portuguese", "ru": "Russian", "sw": "Swahili", "tr": "Turkish",
	"uk": "Ukrainian", "ur": "Urdu", "zh": "Chinese",
}

// langName is the language in words, for a note a person reads. An unknown code
// is shown as itself rather than hidden.
func langName(code string) string {
	if n, ok := langNames[code]; ok {
		return n
	}
	return code
}

// route is what the app decided to do about a detected language.
type route struct {
	Lang     string // the language to pin, or "auto" to let the model decide
	Engine   string // "cohere" or "whisper"
	Unsure   bool   // the guess was not believed
	Progress string // what to show in the job row
	Note     string // what the transcript records, in words a person reads
	// The note as facts, so the window can say it in the interface language:
	// which of the four notes this is, the language it names, and the confidence
	// already formatted the way the note writes it.
	NoteKind string
	NoteLang string
	NoteConf string
}

// decideRoute is pure: same input, same answer, no context, no files, no model.
// That is what makes it testable without the corpus.
func decideRoute(lang string, prob float64) route {
	specific := lang == "ar" // the only language with its own engine today
	// An Arabic guess below the engine bar is never trusted at all: Arabic is
	// the magnet, so whisper is left to decide rather than told to hear Arabic
	// in Hebrew or Persian.
	switch {
	case specific && prob >= engineThreshold:
		return route{
			Lang:     lang,
			Engine:   "cohere",
			Progress: "detected " + lang + " (" + pct(prob) + ")",
		}
	case specific:
		// Arabic, but not sure enough to hand it to an engine that can only do
		// Arabic. Whisper is told the language anyway: a ten second Arabic voice
		// note left on auto comes back in Latin letters, which is unusable, and
		// a wrong word in the right script beats a right-sounding word nobody
		// can read. The second listen is what keeps Hebrew and Persian out of
		// this branch.
		return route{
			Lang:     "ar",
			Engine:   "whisper",
			Unsure:   true,
			Progress: "sounds Arabic, " + pct(prob) + " sure; whisper, told Arabic",
			Note:     "Arabic, detected at " + pct(prob) + " confidence, so whisper transcribed it rather than the Arabic engine. If the text looks wrong, set the language by hand.",
			NoteKind: "arabic-whisper", NoteLang: "ar", NoteConf: pct(prob),
		}
	case prob >= pinThreshold:
		// Not Arabic, and the guess is worth telling whisper. The note is the
		// whole compensation for pinning, so it names the language and the
		// confidence a person can judge.
		r := route{Lang: lang, Engine: "whisper", Progress: "heard as " + langName(lang) + " (" + pct(prob) + ")"}
		if prob < confidentThreshold {
			r.Unsure = true
			r.Note = langName(lang) + ", detected at " + pct(prob) + " confidence, so it was transcribed as " + langName(lang) + ". If the text looks wrong, set the language by hand."
			r.NoteKind, r.NoteLang, r.NoteConf = "pinned", lang, pct(prob)
		}
		return r
	default:
		return route{
			Lang:     "auto",
			Engine:   "whisper",
			Unsure:   true,
			Progress: "not sure this is " + langName(lang) + " (" + pct(prob) + "); letting the model decide",
			Note:     "The language was not clear: the closest guess was " + langName(lang) + " at " + pct(prob) + " confidence. Check the text, and set the language if it looks wrong.",
			NoteKind: "unsure", NoteLang: lang, NoteConf: pct(prob),
		}
	}
}

// probeSeconds is how much audio the second listen asks for: sixty seconds, or
// the whole file when it is shorter than that. Pure, so the bound is tested
// without a model.
func probeSeconds(durationMs float64) int {
	if durationMs <= 0 {
		return 60 // length unknown: ask for the full window
	}
	seconds := int(durationMs/1000) + 1
	if seconds > 60 {
		return 60
	}
	return seconds
}

// vote is one window's opinion of the language.
type vote struct {
	Lang string
	Prob float64
}

// tallyVotes picks the winner of several windows and says whether they all
// agreed. Pure, so the rule is tested without a model.
func tallyVotes(votes []vote) (winner string, meanConf float64, unanimous bool) {
	sum := map[string]float64{}
	count := map[string]int{}
	for _, v := range votes {
		if v.Lang == "" {
			continue
		}
		sum[v.Lang] += v.Prob
		count[v.Lang]++
	}
	best, bestN := "", 0
	for lang, n := range count {
		if n > bestN || (n == bestN && lang < best) {
			best, bestN = lang, n
		}
	}
	if best == "" {
		return "", 0, false
	}
	return best, sum[best] / float64(count[best]), bestN == len(votes)
}

// shortCircuitBar is the confidence at which the first twenty second listen is
// believed and the vote is never paid for.
//
// It is a bet, not a guarantee, and this is what the bet rests on: on the course
// corpus 21 of 32 files had a first window at or above this bar, and one of
// those was wrong - Persian lesson 001, called English at 0.80. The two Urdu
// files called Hindi at 0.95 are wrong under every rule tried, because spoken
// Urdu sounds like Hindi, so they say nothing about where the bar belongs. That
// leaves one wrong confident first window in nineteen, and the language control
// in Settings is what covers it.
//
// Measured on the same 32 files, 13 languages: this rule answers 27 correctly,
// the same as the listen-more ladder it replaced, for 611 seconds of model time
// against 656. Arabic is 8 of 8 at the same 91 seconds and English 3 of 3 at the
// same 34. A higher bar was measured too (0.90): it fixed Persian but lost
// Ukrainian, cost 703 seconds, and doubled the time on Arabic for the same
// answer. Four languages have no file in the corpus at all: Korean, Dutch,
// Polish, Russian.
const shortCircuitBar = 0.75

// listen is one detection pass: a window of the file, read by a named model.
// Passing it in is what lets the decision below be tested on listen counts
// without a model or a file.
type listen func(startSec, seconds int, model string) (string, float64, error)

// detectWith is the whole language decision, with no I/O of its own:
//
//	first twenty seconds, tiny    - if it is sure, that is the answer, one listen
//	two more twenty second windows, voted - only when the first was not sure
//	base on the long listen       - only when the vote split
//
// The vote exists because one window is not always representative: measured on
// the course corpus, Hebrew lesson 050 was called English by the ladder and
// Hebrew by two of three windows. The base step exists because the vote is not
// always right either: Dutch lesson 001 split 2:1 for English on thin
// confidences where base called Dutch at 0.944.
//
// It reports how many listens it took, because on a slow machine that is real
// time the user waits through, and because a change that quietly starts paying
// three listens for every file should fail a test rather than a stopwatch.
func detectWith(read listen, durationMs float64) (route, int, error) {
	lang, prob, err := read(0, 20, "tiny")
	if err != nil {
		return route{}, 0, err
	}
	listens := 1
	if prob >= shortCircuitBar {
		return decideRoute(lang, prob), listens, nil
	}
	votes := []vote{{lang, prob}}
	for _, startSec := range []int{20, 40} {
		if durationMs > 0 && float64(startSec)*1000 >= durationMs {
			break
		}
		l, p, err := read(startSec, 20, "tiny")
		if err != nil {
			break
		}
		votes = append(votes, vote{l, p})
		listens++
	}
	winner, meanConf, unanimous := tallyVotes(votes)
	if winner == "" {
		return decideRoute(lang, prob), listens, nil
	}
	// Unanimity, not a majority, is what the vote needs before it pins a
	// language: a 2:1 split on thin confidences is what Dutch lesson 001 looked
	// like when base was right and the vote was wrong.
	if unanimous && meanConf >= pinThreshold {
		return decideRoute(winner, meanConf), listens, nil
	}
	// The windows disagreed, or agreed weakly. Base is the better detector, so
	// it gets the long listen and the last word when it is confident.
	if lb, pb, err := read(0, probeSeconds(durationMs), "base"); err == nil {
		listens++
		if rb := decideRoute(lb, pb); !rb.Unsure {
			return rb, listens, nil
		}
	}
	// Nobody is sure. The vote still names the best guess, and the transcript
	// says the guess was not believed.
	return decideRoute(winner, meanConf), listens, nil
}

// detectRoute is detectWith over real audio: it cuts the windows and runs the
// models. The decision itself is above, where it can be tested.
func detectRoute(ctx context.Context, src, tmp string, durationMs float64) (route, int, float64, error) {
	started := time.Now()
	elapsed := func() float64 { return time.Since(started).Seconds() }
	read := func(startSec, seconds int, model string) (string, float64, error) {
		w := filepath.Join(tmp, "probe-"+itoa(startSec)+"-"+itoa(seconds)+".wav")
		if err := window(ctx, src, w, startSec, seconds); err != nil {
			return "", 0, err
		}
		return detectLanguage(ctx, w, model)
	}
	r, listens, err := detectWith(read, durationMs)
	return r, listens, elapsed(), err
}

// engineFor names the engine a language runs on. Every language without its own
// engine runs on whisper.
func engineFor(lang string) string {
	if lang == "ar" {
		return "cohere"
	}
	return "whisper"
}

func pct(p float64) string {
	return itoa(int(p*100+0.5)) + "%"
}
