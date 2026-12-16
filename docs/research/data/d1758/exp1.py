import sys
# exp1.py TREE: D1758 experiment on a generated Rust tree -- releases after the
# loop, trims of outputs and inputs, exact paint-row reservations.
T = sys.argv[1]
OPTS = set(sys.argv[2].split(',')) if len(sys.argv) > 2 else {'all'}
def on(k): return 'all' in OPTS or k in OPTS

p = T + '/port.rs'
s = open(p).read()
s += '''
pub fn cells_trim(c: &mut Cells) { c.v.shrink_to_fit(); }
pub fn cells_reserve(c: &mut Cells, n: i32) {
    let n = n.max(0) as usize;
    if c.v.len() + n > c.v.capacity() { c.v.reserve_exact(c.v.len() + n - c.v.len()); }
}
'''
if on('rowsexact'):
    s = s.replace('''    for o in outs {
        let o = o.into_inner().unwrap_or_else(|p| p.into_inner());
        rspans.v.push(recs.v.len() as i32);''', '''    let outs: Vec<Vec<i32>> = outs.into_iter().map(|o| o.into_inner().unwrap_or_else(|p| p.into_inner())).collect();
    let total: usize = outs.iter().map(|o| o.len()).sum();
    recs.v.reserve_exact(total);
    for o in outs {
        rspans.v.push(recs.v.len() as i32);''', 1)
open(p, 'w').write(s)

def edit(path, old, new, count=1):
    s = open(path).read()
    if old not in s:
        raise SystemExit('missing anchor in %s: %s' % (path, old[:80]))
    s = s.replace(old, new, count)
    open(path, 'w').write(s)

P = T + '/nome/projloop.rs'
REL = ['model', 'facts', 'history', 'rwindows', 'rplaced', 'state', 'tmemo', 'hvals', 'hkeys', 'links',
       'results', 'struts', 'kidbuf', 'cands', 'tokens', 'intr', 'heights', 'lines', 'atomics', 'flts',
       'bands', 'tbands', 'tread', 'next', 'hist', 'hix', 'pins', 'shcache', 'round_intr', 'intr_parents',
       'intr_dirty', 'track_intr', 'praw', 'origins', 'cuts', 'frame_cycles', 'pages', 'psizes',
       'relpct', 'rel', 'posn', 'fixed', 'abs', 'gridcols', 'pinsets', 'tcover', 'tranges', 'tff', 'tfnm',
       'tftx', 'tpd', 'twc', 'pbudget', 'noteout', 'layout_work', 'changed_paragraphs']
if on('release'):
    s = open(P).read()
    a = s.index('pub(crate) fn pj_run(')
    anchor = '    fpd_frame_view(geo, pframes, pview);'
    i = s.index(anchor, a); i = s.index(anchor, i + 1)
    j = s.rindex('\n', 0, i) + 1
    s = s[:j] + ''.join('    crate::port::cells_release(%s);\n' % n for n in REL) + s[j:]
    open(P, 'w').write(s)
if on('trimout'):
    s = open(P).read()
    a = s.index('pub(crate) fn pj_run(')
    i = s.index('    return crate::port::cells_len(pagefrags);', a)
    s = s[:i] + ''.join('    crate::port::cells_trim(%s);\n' % n for n in ['runs', 'frags', 'texts', 'placed', 'windows', 'out', 'geo', 'uni']) + s[i:]
    open(P, 'w').write(s)
if on('trimin'):
    s = open(P).read()
    a = s.index('pub(crate) fn pj_run(')
    i = s.index('    let links: &mut crate::port::Cells', a)
    s = s[:i] + ''.join('    crate::port::cells_trim(%s);\n' % n for n in ['boxes', 'kids', 'nodes', 'attrs', 'text', 'rows', 'sizes', 'lens', 'wmd', 'imgs', 'facts', 'style', 'sindex']) + s[i:]
    open(P, 'w').write(s)
if on('rowsres'):
    edit(T + '/nome/paintfill.rs', '''    crate::port::cells_drop(radii, 0);
    // D1750''', '''    crate::port::cells_drop(radii, 0);
    crate::port::cells_reserve(colours, n * 8);
    crate::port::cells_reserve(borders, n * 20);
    crate::port::cells_reserve(radii, n * 16);
    // D1750''')
if on('trimpaint'):
    edit(T + '/nome/emitloop.rs', '''    db_resolved_edges(frags, colours);''', '''    db_resolved_edges(frags, colours);
    crate::port::cells_trim(steps); crate::port::cells_trim(colours); crate::port::cells_trim(borders);
    crate::port::cells_trim(radii); crate::port::cells_trim(lattice); crate::port::cells_trim(index);''')
if on('trimdoc'):
    edit(T + '/nome_api.rs', '''        d.box_tree(self);
        if d.render_owned { d.release_cascade(); }''', '''        d.box_tree(self);
        if d.render_owned { d.release_cascade(); }
        for c in d.ut_share.iter_mut() { crate::port::cells_trim(c); }
        for c in d.cw.iter_mut() { crate::port::cells_trim(c); }
        if let Some(c) = d.disp.as_mut() { crate::port::cells_trim(c); }
        crate::port::cells_trim(&mut d.ut_rows); crate::port::cells_trim(&mut d.nodes); crate::port::cells_trim(&mut d.style);
        crate::port::cells_trim(&mut d.style_index); crate::port::cells_trim(&mut d.text); crate::port::cells_trim(&mut d.attrs);
        crate::port::cells_trim(&mut d.slot_of); crate::port::cells_trim(&mut d.ut_lens); crate::port::cells_trim(&mut d.ut_sizes);
        if let Some(b) = d.boxes.as_mut() { crate::port::cells_trim(&mut b.0); crate::port::cells_trim(&mut b.1); }''')
print('exp1', sorted(OPTS))
# opt-in extras (not in 'all')
def opt(k): return k in OPTS
if opt('grow'):
    edit(T + '/port.rs', '''        let want = (len + n).max(cap.saturating_mul(2)).max(8).min(ARENA_CEILING);''',
         '''        let step = if cap >= (1 << 20) { cap + cap / 4 } else { cap.saturating_mul(2) };
        let want = (len + n).max(step).max(8).min(ARENA_CEILING);''')
if opt('trimloop'):
    s = open(P).read()
    a = s.index('pub(crate) fn pj_run(')
    i = s.index('    crate::port::cells_drop(placed, 0);', a)
    s = s[:i] + ''.join('    crate::port::cells_trim(%s);\n' % n for n in ['runs', 'texts', 'frags', 'uni']) + s[i:]
    open(P, 'w').write(s)
if opt('trimmodel'):
    s = open(P).read()
    a = s.index('pub(crate) fn pj_run(')
    i = s.index('    let links: &mut crate::port::Cells', a)
    s = s[:i] + '    crate::port::cells_trim(model);\n' + s[i:]
    open(P, 'w').write(s)
print('extras', sorted(OPTS))
