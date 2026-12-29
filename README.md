# Midad

**Transcribe any video or audio file on your own computer.** Midad is a Windows
desktop app: drop in a recording, get a transcript with timestamps and subtitles
as SRT or VTT. A transcription never touches the network: the speech never leaves
the machine. The one request the app makes is fetching a model, and only when you
press Download.

Arabic is a first-class language here, not an afterthought: Arabic audio
transcribes, Arabic subtitles are laid out right-to-left the way a player
expects, and the whole interface works in Arabic with RTL.

![The New file screen: a drop zone, the language and model controls, and line length](docs/screenshot-new.png)

*The New file screen, with Persian chosen and the one thing worth knowing about
it said next to the control. Rendered from the app's own page, CSS and script;
the window frame and the native dropdown popups come from the Windows build.*

![Arabic chosen: the model control shows the Arabic engine and stops taking input](docs/screenshot-arabic.png)

*Arabic runs on its own engine whatever the model list says, so the control shows
that rather than a whisper model that will not run.*

The installer is about 250 MB because the work is inside it: the whisper model
that transcribes, the Arabic engine, ffmpeg, and the two transcription binaries.
Nothing is fetched on first run and nothing is fetched during a transcription,
which is the trade this app makes - a large download once, no service after it.

## What it does

- **Any file, no conversion step.** MP4, MKV, MOV, WebM, AVI, MP3, M4A, WAV,
  FLAC, OGG. Midad pulls the audio out with ffmpeg and hands it to whisper.cpp.
- **Timestamps that hold up.** Word-level timings from Whisper become captions
  that break at the end of a sentence or a real pause, never in the middle of a
  word. Arabic lines keep their logical order and are marked for players that
  guess direction from the first character.
- **SRT and VTT**, plus plain text and Markdown.
- **A queue and a real cancel.** A long file shows the position in the file, not
  a spinner, and cancelling actually stops the work.

## Two engines, one pipeline

Arabic runs on **Cohere Transcribe 2.0 nano** (Apache-2.0, 528 MB at Q8_0,
through transcribe.cpp); everything else runs on **whisper.cpp**. Both hand the
app the same thing, text plus a time for every word, so the caption builder does
not know which one ran. The engine that ran is shown under the title of every
transcript, because a fallback to whisper has to be visible rather than guessed
at.

Measured on the same clips, same machine, one thread, Arabic text normalised
before scoring (two clips, 47 reference words, synthetic speech - a signal, not a
rate):

| Clip | whisper `base` | whisper `small` | Cohere 2.0 nano Q8_0 |
| --- | --- | --- | --- |
| 10 s (14 reference words) | 35.7% | 14.3% | **0.0%** |
| 25 s (33 reference words) | 33.3% | not run | **0.0%** |

On real human speech, the four lessons of the 50LANGUAGES Arabic course that
were measured (studio-recorded course audio, 60 to 85 seconds each) came out as
correct Modern Standard Arabic on all four, at about 1.2 times real time on one
slow core. That was a read-through against the lesson topics, not a word error
rate: the published lesson texts were not available to score against. Course
speech is clear and slow, one voice at a time; accents, noise and people talking
over each other are not covered by it.

