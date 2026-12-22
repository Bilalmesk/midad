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
		return route{
			Lang:     "auto",
			Engine:   "whisper",
			Unsure:   true,
			Progress: "sounds Arabic but only " + pct(prob) + " sure; using whisper",
			Note:     "This sounded Arabic with only " + pct(prob) + " confidence, so whisper transcribed it instead of the Arabic engine. If the text looks wrong, set the language by hand.",
		}
	case prob >= pinThreshold:
		// Not Arabic, and the guess is worth telling whisper. The note is the
		// whole compensation for pinning, so it names the language and the
		// confidence a person can judge.
		r := route{Lang: lang, Engine: "whisper", Progress: "heard as " + lang + " (" + pct(prob) + ")"}
		if prob < confidentThreshold {
			r.Unsure = true
			r.Note = "Heard as " + lang + " with " + pct(prob) + " confidence, so it was transcribed as " + lang + ". If the text looks wrong, set the language by hand."
		}
		return r
	default:
		return route{
			Lang:     "auto",
			Engine:   "whisper",
			Unsure:   true,
			Progress: "not sure this is " + lang + " (" + pct(prob) + "); letting the model decide",
			Note:     "The language was not clear: the closest guess was " + lang + " at " + pct(prob) + " confidence. Check the text, and set the language if it looks wrong.",
		}
	}
}

// secondListenWorthwhile says whether a file is long enough that a second,
// longer listen has new audio in it. Pure, so the boundary is tested without a
// model.
func secondListenWorthwhile(durationMs float64) bool {
	if durationMs <= 0 {
		return true // length unknown: let the listens run
	}
	return durationMs >= 35000
}

// detectRoute is the whole language decision: a thirty second listen, and a
// longer second one when the first guess is unsure. It also reports how long it
// spent deciding, because on a slow machine that is real time the user waits
// through, and a short file should not hide it.
func detectRoute(ctx context.Context, src, tmp string, durationMs float64) (route, int, float64, error) {
	started := time.Now()
	elapsed := func() float64 { return time.Since(started).Seconds() }

	probe := filepath.Join(tmp, "probe.wav")
	if err := firstSeconds(ctx, src, probe, 30); err != nil {
		return route{}, 0, elapsed(), err
	}
	lang, prob, err := detectLanguage(ctx, probe)
	if err != nil {
		return route{}, 0, elapsed(), err
	}
	r := decideRoute(lang, prob)
	if !r.Unsure {
		return r, 1, elapsed(), nil
	}

	// A second listen has to have something new to hear. Measured on a ten
	// second clip, a second listen of the same ten seconds cost another 26 s
	// and returned the same answer, so a file only a little longer than the
	// first probe is not listened to twice.
	if !secondListenWorthwhile(durationMs) {
		return r, 1, elapsed(), nil
	}
	// Bound it by the file's own length too: sixty seconds is right on a course
	// lesson and silly on a thirty-five second note.
	seconds := 60
	if durationMs > 0 && durationMs < 60000 {
		seconds = int(durationMs/1000) + 1
	}
	longer := filepath.Join(tmp, "probe-long.wav")
	if err := firstSeconds(ctx, src, longer, seconds); err != nil {
		return r, 1, elapsed(), nil
	}
	lang2, prob2, err := detectLanguage(ctx, longer)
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
