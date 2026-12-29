# The core's line protocol

The shell and the core talk over the core's standard input and output, one JSON
object per line. Everything the page shows about a running job - the bar, the
stage, the transcript - arrives through this, so the shape of a line is a
contract between two programs and the checks that read them.

## What the shell sends

```json
{"id": 1, "cmd": "transcribe", "path": "C:\\audio\\lesson.m4a", "lang": "ar", "model": "base"}
```

`id` is the shell's own counter; the core copies it onto its reply so replies can
be matched to requests. `cmd` is one of `transcribe`, `cancel`, `jobs`, `export`,
`env`, `models`, `download-model`, `remove-model`, `stop-model`, `summary`,
`save`, `open`, `quit`. The other fields belong to the command.

## What the core sends

Every line is a `Response`:

```json
{"id": 1, "event": "result", "job": "j1", "stage": "", "percent": 0,
 "detail": "", "result": {...}, "error": ""}
```

Only `event` is always present. `id` is set on replies to a request, and is
absent on events a job emits on its own. That is the only thing telling the two
apart, and it matters: the first `result` after a `transcribe` is the
acknowledgement `{"id":1,"event":"result","result":{"job":"j1","queued":0}}`, and
the transcript arrives later as a `result` with `job` set and no `id`. `job` names the job the event belongs
to. `percent` is 0 to 99 while a job is working and 100 only when it is done
(`set` caps at 99, `setFinal` allows 100).

The events, and what each one carries:

| event | when | where the payload is |
| --- | --- | --- |
| `ready` | once, at startup | `result` is the environment: `dataDir`, `logPath`, `ffmpeg`, `ffprobe`, `cohereEngine`, and `models`, one row per model with `name`, `downloaded`, `bundled`, `path`, `bytes`, `folder` |
| `progress` | while a job runs | `stage`, `percent`, `detail` |
| `result` | a job finished, or a command answered | the transcript, the export paths, the model list - the answer is always inside `result`, never at the top level |
| `needs-model` | a job stopped for want of a model | `result.model`, `result.lang`, `result.sizeMb` |
| `error` | a command or job failed | `error` is a sentence meant for the person, not a stack trace |
| `quit` | the core is about to exit | nothing |

## The one that bit us

A transcript is inside the `result` of a `result` event:

```json
{"event": "result", "job": "j1", "result": {"model": "base", "engine": "whisper.cpp", "text": "...", "segments": [...]}}
```

Reading `segments` off the top level of the line finds nothing, and a check that
does that reports "no segments" for a transcription that finished correctly. It
did, three times in one afternoon: the 0.1.7 install gate read this output by
substring, then by the wrong level, then stopped at the acknowledgement - the
first `result` after a `transcribe` is the queue acknowledgement, and it is told
from the transcript only by having an `id`. Read `event` first, then `id`, then
the field the table above says the event carries.

## Two more ways a check lies about itself

A check is a program, and it can be wrong in ways that have nothing to do with
what it is checking. Both of these happened while writing the 0.1.7 gate:

- **A script's verdict has to be stated.** The gate ended with `taskkill`, which
  exits 128 when there is nothing left to kill, and the caller read
  `$LASTEXITCODE` as the answer: every check had passed and the step failed. End
  a script with its own exit, not with whatever ran last.
- **The harness can report the consequence of its own previous step.** The fresh
  install check ran first and left 0.1.7 on the machine, so installing 0.1.6 over
  it answered 1638, "another version of this product is already installed". That
  looks exactly like the upgrade being broken. Clear the machine before a test
  that depends on what is already installed, and when a step fails immediately,
  ask what the step before it left behind.
