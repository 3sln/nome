#!/usr/bin/env python3
"""D1710 html-video spike: time evaluated OUTSIDE the engine.

Simulates what a `time` setting would do inside nome: every animated value is
evaluated at t = N / fps by this script (keyframes + CSS cubic-bezier easing),
written as static CSS, and the nome CLI renders the frames to PNG. ffmpeg (if
on PATH) assembles GIF, APNG and MP4. No engine change.

    video_poc.py --nome PATH --out DIR [--res 480,720,1080] [--fps 30] [--seconds 2]

Two ways to hand frames to nome:
  docs   one HTML document a frame, one CLI process a frame
  pages  chunk documents whose page N is frame N (paged media as frames):
         serial, --threads T per chunk, and P chunk processes at once
Prints one JSON line a measurement. Big outputs stay in DIR; delete them.
"""
import argparse, hashlib, json, shutil, subprocess, sys, time
from concurrent.futures import ThreadPoolExecutor
from pathlib import Path

RES = {'480': (854, 480), '720': (1280, 720), '1080': (1920, 1080)}


def bezier(x1, y1, x2, y2):
    """CSS <cubic-bezier-easing-function>: solve x(s) = p by bisection."""
    def f(p):
        if p <= 0 or p >= 1: return max(0.0, min(1.0, p))
        lo, hi = 0.0, 1.0
        for _ in range(40):
            s = (lo + hi) / 2
            x = 3 * (1 - s) ** 2 * s * x1 + 3 * (1 - s) * s * s * x2 + s ** 3
            lo, hi = (s, hi) if x < p else (lo, s)
        s = (lo + hi) / 2
        return 3 * (1 - s) ** 2 * s * y1 + 3 * (1 - s) * s * s * y2 + s ** 3
    return f


EASE_OUT = bezier(0, 0, 0.58, 1)
EASE_IN_OUT = bezier(0.42, 0, 0.58, 1)
BACK_OUT = bezier(0.34, 1.56, 0.64, 1)


def anim(t, delay, dur, a, b, ease=EASE_OUT):
    """animation-delay / duration / fill-mode: both, evaluated at t (seconds)."""
    p = (t - delay) / dur
    return a + (b - a) * ease(min(1.0, max(0.0, p)))


DATA = [('Mon', 42), ('Tue', 67), ('Wed', 55), ('Thu', 88), ('Fri', 73), ('Sat', 31), ('Sun', 49)]


def frame_body(t, w, h):
    s = h / 720  # every length scales with the frame height
    title_x = anim(t, 0.0, 0.6, -60, 0)
    title_o = anim(t, 0.0, 0.6, 0, 1)
    bars = []
    for i, (day, v) in enumerate(DATA):
        bh = anim(t, 0.3 + 0.12 * i, 0.7, 0, v, BACK_OUT)
        bars.append(f'<div class="bar"><div class="fill" style="height:{bh * 3.6 * s:.2f}px"></div>'
                    f'<div class="lab">{day}</div></div>')
    total = round(anim(t, 0.3, 1.5, 0, sum(v for _, v in DATA), EASE_IN_OUT))
    ring = anim(t, 0.4, 1.4, 0, 0.82, EASE_IN_OUT)
    circ = 2 * 3.14159265 * 60
    lt_w = anim(t, 1.0, 0.5, 0, 520 * s)
    lt_o = anim(t, 1.2, 0.4, 0, 1)
    return f'''<section class="frame">
<h1 style="transform:translateX({title_x * s:.2f}px);opacity:{title_o:.4f}">Weekly signups</h1>
<div class="chart">{''.join(bars)}</div>
<div class="kpi"><svg width="{160 * s:.1f}" height="{160 * s:.1f}" viewBox="0 0 160 160">
<circle cx="80" cy="80" r="60" fill="none" stroke="#2a3550" stroke-width="16"/>
<circle cx="80" cy="80" r="60" fill="none" stroke="#5fd3a6" stroke-width="16" stroke-linecap="round"
 stroke-dasharray="{circ * ring:.2f} {circ:.2f}" transform="rotate(-90 80 80)"/></svg>
<div class="num">{total:,}</div><div class="cap">total this week</div></div>
<div class="lower" style="width:{lt_w:.2f}px;opacity:{lt_o:.4f}"><b>Ada Example</b> &middot; Head of Growth</div>
</section>'''


