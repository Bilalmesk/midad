#!/usr/bin/env python3
"""Render the README's benchmark tables from the measurement files.

The tables are generated, never typed: a hand-written table is wrong within a
week and nobody notices. `--check` fails when the README no longer matches the
measurements, so CI catches a claim that drifted from its numbers.

Usage:
  python3 scripts/render-bench.py           # rewrite the README section
  python3 scripts/render-bench.py --check   # exit 1 if it would change
"""
import os
import sys

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
README = os.path.join(ROOT, "README.md")
SPEED = os.path.join(ROOT, "docs", "bench-speed.tsv")
DETECT = os.path.join(ROOT, "docs", "bench-detect.tsv")
BEGIN = "<!-- BEGIN bench -->"
END = "<!-- END bench -->"


def rows(path):
    out = []
    if not os.path.exists(path):
        return out
    header = None
    for line in open(path, encoding="utf-8"):
        line = line.rstrip("\n")
        if not line or line.startswith("#"):
            continue
        cells = [c.strip() for c in line.split("\t")]
        if header is None:
            header = cells
            continue
        out.append(dict(zip(header, cells)))
    return out


def speed_table(rows_):
    if not rows_:
        return "_No speed rows measured yet._\n"
    lines = [
        "| File | Audio | Engine time | Total | Times real time | Engine | Model | Quant | Machine |",
        "| --- | --- | --- | --- | --- | --- | --- | --- | --- |",
    ]
    for r in rows_:
        lines.append(
            "| {file} | {audio_s} s | {engine_s} s | {total_s} s | {times_realtime}x | {engine} | "
            "{model} | {quant} | {cores} core, {cpu}, {os} |".format(**r)
        )
    return "\n".join(lines) + "\n"


def detect_table(rows_):
    if not rows_:
        return "_No detection rows measured yet._\n"
    lines = [
        "| Language | Files | Correct | Accuracy | Wrong files |",
        "| --- | --- | --- | --- | --- |",
    ]
    total = correct = 0
    for r in rows_:
        n, ok = int(r["files"]), int(r["correct"])
        total += n
        correct += ok
        pct = f"{round(100 * ok / n)}%"
        lines.append(f"| {r['language']} | {n} | {ok} | {pct} | {r.get('wrong', '') or '-'} |")
    if total:
        lines.append(f"| **All** | **{total}** | **{correct}** | **{round(100 * correct / total)}%** | |")
    return "\n".join(lines) + "\n"


def section():
    return (
        BEGIN + "\n"
        + "### Speed\n\n"
        + "Measured on one shared virtual core, which is the slowest machine this has run on.\n"
        + "The Settings export on your own machine is the number that matters to you.\n\n"
        + speed_table(rows(SPEED))
        + "\n### Language detection\n\n"
        + "Detection only: no transcription. Three lessons per language, from the same course\n"
        + "corpus, so the comparison is fair. Every percentage carries the number of files\n"
        + "behind it, and the files that were wrong are named rather than only counted.\n\n"
        + detect_table(rows(DETECT))
    )


def main():
    check = "--check" in sys.argv
    text = open(README, encoding="utf-8").read()
    if BEGIN not in text or END not in text:
        print(f"README.md has no {BEGIN} / {END} markers", file=sys.stderr)
        return 2
    head, rest = text.split(BEGIN, 1)
    _, tail = rest.split(END, 1)
    new = head + section() + END + tail
    if new == text:
        print("benchmark section is up to date")
        return 0
    if check:
        print("README.md's benchmark section does not match docs/bench-*.tsv: run python3 scripts/render-bench.py", file=sys.stderr)
        return 1
    open(README, "w", encoding="utf-8").write(new)
    print("benchmark section rewritten from docs/bench-*.tsv")
    return 0


sys.exit(main())
