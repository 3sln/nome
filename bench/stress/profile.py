#!/usr/bin/env python3
"""bench/stress/profile.py -- where does a stress render spend its CPU and memory? (D1613)

A research harness, not a gate. It profiles one input (normally one that
`financial.py` wrote) on the Rust CLI and on the Go host, folds every sampled
stack, maps each emitted gen symbol back to the kin `defn` it came from (and
the `kin/*.kin` module that holds it), and rolls the samples up three ways:

  * by public-API phase (expand, resolve, project, emit), from the stack's root;
  * by pipeline stage (parse, cascade/style, box tree, text, block/table
    layout, projection rounds, paint/display list, PDF emission/compression,
    font subsetting, ...), from the NEAREST frame whose kin module names a
    stage -- model reads (`mm-base-at`), the port's cell arrays and the
    allocator are transparent, so their time lands in the stage that asked;
  * by function: self and inclusive samples, kin name and module.

Samples whose stack passes through a term another worker is already removing
(KNOWN below: the D1607 ST1-ST3 terms) are marked, and the function table is
repeated with them left out, so the ranking shows what ELSE matters.

    profile.py build --work DIR       # Rust CLI (line tables + dSYM) + Go harness
    profile.py run --work DIR --host rust|go --input X.html --label L
               [--measure] [--keep-raw] [--profiler xctrace|sample]
               [--window --max-seconds N] [--threads N] [--top 30]
    profile.py report FILE [--top 30] [--unit ms|MB]   # .folded, .tp.xml, .traces
    profile.py callers FILE NAME [--depth 3]            # who calls a kin function

Profilers, nothing to install. Rust: Instruments' Time Profiler (`xctrace`,
1 kHz) by default, every frame in the nome binary re-symbolised with
`atos -i` (Instruments names a frame by its innermost inlined function only);
or macOS `sample` (1 ms, function level), which `--window` uses. Go:
runtime/pprof (CPU at `--go-hz`, default 500 Hz; the heap at its default
512 KiB sampling rate, written at the PEAK in-use heap seen by a 50 ms poller,
and allocs at the end). Outputs land in `--work`: `<label>.folded`
(root-first stack;stack count, raw symbols), `<label>.report.txt`, the raw
trace or pprof files, and `/usr/bin/time -l` or `--measure` (D1607's
measure.sh, unprofiled) figures. CPU time is the headline; the machine is
loaded, so shares are firmer than seconds. Method and findings:
docs/research/stress-profile-2026-12.md.
"""
import argparse
import collections
import importlib.util
import json
import os
import re
import shutil
import subprocess
import sys
import time
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
LIMITS = ['nodes=100000000', 'stage-ms=2000000000']

# ---------------------------------------------------------------------------
# Known in-progress terms (D1607 ST1-ST3). A sample whose stack holds one of
# these kin functions is counted against it (inclusive), first match wins.
KNOWN = {
    'ST1 bl-table window/placement scans': [
        'bl-table', 'bl-table-window-of', 'bl-table-band-end', 'bl-table-band-reach', 'bl-table-start-in',
        'bl-table-visible'],
    'ST2 tl-cell-borders edge scans': ['tl-cell-borders', 'tl-part-ws'],
    'ST3 rd-table-repeat-windows': ['rd-table-repeat-windows'],
}
# Self time (port/std leaves folded in) of these callers is the known term too:
# Instruments loses `tl-part-ws`'s frame (its body is inlined into both), so
# its own scan shows as their self time; `sample` (no inline frames) sees
# tl-part-ws whole, about the same total (D1613).
KNOWN_SELF = {'tl-prepare': 'ST2 tl-cell-borders edge scans', 'tl-raw-parts': 'ST2 tl-cell-borders edge scans'}

# ---------------------------------------------------------------------------
# Pipeline stages, by kin module (and host module). A module not listed falls
# to the regex rules, then to "other: <module>", which the report prints so
# the table can be extended.
TRANSPARENT = {'port', 'modelmeta', 'lang', 'bytes', 'geom', 'pow', 'trig', 'trigtable', 'digest', 'splitmix',
               'cells', 'slots', 'ir', 'registry', 'stamp', 'tags', 'lu', 'settings', 'limits', 'resourcepolicy',
               'resources', 'mix', 'flat', 'valuelist', '<runtime>', '<libc>', '<std>'}
