package nome

// BULK GENERATORS (BG3a, D1698; SPEC 2.0.5): a data-driven expander for a
// custom element. The embedder's open function answers a Frame -- the head
// and tail of the host's shadow root -- and a Generator, whose Next is pulled
// for chunks of rows until it says they have ended. Rows go into the shadow
// root only, between the head and the tail.
//
// A single-use named flow can leave the frame as a placeholder. The
// render loop below builds the shadow for just the current projection.
// Inspection and unsupported frames use the drain.
//
// WHAT IS KIN'S (`nome.bulkgen`): the `want` hint, the `generated-bytes`
// and `work` charges and the `generator-failed` sentence. What is here is
// the embedder's object, its strings and the memo, which kin cannot hold.

import (
	"errors"
	"io"
	"strings"

	"nome/bulkgen"
	"nome/port"
	"nome/pull"
)

// A Frame is what a generator's open function answers besides its rows: the
// markup before the rows (Head, e.g. `<style>…</style><table><tbody>`) and
// after them (Tail, `</tbody></table>`), and the State recorded in the
// element's `nome:expanded` annotation, as an Answer's.
type Frame struct {
	Head, Tail string
	State      string
}

// A Generator is one generator element's row source.
//
// Next answers the next chunk -- one or more complete rows, markup -- with
// ok true, or ok false once the rows have ended. want is a hint: about one
// and a half pages of rows; answer fewer or more as the source likes. An
// error stops the render with `generator-failed`, naming the tag and the
// chunk, and is kept as the error's cause (errors.Unwrap).
//
// Close is called exactly once for every generator an open function
// answered, after the last chunk, after an error and after a refusal (a
// limit breach) alike. An error from it fails the render the same way.
type Generator interface {
	Next(want int) (chunk string, ok bool, err error)
	Close() error
}

// GenOptions are a generator registration's options.
//
// Token is the registration's version token, as Expander's (SPEC 2.0.1).
//
// Replayable says the generator answers the same chunks every time it is
// opened for the same element. By default nome MEMOISES: each chunk is read
// once a render, and a second pass over the document within the render (the
// render a `Packs` answer runs again, and the windows BG2b-4 will lay out
// lazily) replays the memo. A replayable generator is not memoised: nome opens
// it again for each pass and keeps nothing.
type GenOptions struct {
	Token      string
	Replayable bool
}

type genReg struct {
	open       func(ctx *Context) (Frame, Generator, error)
	replayable bool
}

// genTake is one generator element's answer in one render: its frame and
// the chunks read so far. done once the generator said the rows ended.
type genTake struct {
	tag    string
	frame  Frame
	chunks []string
	done   bool
}

// genMemo is a render's generator answers, in expansion order (kin's, so a
// second pass meets the elements in the same order), shared by every pass of
// the render. at is the next element of the pass in progress.
type genMemo struct {
	window *genWindow
	takes  []*genTake
	at     int
}

func newGenMemo() *genMemo { return &genMemo{} }

// genCursor is one generator element's rows in one pass: chunk i from the
// memo, else from the generator (opened on first need).
type genCursor struct {
	d     *Document
	tag   string
	take  *genTake
	gen   Generator
	keep  bool
	ended bool
}

// genFailure is the `generator-failed` refusal at `at` (a chunk, or
// `gr-at-open`/`gr-at-close`), its cause kept.
func genFailure(tag string, at int32, err error) *port.PortFailure {
	out := port.NewBytes()
	bulkgen.GrFailed([]byte(tag), at, out)
	return &port.PortFailure{Message: string(out.V) + err.Error(), Err: err}
}

// chunk answers chunk i, or false past the last.
func (c *genCursor) chunk(i int) (string, bool) {
	for i >= len(c.take.chunks) {
		if c.ended || c.gen == nil {
			return "", false
		}
		s, ok, err := c.gen.Next(int(bulkgen.GrWant(0)))
		if err != nil {
			panic(genFailure(c.tag, int32(len(c.take.chunks)), err))
		}
		if !ok {
			c.ended = true
			c.take.done = c.keep
			return "", false
		}
		c.take.chunks = append(c.take.chunks, s)
	}
	return c.take.chunks[i], true
}

