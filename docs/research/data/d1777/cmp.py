#!/usr/bin/env python3
"""cmp.py label=dir[,label=dir] fixture-name...: Chrome (cached in chrome/) beside
each nome driver; marks a driver line '=' where it equals Chrome, '!' where not."""
import os, sys, subprocess, importlib.util
here = os.path.dirname(os.path.abspath(__file__))
spec = importlib.util.spec_from_file_location('boxes', here + '/boxes.py')
b = importlib.util.module_from_spec(spec); spec.loader.exec_module(b)
tmp = here + '/tmp/'
os.makedirs(here + '/chrome', exist_ok=True)
CHROME = "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome"
drivers = sys.argv[1].split(',')
for name in sys.argv[2:]:
    fx = here + '/fx/' + name + '.html'
    cache = here + '/chrome/' + name + '.txt'
    if not os.path.exists(cache) or os.path.getmtime(cache) < os.path.getmtime(fx):
        pdf = tmp + 'chrome-%d.pdf' % os.getpid()
        subprocess.run([CHROME, '--headless=new', '--disable-gpu', '--allow-file-access-from-files',
                        '--no-pdf-header-footer', '--virtual-time-budget=3000', '--print-to-pdf=' + pdf,
                        'file://' + fx], capture_output=True, timeout=90)
        open(cache, 'w').write(b.pages_of(pdf))
    ch = open(cache).read()
    print(name)
    print('  chrome   ', ch)
    for arg in drivers:
        label, d = arg.split('=')
        r = subprocess.run([d + '/driver-go', '--stage=render', '--base=file://' + os.path.dirname(fx) + '/',
                            '--root=' + os.path.dirname(fx), fx], capture_output=True)
        cells = r.stdout.split()
        if not cells:
            print('  ', label, 'ERROR', r.stderr[:300]); continue
        p = tmp + label + '-%d.pdf' % os.getpid(); open(p, 'wb').write(bytes(map(int, cells[1:])))
        got = b.pages_of(p)
        print('  %s %-7s' % ('=' if got == ch else '!', label), got)