STAGES = [
    ('parse (HTML/CSS/DOM)', '''tokens csstokens cssparse dombuild entities xmlread dom tree grammar url docurl dataurl
        cssnamespace sheet sheetplan sheetcache sheetcachedata resolvesheet idna idnatable punycode normalize
        htmlfilter expand bundle'''),
    ('cascade / computed style', '''cascade cascadeloop selectors styleshare substitute computed values cssvalues
        props propname shorthand custom media mediafeatures supports ua uasheet resolveplan resolveloop
        resolverpolicy cq cqstyle conds colornames logical logicaltable wm wmtable usedtext usedlen settle
        sizing resolvefont fontmatch fontctx fontface webfont'''),
    ('box tree / generated content', '''boxtree generated contentlist display firstletter marker markerlayout quotes
        counters counterstyle counterformat counterrules counterdata counterbuiltins countercapture counterwords
        cjknum ethiopic genalt'''),
    ('text: shaping / line breaking', '''textpass shape gsub gpos wordcache words linebreak lines linebox linefrag
        para segment segreg segthai graphemes bidi hyphen hyphenreg hyphtable fontpick fontrun textfaces cmap
        metrics inlineflow inlinerect textcursor casemap casetable wspace emphasis ruby strut subline leader
        leaderlayout ellipsis lineclamp hang cjkspace script lbtable wbtable gbtable sctable uctable votable
        bctable mirrortable kwtable usetable ustable intable lttable jntable mgtable nztable pctable xntable
        cxtable bptable igtable cssshape fontfeatures featuretags glyphpath faceinstance gvar unitfaces'''),
    ('table layout', '''tablelayout tableauto tablefix tablegrid tableindex tableborder tableedges tabledata
        tablepage'''),
    ('block / flex / grid / float layout', '''blocklayout flexmain flexline flexcross floats positioned intrinsic
        layoutfill layoutbreak layoutplans lengthplans lengthattach fragment fragmentainer flowpage multicol pagecol
        gridgap gridline gridplace gridtemplate gridtrack subgrid tracks exclusion replacedsize objectfit
        vertical transform
        aspectratio automin breaks breakprop cssbreak earlybreak footarea footpara footpayload footnote adjoin
        pagefloat stickyposition transformlayout mathlayout mathpass formlayout overflowpaint clip'''),
    ('projection rounds / pagination', '''round projloop pagebox pagectx pagesel pagenames namedpage pagesize running
        stringset pageref fixpoint margin pending dest link bookmark cpplan pagelocal pagespike footflow flowpage'''),
    ('paint / display list', '''paint paintfill paintcolor dlbuild displaylist stacking tablepaint background border
        borderimage radius shadow transformpaint layers mask maskeffect blend filter filterpaint pdfdl
        rasterdl gradient cssgradient pageeffect imagerender htmlclip htmlmask htmltransform clipeffect'''),
    ('PDF emission / compression', '''pdfwrite pdfpage emitloop emitfile deflate xref pdfjob pdfwords tagged roles
        pdfimage pdfgradient pdfpattern pdfblend pdfprofile pdfcrypt pdfattach pdfsvgstate conform
        colorprofile icc cms brotli inflate png jpeg impose'''),
    ('font subsetting', '''fontsubset cffsubset cff woff woff2 pdffont fontbytes bundledfonts outline'''),
]
STAGE_OF = {m: s for s, mods in STAGES for m in mods.split()}
HOST_STAGES = [  # host functions (Rust nome_api / Go nome) by name pattern
    (r'(?i)expand|parse|tree_?builder|html', 'parse (HTML/CSS/DOM)'),
    (r'(?i)cascade|pseudo|style|resolve', 'cascade / computed style'),
    (r'(?i)deflate|emit|pdf|write', 'PDF emission / compression'),
    (r'(?i)project|round|page', 'projection rounds / pagination'),
]
PHASES = [  # public API entry points, matched against the raw symbol, root first
    (r'Engine(::|\)\.)[eE]xpand|nome_api::expand', 'expand (parse + DOM)'),
    (r'Document(::|\)\.)[rR]esolve|nome_api::resolve$', 'resolve (cascade, fonts)'),
    (r'Engine(::|\)\.)[pP]roject|nome_api::project', 'project (layout + rounds)'),
    (r'Engine(::|\)\.)[eE]mit|nome_api::emit', 'emit (paint + PDF)'),
]


def kin_index():
    """normalised (module, name) -> kin name, from every `(defn` in kin/*.kin."""
    idx, by_name = {}, collections.defaultdict(set)
    pat = re.compile(r'^\s*\((?:defn|defn-|deftest|defdata)((?:\s+\^\S+)*)\s+([^\s\[\]()]+)', re.M)
    for f in sorted((ROOT / 'kin').glob('*.kin')):
        mod = f.stem
        for m in pat.finditer(f.read_text(errors='replace')):
            name = m.group(2)
            key = norm(name)
            idx[(mod, key)] = name
            by_name[key].add((mod, name))
    return idx, by_name


def norm(s):
    return re.sub(r'[^a-z0-9]', '', s.lower())


class Mapper:
    def __init__(self):
        self.idx, self.by_name = kin_index()
        self.cache = {}

    def map(self, sym):
        """raw symbol -> (display name, module, is_kin)."""
        if sym in self.cache:
            return self.cache[sym]
        r = self._map(sym)
        self.cache[sym] = r
        return r

    def _map(self, sym):
        if '$' in sym:  # legacy Rust mangling left in `sample`'s names
            for a, b in (('$LT$', '<'), ('$GT$', '>'), ('$u20$', ' '), ('$RF$', '&'), ('$C$', ','), ('..', '::')):
                sym = sym.replace(a, b)
        s = re.sub(r'::h[0-9a-f]{16}$', '', sym)
        s = re.sub(r'(::\{\{closure\}\}|::\{closure#\d+\})+', '', s)
        # Rust: nome::nome::<mod>::<fn>, nome::port::..., nome::nome_api::..., nome_cli / nome::...
        m = re.match(r'^(?:<)?nome::nome::([a-z0-9_]+)::([A-Za-z0-9_]+)', s)
        if m:
            return self._kin(m.group(1), m.group(2), sym)
        # Go: nome/<mod>.<Fn>[.funcN|.gowrapN] or nome/<mod>.(*T).M
        m = re.match(r'^nome/([a-z0-9_]+)\.([A-Za-z0-9_]+)', s)
        if m:
            return self._kin(m.group(1), m.group(2), sym)
        m = re.match(r'^nome/([a-z0-9_]+)\.\(\*?([A-Za-z0-9_]+)\)\.([A-Za-z0-9_]+)', s)
        if m:
            mod = m.group(1)
            return (f'{mod}.{m.group(2)}.{m.group(3)}', 'port' if mod == 'port' else 'host:' + mod, False)
        if re.match(r'^(<?nome::(port|resources)::|nome::port)', s):
            return (re.sub(r'^<?nome::', '', s)[:90], 'port', False)
        if re.match(r'^<?(nome::nome_api|nome_cli|nome::)', s):
            return (re.sub(r'^<?nome::(nome_api::)?', '', s)[:90], 'host:rust', False)
        if s.startswith('main.'):
            return (s, 'host:go-harness', False)
        if re.match(r'^(runtime|internal/|sync\.|syscall|gcWriteBarrier|aeshash|memeqbody|indexbytebody)', s):
            return (s[:90], '<runtime>', False)
        if re.match(r'^(madvise|tlv_get_addr|_?_?platform_|_?mem(cpy|move|set|cmp)|_?malloc|_?free|_?realloc|_?calloc|_?nanov2|'
                    r'_?szone|_?tiny_|_?small_|_?medium_|_?mvm_|_xzm|_?bzero|_?os_unfair|___?pthread|_?pthread)', s):
            return (s[:90], '<libc>', False)
        if re.match(r'^<?(core|alloc|std|hashbrown)::|^__rust|^rust_', s) or re.search(r'alloc::alloc::Global|core::', s):
            return (s[:90], '<std>', False)
        return (s[:90], '<other>', False)

    def _kin(self, mod, fn, sym):
        key = norm(fn)
        if (mod, key) in self.idx:
            return (self.idx[(mod, key)], mod, True)
        # Go exported names drop nothing; a method or helper not from a defn:
        hits = self.by_name.get(key)
        if hits and len(hits) == 1:
            mod2, name = next(iter(hits))
            return (name, mod2, True)
        return (f'{mod}::{fn}', mod, False)


