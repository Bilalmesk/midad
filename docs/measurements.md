# Measured, not assumed

Every number here came from running the shipped code on this machine, not from a
README somewhere. The machine is one slow vCPU (Xeon 6975P, AVX2, one thread), so
the wall-clock figures are a worst case; the comparisons between two settings are
the useful part.

## Word timing: whisper's guess versus attention alignment (`-dtw`)

Same 10-second English clip, `base` model, `-oj -ojf`, one thread. Without
`-dtw`, whisper fills word times from its own probability heuristic
(`whisper_exp_compute_token_level_timestamps`). With `-dtw base` the times come
from cross-attention alignment.

| Word | Heuristic start | Aligned start | Difference |
| --- | --- | --- | --- |
| Thanks | 50 ms | 0 ms | -50 ms |
| for | 400 ms | 280 ms | -120 ms |
| joining | 510 ms | 440 ms | -70 ms |
| the | 930 ms | 720 ms | -210 ms |
| call | 1080 ms | 1140 ms | +60 ms |
| today, | 1300 ms | 1140 ms | -160 ms |
| before | 1750 ms | 1700 ms | -50 ms |
| we | 2190 ms | 2000 ms | -190 ms |
| start, | 2340 ms | 2120 ms | -220 ms |
| a | 2920 ms | 2720 ms | -200 ms |
| quick | 2930 ms | 2980 ms | +50 ms |
| note | 3260 ms | 3220 ms | -40 ms |

The heuristic starts a word late by 50 to 220 ms, which is what a caption looks
like when it lags the voice. The alignment moves the same words to where they
are actually spoken.

Cost: 35.1 s with alignment against 34.9 s without, about half a per cent. It
needs flash attention off (`-nfa`); with flash attention on, whisper.cpp prints
`dtw_token_timestamps is not supported with flash_attn - disabling` and silently
gives the guess instead. Both flags are passed together in `core/engine.go`.

## Arabic captions

`captionLimit` gives Arabic 30 characters where Latin gets 42 (a "short" 32 in
the interface becomes 23 in Arabic), and `BuildCues` breaks at the Arabic comma
(`،`), the semicolon (`؛`) and the conjunctions و، أو، لكن، لأن، بينما، عندما،
حيث، كما، إذا، الذي، التي، ثم، بل، حتى, once each side has at least half a line.

Before: `شكرا لحضوركم هذا الاشتماع البرد الأول` on one 42-character line.
After: the same transcript breaks at 30 characters and at the pause, two cues
of two lines each. A caption is never re-merged across a comma or a conjunction.

## Arabic: whisper against Cohere Transcribe 2.0 nano

Same clips, same machine, one thread, text normalised before scoring (diacritics
removed, alef/ya/ta-marbuta unified, punctuation stripped). Reference is the text
the clips were spoken from.

| Clip | whisper `base` | whisper `small` | Cohere 2.0 nano Q8_0 |
| --- | --- | --- | --- |
| 10 s (14 reference words) | 35.7% | 14.3% | **0.0%** |
| 25 s (33 reference words) | 33.3% | not run (too slow here) | **0.0%** |

What the errors look like on the 25 s clip. whisper `base`:
`الأشتماع` for الاجتماع, `أنتها` for انتهى, `فريقى` for فريق, `الشكاء` for
الشكاوى, `فرقة` for فرق, `إشاشة` for شاشة. Cohere: no word errors at all, only
the missing colon after البند الأول, which whisper does not produce either.

Speed, one thread, same 25 s clip: whisper `base` 77 s, Cohere nano 30 s.
`small` is roughly three times `base`, so about 110 s on this machine.

The model: Apache-2.0, 456M parameters, 528 MB at Q8_0, word timestamps marked
supported and verified in transcribe.cpp's own catalog, 14 languages including
Arabic. Its published FLEURS Arabic WER is 10.42% against 32.15% for whisper
`small`, and these two clips agree with that direction.

**Caveats, so nobody over-reads this.** Two clips, 47 reference words, synthetic
speech. That is a signal, not a rate. Cohere also needs transcribe.cpp as a
second engine beside whisper-cli, because the whisper port in transcribe.cpp has
no word timestamps while the Cohere path does. That is a deliberate design
change, not a flag.

## Real human speech: the 50LANGUAGES Arabic course

