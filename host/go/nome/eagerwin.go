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

	"nome/pdfjob"
	"nome/port"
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
