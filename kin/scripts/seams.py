"""Does the host hand kin an arena that was never filled?

Two bugs in two days had the same shape, and neither gate saw either: a kin
module that is right, a host that is right, and a seam between them nobody
asked about.

  * `:defined` was asked against `port.NewCells()` -- an EMPTY registry -- so
    every custom element read as undefined however it was registered, and
    `x-card:not(:defined)` hid a card the engine had just expanded (D514).
  * The staleness rule read `was` out of the registry comment the engine had
    just prepended, so every token matched itself (D515).

The first is what this finds. A kin parameter that is not `^:mut` is one the
callee READS, so handing it an arena nothing ever put anything into is either
a mistake or a placeholder -- and the two are indistinguishable from the call
site, which is exactly why one sat there unnoticed.

WHY A CHECKER AND NOT A ROW: a row can only ask about a seam somebody thought
of. There are some six hundred kin entry points and the host reaches a large
number of them; this asks about all of them at once and costs nothing to keep
asking.

SCOPED TO A FUNCTION BODY, because a name is. The first draft matched names
across a whole file and reported `reg` in the expansion driver -- a different
`reg`, filled by a helper -- because the cascade's `reg` two hundred lines
away happened to share the spelling.
"""

import glob
import os
import re
import sys

KIN = "kin/*.kin"
HOSTS = "host/go/**/*.go"

DEFN = re.compile(
    r"\(defn\s+\^:pub\s+\^I32\s+([a-z0-9\-?*/+]+)\s*\[(.*?)\]", re.S)
# EVERY TYPE COUNTS, not only the arena ones: a parameter's index is its place
# in the whole list, so a `^Bytes` or `^Blobs` the pattern skipped shifted every
# later parameter one left, and `bb seams` blamed the wrong argument (six false
# seams, D1291). Only `^Cells` arguments can be fresh arenas, so the others never
# match a suspect name anyway; they are here to keep the count right.
PARAM = re.compile(
    r"(\^:mut\s+)?\^(?:I32|I64|Blobs|Blob|Bytes|Cells|Sink)\s+([a-z0-9\-?*]+)")
CALL = re.compile(r"\b(\w+)\.([A-Z]\w+)\(")
FUNC = re.compile(r"^func\s", re.M)
ASSIGN = re.compile(r"^\s*((?:\w+\s*,\s*)*\w+)\s*:?=\s*(.+)$", re.M)
WROTE = re.compile(r"port\.Cells(?:Push|Set|Drop)\((\w+)")


def split_top(s):
    """`s` split at its top-level commas."""
    parts, d, cur = [], 0, ""
    for ch in s:
        if ch in "([{":
            d += 1
        if ch in ")]}":
            d -= 1
        if ch == "," and d == 0:
            parts.append(cur.strip())
            cur = ""
        else:
            cur += ch
    if cur.strip():
        parts.append(cur.strip())
    return parts


def fresh_names(body):
    """Each name assigned `port.NewCells()`, pairing a tuple assignment's
    names with its values by position: `info, kind := port.NewCells(), x`
    makes `info` fresh and not `kind` (D1291). A name that is also assigned
    anything else is not fresh."""
    out, other = set(), set()
    for m in ASSIGN.finditer(body):
        names = [n.strip() for n in m.group(1).split(",")]
        values = split_top(m.group(2))
        if len(values) != len(names):
            other.update(names)
            continue
        for n, v in zip(names, values):
            (out if v == "port.NewCells()" else other).add(n)
    # A NAME ALSO ASSIGNED SOMETHING ELSE IS A FALLBACK, not an empty arena:
    # `cpg := d.cw[8]; if cpg == nil { cpg = port.NewCells() }` hands kin the
    # cascade's page rows whenever there are any. Which branch ran is a
    # question about data, and this checker reads source.
    return out - other


def kin_params():
    """Every public kin entry point, as a Go name to its parameter list."""
    out = {}
    for path in sorted(glob.glob(KIN)):
        src = open(path).read()
        for m in DEFN.finditer(src):
            name, sig = m.group(1), m.group(2)
            ps = [(p.group(2), bool(p.group(1))) for p in PARAM.finditer(sig)]
            go = "".join(w.capitalize() for w in name.split("-"))
            out[go] = (os.path.basename(path), name, ps)
    return out