def css(w, h):
    s = h / 720
    return f'''@page {{ size: {w}px {h}px; margin: 0 }}
html, body {{ margin: 0 }}
body {{ font-family: sans-serif; color: #e8ecf6 }}
.frame {{ position: relative; width: {w}px; height: {h}px; overflow: hidden; break-after: page;
  background: linear-gradient(135deg, #10172a, #1d2b4f) }}
h1 {{ position: absolute; left: {60 * s:.1f}px; top: {40 * s:.1f}px; margin: 0; font-size: {54 * s:.1f}px }}
.chart {{ position: absolute; left: {60 * s:.1f}px; bottom: {150 * s:.1f}px; height: {360 * s:.1f}px;
  display: flex; align-items: flex-end; gap: {18 * s:.1f}px }}
.bar {{ display: flex; flex-direction: column; align-items: center; justify-content: flex-end; height: 100%;
  width: {64 * s:.1f}px }}
.fill {{ width: 100%; background: linear-gradient(#7aa8ff, #4a6fd8); border-radius: {8 * s:.1f}px {8 * s:.1f}px 0 0 }}
.lab {{ font-size: {18 * s:.1f}px; margin-top: {8 * s:.1f}px; color: #9fb0d6 }}
.kpi {{ position: absolute; right: {80 * s:.1f}px; top: {170 * s:.1f}px; width: {260 * s:.1f}px; text-align: center }}
.num {{ font-size: {64 * s:.1f}px; font-weight: bold; margin-top: {10 * s:.1f}px }}
.cap {{ font-size: {20 * s:.1f}px; color: #9fb0d6 }}
.lower {{ position: absolute; left: 0; bottom: {50 * s:.1f}px; height: {64 * s:.1f}px; overflow: hidden;
  white-space: nowrap; background: #f2b134; color: #10172a; font-size: {26 * s:.1f}px;
  line-height: {64 * s:.1f}px; padding-left: {60 * s:.1f}px; box-sizing: border-box }}
'''


def doc(frames_html, w, h):
    return f'<!doctype html><html lang="en"><head><meta charset="utf-8"><title>frame</title><style>{css(w, h)}</style></head><body>{"".join(frames_html)}</body></html>'


def run(cmd):
    t0 = time.perf_counter()
    r = subprocess.run(cmd, capture_output=True, text=True)
    if r.returncode: sys.exit(f'{cmd}: {r.stderr[-2000:]}')
    return time.perf_counter() - t0


