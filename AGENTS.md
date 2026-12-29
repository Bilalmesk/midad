# Notes for anyone (or anything) working on Midad

Midad is a Windows desktop transcriber: a Go core, a Rust shell with WebView2, a
vanilla HTML interface, and a WiX 4 installer. Transcription runs locally through
whisper.cpp and ffmpeg; nothing is uploaded.

Rules that are not negotiable:

- No web app, no localhost, no browser window, no console window. The page is
  served from inside the binary on the private `midad://` scheme.
- **No console, from any launch path.** Both executables are built as Windows
  programs, not console programs, and every child process - the core, ffmpeg,
  ffprobe, whisper-cli, transcribe-cli - is started with `CREATE_NO_WINDOW`.
  CI reads the subsystem out of both exes rather than trusting the source,
  because a console window is the one thing this app may never show.
- **With no console, the log is the only place a failure is visible.** The
  shell and the core both write `%AppData%\Midad\midad.log`, capped at a
  megabyte and rotated once, and Settings opens it. Anything worth knowing after
  the fact goes there instead of to a stream nobody can see.
- No fake data in the interface, and no screenshot in the README that the app
  did not actually produce.
- Commits are Bilal Meskine / Bilalmesk, with no AI or tool branding anywhere.
- Tests green before a push. Never commit a session file or a key.

## A flag that disables itself

`whisper-cli -dtw <preset>` computes word times by attention alignment instead of
whisper's probability guess, which starts a word 50 to 220 ms late. It silently
does nothing when flash attention is on: whisper prints
`dtw_token_timestamps is not supported with flash_attn - disabling` and returns
the guess. The text is identical, so the output looks correct either way; only
the `t_dtw` fields in the JSON show it (all `-1`). The app passes `-nfa -dtw
<preset>` together. When adding a flag that changes timing, check the timing
fields, never the text.

## The language rule

**Audio may only go to a language-specific engine on high confidence, and the
output's script must be checked against the language claimed.** The thresholds
(0.75 to believe a guess, 0.90 to route to the Arabic engine) are tuning in
`core/route.go`; the rule is not. A new language-specific engine, or a new
language, inherits it: `decideRoute` is pure and `TestRouteNeverSendsUncertainAudioToALanguageEngine`
plus the property test next to it run in milliseconds, with no audio and no
model, which is why the failure they cover cannot come back unnoticed.

Pinning and routing are two decisions with different costs, and the thresholds
look different for that reason. **Pinning** (0.50) tells whisper what language
to hear; the cost of being wrong is wrong words, and the note in the transcript
names the language and the confidence. **Routing** (0.90) sends audio to an
engine that knows only that language and cannot fall back; the cost of being
wrong is fluent text in the wrong language, which reads as success. An Arabic
guess below the routing bar is never pinned either, because Arabic is the magnet.

The measured reason, from the 50LANGUAGES course: whisper detects real Arabic at
0.97, but Persian at 0.64 and Hebrew at 0.68 **as Arabic**, and Urdu as English.
A single 0.5 threshold shipped fluent Arabic words for Persian audio.

## Two engines

Arabic runs on Cohere through transcribe.cpp, everything else on whisper.cpp,
behind one call that returns text plus word times (`runCohere`, `runWhisper`).
A new feature belongs in the shared pipeline, not in either engine.

## Two red jobs that look the same

A red job means one of two things, and they look identical from outside: the
check was wrong, or the code was. On 29 December a model-download check failed
because it asserted on a progress value between 1 and 99, which on a fast runner
never appears - the check was measuring the clock. After the check was fixed to
wait for the line that cannot arrive early, it failed again on the same step, and
this time the log said `"percent":99,"detail":"done"`: the check was right and
the core was wrong.

So: read the log line before widening the check. The temptation after the first
kind of failure is to assume the second is the same kind, loosen the assertion,
and hide the bug the tightened check had just found.

The code half of that pair: `Job.set` caps progress at 99 on purpose, so a job
never reads 100 per cent while it is still working. A stage that is finished but
not exited - a download whose file is renamed into place - uses `Job.setFinal`,
which allows 100. If a new stage shows a bar, a spinner or an ETA, decide which
of the two it is; at the boundary, "99 and still going" and "99 and done" are
different facts.