def args_at(src, end):
    """The argument list of a call whose open paren ends at `end`."""
    i, depth = end, 1
    while i < len(src) and depth:
        if src[i] == "(":
            depth += 1
        elif src[i] == ")":
            depth -= 1
        i += 1
    inner, parts, d, cur = src[end:i - 1], [], 0, ""
    for ch in inner:
        if ch in "([{":
            d += 1
        if ch in ")]}":
            d -= 1
        if ch == "," and d == 0:
            parts.append(cur.strip())
            cur = ""
        else:
            cur += ch
    if cur.strip():
        parts.append(cur.strip())
    return parts


def bodies(src):
    """Each top-level func body, with the line it starts on."""
    starts = [m.start() for m in FUNC.finditer(src)]
    for n, s in enumerate(starts):
        e = starts[n + 1] if n + 1 < len(starts) else len(src)
        yield src[:s].count("\n") + 1, src[s:e]


# WHERE AN EMPTY ARENA IS THE POINT.
#
# The rule this checker enforces -- a non-`^:mut` parameter is one the caller
# must have filled -- has one documented exception, and `bb seams` reported it as
# a seam: `computed/cv-specified`'s `index`. THE INDEX IS AN OPTIMISATION AND THE
# SCAN IS THE DEFINITION. `kin/computed.kin` says so where the arena is defined:
# an empty index arena means "scan", every reader goes through the same loop
# either way, and `sv-agree` asserts the two answer the same for every key the
# arena holds. Both hosts pass a fresh one at the pseudo-element rollback site,
# and both are right.
#
# AND THE EXEMPTION IS NOT TAKEN ON TRUST. Each entry carries the sentence that
# justifies it, and the sentence must still be in the kin source or the exemption
# LAPSES and the seam is reported again. That is the difference between an
# exemption and a silencing: a list of names would be a second place holding a
# fact that kin already states, and it would outlive the reason.
#
# `textpass/tp-text-pass`'s `bands` is the float bands the last projection round
# derived; the standalone text pass has had no round, and kin's header says an
# empty arena is "none" (D1291, found once the parameter count was right).
EXCUSED = {
    ("computed.kin", "cv-specified", "index"):
        'An empty index arena\n;; means "scan"',
    ("textpass.kin", "tp-text-pass", "bands"):
        "`bands` (the float bands the\n;; last round derived, empty for none)",
}


def excused(kfile, kname, pname):
    """Whether kin still documents this parameter as meaningfully empty."""
    want = EXCUSED.get((kfile, kname, pname))
    if want is None:
        return False
    try:
        src = open(os.path.join("kin", kfile)).read()
    except OSError:
        return False
    if want in src:
        return True
    print("  NOTE the exemption for %s/%s's `%s` has lapsed: kin no longer says"
          % (kfile, kname, pname))
    print("       %r" % (want,))
    return False


def main():
    params = kin_params()
    found = []
    files = sorted(glob.glob(HOSTS, recursive=True))
    for path in files:
        src = open(path).read()
        for base, body in bodies(src):
            fresh = fresh_names(body)
            if not fresh:
                continue
            filled = set(WROTE.findall(body))
            # A name handed to a `^:mut` parameter is one the callee fills.
            for m in CALL.finditer(body):
                fn = m.group(2)
                if fn not in params:
                    continue
                ps = params[fn][2]
                for i, a in enumerate(args_at(body, m.end())):
                    if i < len(ps) and ps[i][1] and a in fresh:
                        filled.add(a)
            suspect = fresh - filled
            if not suspect:
                continue
            for m in CALL.finditer(body):
                fn = m.group(2)
                if fn not in params:
                    continue
                kfile, kname, ps = params[fn]
                for i, a in enumerate(args_at(body, m.end())):
                    if i >= len(ps) or ps[i][1] or a not in suspect:
                        continue
                    if excused(kfile, kname, ps[i][0]):
                        continue
                    found.append((path, base + body[:m.start()].count("\n"),
                                  a, fn, i, ps[i][0], kfile, kname))
    for path, line, var, fn, i, pname, kfile, kname in found:
        print("  FAIL %s:%d" % (path, line))
        print("    `%s` is an arena nothing fills, and %s reads it as `%s`"
              % (var, fn, pname))
        print("    (%s/%s, parameter %d, not `^:mut`)" % (kfile, kname, i))
    print("  %d host files, %d kin entry points, %d seams%s"
          % (len(files), len(params), len(found),
             "" if found else " -- none handed an empty arena"))
    if found:
        sys.exit(1)


if __name__ == "__main__":
    os.chdir(os.path.join(os.path.dirname(os.path.abspath(__file__)), "..", ".."))
    main()
