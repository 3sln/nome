import re, sys
# inventory.py TREE: D1758's rinv.py with D1866's anchors: a phase mark and an
# arena inventory (capacity, length of every function-scope Cells/Bytes).
T = sys.argv[1]
p = T + '/port.rs'
s = open(p).read()
s += '\npub fn cells_cap(c: &Cells) -> (usize, usize) { (c.v.capacity() * 4, c.v.len() * 4) }\n'
open(p, 'w').write(s)
INV = '''
    pub fn inv(tag: &str, xs: &[(&str, (usize, usize))]) {
        mark(tag);
        let live = LIVE.load(Ordering::Relaxed) as f64 / 1048576.0;
        let mut v: Vec<(&str, (usize, usize))> = xs.iter().cloned().filter(|x| x.1.0 >= 1 << 20).collect();
        v.sort_by(|a, b| b.1.0.cmp(&a.1.0));
        let tot: usize = xs.iter().map(|x| x.1.0).sum();
        let totl: usize = xs.iter().map(|x| x.1.1).sum();
        eprintln!("inv {} live {:.1} scoped {:.1} used {:.1}", tag, live, tot as f64 / 1048576.0, totl as f64 / 1048576.0);
        for (n, c) in v { eprintln!("inv {} {} {:.1} {:.1}", tag, n, c.0 as f64 / 1048576.0, c.1 as f64 / 1048576.0); }
    }
'''
p = T + '/main.rs'
s = open(p).read()
s = s.replace('    pub fn install() {', INV + '    pub fn install() {', 1)
open(p, 'w').write(s)

def inventory(path, fn_head, anchors, extra=''):
    s = open(path).read()
    a = s.index(fn_head)
    sig_end = s.index('{\n', a)
    sig = s[a:sig_end]
    names = []
    for m in re.finditer(r'(?:mut )?([a-z_0-9]+): &mut crate::port::Cells', sig):
        names.append((m.group(1), 'c'))
    for m in re.finditer(r'(?:mut )?([a-z_0-9]+): &mut Vec<u8>', sig):
        names.append((m.group(1), 'b'))
    end = s.index('\n}\n', sig_end)
    body = s[sig_end:end]
    lets = []
    for m in re.finditer(r'\n    let (?:mut )?([a-z_0-9]+): &mut (crate::port::Cells|Vec<u8>) = ', body):
        lets.append((sig_end + m.start(), m.group(1), 'c' if 'Cells' in m.group(2) else 'b'))
    out = s
    places = []
    for tag, anchor, nth in anchors:
        i = sig_end
        ok = True
        for _ in range(nth + 1):
            i = out.find(anchor, i + 1)
            if i < 0 or i > end: ok = False; break
        if not ok: print('MISSING anchor', tag); continue
        places.append((i, tag))
    places.sort(reverse=True)
    for i, tag in places:
        j = out.rindex('\n', 0, i) + 1
        vis = names + [(n, k) for (off, n, k) in lets if off + 1 < i]
        seen = set(); items = []
        for n, k in vis:
            if n in seen: continue
            seen.add(n)
            if k == 'c': items.append('("%s", crate::port::cells_cap(&*%s))' % (n, n))
            else: items.append('("%s", (%s.capacity(), %s.len()))' % (n, n, n))
        line = '    crate::peak_alloc::inv("%s", &[%s]);\n' % (tag, ', '.join(items))
        out = out[:j] + line + out[j:]
    open(path, 'w').write(out)