**Not every language works equally well, and the app says so in the transcript.**
Persian on the bundled `base` model comes out in correct Persian script but with
poor accuracy: the model transliterates names it does not know ("Copyright,
Goethe Verlag" arrives as phonetically spelled Persian). With the language left
to auto-detect it is worse, coming back as Latin letters, which is why the app
pins the best guess for whisper rather than letting it choose. The guess is made
twice when the first listen is unsure - a longer second listen, sixty seconds or
the whole file - because thirty seconds called Hebrew Arabic and sixty called it
Hebrew. The routing is right and the model is the limitation; a bigger model or a
better one per language is a separate piece of work.

Whisper `base` mangles the 25 s clip (الأشتماع for الاجتماع, أنتها for انتهى,
فريقى for فريق, الشكاء for الشكاوى, إشاشة for شاشة). Cohere makes no word errors
at all, and it is faster than `base`: 30 s against 77 s on that clip.

## Benchmark

The numbers below are generated from `docs/bench-speed.tsv` and
`docs/bench-detect.tsv` by `scripts/render-bench.py`; CI fails if the tables and
the measurement files disagree. Nothing here is typed by hand.

<!-- BEGIN bench -->
### Speed

Measured on one shared virtual core, which is the slowest machine this has run on.
The Settings export on your own machine is the number that matters to you.

| File | Audio | Engine time | Total | Times real time | Engine | Model | Quant | Machine |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| ARAR001 | 70.9 s | 81.1 s | 81.1 s | 1.14x | cohere-transcribe-2.0-nano | cohere-nano | Q8_0 | 1 core, unknown (shared vCPU), linux/amd64 |
| ARAR002 | 59.1 s | 68.8 s | 68.8 s | 1.16x | cohere-transcribe-2.0-nano | cohere-nano | Q8_0 | 1 core, unknown (shared vCPU), linux/amd64 |
| ARAR003 | 78.2 s | 92.6 s | 92.6 s | 1.18x | cohere-transcribe-2.0-nano | cohere-nano | Q8_0 | 1 core, unknown (shared vCPU), linux/amd64 |
| ARAR004 | 93.7 s | 114.4 s | 114.4 s | 1.22x | cohere-transcribe-2.0-nano | cohere-nano | Q8_0 | 1 core, unknown (shared vCPU), linux/amd64 |

### Language detection

Detection only: no transcription. Three lessons per language, from the same course
corpus, so the comparison is fair. Every percentage carries the number of files
behind it, and the files that were wrong are named rather than only counted.

| Language | Files | Correct | Accuracy | Wrong files |
| --- | --- | --- | --- | --- |
| Arabic | 3 | 3 | 100% | - |
| Chinese | 3 | 3 | 100% | - |
| Dutch | 3 | 3 | 100% | - |
| English | 3 | 3 | 100% | - |
| French | 3 | 3 | 100% | - |
| German | 3 | 3 | 100% | - |
| Hebrew | 3 | 2 | 67% | HEHE025 (said auto) |
| Hindi | 3 | 3 | 100% | - |
| Italian | 3 | 3 | 100% | - |
| Japanese | 3 | 3 | 100% | - |
| Korean | 3 | 3 | 100% | - |
| Persian | 3 | 3 | 100% | - |
| Polish | 3 | 3 | 100% | - |
| Portuguese | 3 | 3 | 100% | - |
| Russian | 3 | 3 | 100% | - |
| Spanish | 3 | 3 | 100% | - |
| Swahili | 3 | 3 | 100% | - |
| Turkish | 3 | 3 | 100% | - |
| Ukrainian | 3 | 2 | 67% | UKUK025 (said ru) |
| Urdu | 3 | 0 | 0% | URUR001 (said ar) URUR025 (said hi) URUR050 (said hi) |
| **All** | **60** | **55** | **92%** | |
<!-- END bench -->

**The detector changed in 0.1.5.** The table above was measured with the rule
before it: thirty seconds on tiny, then a vote over three windows, then base.
This build listens to twenty seconds first and takes that answer when it is
confident, and only pays for a vote when it is not. On the thirty-two lessons
that survived the corpus it answers the same number correctly in 7 per cent less
model time, with Arabic and English unchanged in answer and in time. The full
comparison, the two files that change answer, and what the 0.75 bar is a bet on
are in [docs/measurements.md](docs/measurements.md).

Three things were tried on the speed, and two of them were rejected on the
numbers rather than on taste. Removing silence before the model sees it saves
time and loses words - cutting one second out of thirty lost six to nine of
them, because whisper uses the pauses to decide where sentences end. A cheaper
decode is 15 to 19 per cent faster and gets a word and a web address wrong, so
it is a switch in Settings, off by default, with that cost written next to it.
What is left is the machine: threads and the backend, which the app now reports
so your own export can measure them.

Urdu is the one language here the detector has nothing to work with: spoken
Urdu shares its sound with Hindi and its script with Arabic, so it lands on one
or the other. That is what the language control is for.

**What it does not prove.** The audio is studio-recorded course material: one
voice at a time, no background noise, no accents, no crosstalk, no one talking
over anyone. A noisy interview is a harder test than any file here, and real
recordings will be harder than these. Detection is measured on three files per
language, which is enough to see a language that goes wrong and not enough to
put a decimal place on it.

**How to reproduce.** Settings, then Export: the app runs the whole path on one
file of yours and reports the same numbers - audio length, engine time, the
multiple of real time, the model and quant that ran, and this machine's cores.
Your numbers will differ from these, because your machine is not this one. The
whole point of the export is that your number is the one that matters.

## What is proven, and what is not

Measured, not hoped for:

- **English with the bundled `base` model** is close to perfect on clean speech:
  in a 57-second test clip two words came out wrong ("accounts" heard as
  "counts"), with clean timestamps and sentence splits.
- **Arabic is the Cohere engine**, and it is the difference between shipping
  Arabic and not: no word errors on the two test clips against 35.7% for whisper
  `base` and 14.3% for `small`. Real recordings will be harder than the synthetic
  speech these were measured on.
- **Speed** depends on the machine and the model. On a single slow core, `base`
  ran at about 1.9 times real time; a normal desktop with several cores is far
  faster. `small` costs roughly three times what `base` costs.

The test clips were synthetic speech with known text, which is easier than a
real recording in a real room. Real recordings will be harder.

## Install

Download `Midad-<version>-Setup.exe` from
[Releases](https://github.com/Bilalmesk/midad/releases), run it, and press Next.
The installer is unsigned, so Windows shows an unknown-publisher warning.

## Models

| Model | Size | Use it for |
| --- | --- | --- |
| `tiny` | 78 MB | quick drafts |
| `base` | 148 MB | bundled, good English |
| `cohere-nano` | 528 MB | **Arabic.** Downloaded the first time an Arabic file is transcribed |
| `medium` | 1.5 GB | best quality, slow on an older machine |

`base` ships inside the installer. The others are downloaded from the Models
tab, where each one shows its size, a real byte count while it downloads, a stop
button, and Remove to give the space back. A download that stops part-way
continues from where it stopped instead of starting the 528 MB again.

Arabic asks for `cohere-nano` once, before transcribing, rather than producing a
transcript that mangles the language. That request now comes with the download
in it: the screen says what is missing and how big it is, downloads it with a
progress bar, and carries on with the file when it lands.

![The Models tab: every model, what it is for, its size, and one button per row](docs/screenshot-models.png)

*The Models tab. Downloaded rows can be removed to free the space; the bundled
model is marked as part of the app. Rendered from the app's own page, CSS and
script.*

## When something goes wrong

Midad opens no console window, from the installer, a shortcut or the exe itself,
so there is nowhere for a message to scroll past. The app keeps a log instead, at
`%AppData%\Midad\midad.log`, capped at a megabyte and rotated once. Settings has
a button that opens it, and it holds the start-up line, every command, and what
each child process said when it failed.

## How it is built

- Go core (`core/`): ffmpeg extraction, whisper.cpp, subtitle layout, the queue.
- Rust shell (`shell/`): a frameless window with WebView2, no browser and no
  localhost, and no console. The page is served from inside the binary on a
  private scheme.
- Vanilla HTML, CSS and JS in `web/static`, no framework and no build step.
- WiX 4 installer (`packaging/`): one obvious `Midad-<version>-Setup.exe`, with
  the MSI beside it.

Midad has no account and calls no service: whisper.cpp, the Arabic engine and
ffmpeg run as local processes on local files. Models come from Hugging Face,
public files with no account, and only when you press Download in the Models
tab; the base model ships inside the installer so a fresh copy transcribes with
nothing fetched.

Every child process - the core, ffmpeg, ffprobe, whisper-cli, transcribe-cli - is
started with no console window, and both binaries are built as Windows programs
rather than console programs. CI checks the subsystem of both executables rather
than trusting the source, because a console window is the one thing this app is
never allowed to show.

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
