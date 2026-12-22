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

// detectRoute is the whole language decision, run as a ladder so the expensive
// detector only runs where the cheap one was not good enough:
//
//	tiny on the first thirty seconds   - right for the easy majority, and fast
//	base on the same audio             - only when tiny was unsure
//	base on a longer listen            - only when base was unsure too
//
// It also reports how long it spent deciding and how many listens it took,
// because on a slow machine that is real time the user waits through, and a
// short file should not hide it.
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
	r := decideRoute(lang, prob)
	if !r.Unsure {
		return r, 1, elapsed(), nil
	}

	// Tiny was unsure. Base is the detector that can tell Hebrew from Arabic, so
	// it gets the same thirty seconds before anything longer is cut.
	if lang, prob, err = detectLanguage(ctx, probe, "base"); err == nil {
		if r = decideRoute(lang, prob); !r.Unsure {
			return r, 1, elapsed(), nil
		}
	}

	// Still unsure: listen longer, with the model that can tell them apart. The
	// window is the smaller of sixty seconds and the file's own length, so it
	// never asks for audio that is not there.
	longer := filepath.Join(tmp, "probe-long.wav")
	if err := firstSeconds(ctx, src, longer, probeSeconds(durationMs)); err != nil {
		return r, 1, elapsed(), nil
	}
	lang2, prob2, err := detectLanguage(ctx, longer, "base")
	if err != nil {
		return r, 1, elapsed(), nil
	}
	if r2, ok := secondListen(lang, prob, lang2, prob2); ok {
		r = r2
	}
	return r, 2, elapsed(), nil
}

// secondListen decides whether a longer, second listen replaces the first
// answer. Pure, so the rule is tested without audio and without a model.
//
// It exists because thirty seconds is not always enough: measured on the
// bundled base model, Hebrew read as Arabic at 0.68 from the first 30 s and as
// Hebrew at 0.65 from 60 s, and Persian went from "Arabic" to a language worth
// pinning. Both changes are for the better, and neither was visible at 30 s.
func secondListen(lang string, prob float64, lang2 string, prob2 float64) (route, bool) {
	first := decideRoute(lang, prob)
	second := decideRoute(lang2, prob2)
	// Two listens that decide the same thing gain nothing.
	if second.Lang == first.Lang && second.Engine == first.Engine && second.Unsure == first.Unsure {
		return route{}, false
	}
	if lang2 == lang {
		// Same language, different confidence: believe the surer listen.
		if prob2 > prob {
			return second, true
		}
		return route{}, false
	}
	// A different language. Arabic is the magnet, so a second listen that
	// disagrees with an Arabic first answer wins; otherwise the second answer
	// has to be no less sure than the first to be taken.
	if lang == "ar" || !second.Unsure || prob2 > prob {
		return second, true
	}
	return route{}, false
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
