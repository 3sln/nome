package nome

// BG2b-4b EW2 (D1876; docs/research/eager-windows-plan-2026-12.md §4.2): AN
// EAGER DOCUMENT WHOSE OWN BYTES ARE A D1818 FRAME AND PLAIN ROWS renders a
// page window at a time, its bytes the replayable source. Each window is the
// document's head, the rows a window holds and its tail, expanded as a small
// document of its own; D1818's cursor (`nome.pull`) carries the page offset,
// the page total, the column summary, the predecessor rows and the writer
// state between them, and runs the measure, count and write passes. No DOM of
// the whole document is ever built.
//
// WHAT IS KIN'S: the screen (`pl-document`, on the bytes, before any parse),
// the threshold (`pl-over`, the `eager-window-pages` setting), every cut and
// every pass. What is here is the loop that hands kin byte ranges and expands
// the window documents, which kin cannot do.

import (
	"io"

	"nome/computed"
	"nome/display"
	"nome/eagerwin"
	"nome/ewslice"
	"nome/pdfjob"
	"nome/port"
	"nome/projloop"
	"nome/pull"
	"nome/settings"
)

// onlyWindowSetting: no setting but `eager-window-pages` itself, which only
// decides the route. Any other (PDF/UA, PDF/A, forms, imposition ...) keeps
// the whole path, as the generator's windows do; so does a job input the
// windows' writer does not carry (`jb-windowed`, D1884: it carries object
// streams, encryption and attachments -- a held file stays in the window's
// `out` to the end and the render draws entropy once -- and not imposition,
// the colour job or Factur-X).
func (c *Config) onlyWindowSetting() bool {
	if c.job != nil && pdfjob.JbWindowed(c.job) == 0 {
		return false
	}
	for k := range c.settings {
		if k != settings.SkEagerWindowPages() {
			return false
		}
	}
	return true
}

// renderEager answers whether the document rendered windowed into writer.
// false before any byte: the caller renders it whole. streamed as
// renderWindows'.
func (e *Engine) renderEager(writer io.Writer, streamed bool, source string, m Medium) bool {
	if len(e.gens) != 0 || len(e.cfg.expanders) != 0 || e.cfg.answer != nil || len(e.cfg.sheets) > 1 || !e.cfg.onlyWindowSetting() {
		return false
	}
	src := []byte(source)
	span, ends := port.NewCells(), port.NewCells()
	{
		lower := port.NewBytes()
		pull.PlLower(src, lower)
		if pull.PlDocument(port.BytesBlob(lower), src, span, ends) == 0 {
			return false
		}
	}
	rows := pull.PlResident(ends)
	if pull.PlOver(rows) == 0 {
		return false
	}
	a, b := port.CellsAt(span, 0), port.CellsAt(span, 1)
	head, tail := source[:a], source[b:]
	// The resident rows are always one range of the source's rows: [lo, hi)
	// from a, the carried prefix and the rows read since.
	end := func(r int32) int32 {
		if r == rows {
			return b - a
		}
		return pull.PlRowEnd(ends, r-1)
	}
	w := &genWindow{streamed: streamed}
	pull.PlOpen(&w.st)
	for pull.PlPhase(&w.st) < 3 {
		var lo, hi, r int32
		for {
			for want := pull.PlWant(&w.st); want > 0; want = pull.PlWant(&w.st) {
				if r == rows {
					// The same bytes every pass: a digest mismatch is nome's bug.
					if pull.PlEnd(&w.st) != 0 {
						panic("eager-windows: the document's rows changed between passes")
					}
					break
				}
				next := min(r+want, rows)
				if pull.PlChunkIn(&w.st, src, a+hi, a+end(next), hi-lo) != 0 {
					return w.eagerDecline()
				}
				hi, r = end(next), next
			}
			if pull.PlResident(&w.st) > 0 {
				d := e.expandAs(head+source[a+lo:a+hi]+tail, true, &genMemo{window: w})
				d.renderOwned = true
				d.resolve(e)
				d.fillFaces()
				if d.projectsAgain() {
					return w.eagerDecline()
				}
				p := e.project(d, m)
				if pull.PlReason(&w.st) != 0 {
					return w.eagerDecline()
				}
				if pull.PlPhase(&w.st) == 2 {
					e.emitTo(p, d, writer, true)
				}
			} else if port.CellsLen(&w.summary) == 0 {
				return w.eagerDecline()
			}
			phase := pull.PlPhase(&w.st)
			cut := pull.PlAdvance(&w.st)
			if windowProbe != nil {
				windowProbe([]byte(source[a+lo:a+hi]), cut, phase)
			}
			if cut < 0 {
				break
			}
			lo += cut
		}
	}
	return true
}

