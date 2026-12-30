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
	"bytes"
	"fmt"
	"io"
	"strings"
	"unicode/utf8"
	"unsafe"

	"nome/computed"
	"nome/display"
	"nome/dom"
	"nome/eagerwin"
	"nome/emitfile"
	"nome/ewslice"
	"nome/margin"
	"nome/pageref"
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
	// D1910: the source's own bytes, not a copy of them (every read of src
	// is kin's, and a Blob is never written), and the screen reads their
	// lowering in place: no lowered copy either. Each was a whole source
	// held beside the caller's for the whole render.
	src := unsafe.Slice(unsafe.StringData(source), len(source))
	span, ends := port.NewCells(), port.NewCells()
	if pull.PlDocument(src, span, ends) == 0 {
		return false
	}
	rows := pull.PlResident(ends)
	if pull.PlOver(rows) == 0 {
		return false
	}
	a, b := port.CellsAt(span, 0), port.CellsAt(span, 1)
	// D1902: the pages held for `counter(pages)` (no count pass), and the
	// count pass where the held pages refuse (`pl-held-refused`): nothing
	// has reached the writer then, so the render runs again.
	for _, held := range []bool{true, false} {
		if ok, again := e.eagerWindows(writer, streamed, source, m, src, ends, rows, a, b, held); !again {
			return ok
		}
	}
	return false
}

// eagerWindows is renderEager's window loop, the pages held or counted;
// again is true where the held pages refused before any byte (D1902).
func (e *Engine) eagerWindows(writer io.Writer, streamed bool, source string, m Medium, src []byte, ends *port.Cells, rows, a, b int32, held bool) (ok, again bool) {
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
	if held {
		pull.PlHold(&w.st)
	}
	refused := func() bool { return pull.PlReason(&w.st) == pull.PlHeldRefused() }
	var hpages, hcells, hindex int32
	defer func() {
		if w.heldStore != nil {
			w.heldStore.Close()
		}
	}()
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
					return w.eagerDecline(), false
				}
				hi, r = end(next), next
			}
			if pull.PlResident(&w.st) > 0 {
				d := e.expandAs(head+source[a+lo:a+hi]+tail, true, &genMemo{window: w})
				d.renderOwned = true
				d.resolve(e)
				d.fillFaces()
				if d.projectsAgain() {
					return w.eagerDecline(), false
				}
				p := e.project(d, m)
				if refused() {
					return false, true
				}
				if pull.PlReason(&w.st) != 0 {
					return w.eagerDecline(), false
				}
				if pull.PlPhase(&w.st) == 2 {
					e.emitTo(p, d, writer, true)
					if refused() {
						return false, true
					}
					heldPeak(w, &hpages, &hcells, &hindex)
				}
			} else if port.CellsLen(&w.summary) == 0 {
				return w.eagerDecline(), false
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
	if heldProbe != nil {
		heldProbe(pull.PlHeld(&w.st) == 1, hpages, hcells, hindex)
	}
	return true, false
}

// declineProbe, when set, sees every eager document a window route declined
// (D1962): the reason (`pl-reason`, or EW5's refusals before its first
// window, `pl-units-why`) and a detail (the census's reasons for 48, -1 for
// a document that cannot be cut, -2 for a spine of neither rows nor blocks;
// 0 for a decline in the loop). A test seam, as heldProbe is; the render
// itself goes on whole.
var declineProbe func(reason, detail int32)

func ewDeclined(reason, detail int32) {
	if declineProbe != nil {
		declineProbe(reason, detail)
	}
}

// eagerDecline is a layout decline (`pl-reason`): the whole path renders the
// document, unless a write window already reached the embedder's writer,
// where a second file would follow the first's prefix.
func (w *genWindow) eagerDecline() bool {
	ewDeclined(pull.PlReason(&w.st), 0)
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
	return e.ewPrepare(source, m), nil
}

func (e *Engine) ewPrepare(source string, m Medium) *Document {
	d := e.expandAs(source, true, newGenMemo())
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
	return d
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
	if !d.ewCuttable() {
		return nil, nil, errNoWindow
	}
	w, kept = d.ewWindow(idx, a, b)
	return w, kept, nil
}

// ewCuttable: the builder takes the document (no lazy host's marks, no
// measured container-query table, no box tree yet).
func (d *Document) ewCuttable() bool {
	return !((d.lazyMarks != nil && port.CellsLen(d.lazyMarks) > 0) || (d.cq != nil && port.CellsLen(d.cq) > 0) ||
		d.boxBuilt || d.pgen == nil)
}

