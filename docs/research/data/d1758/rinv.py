import re, sys
# rinv.py TREE: arena inventories (capacity of every function-scope Cells/Bytes)
# at chosen points of pj_run and other functions, for the D1758 harness.
T = sys.argv[1]

p = T + '/port.rs'
s = open(p).read()
s += '\npub fn cells_cap(c: &Cells) -> (usize, usize) { (c.v.capacity() * 4, c.v.len() * 4) }\n'
open(p, 'w').write(s)

INV = '''
    pub fn inv(tag: &str, xs: &[(&str, (usize, usize))]) {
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


def inventory(path, fn_head, anchors):
    s = open(path).read()
    a = s.index(fn_head)
    sig_end = s.index('{\n', a)
    sig = s[a:sig_end]
    names = []
    for m in re.finditer(r'(?:mut )?([a-z_0-9]+): &mut crate::port::Cells', sig):
        names.append((m.group(1), 'c'))
    for m in re.finditer(r'(?:mut )?([a-z_0-9]+): &mut Vec<u8>', sig):
        names.append((m.group(1), 'b'))
    # function end: next line that is exactly "}"
    end = s.index('\n}\n', sig_end)
    body = s[sig_end:end]
    lets = []
    for m in re.finditer(r'\n    let (?:mut )?([a-z_0-9]+): &mut (crate::port::Cells|Vec<u8>) = ', body):
        lets.append((sig_end + m.start(), m.group(1), 'c' if 'Cells' in m.group(2) else 'b'))
    out = s
    # insert from last anchor to first so offsets hold
    places = []
    for tag, anchor, nth in anchors:
        i = sig_end
        for _ in range(nth + 1):
            i = out.index(anchor, i + 1)
        places.append((i, tag))
    places.sort(reverse=True)
    for i, tag in places:
        j = out.rindex('\n', 0, i) + 1
        vis = names + [(n, k) for (off, n, k) in lets if off + 1 < i]
        seen = set(); items = []
        for n, k in vis:
            if n in seen: continue
            seen.add(n)
            if k == 'c':
                items.append('("%s", crate::port::cells_cap(&*%s))' % (n, n))
            else:
                items.append('("%s", (%s.capacity(), %s.len()))' % (n, n, n))
        line = '    crate::peak_alloc::inv("%s", &[%s]);\n' % (tag, ', '.join(items))
        out = out[:j] + line + out[j:]
    open(path, 'w').write(out)


inventory(T + '/nome/projloop.rs', 'pub(crate) fn pj_run(', [
    ('prelude-end', '    rd_bands_begin(hist, hix);', 0),
    ('loop-end', '    if pack_text == 1 {', 0),
    ('post-release', '    rd_placements_in(frags, links, pagefrags, psizes, model, facts, inline, next_room, placed);', 0),
    ('before-images', '    ir_image_place(tstat, boxes, t, rows, frags, placed, windows, mode);', 0),
    ('before-mg', '    fpd_frame_view(geo, pframes, pview);', 1),
    ('before-clusters', '    tp_plain_clusters(texts, runs, uni, bx_count(boxes));', 0),
])
print('inventoried')
inventory(T + '/nome/emitloop.rs', 'pub fn ep_tagged_paint_inputs(', [
    ('ep-box-rows-before', '    pf_box_rows(boxes, nodes, t, rows', 0),
    ('ep-box-rows-after', '    let nb: i32 = pa_count(order);', 0),
    ('ep-set-rules', '    pf_set_rules(boxes, kids, borders);', 0),
])
inventory(T + '/nome/emitloop.rs', 'pub fn ep_table_paint_inputs(', [
    ('ep-tp-before', '    let clipped: &mut crate::port::Cells', 0),
    ('ep-tp-after', '    db_resolved_edges(frags, colours);', 0),
])
inventory(T + '/nome/projloop.rs', 'pub(crate) fn pj_run(', [
    ('pj-entry', '    let links: &mut crate::port::Cells', 0),
])
print('inventoried emission')
# host level: the Document's and Projection's arenas
p = T + '/nome_api.rs'
s = open(p).read()
cells = ['ut_rows','ut_seen','profiles','ut_sizes','ut_lens','vp','grid_names','grid_text','nodes','attrs','text','slot_of','xr','lazy_marks','box_marks','host_sums','block_marks','memo','was','gen_st','style','style_index','pimg','gcx','link_rows','auto_block','cq','cnames','ctext','pcseen']
items = ['("%s", crate::port::cells_cap(&d.%s))' % (c, c) for c in cells]
items += ['("ut_share%d", crate::port::cells_cap(&d.ut_share[%d]))' % (i, i) for i in range(5)]
items += ['("cw%d", crate::port::cells_cap(&d.cw[%d]))' % (i, i) for i in range(11)]
items += ['("ut_text", (d.ut_text.capacity(), d.ut_text.len()))', '("cdt", (d.cdt.capacity(), d.cdt.len()))']
items += ['("disp", d.disp.as_ref().map(|c| crate::port::cells_cap(c)).unwrap_or((0,0)))']
items += ['("boxes.b", d.boxes.as_ref().map(|c| crate::port::cells_cap(&c.0)).unwrap_or((0,0)))', '("boxes.k", d.boxes.as_ref().map(|c| crate::port::cells_cap(&c.1)).unwrap_or((0,0)))']
items += ['("pgen", d.pgen.as_ref().map(|c| crate::port::cells_cap(c)).unwrap_or((0,0)))']
items += ['("pstyle*", d.pstyle.iter().fold((0,0), |a, x| { let c = crate::port::cells_cap(&x.1); (a.0 + c.0, a.1 + c.1) }))']
items += ['("lys*", d.lys.iter().fold((0,0), |a, x| { let c = crate::port::cells_cap(&x.1); (a.0 + c.0, a.1 + c.1) }))']
items += ['("ly_text*", d.ly_text.iter().fold((0,0), |a, x| { let c = crate::port::cells_cap(&x.1); (a.0 + c.0, a.1 + c.1) }))']
items += ['("ords*", d.ords.iter().fold((0,0), |a, x| { let c = crate::port::cells_cap(&x.1); (a.0 + c.0, a.1 + c.1) }))']
items += ['("sheets*", d.sheets.iter().chain(d.inline.iter()).fold((0,0), |a, x| { let c = crate::port::cells_cap(&x.rules); let e = crate::port::cells_cap(&x.decls); (a.0 + c.0 + e.0 + x.src.capacity(), a.1 + c.1 + e.1 + x.src.len()) }))']
items += ['("faces*", d.faces.iter().chain(d.derived.iter()).fold((0,0), |a, x| { match &x.sfnt { std::borrow::Cow::Owned(v) => (a.0 + v.capacity(), a.1 + v.len()), _ => a } }))']
dline = '        crate::peak_alloc::inv(TAG, &[%s]);\n' % ', '.join(items)
pitems = ['("p.%s", crate::port::cells_cap(&p.%s))' % (c, c) for c in ['svg','state','frags','placed','windows','texts','runs','uni','geo']]
pline = '        crate::peak_alloc::inv("emit-proj", &[%s]);\n' % ', '.join(pitems)
a = s.index('    fn emit_stage(')
j = s.index('\n', a) + 1
s = s[:j] + dline.replace('TAG', '"emit-doc"') + pline + s[j:]
a = s.index('    fn project_once(')
k = s.index('        projloop::pj_project(&mut boxes', a)
k = s.rindex('\n', 0, k)
k = s.rindex('\n', 0, k) + 1
loc = ', ("l.boxes", crate::port::cells_cap(&boxes)), ("l.kids", crate::port::cells_cap(&kids)), ("l.facts", crate::port::cells_cap(&facts)), ("l.model", crate::port::cells_cap(&model)), ("l.wmd", crate::port::cells_cap(&wmd)), ("l.imgs", crate::port::cells_cap(&imgs))]);'
s = s[:k] + dline.replace('TAG', '"project-doc"').replace(']);', loc) + s[k:]
open(p, 'w').write(s)
print('host inventoried')