// eagerDecline is a layout decline (`pl-reason`): the whole path renders the
// document, unless a write window already reached the embedder's writer,
// where a second file would follow the first's prefix.
func (w *genWindow) eagerDecline() bool {
	if w.streamed && pull.PlWritten(&w.st) != 0 {
		panic("emit-incomplete: nome refused this file after its first bytes reached the writer; discard them")
	}
	return false
}

// BG2b-4b EW4 (D1890; docs/research/eager-windows-plan-2026-12.md §14): THE
// WINDOW DOCUMENT BUILDER's host half. Kin's `nome.ewslice` decides which
// nodes a window keeps and copies the node records, the per-node tables and
// the style rows by class; what is here is what kin cannot hold: the
// Document value itself (its arenas shared or replaced), the image and
// object tables keyed by element, and the stage calls. NO RENDER CALLS THESE:
// `bb eagerwin --slice` (the oracle) does, and EW5's window loop will.

// errNoWindow: a document the builder does not take (a lazy host's marks, a
// measured container-query table, a box tree already built).
const errNoWindow = bundleError("ew-window: this document cannot be cut into window documents")

// EwPrepare is the document as `Render` holds it where the projection would
// build the box tree (EW4, D1890): expanded and resolved as the render
// expands it, its `@media` marks taken against m, the page medium and the
// viewport guess made, generated content made and the display arena filled.
// The cascade output is then the resident output a window document copies.
//
// Internal: for nome's own gates and tests, not part of the supported API;
// it may change or go away in any release (D1571).
func (e *Engine) EwPrepare(source string, m Medium) (d *Document, err error) {
	defer recovered(&err)
	leave := e.cfg.execution.Enter()
	defer leave()
	d = e.expandAs(source, true, newGenMemo())
	d.renderOwned = true
	d.resolve(e)
	d.withFaces(func() {
		e.media(d, m)
		used := port.NewCells()
		projloop.PjPageMedium(d.wmTable(), d.Nodes, m.Inline, m.FirstRoom, m.NextRoom, m.Mode, m.Dir, used)
		pm := Medium{Inline: port.CellsAt(used, 0), FirstRoom: port.CellsAt(used, 1), NextRoom: port.CellsAt(used, 2),
			Mode: port.CellsAt(used, 3), Dir: port.CellsAt(used, 4)}
		projloop.PjViewportGuess(d.cw[8], d.cdt, d.cw[3], d.cw[4], pm.Inline,
			pm.FirstRoom, pm.NextRoom, pm.Mode, pm.Dir, d.cfg.RootFontSize, d.vp)
		d.Display(e)
	})
	return d, nil
}

// EwGroups is the resident's nodes grouped by owner (`ews-owners`,
// `ews-index`) over the census's units: `ids` the census tree's DOM node an
// ordinal (`ew-tree-ids`), `units` its units.
//
// Internal: for nome's own gates and tests, not part of the supported API;
// it may change or go away in any release (D1571).
func (d *Document) EwGroups(ids, units *port.Cells) *port.Cells {
	own, idx := port.NewCells(), port.NewCells()
	ewslice.EwsOwners(d.Nodes, d.pgen, ids, units, own)
	ewslice.EwsIndex(own, port.CellsLen(units)/eagerwin.EwUnitStride(), idx)
	return idx
}

