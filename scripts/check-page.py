#!/usr/bin/env python3
"""Fail if the page calls a function it never defines.

Two bugs of exactly this shape shipped in one evening: a missing-model screen and
the "measure this PC" button both called a function that had been deleted with
the code around it. Nothing caught them, because a browser only notices when a
person clicks. This notices at build time.
"""
import os
import re
import sys

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
APP = os.path.join(ROOT, "web", "static", "app.js")
HTML = os.path.join(ROOT, "web", "static", "index.html")

# Things the browser gives us. Kept short on purpose: anything not here and not
# defined in the file is a mistake until someone adds it deliberately.
BUILTINS = {
    "if", "for", "while", "switch", "catch", "return", "function", "typeof", "new",
    "Math", "JSON", "Object", "Array", "String", "Number", "Boolean", "Date", "Promise",
    "Set", "Map", "RegExp", "Error", "parseInt", "parseFloat", "isNaN", "isFinite",
    "setTimeout", "clearTimeout", "setInterval", "clearInterval", "encodeURIComponent",
    "decodeURIComponent", "encodeURI", "decodeURI", "console", "alert", "confirm",
    "fetch", "structuredClone", "requestAnimationFrame", "Intl", "Symbol", "WeakMap",
    "URLSearchParams", "URL", "Blob", "FileReader", "localStorage", "navigator", "location",
}


def strip_strings(src):
    """Remove quoted text, so a word in a sentence is not mistaken for a call."""
    src = re.sub(r"`(?:[^`\\]|\\.)*`", '""', src, flags=re.S)
    src = re.sub(r"'(?:[^'\\\n]|\\.)*'", '""', src)
    src = re.sub(r'"(?:[^"\\\n]|\\.)*"', '""', src)
    return src


def main():
    raw = open(APP, encoding="utf-8").read()
    src = strip_strings(raw)
    html = open(HTML, encoding="utf-8").read()

    defined = set(re.findall(r"\bfunction\s+([A-Za-z_$][\w$]*)", src))
    defined |= set(re.findall(r"\b(?:const|let|var)\s+([A-Za-z_$][\w$]*)\s*=", src))
    # parameters of the functions defined here, so a callback's own name is not
    # mistaken for a missing function
    for params in re.findall(r"\bfunction\s*[A-Za-z_$\w]*\s*\(([^)]*)\)", src):
        for p in params.split(","):
            name = p.strip().split("=")[0].strip()
            if name:
                defined.add(name)
    for params in re.findall(r"\(([^()]*)\)\s*=>", src):
        for p in params.split(","):
            name = p.strip().split("=")[0].strip()
            if name:
                defined.add(name)
    for name in re.findall(r"\b([A-Za-z_$][\w$]*)\s*=>", src):
        defined.add(name)

    bad = []
    for m in re.finditer(r"(?<![.\w$])([A-Za-z_$][\w$]*)\s*\(", src):
        name = m.group(1)
        if name in BUILTINS or name in defined:
            continue
        line = src[: m.start()].count("\n") + 1
        bad.append(f"web/static/app.js:{line}: calls {name}(), which is not defined here")

    # every element the page reaches for has to exist
    ids = set(re.findall(r'\$\("([\w-]+)"\)', raw))
    for i in sorted(ids):
        if f'id="{i}"' not in html:
            bad.append(f'web/static/app.js: looks for #{i}, which index.html does not have')

    if bad:
        print("the page would fail when a person used it:", file=sys.stderr)
        for b in bad:
            print("  " + b, file=sys.stderr)
        return 1
    print(f"page check: {len(defined)} names defined, every call and every element accounted for")
    return 0


sys.exit(main())
