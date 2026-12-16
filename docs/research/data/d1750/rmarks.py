import sys
# rmarks.py TREE: phase marks (peak_alloc::mark) into a copied Rust driver tree.
T = sys.argv[1]


def ins(path, anchor, text, after=False, nth=0, start=None):
    s = open(path).read()
    i = s.index(start) if start else 0
    k = 0
    while True:
        i = s.index(anchor, i)
        if k == nth:
            break
        k += 1
        i += 1
    if after:
        j = s.index('\n', i) + 1
    else:
        j = s.rindex('\n', 0, i) + 1
    s = s[:j] + text + '\n' + s[j:]
    open(path, 'w').write(s)


M = 'crate::peak_alloc::mark'
p = T + '/nome/projloop.rs'
ins(p, 'pub(crate) fn pj_run(', '    %s("pj-run");' % M, after=True)
ins(p, '    rd_bands_begin(hist, hix);', '    %s("rounds");' % M, start='pub(crate) fn pj_run(')
ins(p, '    crate::port::cells_release(tc);', '    %s("rounds-done");' % M, nth=1, start='pub(crate) fn pj_run(')
ins(p, '    return crate::port::cells_len(pagefrags);', '    %s("pj-run-end");' % M, start='pub(crate) fn pj_run(')
p = T + '/nome_api.rs'
ins(p, 'fn emit_stage(', '        %s("emit");' % M, after=True)
ins(p, 'emitfile::ef_emit_job(', '        %s("paint-inputs-built");' % M, start='fn emit_stage(')
p = T + '/nome/emitfile.rs'
ins(p, '    ep_pages_file(steps, colours', '    %s("ef-pages");' % M)
ins(p, '    return ef_file_early(faces, keeps, kspan, uni, streams, index, sizes, alphas, imgbytes, images, patterns, gforms, gbytes, boxes, nodes, attrs, text, t, rows, baseurl, placed, windows, links, geo, prog, tags, out, preferences, fields, job, kids, pgen, gcx, state, psheet, svgprepared, frags, paintimages, borders, fxref, pics);', '    %s("ef-file-early");' % M)
p = T + '/nome/footflow.rs'
ins(p, '                        fg_frame_keep(raw, model, boxes, kids, main_facts', '    %s("frame-build");' % M)
ins(p, '                        lent = fg_frame_lend(model, main_model, boxes, mlog);', '    %s("frame-lent");' % M, after=True)
ins(p, '        fg_frame_return(model, main_model, mlog);', '    %s("flow-end");' % M)
p = T + '/nome/emitloop.rs'
for a, n in [('    pf_paint_boxes(boxes, kids, nodes, t, rows, lens, imgs, order);', 'e-paint-boxes'),
             ('    lo_order_ranks(boxes, kids, t, rows, ranks);', 'e-ranks'),
             ('    pf_box_rows(boxes, nodes, t, rows, sizes, lens, root, vw, vh, colours, borders, radii);', 'e-box-rows'),
             ('    pf_set_rules(boxes, kids, borders);', 'e-groups-done'),
             ('    pf_images(boxes, nodes, t, rows, sizes, lens, imgs,', 'e-images'),
             ('    pf_lattices(boxes, t, rows, sizes, lens, bgx, bgl,', 'e-lattices'),
             ('    ep_ellipsis_steps(boxes, kids, texts, steps);', 'e-ellipsis'),
             ('    db_index(steps, placed, texts, index);', 'e-index'),
             ('    if tp_paint_inputs(boxes, kids, nodes, attrs, text, t, rows, sizes, lens, placed, frags,', 'e-table-painter'),
             ('    db_resolved_edges(frags, colours);', 'e-resolved-edges'),
             ('    hp_build(boxes, nodes, attrs, text, t, rows, sizes, lens, placed, frags, root, vw, vh, images);', 'e-hp')]:
    ins(p, a, '    %s("%s");' % (M, n))
p = T + '/nome/footflow.rs'
if 'fg_snap(model, snap);' in open(p).read():
    ins(p, '                        fg_snap(model, snap);', '    %s("snap-begin");' % M)
    ins(p, '                        fg_snap(model, snap);', '    %s("snapped");' % M, after=True)
    ins(p, '                            fg_frame_keep_self(raw, snap, boxes, kids, facts,', '    %s("kept-self");' % M, after=True)
    ins(p, '                            fg_frame_keep_self(raw, snap, boxes, kids, main_facts,', '    %s("kept-self");' % M, after=True)
    ins(p, '                            lent = fg_frame_lend_snap(model, snap, main_model, boxes, mlog, slog);', '    %s("lent-snap");' % M, after=True)
    ins(p, '                            crate::port::cells_release(snap);', '    %s("snap-released");' % M, after=True)
p = T + '/nome/projloop.rs'
st = 'pub(crate) fn pj_run('
for a, n in [('    rd_placements_in(frags, links, pagefrags, psizes, model, facts, inline, next_room, placed);', 'p-placements'),
             ('        fg_windows(boxes, kids, facts, praw, model, pframes, placed,', 'p-windows'),
             ('    rd_column_rules(frags, links, facts, model, brk, placed, windows);', 'p-rules'),
             ('    rd_inline_blocks(frags, links, results, struts, kidbuf, cands,', 'p-inline-blocks'),
             ('    lo_positioned_rows_in(boxes, t, rows, lens, wmd, tsparse,', 'p-positioned'),
             ('    ir_image_place(tstat, boxes, t, rows, frags, placed, windows, mode);', 'p-images'),
             ('    bm_complete_fragment_edges(model, facts, frags, mode);', 'p-edges'),
             ('    fpd_frame_view(geo, pframes, pview);', 'p-margins'),
             ('    tp_plain_clusters(texts, runs, uni, bx_count(boxes));', 'p-clusters')]:
    ins(p, a, '    %s("%s");' % (M, n), start=st)
print('marked')