# byte readers shared across stages (and, in Rust, folded together by the
# linker's identical-code folding: cmap's `u32` symbolises as `sb-u32`)
TRANSPARENT_FN = {'sb-u32', 'fb-u8', 'fb-u16', 'u32', 'u16', 'lu-clamp'}
# the computed-text and used-length tables' READERS (`ut-word`, `ul-sort`...)
# are called by every stage; only their fills are the style stage's own work
READER_MODS = {'usedtext', 'usedlen'}


def stage_of(mod, name):
    if name in TRANSPARENT_FN:
        return None
    if mod in READER_MODS and not name.endswith('-fill'):
        return None  # a computed-value read: its time is the reading stage's
    if mod in STAGE_OF:
        return STAGE_OF[mod]
    if mod.startswith('host:'):
        for pat, st in HOST_STAGES:
            if re.search(pat, name):
                return st
        return None
    if mod.startswith('svg'):
        return 'SVG'
    if mod.startswith(('webp', 'jp2', 'gif', 'png', 'jpeg', 'image', 'exif', 'raster')):
        return 'images / raster'
    if mod.startswith(('math', 'otmath', 'stixmath', 'varmath')):
        return 'MathML'
    if mod.startswith(('form', 'acroform')):
        return 'forms'
    if mod in TRANSPARENT or mod.startswith('<') or mod == 'port':
        return None
    return 'other: ' + mod


# ---------------------------------------------------------------------------
# Folding: a folded file holds `frame;frame;...;leaf count`, root first, raw
# symbols (so a report can be redone with a better mapper).

def fold_sample(text, binary=None):
    """Parse macOS `sample` output's call graph into {stack tuple: self count}."""
    lines = text.splitlines()
    try:
        start = next(i for i, l in enumerate(lines) if l.startswith('Call graph:'))
    except StopIteration:
        sys.exit('no "Call graph:" in sample output')
    node_re = re.compile(r'^([\s+!:|]*?)(\d+)\s+(.*?)(?:\s+\(in ([^)]+)\))?(?:\s+\+\s+(\d+))?(?:\s+\[(0x[0-9a-f]+)(?:,0x[0-9a-f]+)*\])?(?:\s+\S+:\d+)?\s*$')
    stack = []  # (depth, sym, count, childsum, addr)
    out = collections.Counter()
    addrs = collections.Counter()  # (stack-without-leaf, leafaddr) -> self, for atos

    def pop_to(depth):
        while stack and stack[-1][0] >= depth:
            d, sym, cnt, csum, addr = stack.pop()
            selfc = cnt - csum
            path = tuple(x[1] for x in stack) + (sym,)
            if selfc > 0:
                if addr:
                    addrs[(path, addr)] += selfc
                else:
                    out[path] += selfc
            if stack:
                stack[-1][3] += cnt

    for l in lines[start + 1:]:
        if not l.strip():
            break
        m = node_re.match(l)
        if not m:
            continue
        depth = len(m.group(1))
        cnt = int(m.group(2))
        sym = m.group(3).strip()
        addr = m.group(6)
        pop_to(depth)
        stack.append([depth, sym, cnt, 0, addr])
    pop_to(-1)
    return out, addrs


GEN_RUST = {p.stem for p in (ROOT / 'gen/rust/nome').glob('*.rs')}


def atos_inline(binary, uniq, pid_load=None):
    """Re-symbolise addresses with `atos -i`, which expands inlined frames;
    returns {addr: [outermost..innermost names]}."""
    res = {}
    if not uniq or not binary:
        return res
    for i in range(0, len(uniq), 2000):
        chunk = uniq[i:i + 2000]
        args = ['atos', '-i', '-o', str(binary)]
        if pid_load:
            args += ['-l', pid_load]
        p = subprocess.run(args + chunk, capture_output=True, text=True)
        # atos -i prints, per address, the innermost frame first and then its
        # inlining callers, each "name (in bin) (file:line)", and a blank line
        # between addresses.
        blocks = p.stdout.strip('\n').split('\n\n')
        if len(blocks) != len(chunk):
            # fall back: one line per address, no inline expansion
            blocks = p.stdout.strip('\n').split('\n')
        for a, b in zip(chunk, blocks):
            names = []
            for x in b.split('\n'):
                if not x.strip():
                    continue
                # "td_at (in nome) (tabledata.rs:112)": an inlined frame has a
                # bare name; its source file names the gen module.
                m = re.match(r'^(.*?)\s+\(in [^)]+\)(?:\s+\(([A-Za-z0-9_]+)\.rs:\d+\))?', x.strip())
                name = m.group(1) if m else x.strip()
                stem = m.group(2) if m else None
                if stem and '::' not in name:
                    if stem in GEN_RUST:
                        name = f'nome::nome::{stem}::{name}'
                    elif stem in ('port', 'nome_api', 'resources'):
                        name = f'nome::{stem}::{name}'
                    else:
                        name = f'std::{name}'
                names.append(name)
            res[a] = list(reversed(names))
    return res


