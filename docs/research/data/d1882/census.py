import sys
# census.py TREE: D1882's per-cell census of the per-node cascade arenas a
# Document holds (style, style_index, computed-text rows, ut_share, disp, pgen,
# writing modes, slot_of, sizes, lens) at `project-doc` (box tree, facts and
# model made, before pj_step) and at `emit-doc`. For each per-node arena:
# bytes a node, distinct rows, and whether a row is a function of the node's
# style class (`nome.styleshare`'s class, ut_share[1]).
T = sys.argv[1]
p = T + '/port.rs'
s = open(p).read()
s += r'''
pub fn census_vec(c: &Cells) -> &Vec<i32> { &c.v }
pub fn census_cap(c: &Cells) -> usize { c.v.capacity() }
'''
open(p, 'w').write(s)
CEN = r'''
pub(crate) mod census {
    use std::collections::{HashMap, HashSet};
    use crate::port::{census_vec, census_cap, Cells};
    fn mib(x: usize) -> f64 { x as f64 * 4.0 / 1048576.0 }
    pub fn per_node(tag: &str, name: &str, c: &Cells, stride: usize, n: usize, cls: &[i32], tags: &[i32], skip: usize) {
        let v = census_vec(c);
        if v.len() < skip { eprintln!("census {} {} empty", tag, name); return; }
        let rows = std::cmp::min(n, (v.len() - skip) / stride.max(1));
        let mut distinct: HashSet<&[i32]> = HashSet::new();
        let mut byc: HashMap<i32, &[i32]> = HashMap::new();
        let mut bytc: HashMap<(i32, i32), &[i32]> = HashMap::new();
        let (mut viol, mut violt) = (0usize, 0usize);
        let mut fviol = vec![0usize; stride];
        let mut fdist: Vec<HashSet<i32>> = vec![HashSet::new(); stride];
        for e in 0..rows {
            let r = &v[skip + e * stride..skip + (e + 1) * stride];
            distinct.insert(r);
            for f in 0..stride { fdist[f].insert(r[f]); }
            let k = if e < cls.len() { cls[e] } else { -9 };
            let first = *byc.entry(k).or_insert(r);
            if first != r { viol += 1; for f in 0..stride { if first[f] != r[f] { fviol[f] += 1; } } }
            let t = if e < tags.len() { tags[e] } else { -9 };
            let ft = *bytc.entry((k, t)).or_insert(r);
            if ft != r { violt += 1; }
        }
        eprintln!("census {} {} stride {} rows {} len {} cap_mib {:.1} len_mib {:.1} B/node {:.2} distinct {} classes {} not_class_fn {} not_class_tag_fn {} field_not_class_fn {:?} field_distinct {:?}",
            tag, name, stride, rows, v.len(), mib(census_cap(c)), mib(v.len()), v.len() as f64 * 4.0 / n as f64, distinct.len(), byc.len(), viol, violt, fviol,
            fdist.iter().map(|h| h.len()).collect::<Vec<_>>());
    }
    pub fn raw(tag: &str, name: &str, c: &Cells, n: usize) {
        let v = census_vec(c);
        eprintln!("census {} {} len {} cap_mib {:.1} len_mib {:.1} B/node {:.2}", tag, name, v.len(), mib(census_cap(c)), mib(v.len()), v.len() as f64 * 4.0 / n as f64);
    }
    pub fn style(tag: &str, st: &Cells, idx: &Cells, n: usize) {
        let v = census_vec(st);
        if v.len() >= 4 && v[0] == -1624001 {
            let r = v[1] as usize; let t = v[2] as usize;
            let tail = (v.len() - t) / 8;
            let blocks = t - 4 - 2 * r;
            // runs: per element the sequence of block offsets
            let mut runs: HashMap<i32, Vec<i32>> = HashMap::new();
            let mut order: Vec<i32> = Vec::new();
            for i in 0..r { let el = v[4 + 2 * i]; let off = v[4 + 2 * i + 1]; let e = runs.entry(el).or_insert_with(|| { order.push(el); Vec::new() }); e.push(off); }
            let distinct_runs: HashSet<&Vec<i32>> = runs.values().collect();
            let mut contiguous = true; let mut last = i32::MIN; let mut seen: HashSet<i32> = HashSet::new();
            for i in 0..r { let el = v[4 + 2 * i]; if el != last { if seen.contains(&el) { contiguous = false; } seen.insert(el); last = el; } }
            eprintln!("census {} style packed rows {} rows/node {:.2} dir_mib {:.1} blocks_cells {} blocks_mib {:.2} tail_rows {} elements {} distinct_runs {} rows_contiguous_by_el {} len_mib {:.1} cap_mib {:.1}",
                tag, r, r as f64 / n as f64, mib(2 * r), blocks, mib(blocks), tail, runs.len(), distinct_runs.len(), contiguous, mib(v.len()), mib(census_cap(st)));
        } else {
            eprintln!("census {} style dense rows {} len_mib {:.1}", tag, v.len() / 8, mib(v.len()));
        }
        let x = census_vec(idx);
        if !x.is_empty() { eprintln!("census {} style_index buckets {} links {} len_mib {:.1} cap_mib {:.1}", tag, x[0], x.len() - 1 - x[0] as usize, mib(x.len()), mib(census_cap(idx))); }
    }
    pub fn ut_rows(tag: &str, c: &Cells, n: usize, cls: &[i32]) {
        let v = census_vec(c);
        if v.len() < 3 || v[0] != -1157001 { eprintln!("census {} ut_rows not-indexed len {}", tag, v.len()); return; }
        let cap = v[1] as usize; let filled = v[2] as usize;
        let bstart = 3 + 2 * cap;
        let bsize = 1 + 125 * 4;
        let mut dense_end = v.len();
        let mut sp_from = 0usize; let mut sp_count = 0usize;
        let l = v.len();
        if v[l - 1] == -1156001 { sp_from = v[l - 3] as usize; sp_count = v[l - 2] as usize; dense_end = sp_from; }
        let mut blocks: HashSet<i32> = HashSet::new();
        for e in 0..filled { blocks.insert(v[3 + 2 * e]); }
        let mut contents: HashSet<&[i32]> = HashSet::new();
        for b in blocks.iter() { if *b >= 1 { let b = *b as usize; contents.insert(&v[b - 1..b - 1 + bsize]); } }
        // block a function of the class?
        let mut byc: HashMap<i32, i32> = HashMap::new(); let mut nc = 0usize;
        for e in 0..filled { let k = cls.get(e).copied().unwrap_or(-9); let b = v[3 + 2 * e]; let f = *byc.entry(k).or_insert(b); if f != b { nc += 1; } }
        eprintln!("census {} ut_rows indexed cap {} filled {} index_mib {:.1} blocks {} blocks_mib {:.1} distinct_block_contents {} nodes_with_block_not_class_fn {} dense_end {} sparse_rows {} sparse_mib {:.1} footer_cells {} len_mib {:.1} cap_mib {:.1}",
            tag, cap, filled, mib(2 * cap), blocks.len(), mib(dense_end - bstart), contents.len(), nc, dense_end, sp_count, mib(sp_count * 5), l - dense_end, mib(l), mib(census_cap(c)));
        // sparse rows: by slot; per node (slot, from, len, writer-code) as a function of class
        let mut byslot: HashMap<i32, usize> = HashMap::new();
        let mut pern: HashMap<i32, Vec<(i32, i32, i32, i32)>> = HashMap::new();
        let parent = |x: i32| -> i32 { if x < 0 || x as usize >= cap { -1 } else { v[3 + 2 * x as usize + 1] } };
        let mut wdist_ok = 0usize; let mut wself = 0usize; let mut wfar = 0usize;
        for i in 0..sp_count {
            let r = sp_from + 5 * i;
            let (node, slot, from, len, w) = (v[r], v[r + 1], v[r + 2], v[r + 3], v[r + 4]);
            *byslot.entry(slot).or_insert(0) += 1;
            let mut d = -1i32; let mut x = node; let mut k = 0;
            while x >= 0 && k < 64 { if x == w { d = k; break; } x = parent(x); k += 1; }
            if w == node { wself += 1; } if d >= 0 { wdist_ok += 1; } else { wfar += 1; }
            pern.entry(node).or_insert_with(Vec::new).push((slot, from, len, if d >= 0 { -2 - d } else { w }));
        }
        let mut sl: Vec<_> = byslot.into_iter().collect(); sl.sort();
        let mut byc2: HashMap<i32, &Vec<(i32, i32, i32, i32)>> = HashMap::new(); let mut nc2 = 0usize;
        let empty = Vec::new();
        let mut distinct: HashSet<&Vec<(i32, i32, i32, i32)>> = HashSet::new();
        for e in 0..n as i32 { let r = pern.get(&e).unwrap_or(&empty); distinct.insert(r); let k = cls.get(e as usize).copied().unwrap_or(-9); let f = *byc2.entry(k).or_insert(r); if f != r { nc2 += 1; } }
        eprintln!("census {} ut_sparse by_slot {:?} nodes_with_sparse {} writer_self {} writer_ancestor {} writer_far {} distinct_node_sets {} nodes_not_class_fn {}", tag, sl, pern.len(), wself, wdist_ok, wfar, distinct.len(), nc2);
    }
}
'''
p = T + '/nome_api.rs'
s = open(p).read()
s += CEN
CALL = '''        {
            let n = crate::port::cells_len(&d.nodes) as usize / 14;
            let sh = crate::port::census_vec(&d.ut_share[1]);
            let cls: Vec<i32> = (0..n).map(|e| if 2 * e < sh.len() { sh[2 * e] } else { -9 }).collect();
            let nv = crate::port::census_vec(&d.nodes);
            let tags: Vec<i32> = (0..n).map(|e| nv[e * 14 + 11] * 4 + nv[e * 14]).collect();
            let t = TAG;
            eprintln!("census {} nodes {} classes {}", t, n, cls.iter().collect::<std::collections::HashSet<_>>().len());
            census::style(t, &d.style, &d.style_index, n);
            census::ut_rows(t, &d.ut_rows, n, &cls);
            if let Some(x) = d.disp.as_ref() { census::per_node(t, "disp", x, 7, n, &cls, &tags, 0); } else { eprintln!("census {} disp none", t); }
            if let Some(x) = d.pgen.as_ref() { let pv = crate::port::census_vec(x); if pv.len() > 2 && pv[0] == -1702001 { census::per_node(t, "pgen(packed)", x, 1, n, &cls, &tags, 2); } else { census::raw(t, "pgen(dense)", x, n); } } else { eprintln!("census {} pgen none", t); }
            census::per_node(t, "cw6", &d.cw[6], 2, n, &cls, &tags, 0);
            census::per_node(t, "slot_of", &d.slot_of, 1, n, &cls, &tags, 0);
            census::per_node(t, "ut_sizes", &d.ut_sizes, 1, n, &cls, &tags, 0);
            census::raw(t, "ut_lens", &d.ut_lens, n);
            census::per_node(t, "ut_share1(nodes-sy)", &d.ut_share[1], 2, n, &cls, &tags, 0);
            census::raw(t, "ut_share0(byel)", &d.ut_share[0], n);
            census::raw(t, "ut_share2(classes)", &d.ut_share[2], n);
            census::raw(t, "ut_share3(buckets)", &d.ut_share[3], n);
            census::raw(t, "ut_share4(key)", &d.ut_share[4], n);
            census::raw(t, "ut_seen", &d.ut_seen, n);
            eprintln!("census {} ut_text_mib {:.1}", t, d.ut_text.len() as f64 / 1048576.0);
            census::raw(t, "pimg", &d.pimg, n);
            census::raw(t, "gcx", &d.gcx, n);
            for i in 0..11 { census::raw(t, &format!("cw{}", i), &d.cw[i], n); }
        }
'''
a = s.index('    fn emit_stage(')
j = s.index('\n', a) + 1
s = s[:j] + CALL.replace('TAG', '"emit-doc"') + s[j:]
a = s.index('    fn project_step(')
k = s.index('        let [_, _, _, cw_dx, cw_db, _, _, _, cpg, _, _] = &mut d.cw;\n        let mut scratch', a)
s = s[:k] + CALL.replace('TAG', '"project-doc"') + s[k:]
open(p, 'w').write(s)
print('ok')
