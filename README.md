# Sard

**Transcribe any video or audio file on your own computer.** Sard is a Windows
desktop app: drop in a recording, get a transcript with timestamps, subtitles as
SRT or VTT, and a summary. The speech never leaves the machine.

Arabic is a first-class language here, not an afterthought: Arabic audio
transcribes, Arabic subtitles are laid out right-to-left the way a player
expects, and the whole interface works in Arabic with RTL.

![Sard](web/icon.png)

## What it does

- **Any file, no conversion step.** MP4, MKV, MOV, WebM, AVI, MP3, M4A, WAV,
  FLAC, OGG. Sard pulls the audio out with ffmpeg and hands it to whisper.cpp.
- **Timestamps that hold up.** Word-level timings from Whisper become captions
  that break at the end of a sentence or a real pause, never in the middle of a
  word. Arabic lines keep their logical order and are marked for players that
  guess direction from the first character.
- **SRT and VTT**, plus plain text and Markdown with the summary.
- **A summary** when you ask for one, written by publik's AI. That is the only
  part that leaves the machine, and only when you press Summarise.
- **A queue and a real cancel.** A long file shows the position in the file, not
  a spinner, and cancelling actually stops the work.

## What is proven, and what is not

Measured, not hoped for:

- **English with the bundled `base` model** is close to perfect on clean speech:
  in a 57-second test clip two words came out wrong ("accounts" heard as
  "counts"), with clean timestamps and sentence splits.
- **Arabic needs `small`.** With `base`, Modern Standard Arabic comes back
  mangled (الاجتماع heard as الأشتماع, انتهى as أنتها, الترخيص as الترفيسي). With
  `small` most of that goes away, but it is good rather than perfect: in the same
  test sentence two words were still wrong. Sard says so rather than pretending.
- **Speed** depends on the machine and the model. On a single slow core, `base`
  ran at about 1.9 times real time; a normal desktop with several cores is far
  faster. `small` costs roughly three times what `base` costs.

The test clips were synthetic speech with known text, which is easier than a
real recording in a real room. Real recordings will be harder.

## Install

Download `Sard-Setup-<version>.exe` from
[Releases](https://github.com/Bilalmesk/sard/releases), run it, and press Next.
The installer is unsigned, so Windows shows an unknown-publisher warning.

## Models

| Model | Size | Use it for |
| --- | --- | --- |
| `tiny` | 78 MB | quick drafts |
| `base` | 148 MB | bundled, good English |
| `small` | 466 MB | **the one to use for Arabic** |
| `medium` | 1.5 GB | best quality, slow on an older machine |

`base` ships inside the installer. The others download from inside the app,
with the size shown before anything starts.

## How it is built

- Go core (`core/`): ffmpeg extraction, whisper.cpp, subtitle layout, the queue.
- Rust shell (`shell/`): a frameless window with WebView2, no browser and no
  localhost. The page is served from inside the binary on a private scheme.
- Vanilla HTML, CSS and JS in `web/static`, no framework and no build step.
- WiX 4 installer (`packaging/`): one obvious `Sard-Setup-<version>.exe`, with
  the MSI beside it.

Transcription itself calls no service: whisper.cpp and ffmpeg run as local
processes. publik's API is used for summaries, and the publik sign-in gate is
part of the app.

## Build

```
go test ./core/...
cargo build --release --manifest-path shell/Cargo.toml
```

The Windows build, which assembles ffmpeg, whisper.cpp and the model and then
builds the installer, is `.github/workflows/build.yml`.

## Build notes

The installer is built with WiX 4.0.5, the same major and the same version as
the installer in `Bilalmesk/uno`. WiX 7 requires accepting an Open Source
Maintenance Fee EULA before it will build, which is a money obligation and not
something a CI workflow should accept. WiX 5 was considered and rejected: the
per-user bundle defect [wixtoolset#7675](https://github.com/wixtoolset/issues/issues/7675)
is still open and targeted at v8, so the same upgrade workaround applies
whichever of 4 or 5 is used, and one major across his apps is worth more.

## Licence

MIT. Made by Bilal Meskine.
