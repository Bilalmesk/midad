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