Bilal sent a real Arabic corpus: 100 lessons of the 50LANGUAGES audio course,
about an hour and forty minutes of human speech, mono 32 kHz. The readme allows
private use and public schools, so it is measured here and never committed, put
in CI or shipped.

Four lessons were transcribed with the shipped Arabic engine (Cohere 2.0 nano
Q8_0, one thread, this vCPU), chosen across the course:

| Lesson | Audio | Wall clock | Real time factor | Words |
| --- | --- | --- | --- | --- |
| ARAR001 (People) | 70.9 s | 82.0 s | 1.16x | 78 |
| ARAR002 (Family) | 59.1 s | 68.7 s | 1.16x | 68 |
| ARAR010 (Yesterday, today, tomorrow) | 80.2 s | 95.6 s | 1.19x | 118 |
| ARAR050 (In the swimming pool) | 84.9 s | 104.5 s | 1.23x | 130 |

The output is correct Modern Standard Arabic, coherent and complete on every one
of the four: the days of the week in lesson 10, the family vocabulary in lesson
2, the pool questions in lesson 50 (أين الدش؟ هل الماء دافئ؟ سأخرج من الماء
الآن), with the gender variants the course itself teaches.

**This is a read-through, not a word error rate.** The published lesson texts
were not retrievable in this run, so the four outputs were checked against the
lesson topics and phrase lists rather than scored against a reference. Do not
quote a percentage from this table.

What it proves: the Arabic claim holds on real human voices, not only on
synthetic speech, and the shipped engine runs at about 1.2 times real time on a
single slow core. What it does not prove: accents, background noise, crosstalk
or fast speech, because this is studio-recorded course material, one voice at a
time, no overlap. A noisy interview is a harder test than any of these files.

The whole corpus is about two hours of audio, which is two and a half hours of
compute on this machine; four lessons were affordable, a hundred were not.

## Language detection, and the language it guesses wrong

The first thirty seconds of each 50LANGUAGES lesson, whisper's own
detect-and-exit (`-dl`), run as the app runs it: tiny first, base only when tiny
is unsure. Seconds are on one thread of this one-core machine.

| File | tiny | base | What the app does |
| --- | --- | --- | --- |
| Arabic ARAR001 | ar 0.97 | not run, tiny was sure | Cohere engine |
| Persian FAFA001 | ar 0.644 | en 0.407 | unsure, whisper on auto: Latin letters |
| Hebrew HEHE001 | ar 0.680 | **he 0.635** | pinned Hebrew: right script |
| Hindi HIHI001 | hi 0.644 | **hi 0.890** | pinned Hindi |
| Urdu URUR001 | **en 0.279** | **ar 0.452** | unsure, below the pinning bar: Latin letters |
| Ukrainian UKUK001 | **ru 0.227** | **uk 0.803** | pinned Ukrainian |
| Turkish TRTR001 | tr 0.977 | not run | pinned Turkish |
| Spanish ESES001 | es 0.842 | not run | pinned Spanish |
| Portuguese PTPT001 | pt 0.916 | not run | pinned Portuguese |
| German DEDE001 | de 0.994 | not run | pinned German |
| Japanese JAJA001 | ja 0.958 | not run | pinned Japanese |
| Chinese ZHZH001 | zh 0.943 | not run | pinned Chinese |
| Swahili SWSW001 | sw 0.347 | en 0.594 | unsure, whisper on auto |

Tiny is right on the six confident files and pays 11 s instead of 27 s for the
privilege. Base earns its run on every file tiny was unsure about: it names
Hebrew, Hindi and Ukrainian correctly, all three of which tiny got wrong or
refused to call. Persian and Urdu stay wrong from both detectors, and both come
back in Latin letters; the app's answer to that is the language control, not a
better guess.

The pattern that matters: **Arabic is where the right-to-left languages land.**
Persian and Hebrew both came back as Arabic, at 0.64 and 0.68, which is high
enough that a single 0.5 threshold would have sent Persian audio to the Arabic
engine and produced fluent-looking Arabic words that are not Persian.

Two bars now, from this data: 0.75 to believe a language at all, and 0.90 to send
audio to the Arabic engine (real Arabic scores 0.97, so nothing genuine is lost).

Three changes came after this table was first measured, each of them measured
too:

- **Detection runs on `base`, not `tiny`.** The table above was `tiny`. On the
  same audio, `tiny` called Hebrew Arabic at 0.68 where `base` calls it Hebrew at
  0.65. A detector that cannot tell the two apart is not a detector.