// EwWindow is the window document over units [a, b) of an `EwPrepare`d
// document, and the resident node each of its nodes is (`ews-kept`). The
// node records, the slot assignment, the writing modes, `pgen`, the
// generated image nodes, the resolved counters and the style rows (by class)
// are kin's copies; the attribute and text arenas, the sheets, the
// declaration texts, the `@page` rules, the faces and the images are the
// resident's; the computed-text table, the display arena and the box tree
// are the window's own to make. The cascade does not run again.
//
// Internal: for nome's own gates and tests, not part of the supported API;
// it may change or go away in any release (D1571).
func (d *Document) EwWindow(e *Engine, idx *port.Cells, a, b int32) (w *Document, kept *port.Cells, err error) {
	defer recovered(&err)
	leave := e.cfg.execution.Enter()
	defer leave()
	if (d.lazyMarks != nil && port.CellsLen(d.lazyMarks) > 0) || (d.cq != nil && port.CellsLen(d.cq) > 0) ||
		d.boxBuilt || d.pgen == nil {
		return nil, nil, errNoWindow
	}
	kept = port.NewCells()
	ewslice.EwsKept(idx, a, b, kept, port.NewCells())
	nw := *d
	w = &nw
	w.Nodes = port.NewCells()
	ewslice.EwsNodes(d.Nodes, kept, w.Nodes)
	w.Root = ewslice.EwsNew(kept, d.Root)
	w.SlotOf = port.NewCells()
	if d.SlotOf != nil {
		ewslice.EwsPerNode(d.SlotOf, kept, 1, 1, w.SlotOf)
	}
	w.style, w.styleIndex = port.NewCells(), port.NewCells()
	ewslice.EwsStyle(d.style, kept, w.style)
	computed.SvIndex(w.style, w.styleIndex)
	w.pstyle = map[int32]*port.Cells{}
	// The element cascade's working arenas are by element; a window has no
	// cascade to run, so they are empty. The declaration rows, texts and
	// property order (2-5) and the `@page` rules (8) are the document's.
	for _, i := range []int{0, 1, 7, 9, 10} {
		w.cw[i] = port.NewCells()
	}
	w.cw[6] = port.NewCells()
	ewslice.EwsPerNode(d.wmTable(), kept, 2, 0, w.cw[6])
	w.pgen, w.pimg, w.gcx = port.NewCells(), port.NewCells(), port.NewCells()
	ewslice.EwsPgen(d.pgen, kept, w.pgen)
	if d.pimg != nil {
		ewslice.EwsPimg(d.pimg, kept, w.pimg)
	}
	if d.gcx != nil {
		ewslice.EwsGcx(d.gcx, kept, w.gcx)
	}
	w.vp = port.NewCells()
	if d.vp != nil {
		for i := int32(0); i < port.CellsLen(d.vp); i++ {
			port.CellsPush(w.vp, port.CellsAt(d.vp, i))
		}
	}
	newEl := func(el int32) int32 { return ewslice.EwsNew(kept, el) }
	w.images, w.imgDensity, w.objects = map[int32]*Image{}, map[int32]int32{}, map[int32]bool{}
	for el, im := range d.images {
		if to := newEl(el); to >= 0 {
			w.images[to] = im
		}
	}
	for el, v := range d.imgDensity {
		if to := newEl(el); to >= 0 {
			w.imgDensity[to] = v
		}
	}
	for el, v := range d.objects {
		if to := newEl(el); to >= 0 {
			w.objects[to] = v
		}
	}
	w.cssImages, w.cssDensity = map[imgKey]*Image{}, map[imgKey]int32{}
	for k, im := range d.cssImages {
		if to := newEl(k.el); to >= 0 {
			k.el = to
			w.cssImages[k] = im
		}
	}
	for k, v := range d.cssDensity {
		if to := newEl(k.el); to >= 0 {
			k.el = to
			w.cssDensity[k] = v
		}
	}
	w.derived = append([]*Face(nil), d.derived...)
	w.disp, w.boxes, w.boxKids, w.boxRoot, w.boxBuilt = nil, nil, nil, 0, false
	w.utb, w.utRows, w.utSeen, w.utSizes, w.utLens = nil, nil, nil, nil, nil
	w.utShare = [5]*port.Cells{}
	w.linkRows, w.autoBlock, w.gridNames, w.gridText = nil, nil, nil, nil
	w.hostSums, w.xr, w.lazyMarks, w.memo, w.boxMarks, w.blockMarks = nil, nil, nil, nil, nil, nil
	w.cq = nil
	w.acquired, w.run = nil, nil
	w.renderOwned = true
	return w, kept, nil
}