// generated answers a generator element: open (or the memo), every chunk
// drained in order into the shadow root, close.
func (d *Document) generated(ctx *Context, g *genReg) (a Answer) {
	tag := ctx.TagName()
	m := d.gens
	if m == nil {
		m = newGenMemo()
		d.gens = m
	}
	if w := m.window; w != nil {
		m.at++
		if m.at > 1 {
			w.invalid = true
			return Answer{Declined: true}
		}
		if w.rows == nil && !w.replaying() {
			fr, rows, err := g.open(ctx)
			w.rows, w.frame = rows, fr
			if err != nil {
				panic(genFailure(tag, bulkgen.GrAtOpen(), err))
			}
			w.account = port.NewCells()
			bulkgen.GrInit(w.account)
			bulkgen.GrCharge(w.account, size32(len(fr.Head)+len(fr.Tail)), 0)
			w.invalid = rows == nil || pull.PlFrame([]byte(strings.ToLower(strings.TrimSpace(fr.Head))), []byte(strings.TrimSpace(fr.Tail))) == 0
		}
		return Answer{Shadow: w.frame.Head + string(w.buf) + w.frame.Tail, State: w.frame.State}
	}
	at := m.at
	m.at++
	for len(m.takes) <= at {
		m.takes = append(m.takes, nil)
	}
	cur := &genCursor{d: d, tag: tag, keep: !g.replayable}
	finished := false
	if t := m.takes[at]; !g.replayable && t != nil && t.tag == tag && t.done {
		cur.take, cur.ended = t, true
	} else {
		cur.take = &genTake{tag: tag}
		frame, gen, err := g.open(ctx)
		cur.gen = gen
		if gen != nil {
			// CLOSE ALWAYS RUNS: after the last chunk, after an error and
			// after a refusal. Its own error fails a render that was
			// otherwise fine; while another failure is in flight, that one
			// is the render's.
			defer func() {
				if err := gen.Close(); err != nil && finished {
					panic(genFailure(tag, bulkgen.GrAtClose(), err))
				}
			}()
		}
		if err != nil {
			panic(genFailure(tag, bulkgen.GrAtOpen(), err))
		}
		if gen == nil {
			cur.ended = true
		}
		cur.take.frame = frame
		if cur.keep {
			m.takes[at] = cur.take
		}
	}
	fr := cur.take.frame
	bulkgen.GrCharge(d.genAcct(), size32(len(fr.Head)+len(fr.Tail)), 0)
	var sb strings.Builder
	sb.WriteString(fr.Head)
	for i := 0; ; i++ {
		s, ok := cur.chunk(i)
		if !ok {
			break
		}
		bulkgen.GrCharge(d.genAcct(), size32(len(s)), 1)
		sb.WriteString(s)
	}
	sb.WriteString(fr.Tail)
	finished = true
	return Answer{Shadow: sb.String(), State: fr.State}
}

// genAcct is the document's generator account (`gr-init`'s two cells).
func (d *Document) genAcct() *port.Cells {
	if d.genSt == nil {
		d.genSt = port.NewCells()
		bulkgen.GrInit(d.genSt)
	}
	return d.genSt
}

// size32 is a length as kin's i32, saturated: a string past 2 GiB is past
// any `generated-bytes` bound.
func size32(n int) int32 {
	if n > 2147483647 {
		return 2147483647
	}
	return int32(n)
}