// ewPictures is EW6's finding (D1905): a document with a picture (an img,
// inline svg or object, a CSS image) is not windowed. A window's pictures are
// numbered by its own document, and the writer's carried picture names
// (`pics`, D1651) compare them through that window's image rows, so a
// picture an earlier window wrote is taken for another (`bb eagerwin
// --loop`, acceptance renderinput: /Im9 drawn as an earlier window's /Im2).
// It stays on the whole path until the writer numbers pictures as the whole
// render does. Host-side because the resolved pictures are the host's.
func (d *Document) ewPictures() bool {
	return len(d.images) > 0 || len(d.cssImages) > 0
}

func (d *Document) ewWindow(idx *port.Cells, a, b int32) (w *Document, kept *port.Cells) {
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
	return w, kept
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

// BG2b-4b EW5 (D1897; docs/research/eager-windows-plan-2026-12.md §15): THE
// WINDOW LOOP OVER A RESIDENT DOCUMENT. The document is expanded, resolved and
// cascaded once (`ewPrepare`), the census cuts its flow into units, and each
// window is EW4's window document over units [lo, hi) -- the skeleton laid
// out again, one carried predecessor, the window's own units -- projected
// and, in the write pass, emitted; then dropped. D1818's cursor (`nome.pull`)
// carries the page offset, the page total, the column summary and the writer
// state from one window to the next and runs the measure (a table's rows
// only), count and write passes. A cut falls only at a unit's edge.
//
// WHAT IS KIN'S: the census (`nome.eagerwin`) and its admission
// (`ew-admits`, `ew-over`), the builder (`nome.ewslice`), every cut and
// every pass (`pl-unit-*`, `pl-*`). What is here: the feature bits from the
// computed values (strings, as `bb eagerwin` always read them), the
// Document values a window is, and the loop that hands kin unit ranges.

// EwFeatures is the census's `eb-*` bits a DOM node (0 for a non-element),
// read from the computed values.
//
// Internal: for nome's own gates and tests, not part of the supported API;
// it may change or go away in any release (D1571).
func (d *Document) EwFeatures(e *Engine) *port.Cells {
	feats := port.NewCells()
	n := port.CellsLen(d.Nodes) / dom.NodeStride()
	for i := int32(0); i < n; i++ {
		port.CellsPush(feats, 0)
	}
	leave := d.cfg.execution.Enter()
	defer leave()
	forward := d.ewForwardText(e)
	// The rows looked up once: `propRow` per element and property was two
	// thirds of the census (D1897).
	rows := map[string]int32{}
	for _, p := range ewProps {
		rows[p] = d.propRow(p)
	}
	// EW8 (D1946): read only where a sheet could name a forward reference.
	rows["bookmark-label"] = d.propRow("bookmark-label")
	for _, el := range d.Elements() {
		if el < n {
			port.CellsSet(feats, el, d.ewBits(e, el, forward, rows))
		}
	}
	return feats
}

var ewProps = []string{"position", "transform", "float", "float-reference",
	"content", "container-type", "page", "break-before", "break-after", "column-count", "column-width",
	"max-lines", "continue", "margin-top", "overflow-x", "overflow-y", "float-defer"}

// ewForwardText is whether any author or user sheet, or a style attribute,
// could name a forward reference: `pages` or `target-` in its text, its CSS
// escapes decoded (`ewUnescape`), without case. Where none does, no
// element's content needs its pseudo-elements' computed `content` read,
// which was a sixth of a book's render (D1897).
func (d *Document) ewForwardText(e *Engine) bool {
	has := func(b []byte) bool {
		if bytes.IndexByte(b, '\\') >= 0 {
			b = ewUnescape(b)
		}
		l := bytes.ToLower(b)
		return bytes.Contains(l, []byte("pages")) || bytes.Contains(l, []byte("target-"))
	}
	for _, s := range d.sheets {
		if s != nil && has(s.Src) {
			return true
		}
	}
	for _, c := range e.cfg.sheets {
		if has([]byte(c.css)) {
			return true
		}
	}
	for _, el := range d.Elements() {
		if v := d.Attr(el, "style"); v != "" && has([]byte(v)) {
			return true
		}
	}
	return false
}

// ewUnescape decodes CSS escapes (css-syntax-3 4.3.7): up to six hex digits
// and one white space after them, or the next character itself.
func ewUnescape(b []byte) []byte {
	out := make([]byte, 0, len(b))
	for i := 0; i < len(b); i++ {
		if b[i] != '\\' || i+1 >= len(b) {
			out = append(out, b[i])
			continue
		}
		j, v := i+1, rune(0)
		for j < len(b) && j < i+7 && strings.IndexByte("0123456789abcdefABCDEF", b[j]) >= 0 {
			c := b[j]
			switch {
			case c <= '9':
				v = v*16 + rune(c-'0')
			case c >= 'a':
				v = v*16 + rune(c-'a'+10)
			default:
				v = v*16 + rune(c-'A'+10)
			}
			j++
		}
		if j == i+1 {
			out = append(out, b[j])
			i = j
			continue
		}
		out = utf8.AppendRune(out, v)
		if j < len(b) && (b[j] == ' ' || b[j] == '\t' || b[j] == '\n') {
			j++
		}
		i = j - 1
	}
	return out
}

// ewBits is one element's `eb-*` bits.
func (d *Document) ewBits(e *Engine, el int32, forward bool, rows map[string]int32) int32 {
	value := func(p string) string {
		if r, ok := rows[p]; ok && r != noRow {
			return d.valueRow(el, r)
		}
		return ""
	}
	// D1940: which bits each computed value sets is kin's
	// (`ew-value-bits`), compared as the cascade's readers compare it --
	// ASCII case-insensitively -- where this host had compared exactly
	// (doc.html's `float: Right` was a page float).
	root := int32(0)
	if el == d.DocumentElement() {
		root = 1
	}
	b := int32(0)
	for _, p := range ewProps {
		if p == "content" || (p == "margin-top" && root == 0) {
			continue
		}
		if r, ok := rows[p]; ok && r != noRow {
			v := []byte(d.valueRow(el, r))
			b |= eagerwin.EwValueBits(r, v, 0, int32(len(v)), root)
		}
	}
	// EW7 (D1899, D1900): a `string-set` and a bookmark (the UA's headings'
	// `bookmark-level`) are carried across a window's cut -- the named
	// strings' exit values (`mg-carry-out`) and the outline's records by
	// window (`ef-bookmarks-window`) -- so neither is a reason; a running
	// element still is.
	if forward {
		content := value("content")
		for _, ps := range []string{"before", "after", "marker"} {
			content += " " + d.PseudoValue(e, el, ps, "content")
		}
		// A function name's escapes decoded, as `nome.contentlist` decodes
		// a token's (D1940).
		cb := []byte(content)
		if bytes.IndexByte(cb, '\\') >= 0 {
			cb = ewUnescape(cb)
		}
		b |= eagerwin.EwValueBits(rows["content"], cb, 0, int32(len(cb)), root)
		// D1948: a footnote's call or marker naming a page reference, which
		// no window carries (`ew-note-content-bits`). Read on a footnote only
		// (`float: footnote`), the one element with either pseudo-element:
		// on every element the two reads cost the census 50x on a ledger.
		if b&eagerwin.EbFootnote() != 0 {
			note := d.PseudoValue(e, el, "footnote-call", "content") + " " + d.PseudoValue(e, el, "footnote-marker", "content")
			nb := []byte(note)
			if bytes.IndexByte(nb, '\\') >= 0 {
				nb = ewUnescape(nb)
			}
			b |= eagerwin.EwNoteContentBits(nb, 0, int32(len(nb)))
		}
		// EW8 (D1946): and the element's bookmark label, a content list
		// written with the file, whose page references and target texts the
		// window loop's forward table carries (`xp-fwd-labels`).
		if r := rows["bookmark-label"]; r != noRow {
			lb := []byte(d.valueRow(el, r))
			if bytes.IndexByte(lb, '\\') >= 0 {
				lb = ewUnescape(lb)
			}
			b |= eagerwin.EwValueBits(r, lb, 0, int32(len(lb)), root)
		}
	}
	// EW9 (D1906): an HTML `<a>`'s `#name` link is carried across a cut
	// (its rows and every window's destinations, `ef-links-window`): no
	// reason. Any other `#` reference (an SVG `<use>`'s) resolves against
	// the whole document, which a window document is not, and an SVG
	// `<a>`'s is in a picture no windowed render has yet drawn as the whole
	// does (D1906): both stay one.
	if d.TagName(el) != "a" || dom.NodeAt(d.Nodes, el, dom.NfNs()) != 0 {
		for _, a := range []string{"href", "xlink:href"} {
			if strings.HasPrefix(strings.TrimSpace(d.Attr(el, a)), "#") {
				b |= eagerwin.EbLink()
			}
		}
	}
	switch d.TagName(el) {
	case "input", "select", "textarea", "button":
		b |= eagerwin.EbForm()
	}
	if tag := d.TagName(el); tag == "fieldset" || tag == "legend" {
		b |= eagerwin.EbFlow()
	}
	return b
}

// EwDocFlags is the census's document flags from the author sheets:
// `ed-page-sides` where an `@page` prelude names a side, `:blank` or `:nth()`,
// and `ed-page-lr` where it names a side (D1948).
//
// Internal: for nome's own gates and tests, not part of the supported API;
// it may change or go away in any release (D1571).
func (d *Document) EwDocFlags() int32 {
	flags := int32(0)
	for _, s := range d.sheets {
		if s == nil {
			continue
		}
		lower := port.NewBytes()
		pull.PlLower(s.Src, lower)
		if eagerwin.EwPageSides(port.BytesBlob(lower)) == 1 {
			flags |= eagerwin.EdPageSides()
		}
		if eagerwin.EwPageLr(port.BytesBlob(lower)) == 1 {
			flags |= eagerwin.EdPageLr()
		}
	}
	return flags
}

// slots is the slot assignment the census walks the flat tree by (D1962), an
// empty table where the document has none.
func (d *Document) slots() *port.Cells {
	if d.SlotOf == nil {
		return port.NewCells()
	}
	return d.SlotOf
}

// ewCensus is the census of a prepared document (`nome.eagerwin`).
type ewCensus struct {
	tree, ids, sums, units, skel, res *port.Cells
	spine, n                          int32
	// forward: an element's content names a page reference or
	// `counter(pages)` (`eb-forward`), which the window loop's count passes
	// carry as rounds (EW8, D1932).
	forward bool
}

func (d *Document) ewCensusOf(e *Engine) *ewCensus {
	c := &ewCensus{tree: port.NewCells(), ids: port.NewCells(), sums: port.NewCells(),
		units: port.NewCells(), skel: port.NewCells(), res: port.NewCells()}
	feats := d.EwFeatures(e)
	for i := int32(0); i < port.CellsLen(feats); i++ {
		if port.CellsAt(feats, i)&eagerwin.EbForward() != 0 {
			c.forward = true
			break
		}
	}
	eagerwin.EwTreeIds(d.Nodes, d.slots(), d.Display(e), feats, d.DocumentElement(), c.tree, c.ids)
	eagerwin.EwSums(c.tree, c.sums)
	c.spine = eagerwin.EwSpine(c.tree, c.sums)
	c.n = eagerwin.EwUnits(c.tree, c.sums, c.spine, c.units, c.skel)
	eagerwin.EwReasons(c.tree, c.sums, c.spine, c.units, c.skel, d.EwDocFlags(),
		eagerwin.EwWindowWeight(), 2, c.res)
	return c
}

// kind is the cursor's source kind for the census's spine (`pl-open-units`):
// 1 a row group of rows, 2 a block container, 0 neither.
func (c *ewCensus) kind() int32 {
	if c.spine < 0 || c.n < 2 {
		return 0
	}
	switch eagerwin.EwAt(c.tree, c.spine, eagerwin.EwFClass()) {
	case eagerwin.EcGroup():
		for u := int32(0); u < c.n; u++ {
			if eagerwin.EwAt(c.tree, port.CellsAt(c.units, u*eagerwin.EwUnitStride()), eagerwin.EwFClass()) != eagerwin.EcRow() {
				return 0
			}
		}
		return 1
	case eagerwin.EcBlock():
		return 2
	}
	return 0
}

// unitsScreen is the route's test on the source alone, before any parse: the
// configuration the windows carry, and a source past the threshold (its
// bytes are at least its census weight).
func (e *Engine) unitsScreen(source string) bool {
	if len(e.gens) != 0 || len(e.cfg.expanders) != 0 || e.cfg.answer != nil || len(e.cfg.sheets) > 1 || !e.cfg.onlyWindowSetting() {
		return false
	}
	return eagerwin.EwOver(size32(len(source))) == 1
}

// renderUnits renders the document through EW5's window loop into writer,
// `pages` a window's pages (0: `pw-pages`), past the threshold unless force.
// It answers whether it did, how many windows it wrote (minus
// `pl-token-mismatch` where a resumed window missed its token, EW6), and, when it did not
// and nothing has touched the prepared document yet, that document, which
// the whole path projects instead of expanding the source again.
func (e *Engine) renderUnits(writer io.Writer, streamed bool, source string, m Medium, pages int32, force bool) (bool, int32, *Document) {
	d := e.ewPrepare(source, m)
	if !d.ewCuttable() || d.projectsAgain() || d.ewPictures() {
		ewDeclined(pull.PlUnitsWhy(0, 0, port.NewCells(), 0), -1)
		return false, 0, d
	}
	c := d.ewCensusOf(e)
	kind := c.kind()
	// D1962: a refusal names its reason (`pl-units-why`), as a decline in
	// the loop does; the detail is the census's reasons (units, skeleton and
	// document ORed), or -2 for a spine of neither rows nor blocks.
	f := int32(0)
	if force {
		f = 1
	}
	if why := pull.PlUnitsWhy(1, kind, c.res, f); why != 0 {
		detail := port.CellsAt(c.res, 0) | port.CellsAt(c.res, 1) | port.CellsAt(c.res, 2)
		if kind == 0 {
			detail = -2
		}
		ewDeclined(why, detail)
		return false, 0, d
	}
	idx := d.EwGroups(c.ids, c.units)
	stride := eagerwin.EwUnitStride()
	node := func(u int32) int32 { return port.CellsAt(c.ids, port.CellsAt(c.units, u*stride)) }
	weight := func(a, b int32) int32 {
		w := int32(0)
		for u := a; u < b; u++ {
			w += port.CellsAt(c.units, u*stride+3)
		}
		return w
	}
	spine := port.CellsAt(c.ids, c.spine)
	// D1902: held pages, and the count pass where they refuse (renderEager).
	// EW8 (D1932): a document with page references takes the count passes,
	// one a round, which the held pages cannot be.
	routes := []bool{true, false}
	if c.forward {
		routes = []bool{false}
	}
	for _, held := range routes {
		ok, windows, again := e.unitsWindows(writer, streamed, d, c, idx, m, kind, pages, spine, node, weight, held)
		if !again {
			return ok, windows, nil
		}
	}
	return false, 0, nil
}

// unitsWindows is renderUnits' window loop over the prepared document, the
// pages held or counted; again is true where the held pages refused before
// any byte (D1902).
func (e *Engine) unitsWindows(writer io.Writer, streamed bool, d *Document, c *ewCensus, idx *port.Cells, m Medium,
	kind, pages, spine int32, node func(int32) int32, weight func(int32, int32) int32, held bool) (bool, int32, bool) {
	gw := &genWindow{streamed: streamed}
	pull.PlOpenUnits(&gw.st, kind, pages)
	if held {
		pull.PlHold(&gw.st)
	}
	// EW8 (D1932): the forward facts' table over the resident document
	// (`xp-fwd-open`), which every pass's windows read and record; D1944:
	// and the spine, whose ancestors no window holds whole.
	if c.forward {
		pageref.XpFwdOpen(&gw.fwd, &gw.fids, d.Nodes, d.Attrs, d.Text, d.DocumentElement(), spine)
	}
	refused := func() bool { return pull.PlReason(&gw.st) == pull.PlHeldRefused() }
	var hpages, hcells, hindex int32
	defer func() {
		if gw.heldStore != nil {
			gw.heldStore.Close()
		}
	}()
	windows := int32(0)
	// D1898: THE GLYPH WHERE THE WHOLE DOCUMENT'S BODY AND MARGIN PAIRS
	// MEET, which a whole render reads as one glyph of two characters and
	// draws under ActualText. The count pass merges its windows' body pairs
	// as the writer will (`ef-plain-body-last`); its last window, projected
	// once as the write pass will, gives the first margin pair; the write
	// pass marks with the whole's verdict and checks it at its last window.
	var sim port.Cells
	body, plain := int32(-2), int32(-2)
	// D1920: and every other glyph -- each write window notes the verdict
	// it read for every glyph its pairs name (`ef-plain-note`); two windows
	// that read two, or a note the whole document's map does not give at
	// the last window (`ef-plain-check`), refuse the held pages (the count
	// pass then gives the write pass the whole's body map, gw.plain) or,
	// counted, decline.
	var notes port.Cells
	if held {
		// The held pages' verdict: no forced glyph (`pl-hold`), checked at
		// the last window.
		plain = -1
	}
	var snap, snapSum, snapCarry port.Cells
	var snapLo, snapHi int32
	clone := func(to, from *port.Cells) {
		*to = port.Cells{}
		port.CellsAppend(to, from, 0, port.CellsLen(from))
	}
	decline := func() (bool, int32, bool) {
		gw.eagerDecline()
		return false, 0, false
	}
	for pull.PlPhase(&gw.st) < 3 {
		var lo, hi int32
		// EW7 (D1899, D1900): each pass carries the named strings from an
		// empty table, and the write pass gathers the bookmark records.
		margin.MgCarryOpen(&gw.carry)
		gw.marks, gw.mbytes = port.Cells{}, port.Cells{}
		gw.links, gw.lbytes = port.Cells{}, port.Cells{}
		// EW8 (D1932): a pass records the table afresh; a count pass run
		// again merges its own body pairs (D1898, D1920) from none.
		pageref.XpFwdPass(&gw.fwd)
		if pull.PlPhase(&gw.st) == 1 {
			sim, body = port.Cells{}, -2
		}
		for {
			if kind == 2 {
				for hi < c.n && (weight(lo, hi) < pull.PlTarget(&gw.st) || hi < lo+2) {
					hi++
				}
				if hi == c.n && pull.PlLast(&gw.st) == 0 {
					pull.PlEnd(&gw.st)
				}
			} else {
				for want := pull.PlWant(&gw.st); want > 0; want = pull.PlWant(&gw.st) {
					if hi == c.n {
						pull.PlEnd(&gw.st)
						break
					}
					next := min(hi+want, c.n)
					for u := hi; u < next; u++ {
						pull.PlPushUnit(&gw.st, u-lo+1)
					}
					hi = next
				}
			}
			wd, kept := d.ewWindow(idx, lo, hi)
			pageref.XpFwdWindow(&gw.fwd, kept)
			if kind == 2 {
				pull.PlUnitsReset(&gw.st, ewslice.EwsNew(kept, spine))
				for u := lo; u < hi; u++ {
					pull.PlPushUnit(&gw.st, ewslice.EwsNew(kept, node(u)))
				}
			}
			if pull.PlPhase(&gw.st) == 1 {
				clone(&snap, &gw.st)
				clone(&snapSum, &gw.summary)
				clone(&snapCarry, &gw.carry)
				snapLo, snapHi = lo, hi
			}
			wd.gens = &genMemo{window: gw}
			p := e.project(wd, m)
			if refused() {
				return false, 0, true
			}
			if why := pull.PlReason(&gw.st); why == pull.PlGrow() {
				if pull.PlGrowWindow(&gw.st) == 0 {
					return decline()
				}
				continue
			} else if why == pull.PlTokenMismatch() {
				// EW6 (D1904): the window laid out again from its anchor
				// did not reach the token the window before it cut at.
				// Production renders whole; the loop's oracle is told.
				gw.eagerDecline()
				return false, -why, false
			} else if why != 0 {
				return decline()
			}
			switch pull.PlPhase(&gw.st) {
			case 1:
				body = emitfile.EfPlainBodyLast(&sim, gw.uni, &gw.st)
			case 2:
				clash := emitfile.EfPlainNote(&notes, &gw.plain, p.uni, &gw.st) == 1
				if got := emitfile.EfPlainCollision(&sim, p.uni, &gw.st); clash || (got > -2 && got != plain) ||
					(pull.PlLast(&gw.st) == 1 && emitfile.EfPlainCheck(&notes, &sim) == 1) {
					if held {
						return false, 0, true
					}
					return decline()
				}
				e.emitTo(p, wd, writer, true)
				if refused() {
					return false, 0, true
				}
				heldPeak(gw, &hpages, &hcells, &hindex)
				windows++
			}
			var cut int32
			if kind == 2 {
				prefix, used := port.CellsAt(&gw.st, 4), port.CellsAt(&gw.st, 7)
				cut = pull.PlUnitAdvance(&gw.st, weight(lo+prefix, lo+used))
			} else {
				cut = pull.PlAdvance(&gw.st)
			}
			if cut < 0 {
				break
			}
			// What left the committed window enters the next (D1899).
			margin.MgCarryCommit(&gw.carry)
			lo += cut
		}
		// EW8 (D1932): a count pass is a round -- run again until one
		// reproduces the table it read; the write pass must have.
		if projloop.PjFwdNext(&gw.st, &gw.fwd) == 1 {
			if pull.PlReason(&gw.st) == pull.PlFwdMismatch() {
				panic("eager-windows: the write pass's page references are not the count pass's")
			}
			return decline()
		}
		if pull.PlPhase(&gw.st) == 1 {
			continue
		}
		if pull.PlPhase(&gw.st) == 2 && plain == -2 {
			plain = e.unitsPlain(d, idx, m, &snap, &snapSum, &snapCarry, &gw.fwd, &gw.fids, snapLo, snapHi, body, pull.PlTotal(&gw.st))
			pull.PlSetPlain(&gw.st, plain)
			// D1920: the count pass's merged body map, the whole's.
			gw.plain, sim = sim, port.Cells{}
		}
	}
	if heldProbe != nil {
		heldProbe(pull.PlHeld(&gw.st) == 1, hpages, hcells, hindex)
	}
	return true, windows, false
}

// unitsPlain is D1898's verdict for the write pass: the count pass's last
// window projected again as the write pass will (its cursor copied, the
// phase the write pass's, the total known) for the whole document's first
// margin pair; the glyph when it is the whole's last body pair, else -1.
func (e *Engine) unitsPlain(d *Document, idx *port.Cells, m Medium, snap, sum, carry, fwd, fids *port.Cells, lo, hi, body, total int32) int32 {
	if body < 0 {
		return -1
	}
	tmp := &genWindow{}
	port.CellsAppend(&tmp.st, snap, 0, port.CellsLen(snap))
	port.CellsAppend(&tmp.summary, sum, 0, port.CellsLen(sum))
	port.CellsAppend(&tmp.carry, carry, 0, port.CellsLen(carry))
	// EW8 (D1932): the settled table, read as the write pass will; the
	// copy's records go nowhere.
	port.CellsAppend(&tmp.fwd, fwd, 0, port.CellsLen(fwd))
	tmp.fids = *fids
	port.CellsSet(&tmp.st, 0, 2)
	port.CellsSet(&tmp.st, 3, total)
	wd, kept := d.ewWindow(idx, lo, hi)
	pageref.XpFwdWindow(&tmp.fwd, kept)
	wd.gens = &genMemo{window: tmp}
	if e.project(wd, m) == nil || tmp.uni == nil {
		return -1
	}
	if emitfile.EfPlainMarginFirst(tmp.uni, &tmp.st) == body {
		return body
	}
	return -1
}

// EwLoopRender renders the document through EW5's window loop with windows
// of `pages` pages, whatever its size and the byte route (the oracle and the
// measurements force the general path with it). windows is 0 and pdf nil
// where the loop declined the document, and err says so where a resumed
// window did not reach the break token it resumes at (EW6), which is a fault.
//
// Internal: for nome's own gates and tests, not part of the supported API;
// it may change or go away in any release (D1571).
func (e *Engine) EwLoopRender(source string, m Medium, pages int32) (pdf []byte, windows int32, err error) {
	defer recovered(&err)
	leave := e.cfg.execution.Enter()
	defer leave()
	var buf bytes.Buffer
	ok, n, _ := e.renderUnits(&buf, false, source, m, pages, true)
	if n < 0 {
		return nil, 0, fmt.Errorf("nome: a resumed window did not reach its token (reason %d)", -n)
	}
	if !ok {
		return nil, 0, nil
	}
	return buf.Bytes(), n, nil
}

// EwLoopRenderTo is EwLoopRender into w, as RenderTo writes.
//
// Internal: for nome's own gates and tests, not part of the supported API;
// it may change or go away in any release (D1571).
func (e *Engine) EwLoopRenderTo(w io.Writer, source string, m Medium, pages int32) (windows int32, err error) {
	defer recovered(&err)
	leave := e.cfg.execution.Enter()
	defer leave()
	ok, n, _ := e.renderUnits(w, true, source, m, pages, true)
	if n < 0 {
		return 0, fmt.Errorf("nome: a resumed window did not reach its token (reason %d)", -n)
	}
	if !ok {
		return 0, nil
	}
	return n, nil
}
