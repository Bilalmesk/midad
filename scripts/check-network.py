#!/usr/bin/env python3
"""Fail if anything outside the known places can make a network call.

Sard is a local app: transcription never leaves the machine. Two places are
allowed to talk to the outside world, and both are deliberate:

  core/models.go   model downloads, only when a person presses Download
  core/summary.go  the summary, only with a publik key, and the publik gate is off
  shell/src/publik.rs  the store gate, which refuses every request while
                       publik::GATE_ON is false

Anything else is a mistake, and a mistake here is a promise the app did not mean
to make. Reading the tree found one such call once; this check is so the next
one does not need a reader.
"""
import os
import re
import sys

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
ALLOWED = {
    os.path.join("core", "models.go"),
    os.path.join("core", "summary.go"),
    os.path.join("shell", "src", "publik.rs"),
}
PATTERNS = [
    (re.compile(r"net/http"), "Go HTTP client"),
    (re.compile(r"http\.(Get|Post|NewRequest|Client|DefaultClient)"), "Go HTTP call"),
    (re.compile(r"Command::new\(\"curl\"\)"), "curl subprocess"),
    (re.compile(r"\b(reqwest|ureq|hyper|TcpStream|UdpSocket)\b"), "Rust network client"),
]


def main():
    bad = []
    for base, _, files in os.walk(ROOT):
        if any(part in base for part in (".git", "target", "node_modules")):
            continue
        for name in files:
            if not name.endswith((".go", ".rs")):
                continue
            path = os.path.join(base, name)
            rel = os.path.relpath(path, ROOT)
            if rel in ALLOWED:
                continue
            with open(path, encoding="utf-8", errors="replace") as f:
                for n, line in enumerate(f, 1):
                    if line.lstrip().startswith("//"):
                        continue
                    for pattern, what in PATTERNS:
                        if pattern.search(line):
                            bad.append(f"{rel}:{n}: {what}: {line.strip()[:100]}")
    if bad:
        print("network calls outside the allowed places:", file=sys.stderr)
        for b in bad:
            print("  " + b, file=sys.stderr)
        print("\nIf this one is deliberate, add the file to ALLOWED in scripts/check-network.py and say why there.", file=sys.stderr)
        return 1
    print("no network calls outside the allowed places")
    return 0


sys.exit(main())