// Arenas carried across calls to pj-step and ef-step. The first two are the
// row cursor and table summary. The rest belong to one open PDF file.
type genWindow struct {
	st, summary port.Cells
	pdf         [9]port.Cells
	// heldStore: the render's held pages (D1914; on the embedder's spill,
	// D1915), put on each window's emission; closed when the loop ends.
	heldStore *port.HeldStore
	// held: the file's bytes so far when it is held to the end -- object
	// streams, encryption, PDF/X or a claim (`pd-streams-file` 0) -- which
	// the next window appends to (D1884). Empty while the file streams.
	held port.Cells
	// job: the job with the render's one entropy draw, from the first write
	// window (D1884).
	job     *port.Cells
	frame   Frame
	rows    Generator
	account *port.Cells
	buf     []byte
	index   int32
	invalid bool
	once    bool
	// streamed: the write pass goes straight to the embedder's writer, so a
	// decline after its first window cannot fall back (B37).
	streamed bool
	fields   [][]byte
	// uni: the last projection's glyph pairs, which EW5's loop merges as
	// the writer will (D1898).
	uni *port.Cells
	// carry: EW5's named strings across a cut (D1899, `mg-carry-*`), empty
	// on every other windowed render; marks, mbytes: its bookmark records
	// gathered by window for the file's end (D1900).
	carry, marks, mbytes port.Cells
	// links, lbytes: a windowed render's link and destination records
	// gathered by window for the file's end (EW9, D1906, D1907).
	links, lbytes port.Cells
	// plain: EW5's count pass's merged body glyph map, which every write
	// window's plain-glyph verdict reads (D1920, `tp-plain-index-of`);
	// empty while the pages are held and on every other windowed render.
	plain port.Cells
	// fwd, fids: EW5's forward facts (EW8, D1932): the document page of
	// every element the last pass recorded, read by the windows' page
	// references, and the resident document's id index (`xp-fwd-*`);
	// empty on every render whose units hold no page reference.
	fwd, fids port.Cells
}

func (w *genWindow) close(tag string, report bool) {
	if w.rows != nil {
		g := w.rows
		w.rows = nil
		if err := g.Close(); err != nil && report {
			panic(genFailure(tag, bulkgen.GrAtClose(), err))
		}
	}
}

// Test seam. Observe the actual buffer and the cut at the host boundary.
var windowProbe func([]byte, int32, int32)

// heldProbe, when set, sees each eager window loop that renders (D1903):
// whether its pages were held for `counter(pages)` (no count pass), and the
// held store at its largest, its pages and its cells.
var heldProbe func(held bool, pages, cells, index int32)

// heldPeak is heldProbe's measure of the held pages after a window: the
// cells of the window's own arena `hs` (since D1914 the index alone) and of
// the render's held store, its largest.
func heldPeak(w *genWindow, pages, cells, index *int32) {
	hs := &w.pdf[8]
	n := int64(port.CellsLen(hs))
	if w.heldStore != nil {
		n += w.heldStore.Cells()
	}
	if int32(n) > *cells {
		*cells, *pages, *index = int32(n), port.CellsAt(hs, 0), port.CellsLen(hs)
	}
}

func (w *genWindow) replaying() bool { return w.once && pull.PlReplays(&w.st) != 0 }

func replayFields(data []byte) string {
	out := port.NewBytes()
	pull.PlReplay(data, out)
	return string(port.BytesBlob(out))
}

// changed refuses a source whose rows differ from an earlier pass's (B38):
// in any pass and whatever was written, never a fallback.
func (w *genWindow) changed(tag string) {
	cause := port.NewBytes()
	bulkgen.GrChanged(cause)
	panic(genFailure(tag, w.index, errors.New(string(port.BytesBlob(cause)))))
}

// A late decline on a one-shot source must resume the open cursor.
// Convert field data to the old memo only on this fallback.
func (w *genWindow) decline(tag string, memo *genMemo, rejected ...string) bool {
	if w.streamed && pull.PlWritten(&w.st) != 0 {
		// Part of the file is already the embedder's. A fallback would
		// append a second file to it, so refuse by name instead.
		w.changed(tag)
	}
	if w.once && w.account != nil {
		take := &genTake{tag: tag, frame: w.frame, done: true}
		for _, fields := range w.fields {
			take.chunks = append(take.chunks, replayFields(fields))
		}
		take.chunks = append(take.chunks, rejected...)
		for w.rows != nil && pull.PlLast(&w.st) == 0 {
			chunk, ok, err := w.rows.Next(int(bulkgen.GrWant(0)))
			if err != nil {
				panic(genFailure(tag, int32(len(take.chunks)), err))
			}
			if !ok {
				break
			}
			bulkgen.GrCharge(w.account, size32(len(chunk)), 1)
			take.chunks = append(take.chunks, chunk)
		}
		memo.takes = append(memo.takes, take)
	}
	w.close(tag, true)
	return false
}

