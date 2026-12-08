#!/usr/bin/env python3
"""D1496's instrument.py with `pub(crate)` and `name@module` (scratch only).
usage: instrument.py <rustdir> name[@module]...   (writes prof module into port.rs)"""
import re, sys, pathlib
root = pathlib.Path(sys.argv[1]); specs = sys.argv[2:]
done = set()
for f in sorted((root/'nome').glob('*.rs')):
    s = f.read_text(); changed = False
    for i, spec in enumerate(specs):
        n, _, mod = spec.partition('@')
        if mod and f.stem != mod: continue
        m = re.search(r'^(pub(?:\(crate\))? )?fn ' + n + r'\((.*)\) -> (i32) \{$', s, re.M)
        if not m: continue
        params = m.group(2)
        args = []; depth = 0; cur = ''
        for ch in params:
            if ch in '<[(': depth += 1
            if ch in '>])': depth -= 1
            if ch == ',' and depth == 0: args.append(cur); cur = ''
            else: cur += ch
        if cur.strip(): args.append(cur)
        anames = [a.split(':')[0].strip().replace('mut ', '') for a in args]
        clean = ', '.join(a.strip().replace('mut ', '', 1) if a.strip().startswith('mut ') else a.strip() for a in args)
        vis = m.group(1) or ''
        wrapper = (f"{vis}fn {n}({clean}) -> i32 {{ let __g = crate::port::prof_enter({i}); "
                   f"let __r = {n}__inner({', '.join(anames)}); crate::port::prof_exit({i}, __g); __r }}\n"
                   f"fn {n}__inner({params}) -> i32 {{")
        s = s[:m.start()] + wrapper + s[m.end():]
        changed = True; done.add(spec)
    if changed: f.write_text(s)
missing = [n for n in specs if n not in done]
if missing: print('missing', missing, file=sys.stderr)
port = root/'port.rs'
p = port.read_text()
p += '''
// ---- scratch profiling (D1500) ----
pub static PROF_NAMES: &[&str] = &[%s];
static PROF_NS: [std::sync::atomic::AtomicU64; 96] = [const { std::sync::atomic::AtomicU64::new(0) }; 96];
static PROF_N: [std::sync::atomic::AtomicU64; 96] = [const { std::sync::atomic::AtomicU64::new(0) }; 96];
thread_local! { static PROF_DEPTH: std::cell::RefCell<[u32; 96]> = std::cell::RefCell::new([0; 96]); }
extern "C" { fn clock_gettime(clk: i32, tp: *mut [i64;2]) -> i32; }
fn prof_now() -> u64 { let mut t=[0i64;2]; unsafe{ clock_gettime(16, &mut t);} (t[0] as u64)*1_000_000_000 + t[1] as u64 }
pub fn prof_enter(i: usize) -> u64 { let d = PROF_DEPTH.with(|d| { let mut d = d.borrow_mut(); d[i] += 1; d[i] }); if d == 1 { prof_now() } else { 0 } }
pub fn prof_exit(i: usize, t0: u64) { let d = PROF_DEPTH.with(|d| { let mut d = d.borrow_mut(); d[i] -= 1; d[i] }); PROF_N[i].fetch_add(1, std::sync::atomic::Ordering::Relaxed); if d == 0 { PROF_NS[i].fetch_add(prof_now() - t0, std::sync::atomic::Ordering::Relaxed); } }
pub fn prof_dump() -> String { let mut s = String::new(); for (i, n) in PROF_NAMES.iter().enumerate() { let ns = PROF_NS[i].swap(0, std::sync::atomic::Ordering::Relaxed); let c = PROF_N[i].swap(0, std::sync::atomic::Ordering::Relaxed); s += &format!("  {:<32} {:>8.3} s {:>9} calls\\n", n, ns as f64 * 1e-9, c); } s }
''' % ', '.join('"%s"' % n for n in specs)
port.write_text(p)