// EwDiff is the per-node oracle over a window document (EW4, D1890): how
// many cells of each table differ between the resident document's rows,
// renumbered, and the window's own -- the style rows the builder copied,
// and the computed text, display arena and font sizes the window made
// again from them; `pgen`, the writing modes, the slots and the counter rows
// it copied. The computed text of a node out of the tree (`ews-reached`) is
// not compared: no box reads it.
//
// Internal: for nome's own gates and tests, not part of the supported API;
// it may change or go away in any release (D1571).
func (d *Document) EwDiff(e *Engine, w *Document, kept *port.Cells) (out map[string]int32, err error) {
	defer recovered(&err)
	leave := e.cfg.execution.Enter()
	defer leave()
	td, rd := d.used()
	w.Display(e)
	tw, rw := w.used()
	or := func(c *port.Cells) *port.Cells {
		if c == nil {
			return port.NewCells()
		}
		return c
	}
	reached := port.NewCells()
	ewslice.EwsReached(w.Nodes, w.pgen, reached)
	out = map[string]int32{
		"style":    ewslice.EwsDiffStyle(d.style, w.style, kept),
		"text":     ewslice.EwsDiffText(td, rd, tw, rw, kept, reached),
		"display":  ewslice.EwsDiffCells(d.Display(e), w.disp, kept, display.DpSize(), 0, 0),
		"pgen":     ewslice.EwsDiffPgen(d.pgen, w.pgen, kept),
		"wm":       ewslice.EwsDiffCells(d.wmTable(), w.wmTable(), kept, 2, 0, 0),
		"slot":     ewslice.EwsDiffCells(or(d.SlotOf), or(w.SlotOf), kept, 1, 1, -1),
		"counters": ewslice.EwsDiffGcx(or(d.gcx), or(w.gcx), kept),
		"sizes":    ewslice.EwsDiffCells(or(d.utSizes), or(w.utSizes), kept, 1, 0, 0),
	}
	return out, nil
}

// EwRender is `Render`'s tail on a document: project, then emit.
//
// Internal: for nome's own gates and tests, not part of the supported API;
// it may change or go away in any release (D1571).
func (e *Engine) EwRender(d *Document, m Medium) (pdf []byte, err error) {
	defer recovered(&err)
	leave := e.cfg.execution.Enter()
	defer leave()
	p := e.project(d, m)
	return e.emit(p, d), nil
}

// EwDiffTree is the structural half of the oracle (`ews-diff-tree`): the
// window's tree against the resident's with the units outside [a, b) taken
// out by the census alone. `tree`, `ids`, `units` and `spine` are the
// census's (`ew-tree-ids`, `ew-units`, `ew-spine`).
//
// Internal: for nome's own gates and tests, not part of the supported API;
// it may change or go away in any release (D1571).
func (d *Document) EwDiffTree(w *Document, kept, tree, ids, units *port.Cells, spine, a, b int32) int32 {
	return ewslice.EwsDiffTree(d.Nodes, d.Root, tree, ids, units, spine, a, b, w.Nodes, w.Root, kept)
}