- **Detection is a ladder, not one model.** Tiny first, because it is cheap and
  right for the easy majority; base only when tiny is unsure; a longer listen
  only when base is unsure too. On thirty second probes, one thread: German
  `de 0.994` from tiny in 11 s against `de 0.992` from base in 27 s, so the
  confident case pays 11 s instead of 27. Hebrew `ar 0.680` from tiny (wrong,
  and unsure) against `he 0.635` from base (right, and above the pinning bar),
  so the base step is what saves it. Persian `ar 0.644` from tiny against
  `en 0.407` from base: both wrong, so it goes on to the longer listen.
- **An unsure guess gets a second, longer listen**, and the surer listen wins.
  Which listen wins is a pure function (`secondListen`) with tests, not two `if`s
  in the job runner.
- **Arabic below the engine bar is pinned to whisper in Arabic**, not left on
  auto. A ten second Arabic voice note on auto came back in Latin letters
  ("Copyright? Good to fallak, stand back"), which is unreadable; on the same
  clip the second listen also lifted the confidence to 0.97, so it went to
  Cohere and came back correct: "دورة صوتية مجانية بلغات عديدة". The rule is
  only safe because the second listen moves Hebrew and Persian away from Arabic
  first.

### Persian and Hebrew through the real route

The two languages that were nearly sent to the Arabic engine, run through the
route the app actually uses (detection ladder, then whisper pinned to the
language the route chose), thirty second probes, one thread:

| File | tiny | base | Route | Transcript |
| --- | --- | --- | --- | --- |
| Hebrew HEHE001 | ar 0.680 | he 0.635 | pinned Hebrew, note names it | Hebrew script (63 Hebrew letters; the English intro stays Latin) |
| Persian FAFA001 | ar 0.644 | en 0.407 | unsure, whisper on auto | Latin transliteration |

Hebrew is fixed: base names it at 0.635, which is over the pinning bar, so the
script is right. Persian FAFA001 is not fixed by either detector at 30 s or at
60 s (`en 0.406`), so it still comes back in Latin letters and the transcript
says the language was unclear and to set it by hand. Setting Persian by hand
produces correct Persian script (see the pinned row above). The remaining work
is a better detector or a Persian-specific model, not a routing change.

`scriptMismatch` still reads the finished text and reports Persian (پ چ ژ گ) or
Hebrew letters in a transcript labelled Arabic, because the output is the last
place that mistake can be caught.

What the ladder and the second listen cost, measured on this one-core machine:
a confident file pays for tiny only (11 s on a thirty second probe); an unsure
file pays tiny plus base (33 s); a file that needs the long listen pays all
three. A ten second clip spends 52.7 s deciding its language - 5.3 times the
audio's own length - and 63.7 s in total. That is slower than base alone on an
unsure file, and the trade is deliberate: most files are the confident case. The bench reports detection as its own stage, with
the number of listens and that time as a share of the audio, so the cost shows up
in the Settings export instead of hiding in the total. On a multi-core machine it
is seconds; that has not been measured here.

## The vote, and what the short-circuit costs

The detector used to spend a ladder on a hard file: thirty seconds on tiny, then
base on the same thirty, then base on a longer listen. The version in this build
spends a vote instead: twenty seconds on tiny, and if that window is sure the
answer is taken and nothing else runs; otherwise two more twenty second windows
are read and the majority decides, and base gets the long listen only when the
vote splits.

These are the three rules on the same files, same machine, same models. **A** is
the ladder, **C** is the short-circuit at 0.75 that this build ships, **D** is a
short-circuit at 0.90. C and D are compared against A because A is what the
vote replaced in the measurement script; the app as shipped in 0.1.4 already
voted over three windows, so neither column is a before-and-after of 0.1.4.

Thirty-two files, the lessons that survived from the course corpus, thirteen
languages. Four languages the corpus used to cover have no file left at all:
Korean, Dutch, Polish and Russian. Hebrew lesson 025, the file that started
this, is not among them either.

| | Files | Correct | Model seconds |
| --- | --- | --- | --- |
| A, the ladder | 32 | 27 | 656 |
| C, short-circuit at 0.75 | 32 | 27 | 611 |
| D, short-circuit at 0.90 | 32 | 28 | 703 |

C is the same accuracy as the ladder for 7 per cent less model time. D is one
file better and 7 per cent dearer, and on Arabic it is twice the time for the
same answer, because Arabic first windows are often below 0.90 (0.35, 0.69) even
when the file is obviously Arabic.