def digest(paths):
    h = hashlib.sha256()
    for p in paths: h.update(Path(p).read_bytes())
    return h.hexdigest()[:16]


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument('--nome', required=True)
    ap.add_argument('--out', required=True)
    ap.add_argument('--res', default='480,720,1080')
    ap.add_argument('--fps', type=int, default=30)
    ap.add_argument('--seconds', type=float, default=2.0)
    ap.add_argument('--threads', type=int, default=8)
    ap.add_argument('--chunk', type=int, default=10, help='frames a chunk document')
    ap.add_argument('--procs', type=int, default=4, help='chunk documents rendered at once')
    ap.add_argument('--docs-frames', type=int, default=12, help='frames timed in docs mode (one process each)')
    a = ap.parse_args()
    out = Path(a.out); out.mkdir(parents=True, exist_ok=True)
    n = round(a.fps * a.seconds)
    ffmpeg = shutil.which('ffmpeg')
    for key in a.res.split(','):
        w, h = RES[key]
        d = out / key
        if d.exists(): shutil.rmtree(d)
        (d / 'docs').mkdir(parents=True); (d / 'pages').mkdir()
        bodies = [frame_body(i / a.fps, w, h) for i in range(n)]
        base = [a.nome, '--setting', 'output-format=png', '--setting', 'raster-dpi=96']
        # docs: one process a frame (spread over the clip)
        step = max(1, n // a.docs_frames)
        picks = list(range(0, n, step))[:a.docs_frames]
        secs = 0.0
        for i in picks:
            src = d / 'docs' / f'f{i:04d}.html'
            src.write_text(doc([bodies[i]], w, h))
            # one 1080p frame of this scene alone passes the default pixels-total (see 2.6)
            secs += run([*base[:1], str(src), '-o', str(d / 'docs' / f'f{i:04d}.png'), *base[1:],
                         '--limit', 'pixels-total=2147483647'])
        print(json.dumps({'res': key, 'mode': 'docs', 'frames': len(picks), 'ms_per_frame': round(1000 * secs / len(picks), 1)}))
        # pages: page N of a chunk document = frame N. Chunks, because
        # `pixels-total` is charged per document and every vector op clears a
        # full-frame plane (~58 Mpx a 480p frame here; 60 frames overflow i32).
        chunks = [list(range(i, min(n, i + a.chunk))) for i in range(0, n, a.chunk)]
        srcs = []
        for c, idx in enumerate(chunks):
            src = d / 'pages' / f'chunk{c:03d}.html'
            src.write_text(doc([bodies[i] for i in idx], w, h)); srcs.append(src)
        lim = ['--limit', 'pixels-total=2147483647']
        def chunk_cmd(c, pd, th):
            return [a.nome, str(srcs[c]), '-o', str(pd / f'c{c:03d}.png'), *base[1:], '--threads', str(th), *lim]
        def frames_of(pd):  # c007-3.png -> frame 7*chunk + 2 (a 1-page chunk is c007.png)
            got = {}
            for q in pd.glob('c*.png'):
                stem = q.stem[1:]
                c, k = (stem.split('-') + ['1'])[:2]
                got[int(c) * a.chunk + int(k) - 1] = q
            return [got[i] for i in sorted(got)]
        digests = {}
        variants = [('serial', 0, 1), (f'threads{a.threads}', a.threads, 1), (f'procs{a.procs}', 0, a.procs)]
        for name, th, procs in variants:
            pd = d / 'pages' / name; pd.mkdir()
            t0 = time.perf_counter()
            with ThreadPoolExecutor(procs) as ex:
                list(ex.map(lambda c: run(chunk_cmd(c, pd, th)), range(len(chunks))))
            secs = time.perf_counter() - t0
            pngs = frames_of(pd)
            digests[name] = digest(pngs)
            print(json.dumps({'res': key, 'mode': 'pages', 'variant': name, 'frames': len(pngs), 'chunk': a.chunk,
                              'ms_per_frame': round(1000 * secs / len(pngs), 1), 'total_s': round(secs, 2),
                              'png_bytes_avg': sum(q.stat().st_size for q in pngs) // len(pngs), 'digest': digests[name]}))
        # the same chunks as PDF: what the engine costs without the rasterizer
        pdfd = d / 'pages' / 'pdf'; pdfd.mkdir()
        secs = sum(run([a.nome, str(srcs[c]), '-o', str(pdfd / f'c{c:03d}.pdf')]) for c in range(len(chunks)))
        print(json.dumps({'res': key, 'mode': 'pages-pdf', 'frames': n, 'ms_per_frame': round(1000 * secs / n, 1)}))
        serial = frames_of(d / 'pages' / 'serial')
        same = all(Path(d / 'docs' / f'f{i:04d}.png').read_bytes() == serial[i].read_bytes() for i in picks)
        print(json.dumps({'res': key, 'variants_identical': len(set(digests.values())) == 1, 'docs_equal_pages': same}))
        frames_dir = d / 'frames'; frames_dir.mkdir()
        for i, q in enumerate(serial): shutil.copy(q, frames_dir / f'frame-{i + 1}.png')
        if not ffmpeg: continue
        pat = str(d / 'frames' / 'frame-%d.png')
        enc = {
            'gif': [ffmpeg, '-y', '-v', 'error', '-framerate', str(a.fps), '-start_number', '1', '-i', pat, '-vf',
                    f'fps=15,scale={min(w, 480)}:-1:flags=lanczos,split[a][b];[a]palettegen[p];[b][p]paletteuse', str(d / 'clip.gif')],
            'apng': [ffmpeg, '-y', '-v', 'error', '-framerate', str(a.fps), '-start_number', '1', '-i', pat, '-plays', '0', '-f', 'apng', str(d / 'clip.apng')],
            'mp4': [ffmpeg, '-y', '-v', 'error', '-framerate', str(a.fps), '-start_number', '1', '-i', pat, '-c:v', 'libx264',
                    '-pix_fmt', 'yuv420p', '-crf', '20', '-preset', 'medium', str(d / 'clip.mp4')],
        }
        for name, cmd in enc.items():
            secs = run(cmd)
            f = d / ('clip.' + name)
            print(json.dumps({'res': key, 'encode': name, 'frames': n, 'seconds': round(secs, 2), 'bytes': f.stat().st_size}))


if __name__ == '__main__':
    main()
