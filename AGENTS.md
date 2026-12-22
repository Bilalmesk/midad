# Notes for anyone (or anything) working on Sard

Sard is a Windows desktop transcriber: a Go core, a Rust shell with WebView2, a
vanilla HTML interface, and a WiX 4 installer. Transcription runs locally through
whisper.cpp and ffmpeg; nothing is uploaded.

Rules that are not negotiable:

- No web app, no localhost, no browser window, no console window. The page is
  served from inside the binary on the private `sard://` scheme.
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

## publik API

- Base URL: https://publikhq.com/api/v1 (OpenAI Chat Completions, Responses, Anthropic Messages)
- Models: publik-fast, publik-balanced, publik-smart or a vendor/model name from GET /models; never a bare model name
- Sign in with publik: the publik module's gate runs at start-up, before the first screen; it also sends usage telemetry
- Key: per-install `pk_` from POST /installs, stored at the publik credential path; env PUBLIK_API_KEY / PUBLIK_API_BASE_URL override
- App token: shell/publik-app-token.txt, next to Cargo.toml (public by design, committed) or PUBLIK_APP_TOKEN
- 402: show error.message + error.top_up_url only
- Show use: GET /wallet used_percent or prepaid_remaining_percent, never money
- Never print or log a key
- Docs: https://publikhq.com/llms.txt, https://publikhq.com/developers, https://publikhq.com/skills/api.md
