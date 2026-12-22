# PublikHQ listing, drafted and not submitted

Held on purpose: Bilal said "Sont release it yet in publkhq yet". Nothing here
has been sent to publik. When he says go, the flow is
https://publikhq.com/skills/setup.md with the module already in `shell/src/publik.rs`
and `PUBLIK_GATE` flipped to `true` in `shell/src/main.rs`.

## Listing fields

- name: `Sard`
- summary (80 max): `Transcribe video and audio on your PC. Arabic included.`
- category: audio and video
- alternativeTo: `Otter.ai` (a square logo file is needed at publish time)
- license: MIT
- platforms: Windows
- artifacts: `Sard-Setup-<version>.exe` (installer), `sard-<version>-x64.msi`
- run: install with the exe, then open Sard from the Start menu

## publikApi

- enabled: true
- products: `["ai.chat"]` (the summary only; transcription is local)
- creditReason:
  - why: `Sard transcribes on your own machine for free. A summary of the transcript runs on a paid AI model, and that is what credit pays for.`
  - features: `["Summary of a transcript", "Key points and action items"]`

## About text (plain, under 1,500 characters, no links)

Sard turns a video or audio file into text you can read, search and subtitle,
and it does the work on your own computer. Nothing is uploaded, so a private
meeting, a lecture or a family recording never leaves the machine.

## What you can do

- Drop in an MP4, MKV, MOV, MP3, M4A, WAV, FLAC or OGG file and get a transcript with timestamps.
- Export subtitles as SRT or VTT, with Arabic laid out right to left the way players expect.
- Ask for a summary: the overview, the key points and the action items.
- Keep a library of everything you have transcribed, on your own disk.
- Work in English or Arabic, with the whole interface in either.

## How to set it up

1. Download the installer from the listing and run it.
2. Open Sard and drop in a file.
3. For Arabic, Sard offers the larger model once: Arabic subtitles need it.

## What the README claims, and what it must not

Claimed and measured: English with the bundled model is close to perfect on
clean speech. Arabic needs the larger model and is good rather than perfect.
Do not upgrade those words in the listing: someone will check them in a minute.