def fold_rust(sfile, binary, inline=True):
    """A `sample` report -> folded stacks; each leaf address expanded by
    `atos -i` into its inline chain (needs the binary's dSYM)."""
    text = Path(sfile).read_text(errors='replace')
    load = re.search(r'^Load Address:\s+(0x[0-9a-f]+)', text, re.M)
    folded, addrs = fold_sample(text)
    inl = atos_inline(binary, sorted({a for (_, a) in addrs}), load.group(1) if load else None) if inline else {}
    for (path, addr), n in addrs.items():
        names = inl.get(addr)
        if names and len(names) > 1:
            # replace the leaf (the containing function) by its inline chain
            folded[path[:-1] + tuple(names)] += n
        else:
            folded[path] += n
    return folded


def fold_xctrace(xml):
    """An `xctrace export` of a Time Profiler table -> folded stacks in ms.
    Instruments names each physical frame by its INNERMOST inlined function
    only (a frame of `tl-part-ws` executing inlined `tl-cell-borders` code
    is called `tl_cell_borders`, and `tl-part-ws` disappears), so every
    frame in the profiled binary is re-symbolised from its address with
    `atos -i`, which gives the whole inline chain (needs the dSYM)."""
    import xml.etree.ElementTree as ET
    frames, stacks, bins, paths, weights = {}, {}, {}, {}, {}
    out = collections.Counter()

    def frame(el):
        if el.get('ref'):
            return frames[el.get('ref')]
        name = el.get('name') or el.get('addr') or '?'
        b = el.find('binary')
        binary = None
        if b is not None:
            if b.get('ref'):
                binary = bins.get(b.get('ref'))
            else:
                binary = (b.get('path'), b.get('load-addr'))
                bins[b.get('id')] = binary
        src = el.find('source/path')
        path = None
        if src is not None:
            if src.get('ref'):
                path = paths.get(src.get('ref'))
            else:
                path = src.text
                paths[src.get('id')] = path
        if '::' not in name and path and re.search(r'/(library|rustc)/', path):
            name = f'std::{name}'
        key = (name, binary, el.get('addr'))
        frames[el.get('id')] = key
        return key

    for _, el in ET.iterparse(str(xml), events=('end',)):
        if el.tag != 'row':
            continue
        w = el.find('weight')
        bt = el.find('backtrace')
        weight = 1.0
        if w is not None:
            if w.get('ref'):
                weight = weights.get(w.get('ref'), 1.0)
            else:
                weight = int(w.text) / 1e6
                weights[w.get('id')] = weight
        if bt is None:
            el.clear()
            continue
        if bt.get('ref'):
            st = stacks[bt.get('ref')]
        else:
            st = tuple(frame(f) for f in bt.findall('frame'))  # leaf first
            stacks[bt.get('id')] = st
        out[st] += weight
        el.clear()
    # one atos -i per binary of ours (the profiled nome, with its dSYM)
    want = collections.defaultdict(set)
    def adj(i, key):
        a = int(key[2], 16)
        return hex(a if i == 0 else a - 1)  # a caller's frame holds a return address
    for st in out:
        for i, key in enumerate(st):
            if key[1] and key[1][0] and Path(key[1][0]).name == 'nome' and key[2]:
                want[key[1]].add(adj(i, key))
    chains = {}
    for (binpath, load), addrs in want.items():
        for a, names in atos_inline(binpath, sorted(addrs), load).items():
            chains[(binpath, load, a)] = names
    res = collections.Counter()
    for st, v in out.items():
        names = []
        for i, key in reversed(list(enumerate(st))):  # root first
            ch = chains.get((key[1][0], key[1][1], adj(i, key))) if key[1] and key[2] else None
            names.extend(ch if ch else [key[0]])
        r = int(round(v))
        if r:
            res[tuple(names)] += r
    return res


def write_folded(path, counter):
    with open(path, 'w') as f:
        for stack, n in sorted(counter.items(), key=lambda kv: -kv[1]):
            f.write(';'.join(s.replace(';', ',') for s in stack) + ' ' + str(n) + '\n')


def read_folded(path):
    c = collections.Counter()
    for l in open(path):
        l = l.rstrip('\n')
        if not l:
            continue
        stack, _, n = l.rpartition(' ')
        c[tuple(stack.split(';'))] += int(n)
    return c


def fold_pprof_traces(text):
    """`go tool pprof -traces` output -> {stack (root first): value}."""
    out = collections.Counter()
    for block in re.split(r'(?m)^-+\+-+\s*$', text):
        lines = [l for l in block.splitlines() if l.strip() and not l.strip().startswith("bytes:")]
        if not lines:
            continue
        m = re.match(r'^\s*([0-9.]+)(ns|us|µs|ms|s|B|kB|KB|MB|GB|)\s+(\S.*)$', lines[0])
        if not m:
            continue
        val, unit = float(m.group(1)), m.group(2)
        scale = {'ns': 1e-6, 'us': 1e-3, 'µs': 1e-3, 'ms': 1, 's': 1e3, 'B': 1, 'kB': 1024, 'KB': 1024,
                 'MB': 1024 ** 2, 'GB': 1024 ** 3, '': 1}[unit]
        frames = [m.group(3).strip()] + [l.strip() for l in lines[1:]]
        frames = [re.sub(r'\s+\(inline\)$', '', f) for f in frames if not f.startswith('bytes:')]
        out[tuple(reversed(frames))] += int(round(val * scale))
    return out


# ---------------------------------------------------------------------------
# Reporting

