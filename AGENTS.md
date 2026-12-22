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
