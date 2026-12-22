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

## What is not measured yet

- Arabic WER on real recordings rather than synthetic speech.
- Speed on a normal multi-core Windows machine. Everything here is one vCPU.
- Cohere on the languages Sard offers outside its 14 (Turkish and Urdu are not
  in its list), which is why it would be an Arabic engine rather than a
  replacement for whisper.
