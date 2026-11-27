#!/usr/bin/env python3
"""A Ragel scanner's grammar compiled to a minimized DFA, and checked.

HarfBuzz states each syllabic shaper's clusters as a Ragel scanner
(`hb-ot-shaper-*-machine.rl`) over the shaper's own categories. A scanner
means LONGEST MATCH, and among equally long matches the rule listed first;
an empty match never counts. `usetable.py` (USE) and `indictable.py` (Indic,
Khmer, Myanmar) write their grammars out with the constructors below and
compile them here: a Thompson NFA, subset construction (each DFA state
records the first rule it accepts), Moore minimization keeping the dead
state 0 and the start 1. `check` then segments a fixed pseudo-random corpus
by the machine and by the rules read directly as Python regular expressions,
one rule at a time, longest prefix -- and refuses to go on if they differ.
"""
import random
import re


def C(number, *names):
    """One category by name, or an alternation of several."""
    if len(names) == 1:
        return ("c", number[names[0]])
    return ("alt",) + tuple(("c", number[n]) for n in names)


def seq(*p): return ("seq",) + p
def alt(*p): return ("alt",) + p
def star(p): return ("star", p)
def plus(p): return ("plus", p)
def opt(p): return ("opt", p)


ANY = ("any",)


class Machine:
    """`rules` is [(syllable type, pattern)] in the scanner's order over
    `width` categories. `trans[state][category]` and `accept[state]` (1 + the
    index of the first rule a state accepts, 0 none) are the result."""

    def __init__(self, rules, width):
        self.rules = rules
        self.width = width
        edges = []
        count = [0]

        def new():
            count[0] += 1
            return count[0] - 1

        def build(p):
            kind = p[0]
            s, e = new(), new()
            if kind == "c":
                edges.append((s, p[1], e))
            elif kind == "any":
                for k in range(width):
                    edges.append((s, k, e))
            elif kind == "seq":
                cur = s
                for q in p[1:]:
                    a, b = build(q)
                    edges.append((cur, None, a))
                    cur = b
                edges.append((cur, None, e))
            elif kind == "alt":
                for q in p[1:]:
                    a, b = build(q)
                    edges.append((s, None, a))
                    edges.append((b, None, e))
            elif kind in ("star", "plus", "opt"):
                a, b = build(p[1])
                edges.append((s, None, a))
                if kind != "plus":
                    edges.append((s, None, e))
                edges.append((b, None, e))
                if kind != "opt":
                    edges.append((b, None, a))
            return s, e

        start = new()
        accepting = {}
        for ri, (_, pat) in enumerate(rules):
            a, b = build(pat)
            edges.append((start, None, a))
            accepting[b] = ri
        eps, moves = {}, {}
        for a, sym, b in edges:
            if sym is None:
                eps.setdefault(a, []).append(b)
            else:
                moves.setdefault(a, {}).setdefault(sym, []).append(b)

        def closure(states):
            out = set(states)
            todo = list(states)
            while todo:
                s = todo.pop()
                for t in eps.get(s, ()):
                    if t not in out:
                        out.add(t)
                        todo.append(t)
            return frozenset(out)

        dstates = [frozenset(), closure([start])]
        index = {dstates[0]: 0, dstates[1]: 1}
        trans = []
        i = 0
        while i < len(dstates):
            row = []
            for sym in range(width):
                nxt = set()
                for s in dstates[i]:
                    nxt.update(moves.get(s, {}).get(sym, ()))
                c = closure(nxt) if nxt else frozenset()
                if c not in index:
                    index[c] = len(dstates)
                    dstates.append(c)
                row.append(index[c])
            trans.append(row)
            i += 1
        accept = []
        for d in dstates:
            hit = [accepting[s] for s in d if s in accepting]
            accept.append(min(hit) + 1 if hit else 0)

        block = [(accept[s], s == 0) for s in range(len(trans))]
        while True:
            sig = [(block[s],) + tuple(block[t] for t in trans[s])
                   for s in range(len(trans))]
            names = {}
            nb = [names.setdefault(x, len(names)) for x in sig]
            if len(names) == len(set(block)):
                block = nb
                break
            block = nb
        order = []
        for s in [0, 1] + list(range(2, len(trans))):
            if block[s] not in order:
                order.append(block[s])
        renum = {b: i for i, b in enumerate(order)}
        mtrans = [None] * len(order)
        maccept = [0] * len(order)
        for s in range(len(trans)):
            m = renum[block[s]]
            if mtrans[m] is None:
                mtrans[m] = [renum[block[t]] for t in trans[s]]
                maccept[m] = accept[s]
        if renum[block[0]] != 0 or renum[block[1]] != 1:
            raise SystemExit("machine.py: minimization moved the dead or start state")
        self.unminimized = len(trans)
        self.trans, self.accept = mtrans, maccept

    def scan(self, cats):
        """(end, type) of each syllable by the compiled machine."""
        out, at = [], 0
        while at < len(cats):
            state, last, kind, k = 1, -1, -1, at
            while k < len(cats):
                state = self.trans[state][cats[k]]
                if state == 0:
                    break
                k += 1
                if self.accept[state]:
                    last, kind = k, self.rules[self.accept[state] - 1][0]
            out.append((last, kind))
            at = last
        return out

    def check(self, name, alphabet, common, seed, trials=4000):
        """The machine against the rules read directly; answers how many
        strings agreed, or stops the generator."""
        letter = {k: chr(0x100 + k) for k in range(self.width)}

        def rx(p):
            kind = p[0]
            if kind == "c":
                return re.escape(letter[p[1]])
            if kind == "any":
                return "."
            if kind == "seq":
                return "".join("(?:%s)" % rx(q) for q in p[1:])
            if kind == "alt":
                return "|".join("(?:%s)" % rx(q) for q in p[1:])
            return "(?:%s)%s" % (rx(p[1]), {"star": "*", "plus": "+", "opt": "?"}[kind])

        compiled = [re.compile(rx(pat), re.S) for _, pat in self.rules]

        def re_scan(cats):
            s = "".join(letter[c] for c in cats)
            out, at = [], 0
            while at < len(s):
                best, kind = -1, -1
                for ri, r in enumerate(compiled):
                    for end in range(len(s), at, -1):
                        if end <= best:
                            break
                        if r.fullmatch(s, at, end):
                            best, kind = end, self.rules[ri][0]
                            break
                out.append((best, kind))
                at = best
            return out

        rng = random.Random(seed)
        checked = 0
        for _ in range(trials):
            n = rng.randint(1, 9)
            s = [rng.choice(common if rng.random() < 0.8 else alphabet) for _ in range(n)]
            if self.scan(s) != re_scan(s):
                raise SystemExit("%s: the machine segments %r as %r, the rules as %r"
                                 % (name, s, self.scan(s), re_scan(s)))
            checked += 1
        return checked
