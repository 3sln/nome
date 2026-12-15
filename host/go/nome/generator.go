package nome

// BULK GENERATORS (BG3a, D1698; SPEC 2.0.5): a data-driven expander for a
// custom element. The embedder's open function answers a Frame -- the head
// and tail of the host's shadow root -- and a Generator, whose Next is pulled
// for chunks of rows until it says they have ended. Rows go into the shadow
// root only, between the head and the tail.
//
// TODAY THE CHUNKS ARE DRAINED AT EXPANSION, in order, into the shadow root,
// which is byte for byte the document with the same rows written as a
// declarative shadow root. The cursor below answers chunk i whoever asks --
// the drain today, a layout window when BG2b-4 lays a host out a page window
// at a time -- from the memo when it has it and from the generator when it
// does not, so that change needs no API change.
//
// WHAT IS KIN'S (`nome.bulkgen`): the `want` hint, the `generated-bytes`
// and `work` charges and the `generator-failed` sentence. What is here is
// the embedder's object, its strings and the memo, which kin cannot hold.

import (
	"strings"

	"nome/bulkgen"
	"nome/port"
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
	takes []*genTake
	at    int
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
