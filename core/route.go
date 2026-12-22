package main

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
	// pinThreshold is the confidence at which a language guess is believed at
	// all. Below it the app says it is unsure and lets whisper decide per
	// window.
	pinThreshold = 0.75
	// engineThreshold is the confidence at which audio may go to an engine that
	// only knows one language. Arabic is what Persian (0.64) and Hebrew (0.68)
	// are mistaken for, and real Arabic scores 0.97, so the bar is high.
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
	believed := prob >= pinThreshold
	specific := lang == "ar" // the only language with its own engine today
	switch {
	case believed && (!specific || prob >= engineThreshold):
		return route{
			Lang:     lang,
			Engine:   engineFor(lang),
			Progress: "detected " + lang + " (" + pct(prob) + ")",
		}
	case specific && believed:
		return route{
			Lang:     "auto",
			Engine:   "whisper",
			Unsure:   true,
			Progress: "sounds Arabic but only " + pct(prob) + " sure; using whisper",
			Note:     "This sounded Arabic with only " + pct(prob) + " confidence, so whisper transcribed it instead of the Arabic engine. If the text looks wrong, set the language by hand.",
		}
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