def report(counter, top=30, unit='samples', known=KNOWN, scale=None, title=''):
    mp = Mapper()
    known_names = {n: k for k, ns in known.items() for n in ns}
    total = sum(counter.values()) or 1
    selfc, incl, selfk = collections.Counter(), collections.Counter(), collections.Counter()
    selfc_rest, incl_rest = collections.Counter(), collections.Counter()
    stage, phase, kn = collections.Counter(), collections.Counter(), collections.Counter()
    stage_known = collections.Counter()
    modself = collections.Counter()
    runtime_self = 0
    info = {}
    for stack, n in counter.items():
        mapped = [mp.map(s) for s in stack]
        for s, (name, mod, k) in zip(stack, mapped):
            info[name] = (mod, k)
        ph = 'other (startup, CLI, runtime)'
        for s in stack:
            hit = next((p for pat, p in PHASES if re.search(pat, s)), None)
            if hit:
                ph = hit
                break
        phase[ph] += n
        st = None
        for name, mod, k in reversed(mapped):
            st = stage_of(mod, name)
            if st:
                break
        if st is None:
            leafmod = mapped[-1][1] if mapped else '<other>'
            st = 'Go GC / runtime (no kin caller)' if leafmod == '<runtime>' else 'unattributed (' + leafmod + ')'
        stage[st] += n
        k_hit = next((known_names[name] for name, mod, k in mapped if name in known_names), None)
        owner = next((name for name, mod, k in reversed(mapped)
                      if mod not in ('port', '<runtime>', '<libc>', '<std>', '<other>')), None)
        if not k_hit and owner in KNOWN_SELF:
            k_hit = KNOWN_SELF[owner]
        if k_hit:
            kn[k_hit] += n
            stage_known[st] += n
        leaf = mapped[-1][0] if mapped else '?'
        selfc[leaf] += n
        # self time with port/std/libc/runtime leaves folded into the nearest
        # kin (or host) caller: which kin function's own code to make cheaper
        owner = next((name for name, mod, k in reversed(mapped)
                      if mod not in ('port', '<runtime>', '<libc>', '<std>', '<other>')), leaf)
        selfk[owner] += n
        modself[mapped[-1][1] if mapped else '?'] += n
        if mapped and mapped[-1][1] in ('<runtime>', '<libc>', '<std>'):
            runtime_self += n
        seen = set()
        for name, mod, k in mapped:
            if name not in seen:
                incl[name] += n
                seen.add(name)
        if not k_hit:
            selfc_rest[owner] += n
            for name in seen:
                incl_rest[name] += n
    kn_total = sum(kn.values())
    rest_total = total - kn_total
    fmt = (lambda v: f'{v * scale:,.1f}') if scale else (lambda v: f'{v:,}')
    o = []
    if title:
        o.append(f'== {title}')
    o.append(f'total {fmt(total)} {unit}; leaf in runtime/libc/std (alloc, memcpy, GC): {100 * runtime_self / total:.1f}%')
    o.append('\n-- by API phase (from the stack root)')
    for k, v in phase.most_common():
        o.append(f'  {100 * v / total:5.1f}%  {fmt(v):>12}  {k}')
    o.append('\n-- by pipeline stage (nearest kin module with a stage; [of which ST1-3])')
    for k, v in stage.most_common():
        sk = stage_known.get(k, 0)
        o.append(f'  {100 * v / total:5.1f}%  {fmt(v):>12}  {k}' + (f'   [ST: {100 * sk / total:.1f}%]' if sk else ''))
    o.append('\n-- known terms in progress (inclusive, first match on the stack)')
    for k, v in kn.most_common():
        o.append(f'  {100 * v / total:5.1f}%  {fmt(v):>12}  {k}  (in progress)')
    o.append(f'  {100 * rest_total / total:5.1f}%  {fmt(rest_total):>12}  everything else')

    def table(selfm, inclm, tot, head):
        o.append(f'\n-- {head}')
        o.append(f'  {"self%":>6} {"incl%":>6}  {"function (kin)":<44} module')
        for name, v in selfm.most_common(top):
            mod, k = info.get(name, ('?', False))
            tag = '  (in progress)' if name in known_names else ('  (self: in progress, inlined tl-part-ws)' if name in KNOWN_SELF else '')
            o.append(f'  {100 * v / tot:6.1f} {100 * inclm[name] / tot:6.1f}  {name[:44]:<44} {mod}{tag}')
    table(selfk, incl, total, f'top {top} kin functions by self time, port/std/libc/runtime leaves folded into their kin caller (share of all)')
    table(selfc, incl, total, f'top {top} functions by raw self time (share of all)')
    table(selfc_rest, incl_rest, rest_total or 1,
          f'top {top} kin functions by self time (folded as above), ST1-ST3 stacks left out (share of the rest)')
    o.append(f'\n-- top {top} by inclusive time (share of all), kin functions only')
    for name, v in sorted(((n, v) for n, v in incl.items() if info.get(n, ('', False))[1]), key=lambda kv: -kv[1])[:top]:
        o.append(f'  {100 * v / total:6.1f}  {name[:50]:<50} {info[name][0]}')
    o.append('\n-- self time by kin module')
    for name, v in modself.most_common(top):
        o.append(f'  {100 * v / total:6.1f}  {name}  -> {stage_of(name, "") or "(transparent)"}')
    return '\n'.join(o)


# ---------------------------------------------------------------------------
# Builds