Per language, C against A:

| Language | Files | A correct | C correct |
| --- | --- | --- | --- |
| Arabic | 8 | 8 | 8 |
| English | 3 | 3 | 3 |
| Persian | 3 | 2 | 2 |
| Hindi | 2 | 2 | 2 |
| Japanese | 2 | 2 | 2 |
| Turkish | 3 | 3 | 3 |
| Chinese | 2 | 2 | 2 |
| German, Spanish, Hebrew, Portuguese | 1 each | 4 | 4 |
| Swahili | 1 | 0 | **1** |
| Ukrainian | 1 | 1 | **0** |
| Urdu | 3 | 0 | 0 |

Two files change answer between A and C. Swahili lesson 001: the ladder said
English at 0.594 after two listens, the vote says Swahili with two windows at
0.58 and 0.73, in 34 s instead of 65. Ukrainian lesson 001: the ladder said
Ukrainian at 0.803, and in the script's model of C the vote says Russian with
all three windows at 0.29, 0.32 and 0.54.

**The build does not lose that file, and the reason matters.** The script's C
takes a majority; the shipped rule keeps the older gate as well - the vote must
be unanimous *and* its mean confidence must clear the pinning bar before it is
believed. Ukrainian's three windows all said Russian but averaged 0.38, under
the bar, so base got the long listen and named Ukrainian at 0.803. Measured
through the built binary's own detection path over the same 32 files: **28 of 32
correct**, one more than the ladder and equal to D, with Swahili fixed and no
language lost.

That app-path number is the one that describes what ships, and its timing (770 s
over the 32 files) includes cutting the windows with ffmpeg. The script's
figures above count model time only, so 770 against 656 is not a before-and-after
and is not presented as one: the like-for-like cost claim is the script's, C 611
against A 656.

Arabic and English, the two languages this app is built around, are unchanged in
answer and in time: 8 of 8 at 91 s, 3 of 3 at 34 s.

### The bar is a bet, and this is its size

Of the 32 files, 21 had a first window at or above 0.75. Three of those 21 were
wrong: Persian lesson 001, called English at 0.80, and two Urdu files called
Hindi at 0.95. The Urdu files are wrong under every rule tried, because spoken
Urdu sounds like Hindi, so they say nothing about where the bar belongs. That
leaves one wrong confident first window in nineteen, and the language control in
Settings is what covers it.

A bar of 0.90 does not buy safety the way it looks like it should: one of the
confidently wrong windows was at 0.95. A bar is a bet on how often the first
window is confidently wrong, not a guarantee.

The listen counts are asserted in `core/subs_test.go`: one listen when the first
window is sure, three when it is not, four when the vote splits and base has to
settle it. A change that starts paying three listens for every file fails there
rather than on somebody's laptop.

## Quantisation of the Arabic engine

The Arabic engine ships as Q8_0. Smaller quants were run on the same slice of
ARAR050, one thread, same language, to see whether a smaller download produces
the same words. Twenty second slice:

| Quant | Size | Run | Text |
| --- | --- | --- | --- |
| Q8_0 | 528 MB | 23 s | baseline, 22 words |
| Q5_K_M | 386 MB | 61 s | identical to Q8_0, character for character |
| Q4_K_M | 335 MB | 60 s | same words, **punctuation lost** (خمسون for خمسون.) |

Forty second slice: Q8_0 finished in 48.1 s, and Q6_K (421 MB) loaded but
produced no output before 108 s, twice. That is a fail, not a slow pass.

Q8_0 stays the default. Every smaller quant here is two and a half times slower
on this machine, and the smallest one loses sentence punctuation; a smaller
download is not worth slower and worse. The speed work is threads, not
compression.

## Silence trimming, and why it does not ship

The idea was cheap: remove silence before the model sees it, and there is less
audio to decode. Measured on the same clips with the same model, cutting pauses
saves time and loses words.

| Clip | Setting | Audio before | Audio after | Time before | Time after | Words |
| --- | --- | --- | --- | --- | --- | --- |
| Spanish, 30 s | every gap over 0.4 s below -35 dB | 30.0 s | 25.6 s | 69 s | 36 s | **last sentence lost**, three runs of three |
| Spanish, 30 s | every gap over 1.0 s below -50 dB | 30.0 s | 29.9 s | 70 s | 70 s | differs slightly; nothing saved |
| Spanish, 30 s | every gap over 0.5 s below -45 dB | 30.0 s | 28.9 s | 30.4 s | 16.1 s | **34 words became 25** |
| German, 30 s | every gap over 0.5 s below -45 dB | 30.0 s | 29.1 s | 31.8 s | 29.4 s | **43 words became 37** |

