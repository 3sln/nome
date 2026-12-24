import sys
# census.py TREE: per-field census of the layout model (69 cells a box), the facts (18)
# and the texts (12) at points of pj_run, plus per-field read/write counts on the model.
T = sys.argv[1]
p = T + '/port.rs'
s = open(p).read()
s = s.replace('''pub fn cells_at(c: &Cells, i: i32) -> i32 {
    c.v[i as usize]
}''', '''pub fn cells_at(c: &Cells, i: i32) -> i32 {
    if (c as *const Cells as usize) == census::ADDR.load(std::sync::atomic::Ordering::Relaxed) {
        let u = i as usize;
        if u < census::LIM.load(std::sync::atomic::Ordering::Relaxed) { census::R[u % 28].fetch_add(1, std::sync::atomic::Ordering::Relaxed); }
    }
    c.v[i as usize]
}''')
s = s.replace('''pub fn cells_set(c: &mut Cells, i: i32, v: i32) {
    c.v[i as usize] = v;
}''', '''pub fn cells_set(c: &mut Cells, i: i32, v: i32) {
    if (c as *const Cells as usize) == census::ADDR.load(std::sync::atomic::Ordering::Relaxed) {
        let u = i as usize;
        if u < census::LIM.load(std::sync::atomic::Ordering::Relaxed) {
            census::W[u % 28].fetch_add(1, std::sync::atomic::Ordering::Relaxed);
            if c.v[u] != v { census::WC[u % 28].fetch_add(1, std::sync::atomic::Ordering::Relaxed); }
        }
    }
    c.v[i as usize] = v;
}''')
assert 'census::R' in s and 'census::WC' in s
s += r'''
pub mod census {
    use std::sync::atomic::{AtomicUsize, AtomicU64, Ordering};
    pub static ADDR: AtomicUsize = AtomicUsize::new(0);
    pub static LIM: AtomicUsize = AtomicUsize::new(0);
    #[allow(clippy::declare_interior_mutable_const)]
    const Z: AtomicU64 = AtomicU64::new(0);
    pub static R: [AtomicU64; 28] = [Z; 28];
    pub static W: [AtomicU64; 28] = [Z; 28];
    pub static WC: [AtomicU64; 28] = [Z; 28];
    pub fn register(m: &super::Cells, nb: i32) {
        ADDR.store(m as *const super::Cells as usize, Ordering::Relaxed);
        LIM.store(nb as usize * 28, Ordering::Relaxed);
    }
    fn table(tag: &str, what: &str, c: &super::Cells, stride: usize, nb: usize, dflt: Option<&[i32]>, rw: bool) {
        let rows = std::cmp::min(nb, c.v.len() / stride);
        eprintln!("census {} {} rows {} len {} stride {}", tag, what, rows, c.v.len(), stride);
        for f in 0..stride {
            let mut h: std::collections::HashMap<i32, u64> = std::collections::HashMap::new();
            for b in 0..rows { *h.entry(c.v[b * stride + f]).or_insert(0) += 1; }
            let (mv, mc) = h.iter().fold((0i32, 0u64), |a, (k, v)| if *v > a.1 || (*v == a.1 && *k < a.0) { (*k, *v) } else { a });
            let d = dflt.map(|d| d[f]).unwrap_or(mv);
            let nd = rows as u64 - h.get(&d).cloned().unwrap_or(0);
            let (r, w, wc) = if rw { (R[f].load(Ordering::Relaxed), W[f].load(Ordering::Relaxed), WC[f].load(Ordering::Relaxed)) } else { (0, 0, 0) };
            eprintln!("census {} {} f {} default {} nondefault {} mode {} modecount {} distinct {} reads {} writes {} changes {}",
                tag, what, f, d, nd, mv, mc, h.len(), r, w, wc);
        }
    }
    pub struct Guard(pub *const super::Cells, pub *const super::Cells, pub *const super::Cells, pub i32);
    impl Drop for Guard {
        fn drop(&mut self) { unsafe { dump("run-end", &*self.0, &*self.1, &*self.2, self.3); } }
    }
    pub fn dump(tag: &str, model: &super::Cells, facts: &super::Cells, texts: &super::Cells, nb: i32) {
        let mut d = super::Cells::new();
        crate::nome::blocklayout::bm_push_bounded(&mut d, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, crate::nome::sizing::sz_no_max());
        let dv: Vec<i32> = (0..28).map(|i| d.v[i]).collect();
        eprintln!("census {} boxes {} modellen {}", tag, nb, model.v.len());
        table(tag, "model", model, 28, nb as usize, Some(&dv), true);
        table(tag, "facts", facts, 18, nb as usize, None, false);
        table(tag, "texts", texts, 12, nb as usize, None, false);
    }
}
'''
open(p, 'w').write(s)

p = T + '/nome/projloop.rs'
s = open(p).read()
a = s.index('pub(crate) fn pj_run(')
j = s.index('{\n', a) + 2
s = s[:j] + '    crate::port::census::register(&*model, crate::nome::boxtree::bx_count(boxes));\n    crate::port::census::dump("pj-entry", &*model, &*facts, &*texts, crate::nome::boxtree::bx_count(boxes));\n    let _cen_guard = crate::port::census::Guard(&*model as *const crate::port::Cells, &*facts as *const crate::port::Cells, &*texts as *const crate::port::Cells, crate::nome::boxtree::bx_count(boxes));\n' + s[j:]


def before(anchor, tag, nth=0):
    global s
    i = s.index('pub(crate) fn pj_run(')
    for _ in range(nth + 1):
        i = s.index(anchor, i + 1)
    k = s.rindex('\n', 0, i) + 1
    s = s[:k] + '    crate::port::census::dump("%s", &*model, &*facts, &*texts, crate::nome::boxtree::bx_count(boxes));\n' % tag + s[k:]


before('    rd_bands_begin(hist, hix);', 'prelude-end')
before('    rd_placements_in(frags, links, pagefrags, psizes, model, facts, inline, next_room, placed);', 'loop-end')
open(p, 'w').write(s)
print('census patched')