GO_MAIN = r'''package main

// D1613's Go profiling harness: Expand, Resolve, Project, Emit with CPU
// time per phase, a CPU pprof, the heap at its observed peak and at the end.
import (
	"bytes"
	"fmt"
	"os"
	"runtime"
	"runtime/metrics"
	"runtime/pprof"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	nomeapi "nome/nome"
)

func cpu() float64 {
	var r syscall.Rusage
	syscall.Getrusage(syscall.RUSAGE_SELF, &r)
	return float64(r.Utime.Sec+r.Stime.Sec) + float64(r.Utime.Usec+r.Stime.Usec)/1e6
}

func must[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}

func main() {
	src := must(os.ReadFile(os.Args[1]))
	out, prefix := os.Args[2], os.Args[3]
	threads, _ := strconv.Atoi(os.Args[4])
	hz, _ := strconv.Atoi(os.Args[5])
	runtime.SetCPUProfileRate(hz)
	cf := must(os.Create(prefix + ".cpu.pprof"))
	pprof.StartCPUProfile(cf)
	var mu sync.Mutex
	var peak uint64
	var peakProf bytes.Buffer
	done := make(chan bool)
	go func() {
		s := []metrics.Sample{{Name: "/memory/classes/heap/objects:bytes"}}
		var last uint64
		for {
			select {
			case <-done:
				return
			case <-time.After(50 * time.Millisecond):
			}
			metrics.Read(s)
			v := s[0].Value.Uint64()
			if v > peak {
				peak = v
			}
			if v > last+last/20 {
				last = v
				mu.Lock()
				peakProf.Reset()
				pprof.Lookup("heap").WriteTo(&peakProf, 0)
				mu.Unlock()
			}
		}
	}()
	if secs, _ := strconv.Atoi(os.Getenv("NOME_PROFILE_WINDOW_S")); secs > 0 {
		// A time-boxed window of a render too long to finish: stop here.
		time.AfterFunc(time.Duration(secs)*time.Second, func() {
			pprof.StopCPUProfile()
			cf.Close()
			mu.Lock()
			os.WriteFile(prefix+".peakheap.pprof", peakProf.Bytes(), 0o644)
			fmt.Printf("{\"window_s\": %d, \"peak_heap_objects_mb\": %.1f}\n", secs, float64(peak)/1048576)
			os.Exit(0)
		})
	}
	cfg := nomeapi.NewConfig()
	cfg.Limit("nodes", 100000000)
	cfg.Limit("stage-ms", 2000000000)
	// D1650: job settings and limits, "setting:NAME=VALUE;limit:NAME=N"
	for _, kv := range strings.Split(os.Getenv("NOME_PROFILE_JOB"), ";") {
		k, v, ok := strings.Cut(kv, "=")
		if !ok {
			continue
		}
		if strings.HasPrefix(k, "limit:") {
			n, _ := strconv.Atoi(v)
			cfg.Limit(k[6:], int32(n))
		} else {
			cfg.Setting(strings.TrimPrefix(k, "setting:"), v)
		}
	}
	if threads > 1 {
		cfg.Executor(nomeapi.Workers(threads))
	}
	eng := must(nomeapi.New(cfg))
	t := []float64{cpu()}
	d := must(eng.Expand(string(src)))
	t = append(t, cpu())
	if _, err := d.Resolve(eng); err != nil {
		panic(err)
	}
	t = append(t, cpu())
	p := must(eng.Project(d, nomeapi.Medium{Inline: 794 * 64, FirstRoom: 1123 * 64, NextRoom: 1123 * 64}))
	t = append(t, cpu())
	pdf := must(eng.Emit(p, d))
	t = append(t, cpu())
	pprof.StopCPUProfile()
	cf.Close()
	close(done)
	os.WriteFile(out, pdf, 0o644)
	mu.Lock()
	os.WriteFile(prefix+".peakheap.pprof", peakProf.Bytes(), 0o644)
	mu.Unlock()
	runtime.GC()
	hf := must(os.Create(prefix + ".endheap.pprof"))
	pprof.Lookup("allocs").WriteTo(hf, 0)
	hf.Close()
	var ms runtime.MemStats
	runtime.ReadMemStats(&ms)
	laid, reused := p.LayoutWork()
	broken, replayed := p.TextCache()
	fmt.Printf("{\"expand\": %.3f, \"resolve\": %.3f, \"project\": %.3f, \"emit\": %.3f, \"peak_heap_objects_mb\": %.1f, \"total_alloc_mb\": %.1f, \"mallocs\": %d, \"num_gc\": %d, \"elements\": %d, \"boxes\": %d, \"pages\": %d, \"rounds\": %d, \"laid\": %d, \"reused\": %d, \"text_broken\": %d, \"text_replayed\": %d}\n",
		t[1]-t[0], t[2]-t[1], t[3]-t[2], t[4]-t[3], float64(peak)/1048576, float64(ms.TotalAlloc)/1048576, ms.Mallocs, ms.NumGC,
		len(d.Elements()), p.Boxes(), p.Pages(), p.Rounds(), laid, reused, broken, replayed)
}
'''


def cmd_build(a):
    work = Path(a.work).resolve()
    work.mkdir(parents=True, exist_ok=True)
    env = dict(os.environ)
    if 'rust' in a.hosts:
        spec = importlib.util.spec_from_file_location('nome_package', ROOT / 'tools/package.py')
        pk = importlib.util.module_from_spec(spec)
        spec.loader.exec_module(pk)
        stage = work / 'rust-src'
        if stage.exists():
            shutil.rmtree(stage)
        pk.rust_tree(stage / 'rust')
        pk.put(ROOT / 'release/pkg/rust/Cargo.toml', stage / 'rust/Cargo.toml')
        pk.cli_tree(stage / 'cli')
        flags = subprocess.run([str(ROOT / 'kin/scripts/driver'), 'rustflags'], capture_output=True,
                               text=True).stdout.strip()
        renv = dict(env, RUSTFLAGS=flags, CARGO_PROFILE_RELEASE_DEBUG='line-tables-only',
                    CARGO_TARGET_DIR=str(work / 'rust-target'))
        subprocess.run(['cargo', 'build', '--release', '--offline'], cwd=stage / 'cli', env=renv, check=True)
        shutil.copy(work / 'rust-target/release/nome', work / 'nome')
        # a dSYM beside the binary, so `atos -i` can expand inlined frames
        shutil.rmtree(work / 'nome.dSYM', ignore_errors=True)
        subprocess.run(['dsymutil', str(work / 'nome')], check=True)
        print('rust:', work / 'nome')
    if 'go' in a.hosts:
        tree = work / 'go-src'
        if tree.exists():
            shutil.rmtree(tree)
        tree.mkdir()
        for m in sorted((ROOT / 'gen/go').iterdir()):
            if (m / (m.name + '.go')).exists():
                (tree / m.name).mkdir()
                shutil.copy(m / (m.name + '.go'), tree / m.name)
        for h in sorted((ROOT / 'host/go').iterdir()):
            if h.is_dir():
                shutil.copytree(h, tree / h.name, dirs_exist_ok=True,
                                ignore=shutil.ignore_patterns('*_test.go'))
        (tree / 'go.mod').write_text('module nome\n\ngo 1.21\n')
        (tree / 'main.go').write_text(GO_MAIN)
        genv = dict(env, GOCACHE=env.get('GOCACHE', str(ROOT / '.cache/go-build')))
        subprocess.run(['go', 'build', '-o', str(work / 'nome-go'), '.'], cwd=tree, env=genv, check=True)
        print('go:', work / 'nome-go')