The last two are the interesting rows: cutting one second out of thirty lost six
to nine words. The pauses are not empty time to whisper - it uses them to decide
where a sentence ends, so removing them changes the segmentation and the model
drops content. A transcriber that silently loses a sentence is worse than a slow
one, because the person never learns which file it happened on.

So silence trimming is not a lever on this material. What would make it one is a
model that takes silence as input rather than a filter that removes it, or a
decode that is told where the gaps were. Until then, the honest answer is that
the speed work is threads, the backend and the decode settings.

## The decode settings, measured

One thread, whisper base, the same 30 s Spanish clip, three runs per row:

| Setting | Time | Transcript |
| --- | --- | --- |
| defaults (`-bs 5 -bo 5`) | 69, 70, 69 s | baseline |
| cheap decode (`-bs 1 -bo 1`) | 56 s, and 58.5 s through the core | one extra word and a mangled web address |

The cheap decode is 15 to 19 per cent faster and it costs accuracy, so it is a
switch in Settings that is off by default, with that cost written next to it,
rather than a default that quietly makes transcripts worse.

## A bigger model, and what it costs

Whisper reads thirty seconds of audio at a time, so a model's cost is per chunk
rather than per file: a twenty second clip and a thirty second clip cost the
same. Measured on this one shared virtual core, the same twenty second slice of
English lesson 001, same settings, only the model changed:

| Model | Time for the same clip |
| --- | --- |
| base, the default | 35.3 s |
| small | 114.1 s |

That is 3.2 times the time for the same audio. `medium` was downloaded and
removed again: it did not finish one chunk in under two minutes on this machine,
so this box cannot price it, and nothing in the app claims it can.

Accuracy is not measured for small here, and the app does not claim it. On this
slice base wrote "Copyright, good to for luck, stand back. 50 languages A free
audio course in many languages", and small wrote only the second sentence: the
clip opens with a spoken announcement over music and both models stumble on it,
which is a property of the clip rather than of the models. A fair accuracy
comparison needs clean speech and a reference text, which this corpus does not
give us for English.

What the Settings list can honestly say is about time: a bigger model costs
about three times base for the same audio on a one-core machine, and on a
machine with cores the ratio holds while the absolute numbers fall. The app's own
speed panel measures the machine it runs on.

## Accuracy: base against small, on speech with a transcript

Read speech with a manual transcript, from LibriSpeech's public dummy set: six
English clips, 4.8 to 29.4 seconds, run through both models on this one shared
virtual core. Word error rate after lowercasing and stripping punctuation.

| Model | Clips | Words | Errors | WER | Time |
| --- | --- | --- | --- | --- | --- |
| base | 6 | 174 | 18 | 10.3% | 30 to 75 s per clip |
| small | 1 | 11 | 1 | 9.1% | 114.6 s for the same clip base did in 30.1 s |

On the one clip both models ran, both produced exactly the same sentence, and
both had the same single error: the reference says "Mister Quilter", both models
wrote "Mr. Quilter". So small bought 3.8 times the time and nothing else. The other clips could not be run through small at all: a single
thirty second chunk takes 115 to 125 seconds here, and one shell invocation in
this environment is capped at 120, so about half the attempts finish. **small
sits at or above that ceiling on a single core**, which is the finding, and it is
a property of the machine rather than of the model.

That is why the model list says a bigger model is slower and does not say it is
more accurate: on this evidence it is not.

**Arabic is unmeasured here.** The public Arabic set that was to hand is two to
five second dialect subtitle fragments, and whisper is not the engine Arabic
runs on in this app - Cohere is. A number from it would have been 145 per cent
word error and would have told nobody anything true. It needs continuous Modern
Standard Arabic with a real transcript, and that has not been found yet.

## What is not measured yet

- Arabic WER on real recordings rather than synthetic speech.
- Speed on a normal multi-core Windows machine. Everything here is one vCPU.
- Cohere on the languages Midad offers outside its 14 (Turkish and Urdu are not
  in its list), which is why it would be an Arabic engine rather than a
  replacement for whisper.
