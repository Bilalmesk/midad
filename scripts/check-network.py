#!/usr/bin/env python3
"""Fail if anything outside the known places can make a network call.

Midad has no account and calls no service. One file may reach the network, and it
is the one that fetches a model when a person asks for it; transcription itself
never does. Everything else is a mistake.

Anything that can reach the network is a mistake, and a mistake here is a
promise the app did not mean to make. Reading the tree found one such call once;
this check is so the next one does not need a reader.
"""
import os
import re
import sys

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
ALLOWED = {
    os.path.join("core", "models.go"),  # model downloads, on a person's click
}
# The service that was removed, by every name it went by. A comment that names it
# is how it comes back.
FORBIDDEN_WORDS = re.compile(r"publik|pk_live|pk_test", re.IGNORECASE)
TEXT_SUFFIXES = (".go", ".rs", ".js", ".html", ".css", ".md", ".yml", ".yaml", ".py", ".toml", ".wxs", ".txt", ".json")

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
            if not name.endswith(TEXT_SUFFIXES):
                continue
            path = os.path.join(base, name)
            rel = os.path.relpath(path, ROOT)
            if rel in ALLOWED or rel == os.path.join("scripts", "check-network.py"):
                continue
            with open(path, encoding="utf-8", errors="replace") as f:
                for n, line in enumerate(f, 1):
                    if line.lstrip().startswith("//"):
                        continue
                    for pattern, what in PATTERNS:
                        if pattern.search(line):
                            bad.append(f"{rel}:{n}: {what}: {line.strip()[:100]}")
                    if FORBIDDEN_WORDS.search(line) and not name.endswith(".py"):
                        bad.append(f"{rel}:{n}: names a service that was removed: {line.strip()[:100]}")
    if bad:
        print("network code in the tree:", file=sys.stderr)
        for b in bad:
            print("  " + b, file=sys.stderr)
        print("\nMidad does not talk to the network. If this one is deliberate, it is a decision", file=sys.stderr)
        print("for the person who owns the app, not a line to add to ALLOWED.", file=sys.stderr)
        return 1
    print("no network code outside the model downloader")
    return 0


sys.exit(main())