# ---------------------------------------------------------------------------
# Runs

def time_l(path):
    t = Path(path).read_text()
    g = lambda pat: float(m.group(1)) if (m := re.search(pat, t)) else 0.0
    return {'wall_s': g(r'([0-9.]+) real'), 'cpu_s': g(r'([0-9.]+) user') + g(r'([0-9.]+) sys'),
            'rss_mb': g(r'(\d+)\s+maximum resident set size') / 1048576,
            'footprint_mb': g(r'(\d+)\s+peak memory footprint') / 1048576,
            'instructions_g': g(r'(\d+)\s+instructions retired') / 1e9}


def pages(pdf):
    p = subprocess.run(['qpdf', '--show-npages', str(pdf)], capture_output=True, text=True)
    return int(p.stdout.strip() or 0) if p.returncode == 0 else 0


def cmd_run(a):
    work = Path(a.work).resolve()
    inp = Path(a.input).resolve()
    label = a.label
    prefix = work / label
    pdf = Path(str(prefix) + '.pdf')
    tfile = Path(str(prefix) + '.time.txt')
    tfile.unlink(missing_ok=True)
    meta = {'label': label, 'host': a.host, 'input': str(inp), 'threads': a.threads,
            'load_start': os.getloadavg()[0]}
    if a.host == 'rust':
        binary = work / 'nome'
        cmd = [str(binary), str(inp), '-o', str(pdf), '--threads', str(a.threads)]
        for l in LIMITS + a.limit:
            cmd += ['--limit', l]
        for v in a.setting:
            cmd += ['--setting', v]
        if a.measure:
            # the same render unprofiled, through D1607's measure.sh
            m = subprocess.run(['sh', str(ROOT / 'bench/stress/measure.sh'), label, str(pdf)] + cmd,
                               capture_output=True, text=True).stdout.split('\t')
            keys = ['label', 'cpu_s', 'wall_s', 'rss_mb', 'pages', 'pdf_mb', 'load0', 'load1', 'rc',
                    'footprint_mb', 'instructions_g']
            meta['unprofiled'] = dict(zip(keys, [x.strip() for x in m]))
    if a.host == 'rust' and a.window and a.profiler == 'xctrace':
        # `xctrace record --time-limit` on a launched target failed to stop
        # ("Context switch sampling couldn't be disabled") and exported an
        # empty table (D1613), so a time-boxed window uses `sample`.
        a.profiler = 'sample'
        meta['profiler'] = 'sample (window)'
    if a.host == 'rust' and a.profiler == 'xctrace':
        trace = Path(str(prefix) + '.trace')
        shutil.rmtree(trace, ignore_errors=True)
        rec = ['xctrace', 'record', '--template', 'Time Profiler', '--output', str(trace), '--no-prompt']
        rc = subprocess.run(rec + ['--launch', '--'] + cmd, stdout=subprocess.DEVNULL).returncode
        meta['rc'] = rc
        xml = Path(str(prefix) + '.tp.xml')
        with open(xml, 'w') as f:
            subprocess.run(['xctrace', 'export', '--input', str(trace), '--xpath',
                            '/trace-toc/run[@number="1"]/data/table[@schema="time-profile"]'], stdout=f, check=True)
        folded = fold_xctrace(xml)
        meta['samples_ms'] = sum(folded.values())
        if not a.keep_raw:
            shutil.rmtree(trace, ignore_errors=True)
            xml.unlink()
    elif a.host == 'rust':
        tp = subprocess.Popen(['/usr/bin/time', '-l', '-o', str(tfile)] + cmd)
        child = None
        for _ in range(200):
            q = subprocess.run(['pgrep', '-P', str(tp.pid)], capture_output=True, text=True).stdout.split()
            if q:
                child = q[0]
                break
            time.sleep(0.01)
        if not child:
            tp.wait()
            sys.exit('render exited before it could be sampled')
        sfile = Path(str(prefix) + '.sample.txt')
        if a.delay:
            time.sleep(a.delay)
        sp = subprocess.Popen(['sample', child, str(a.max_seconds), str(a.interval_ms), '-mayDie',
                               '-file', str(sfile)], stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
        if a.window:
            # A time-boxed window of a render too long to finish (the cubic
            # single table): sample, then stop the render we started.
            sp.wait()
            if tp.poll() is None:
                os.kill(int(child), 15)
                meta['stopped_after_window'] = True
            rc = tp.wait()
        else:
            rc = tp.wait()
            sp.wait()
        meta['rc'] = rc
        folded = fold_rust(sfile, binary, not a.no_inline)
        meta['samples'] = sum(folded.values())
    else:
        binary = work / 'nome-go'
        cmd = [str(binary), str(inp), str(pdf), str(prefix), str(a.threads), str(a.go_hz)]
        genv = dict(os.environ, NOME_PROFILE_WINDOW_S=str(a.max_seconds if a.window else 0),
                    NOME_PROFILE_JOB=';'.join(['setting:' + v for v in a.setting] + ['limit:' + v for v in a.limit]))
        r = subprocess.run(['/usr/bin/time', '-l', '-o', str(tfile)] + cmd, capture_output=True, text=True, env=genv)
        meta['rc'] = r.returncode
        if r.returncode:
            print(r.stderr[-3000:], file=sys.stderr)
        try:
            meta['phases_cpu_s'] = json.loads(r.stdout.strip().splitlines()[-1])
        except Exception:
            meta['phases_raw'] = r.stdout[-500:]
        tr = subprocess.run(['go', 'tool', 'pprof', '-traces', str(binary), str(prefix) + '.cpu.pprof'],
                            capture_output=True, text=True).stdout
        folded = fold_pprof_traces(tr)
        meta['samples_ms'] = sum(folded.values())
    if tfile.exists():
        meta.update(time_l(tfile))
    meta['load_end'] = os.getloadavg()[0]
    meta['pages'] = pages(pdf)
    meta['pdf_mb'] = pdf.stat().st_size / 1048576 if pdf.exists() else 0
    write_folded(str(prefix) + '.folded', folded)
    rep = [json.dumps(meta, indent=1),
           report(folded, a.top, 'samples' if a.profiler == 'sample' and a.host == 'rust' else 'ms', title=f'{label}: CPU ({a.host})')]
    if a.host == 'go':
        for kind, idx in (('peakheap', 'inuse_space'), ('endheap', 'alloc_space')):
            f = Path(str(prefix) + f'.{kind}.pprof')
            if not f.exists() or f.stat().st_size == 0:
                continue
            tr = subprocess.run(['go', 'tool', 'pprof', '-sample_index=' + idx, '-traces', str(binary), str(f)],
                                capture_output=True, text=True).stdout
            hf = fold_pprof_traces(tr)
            write_folded(str(prefix) + f'.{kind}.folded', hf)
            rep.append(report(hf, a.top, 'MB', scale=1 / 1048576,
                              title=f'{label}: {"peak in-use heap" if kind == "peakheap" else "allocated bytes, whole run"} (go)'))
    text = '\n\n'.join(rep) + '\n'
    Path(str(prefix) + '.report.txt').write_text(text)
    print(text)
    if not a.keep_pdf and pdf.exists():
        pdf.unlink()


def load(a):
    if a.sample or a.folded.endswith('.xml'):
        c = fold_rust(a.folded, a.binary, True) if a.sample else fold_xctrace(a.folded)
        if a.write:
            write_folded(a.write, c)
        return c
    if a.folded.endswith('.traces'):  # `go tool pprof -traces` output
        return fold_pprof_traces(Path(a.folded).read_text())
    return read_folded(a.folded)


def cmd_report(a):
    c = load(a)
    print(report(c, a.top, a.unit, scale=(1 / 1048576 if a.unit == 'MB' else None)))


def cmd_callers(a):
    """Who calls kin function NAME (inclusive samples by caller chain of
    --depth kin frames), and what it calls."""
    c = load(a)
    mp = Mapper()
    total = sum(c.values()) or 1
    up, down, tot = collections.Counter(), collections.Counter(), 0
    for stack, n in c.items():
        names = [mp.map(s)[0] for s in stack]
        if a.name not in names:
            continue
        i = names.index(a.name)
        tot += n
        up[' <- '.join(reversed(names[max(0, i - a.depth):i]))] += n
        down[names[i + 1] if i + 1 < len(names) else '(self)'] += n
    print(f'{a.name}: {100 * tot / total:.1f}% inclusive')
    print('-- callers')
    for k, v in up.most_common(a.top):
        print(f'  {100 * v / total:5.1f}%  {k}')
    print('-- callees')
    for k, v in down.most_common(a.top):
        print(f'  {100 * v / total:5.1f}%  {k}')


def main():
    ap = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    sub = ap.add_subparsers(dest='cmd', required=True)
    b = sub.add_parser('build')
    b.add_argument('--work', required=True)
    b.add_argument('--hosts', default='rust,go')
    r = sub.add_parser('run')
    r.add_argument('--work', required=True)
    r.add_argument('--host', choices=['rust', 'go'], required=True)
    r.add_argument('--input', required=True)
    r.add_argument('--label', required=True)
    r.add_argument('--threads', type=int, default=1)
    r.add_argument('--interval-ms', type=int, default=1)
    r.add_argument('--max-seconds', type=int, default=7200, help='sample duration cap (Rust)')
    r.add_argument('--delay', type=float, default=0, help='Rust: seconds into the render before recording starts (with --window)')
    r.add_argument('--window', action='store_true',
                   help='Rust: record --delay..--delay+--max-seconds only, then stop the render (for the cubic single table)')
    r.add_argument('--go-hz', type=int, default=500)
    r.add_argument('--setting', action='append', default=[], help='NAME=VALUE, a job setting (D1650)')
    r.add_argument('--limit', action='append', default=[], help='NAME=N, a limit beyond nodes/stage-ms (D1650)')
    r.add_argument('--top', type=int, default=30)
    r.add_argument('--no-inline', action='store_true', help='skip the atos -i inline expansion (Rust)')
    r.add_argument('--keep-pdf', action='store_true')
    r.add_argument('--keep-raw', action='store_true', help='keep the .trace and its XML export (Rust, xctrace)')
    r.add_argument('--profiler', choices=['xctrace', 'sample'], default='xctrace',
                   help='Rust: xctrace (Time Profiler, 1 kHz, inlined frames expanded; default) or sample')
    r.add_argument('--measure', action='store_true',
                   help='Rust: first run the render unprofiled through measure.sh (CPU, footprint, instructions)')
    for name in ('report', 'callers'):
        p = sub.add_parser(name)
        p.add_argument('folded', help='a .folded file, an xctrace .tp.xml export, or with --sample a `sample` report')
        p.add_argument('--sample', action='store_true', help='FOLDED is a raw `sample` report (Rust)')
        p.add_argument('--binary', help='with --sample: the profiled binary (its dSYM beside it)')
        p.add_argument('--write', help='with --sample or an .xml: also write the folded stacks here')
        p.add_argument('--top', type=int, default=30)
        p.add_argument('--unit', default='samples')
        if name == 'callers':
            p.add_argument('name', help='a kin function name, e.g. sy-classify')
            p.add_argument('--depth', type=int, default=3)
    a = ap.parse_args()
    {'build': cmd_build, 'run': cmd_run, 'report': cmd_report, 'callers': cmd_callers}[a.cmd](a)


if __name__ == '__main__':
    main()
