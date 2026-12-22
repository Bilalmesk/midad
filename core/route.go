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
		}
	case prob >= pinThreshold:
		// Not Arabic, and the guess is worth telling whisper. The note is the
		// whole compensation for pinning, so it names the language and the
		// confidence a person can judge.
		r := route{Lang: lang, Engine: "whisper", Progress: "heard as " + langName(lang) + " (" + pct(prob) + ")"}
		if prob < confidentThreshold {
			r.Unsure = true
			r.Note = langName(lang) + ", detected at " + pct(prob) + " confidence, so it was transcribed as " + langName(lang) + ". If the text looks wrong, set the language by hand."
		}
		return r
	default:
		return route{
			Lang:     "auto",
			Engine:   "whisper",
			Unsure:   true,
			Progress: "not sure this is " + langName(lang) + " (" + pct(prob) + "); letting the model decide",
			Note:     "The language was not clear: the closest guess was " + langName(lang) + " at " + pct(prob) + " confidence. Check the text, and set the language if it looks wrong.",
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

// detectRoute is the whole language decision:
//
//	tiny on the first thirty seconds  - right for the easy majority, and cheap
//	tiny over three twenty second windows, voted
//	base on the thirty seconds        - only when the vote was not unanimous
//
// The vote exists because one window is not always representative: measured on
// the course corpus, Hebrew lesson 050 was called English twice by the ladder
// and Hebrew by two of three windows. The base step exists because the vote is
// not always right either: Dutch lesson 001 split 2:1 for English on thin
// confidences where base called Dutch at 0.944.
//
// The gate is unanimity, not a threshold, and it also requires the winner's mean
// confidence to clear the pinning bar: a unanimous low-confidence vote must not
// pin a language the app should be unsure about.
//
// It reports how long it spent deciding and how many listens it took, because on
// a slow machine that is real time the user waits through.
func detectRoute(ctx context.Context, src, tmp string, durationMs float64) (route, int, float64, error) {
	started := time.Now()
	elapsed := func() float64 { return time.Since(started).Seconds() }

	probe := filepath.Join(tmp, "probe.wav")
	if err := firstSeconds(ctx, src, probe, 30); err != nil {
		return route{}, 0, elapsed(), err
	}
	lang, prob, err := detectLanguage(ctx, probe, "tiny")
	if err != nil {
		return route{}, 0, elapsed(), err
	}
	first := decideRoute(lang, prob)
	if !first.Unsure {
		return first, 1, elapsed(), nil
	}

	listens := 1
	var votes []vote
	for _, startSec := range []int{0, 20, 40} {
		if durationMs > 0 && float64(startSec)*1000 >= durationMs {
			break
		}
		w := filepath.Join(tmp, "probe-w"+itoa(startSec)+".wav")
		if err := window(ctx, src, w, startSec, 20); err != nil {
			break
		}
		l, p, err := detectLanguage(ctx, w, "tiny")
		if err != nil {
			break
		}
		votes = append(votes, vote{l, p})
		listens++
	}
	winner, meanConf, unanimous := tallyVotes(votes)
	if winner == "" {
		return first, listens, elapsed(), nil
	}
	if unanimous && meanConf >= pinThreshold {
		return decideRoute(winner, meanConf), listens, elapsed(), nil
	}
	// The windows disagreed, or agreed weakly. Base is the better detector, so
	// it gets the thirty seconds and the last word when it is confident.
	if lb, pb, err := detectLanguage(ctx, probe, "base"); err == nil {
		listens++
		if rb := decideRoute(lb, pb); !rb.Unsure {
			return rb, listens, elapsed(), nil
		}
	}
	// Nobody is sure. The vote still names the best guess, and the transcript
	// says the guess was not believed.
	return decideRoute(winner, meanConf), listens, elapsed(), nil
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