// streamed: writer is the embedder's (RenderTo), not a buffer the caller
// can discard on a decline (Render).
func (e *Engine) renderWindows(writer io.Writer, streamed bool, source string, m Medium, memo *genMemo) bool {
	if len(e.gens) != 1 || len(e.cfg.expanders) != 1 || e.cfg.answer != nil || !e.cfg.onlyWindowSetting() || len(e.cfg.sheets) > 1 {
		return false
	}
	reg := e.cfg.expanders[0]
	tag := reg.name
	if len(memo.takes) != 0 || strings.Count(source, "<"+tag) != 1 || !strings.Contains(source, "<"+tag+"></"+tag+">") || pull.PlSource([]byte(strings.ToLower(source))) == 0 {
		return false
	}
	w := &genWindow{once: !reg.gen.replayable, streamed: streamed}
	defer w.close(tag, false)
	pull.PlOpen(&w.st)
	for pull.PlPhase(&w.st) < 3 {
		// Only this expansion opens the source. Its empty shadow holds the
		// frame until a window can be materialised. Re-enter the same lazy
		// expansion for each window with the cursor already installed.
		e.expandAs(source, true, &genMemo{window: w})
		if w.invalid || (w.rows == nil && !w.replaying()) {
			return w.decline(tag, memo)
		}
		w.index = 0
		for {
			for want := pull.PlWant(&w.st); want > 0; want = pull.PlWant(&w.st) {
				var chunk string
				if w.replaying() {
					if int(w.index) == len(w.fields) {
						if pull.PlEnd(&w.st) != 0 {
							w.changed(tag)
						}
						break
					}
					chunk = replayFields(w.fields[w.index])
				} else {
					value, ok, err := w.rows.Next(int(want))
					if err != nil {
						panic(genFailure(tag, w.index, err))
					}
					if !ok {
						// A replayable source read other rows than
						// the first pass did: an error, not a decline.
						if pull.PlEnd(&w.st) != 0 {
							w.changed(tag)
						}
						break
					}
					chunk = value
					bulkgen.GrCharge(w.account, size32(len(chunk)), 1)
				}
				data := []byte(chunk)
				if pull.PlChunk(&w.st, data, size32(len(w.buf))) != 0 {
					return w.decline(tag, memo, chunk)
				}
				if w.once && !w.replaying() {
					fields := port.NewBytes()
					if pull.PlValues(data, fields) != 0 {
						return w.decline(tag, memo, chunk)
					}
					w.fields = append(w.fields, port.BytesBlob(fields))
				}
				w.index++
				w.buf = append(w.buf, chunk...)
			}
			if pull.PlResident(&w.st) > 0 {
				d := e.expandAs(source, true, &genMemo{window: w})
				d.renderOwned = true
				d.resolve(e)
				d.fillFaces()
				if w.invalid || d.projectsAgain() {
					return w.decline(tag, memo)
				}
				p := e.project(d, m)
				if d.blockMarks == nil || port.CellsLen(d.blockMarks) == 0 || pull.PlReason(&w.st) != 0 {
					return w.decline(tag, memo)
				}
				if pull.PlPhase(&w.st) == 2 {
					e.emitTo(p, d, writer, true)
				}
			} else if port.CellsLen(&w.summary) == 0 {
				return w.decline(tag, memo)
			}
			// After the projection: a first window whose column widths
			// are known turns the measure pass into the count pass (4a).
			phase := pull.PlPhase(&w.st)
			cut := pull.PlAdvance(&w.st)
			if windowProbe != nil {
				windowProbe(w.buf, cut, phase)
			}
			if cut < 0 {
				w.close(tag, true)
				w.buf = nil
				break
			}
			w.buf = append(w.buf[:0], w.buf[cut:]...)
		}
	}
	return true
}