inventory(T + '/nome/projloop.rs', 'pub(crate) fn pj_run(', [
    ('pj-entry', '    let links: &mut crate::port::Cells', 0),
    ('prelude-end', '    rd_bands_begin(hist, hix);', 0),
    ('loop-end', '    if pack_text == 1 {', 0),
    ('before-mg', 'fpd_frame_view(geo, pframes, pview);', 1),
    ('before-clusters', '    tp_plain_clusters(texts, runs, uni, bx_count(boxes));', 0),
])
inventory(T + '/nome/emitloop.rs', 'pub fn ep_tagged_paint_inputs(', [
    ('ep-box-rows-before', '    pf_box_rows(boxes, nodes, t, rows', 0),
    ('ep-box-rows-after', '    let nb: i32 = pa_count(order);', 0),
])
inventory(T + '/nome/emitloop.rs', 'pub fn ep_table_paint_inputs(', [
    ('ep-tp-before', '    let clipped: &mut crate::port::Cells', 0),
    ('ep-tp-after', '    db_resolved_edges(frags, colours);', 0),
])
inventory(T + '/nome/emitloop.rs', 'pub fn ep_pages_file(', [
    ('ep-pages-file', '    let whole: &mut crate::port::Cells', 0),
    ('ep-pages-flushed', '    if svg == 1 {\n        si_drop_unused', 0),
    ('ep-pages-end', '    ep_group_keeps(pairs, nfaces, keeps, kspan);\n    return pages;', 0),
])
p = T + '/nome_api.rs'
s = open(p).read()
cells = ['ut_rows','ut_seen','profiles','ut_sizes','ut_lens','vp','grid_names','grid_text','nodes','attrs','text','slot_of','xr','lazy_marks','box_marks','host_sums','block_marks','memo','was','gen_st','style','style_index','pimg','gcx','link_rows','auto_block','cq','cnames','ctext','pcseen']
items = ['("%s", crate::port::cells_cap(&d.%s))' % (c, c) for c in cells]
items += ['("ut_share%d", crate::port::cells_cap(&d.ut_share[%d]))' % (i, i) for i in range(5)]
items += ['("ut_text", (d.ut_text.capacity(), d.ut_text.len()))', '("cdt", (d.cdt.capacity(), d.cdt.len()))']
items += ['("disp", d.disp.as_ref().map(|c| crate::port::cells_cap(c)).unwrap_or((0,0)))']
items += ['("pgen", d.pgen.as_ref().map(|c| crate::port::cells_cap(c)).unwrap_or((0,0)))']
items += ['("sheets*", d.sheets.iter().chain(d.inline.iter()).fold((0,0), |a, x| { let c = crate::port::cells_cap(&x.rules); let e = crate::port::cells_cap(&x.decls); (a.0 + c.0 + e.0 + x.src.capacity(), a.1 + c.1 + e.1 + x.src.len()) }))']
cwitems = ['("cw%d", crate::port::cells_cap(&d.cw[%d]))' % (i, i) for i in range(11)]
bitems = ['("boxes.b", d.boxes.as_ref().map(|c| crate::port::cells_cap(&c.0)).unwrap_or((0,0)))', '("boxes.k", d.boxes.as_ref().map(|c| crate::port::cells_cap(&c.1)).unwrap_or((0,0)))']
dline = '        crate::peak_alloc::inv(TAG, &[%s]);\n'
pitems = ['("p.%s", crate::port::cells_cap(&p.%s))' % (c, c) for c in ['svg','state','frags','placed','windows','texts','runs','uni','geo']]
pline = '        crate::peak_alloc::inv("emit-proj", &[%s]);\n' % ', '.join(pitems)
a = s.index('    fn emit_stage(')
j = s.index('\n', a) + 1
s = s[:j] + (dline % ', '.join(items + cwitems + bitems)).replace('TAG', '"emit-doc"') + pline + s[j:]
a = s.index('    fn project_step(')
k = s.find('        let [_, _, _, cw_dx, cw_db, _, _, _, cpg, _, _] = &mut d.cw;\n        let mut scratch', a)
if k < 0: k = s.index('        let [_, _, _, cw_dx, cw_db, _, wmd, _, cpg, _, _] = &mut d.cw;\n        let mut scratch', a)
wmd_local = 'let mut wmd = d.wm_table();' in s[a:k]
loc = ['("l.boxes", crate::port::cells_cap(&boxes))', '("l.kids", crate::port::cells_cap(&kids))', '("l.facts", crate::port::cells_cap(&facts))', '("l.model", crate::port::cells_cap(&model))', '("l.imgs", crate::port::cells_cap(&imgs))', '("l.fspan", crate::port::cells_cap(&fspan))', '("l.cimg", crate::port::cells_cap(&cimg))']
if wmd_local: loc.append('("l.wmd", crate::port::cells_cap(&wmd))')
s = s[:k] + (dline % ', '.join(items + cwitems + loc)).replace('TAG', '"project-doc"') + s[k:]
# after the cascade and after the box tree: marks only
a = s.index('    fn project_step(')
k = s.index('        d.box_tree(self);\n', a)
s = s[:k] + (dline % ', '.join(items + cwitems + bitems)).replace('TAG', '"before-boxes"') + s[k:]
open(p, 'w').write(s)
print('ok')
