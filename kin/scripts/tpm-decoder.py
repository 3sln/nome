#!/usr/bin/env python3
"""VT6: the test-pattern media (test/vt/media-*/*.tpm) as a `--decoder
exec:[...]` program -- the CLI's exec contract (host/cli/src/decoder.rs),
speaking for the drivers' test decoder (driver.go's testDecoder), pixel for
pixel, integer math only. Standard library only, so `bb cli` checks the
contract with no codec installed.

    python3 tpm-decoder.py {input}             the contract
    python3 tpm-decoder.py {input} error       answers every frame `error`
    python3 tpm-decoder.py {input} exit3       exits 3 at close
"""
import sys


def ratio(t):
    t = t[:-1] if t.endswith('s') else t
    if '/' in t:
        n, d = t.split('/')
        return int(n), int(d)
    whole, _, frac = t.partition('.')
    return int((whole or '0') + frac), 10 ** len(frac)


def main():
    path, mode = sys.argv[1], (sys.argv[2] if len(sys.argv) > 2 else '')
    lines = open(path, 'rb').read().decode().split('\n')
    if not lines or lines[0].strip() != 'nome-test-media 1':
        sys.stderr.write(f'{path} is not test media\n'); sys.exit(1)
    w = h = frames = 0; fn, fd = 10, 1; audio = False; fail_frame = -1
    for l in lines[1:]:
        f = l.split()
        if len(f) < 2: continue
        if f[0] == 'size':
            a, _, b = f[1].partition('x'); w, h = int(a or 0), int(b or 0)
        elif f[0] == 'fps':
            a, _, b = f[1].partition('/'); fn, fd = int(a), int(b) if b else 1
        elif f[0] == 'frames': frames = int(f[1])
        elif f[0] == 'audio': audio = f[1] == '1'
        elif f[0] == 'fail' and f[1] == 'frame' and len(f) > 2: fail_frame = int(f[2])
        elif f[0] == 'fail' and f[1] == 'open':
            sys.stderr.write('the test media says it cannot be opened\n'); sys.exit(1)
    out = sys.stdout.buffer
    out.write(f'nome-media 1 duration={frames * fd}/{fn}s width={w} height={h} fps={fn}/{fd} audio={int(audio)}\n'.encode())
    out.flush()
    for line in sys.stdin.buffer:
        word = line.decode().split()
        if not word: continue
        if word[0] != 'frame' or len(word) != 4:
            out.write(b'error not a frame request\n'); out.flush(); continue
        if mode == 'error':
            out.write(b'error the test decoder was told to fail\n'); out.flush(); continue
        tn, td = ratio(word[1])
        n = min(max(tn * fn // (td * fd), 0), frames - 1)
        if 0 <= fail_frame <= n:
            out.write(f'error the test media says frame {n} cannot be decoded\n'.encode()); out.flush(); continue
        aw, ah = int(word[2]), int(word[3])
        if aw <= 0 or ah <= 0: aw, ah = w, h
        bar, barw = n * w // frames, max(w // 16, 1)
        red = n * 37 % 256
        px = bytearray(aw * ah * 4)
        for y in range(ah):
            Y = y * h // ah
            blue = Y * 255 // max(h - 1, 1)
            for x in range(aw):
                X = x * w // aw
                i = (y * aw + x) * 4
                px[i:i + 4] = b'\xff\xff\xff\xff' if bar <= X < bar + barw else bytes((red, X * 255 // max(w - 1, 1), blue, 255))
        out.write(f'ok {n * fd}/{fn}s {aw} {ah}\n'.encode()); out.write(px); out.flush()
    sys.exit(3 if mode == 'exit3' else 0)


main()
