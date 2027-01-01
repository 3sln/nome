// BG1a (D1623): the emission's sink and spill.
//
// @kin:link:ns: nome.port

package port

import (
	"io"
	"math"
	"strconv"
)

// An emission writes its file to the host's SINK as it goes (`sink-put`, from
// kin's `pw-flush`) and parks each 64-page window's deflated streams in a
// SPILL (`spill-put`) until the fonts are written, reading them back in page
// order (`spill-get`). Both live on the emitting thread's frame for one
// emission (`InstallEmission`); outside one `sink-put` answers 0 and
// `spill-put` -1, and kin keeps the bytes in its arenas exactly as before.

// SpillStore is the spill a host installs: appended to, read back at offsets.
type SpillStore interface {
	Write(p []byte) (int, error)
	ReadAt(p []byte, off int64) (int, error)
}

// Emission is one emission's sink and spill, and, in a windowed render, the
// render's held pages (D1914).
type Emission struct {
	Sink    func([]byte) error
	Spill   SpillStore
	Held    *HeldStore
	Written int64
	spilled int64
	buf     []byte
}

// PortFailure is a sink's or a spill's failure, carried by the panic that
// stops the render: `Error` is the named diagnostic, `Unwrap` the cause.
type PortFailure struct {
	Message string
	Err     error
}

func (f *PortFailure) Error() string { return f.Message }
func (f *PortFailure) Unwrap() error { return f.Err }

// InstallEmission puts e on the running execution's frame until the returned
// restoration runs. Outside an execution it installs nothing.
func InstallEmission(e *Emission) func() {
	frame := currentFrame()
	if frame == nil {
		return func() {}
	}
	was := frame.emission
	frame.emission = e
	return func() { frame.emission = was }
}

func currentEmission() *Emission {
	if frame := currentFrame(); frame != nil {
		return frame.emission
	}
	return nil
}

func (e *Emission) bytesOf(c *Cells, from, n int32) []byte {
	b := e.buf[:0]
	for _, v := range c.V[from : from+n] {
		b = append(b, byte(v))
	}
	e.buf = b
	return b
}

// @kin:link:form:sink-put: {:template "port.SinkPut({0})" :import "nome/port" :arity 1}
//
// SinkPut hands every cell of `out`, a byte each, to the installed sink.
// Answers 1, or 0 with no sink (the caller keeps the bytes); a sink that
// fails stops the render with `sink-failed`.
func SinkPut(out *Cells) int32 {
	e := currentEmission()
	if e == nil || e.Sink == nil {
		return 0
	}
	b := e.bytesOf(out, 0, int32(len(out.V)))
	if err := e.Sink(b); err != nil {
		panic(&PortFailure{Message: "sink-failed: the output writer refused the file's bytes after " +
			strconv.FormatInt(e.Written, 10) + " of them: " + err.Error(), Err: err})
	}
	e.Written += int64(len(b))
	return 1
}

// @kin:link:form:spill-put: {:template "port.SpillPut({0}, {1}, {2})" :import "nome/port" :arity 3}
//
// SpillPut appends `src`'s cells from..from+n, a byte each, to the installed
// spill and answers the spill offset they start at; -1 with no spill (the
// caller keeps them). A spill that fails, or would pass 2 GiB (offsets are
// cells), stops the render with `spill-failed`.
func SpillPut(src *Cells, from, n int32) int32 {
	e := currentEmission()
	if e == nil || e.Spill == nil {
		return -1
	}
	at := e.spilled
	if at+int64(n) > math.MaxInt32 {
		panic(&PortFailure{Message: "spill-failed: the spill would pass 2 GiB of deflated page streams"})
	}
	if _, err := e.Spill.Write(e.bytesOf(src, from, n)); err != nil {
		panic(&PortFailure{Message: "spill-failed: the spill refused " + strconv.Itoa(int(n)) +
			" bytes: " + err.Error(), Err: err})
	}
	e.spilled += int64(n)
	return int32(at)
}

// @kin:link:form:spill-get: {:template "port.SpillGet({0}, {1}, {2})" :import "nome/port" :arity 3}
//
// SpillGet appends the spill's bytes at..at+n to `dst`, a cell each, and
// answers n. A spill that fails stops the render with `spill-failed`.
func SpillGet(at, n int32, dst *Cells) int32 {
	e := currentEmission()
	if e == nil || e.Spill == nil {
		panic(&PortFailure{Message: "spill-failed: a page stream was spilled and no spill is installed"})
	}
	if cap(e.buf) < int(n) {
		e.buf = make([]byte, n)
	}
	b := e.buf[:n]
	if got, err := e.Spill.ReadAt(b, int64(at)); got < int(n) {
		if err == nil {
			err = io.ErrUnexpectedEOF
		}
		panic(&PortFailure{Message: "spill-failed: the spill could not read back " + strconv.Itoa(int(n)) +
			" bytes at " + strconv.Itoa(int(at)) + ": " + err.Error(), Err: err})
	}
	for _, v := range b {
		dst.V = append(dst.V, int32(v))
	}
	return n
}

// THE HELD PAGES' STORE (D1914, D1915). A windowed render that holds its
// pages for `counter(pages)` (D1902) keeps each page's record, which kin
// builds (`ep-held-store`), until its last window finishes them: one store a
// render, on the window loop's state, put on each window's emission. In
// memory (the default) the records go into pieces of heldPiece cells that
// are never moved or copied, so the store grows by its records alone: kin's
// one arena grew by a quarter a step, the old and the new storage both live
// at the step, about twice the records at the peak (D1910). NOT LOGIC: no
// cell changes, only where the records are kept. Given an opener (the
// embedder's `Config.Spill`, D1915), the records go to one spill it opens
// for the render at the first record, four little-endian bytes a cell, and
// only their offsets stay in memory.
type HeldStore struct {
	open   func() (SpillStore, error)
	spill  SpillStore
	pieces [][]int32
	at     []heldAt
	end    int64
	cells  int64
	buf    []byte
}

type heldAt struct {
	at int64
	n  int32
}

const heldPiece = 1 << 20

// NewHeldStore is a render's held store: in memory with open nil, else on
// the spill open answers (closed by Close when it can be).
func NewHeldStore(open func() (SpillStore, error)) *HeldStore {
	return &HeldStore{open: open}
}

// Cells is the cells the records hold.
func (h *HeldStore) Cells() int64 { return h.cells }

// Close gives back the store, the spill closed if it is an io.Closer.
func (h *HeldStore) Close() {
	if c, ok := h.spill.(io.Closer); ok {
		c.Close()
	}
	h.spill, h.pieces, h.at = nil, nil, nil
}

func (h *HeldStore) put(src []int32) int32 {
	n := int64(len(src))
	if h.open != nil && h.spill == nil {
		s, err := h.open()
		if err != nil {
			panic(&PortFailure{Message: "spill-failed: the held pages' spill could not be opened: " + err.Error(), Err: err})
		}
		h.spill = s
	}
	if h.spill != nil {
		b := h.buf[:0]
		for _, v := range src {
			b = append(b, byte(v), byte(v>>8), byte(v>>16), byte(v>>24))
		}
		h.buf = b
		if _, err := h.spill.Write(b); err != nil {
			panic(&PortFailure{Message: "spill-failed: the spill refused a held page of " +
				strconv.Itoa(len(b)) + " bytes: " + err.Error(), Err: err})
		}
		h.at = append(h.at, heldAt{h.end, int32(n)})
		h.end += 4 * n
	} else {
		last := len(h.pieces) - 1
		if last < 0 || int64(cap(h.pieces[last])-len(h.pieces[last])) < n {
			size := int64(heldPiece)
			if n > size {
				size = n
			}
			h.pieces = append(h.pieces, make([]int32, 0, size))
			last++
		}
		h.at = append(h.at, heldAt{int64(last)<<32 | int64(len(h.pieces[last])), int32(n)})
		h.pieces[last] = append(h.pieces[last], src...)
	}
	h.cells += n
	return int32(len(h.at) - 1)
}

func (h *HeldStore) get(k int32, dst *Cells) int32 {
	r := h.at[k]
	if h.spill == nil {
		piece := h.pieces[r.at>>32]
		off := int(r.at & 0xffffffff)
		dst.V = append(dst.V, piece[off:off+int(r.n)]...)
		return r.n
	}
	if cap(h.buf) < 4*int(r.n) {
		h.buf = make([]byte, 4*int(r.n))
	}
	b := h.buf[:4*int(r.n)]
	if got, err := h.spill.ReadAt(b, r.at); got < len(b) {
		if err == nil {
			err = io.ErrUnexpectedEOF
		}
		panic(&PortFailure{Message: "spill-failed: the spill could not read back a held page of " +
			strconv.Itoa(len(b)) + " bytes at " + strconv.FormatInt(r.at, 10) + ": " + err.Error(), Err: err})
	}
	for i := 0; i < len(b); i += 4 {
		dst.V = append(dst.V, int32(uint32(b[i])|uint32(b[i+1])<<8|uint32(b[i+2])<<16|uint32(b[i+3])<<24))
	}
	return r.n
}

// @kin:link:form:held-put: {:template "port.HeldPut({0}, {1}, {2})" :import "nome/port" :arity 3}
//
// HeldPut keeps `src`'s cells from..from+n as the render's next held record
// and answers its number, or -1 with no held store installed (the caller
// refuses the held pages). A spill that fails stops the render with
// `spill-failed`.
func HeldPut(src *Cells, from, n int32) int32 {
	e := currentEmission()
	if e == nil || e.Held == nil {
		return -1
	}
	return e.Held.put(src.V[from : from+n])
}

// @kin:link:form:held-get: {:template "port.HeldGet({0}, {1})" :import "nome/port" :arity 2}
//
// HeldGet appends held record k's cells to `dst` and answers their count; 0
// with no held store or no such record.
func HeldGet(k int32, dst *Cells) int32 {
	e := currentEmission()
	if e == nil || e.Held == nil || k < 0 || int(k) >= len(e.Held.at) {
		return 0
	}
	return e.Held.get(k, dst)
}

// FrameHistory is one chain of a scene's frames (VT5, VT-164; VT-105): the
// surface and frame ids the next frame is drawn as, and the history the
// frame before it left (its item keys and pixels), which the next frame's
// raster redraws from only where the two differ.
type FrameHistory struct {
	Surface, Frame uint64
	cells          *Cells
}

// InstallFrameHistory puts h on the running execution's frame until the
// returned restoration runs: the frame drawn meanwhile is h's next one.
func InstallFrameHistory(h *FrameHistory) func() {
	frame := currentFrame()
	if frame == nil {
		return func() {}
	}
	was := frame.history
	frame.history = h
	return func() { frame.history = was }
}

func currentHistory() *FrameHistory {
	if frame := currentFrame(); frame != nil {
		return frame.history
	}
	return nil
}

// @kin:link:form:frame-history-take: {:template "port.FrameHistoryTake({0}, {1})" :import "nome/port" :arity 2}
//
// FrameHistoryTake fills ids with the installed chain's [surface hi, lo,
// frame hi, lo] and moves the previous frame's history into before (no
// copy). Answers 1, or 0 with no chain (ids and before left empty).
func FrameHistoryTake(ids, before *Cells) int32 {
	ids.V = ids.V[:0]
	h := currentHistory()
	if h == nil {
		return 0
	}
	ids.V = append(ids.V, int32(uint32(h.Surface>>32)), int32(uint32(h.Surface)),
		int32(uint32(h.Frame>>32)), int32(uint32(h.Frame)))
	if h.cells != nil {
		before.V, h.cells.V = h.cells.V, before.V[:0]
	}
	return 1
}

// @kin:link:form:frame-history-keep: {:template "port.FrameHistoryKeep({0})" :import "nome/port" :arity 1}
//
// FrameHistoryKeep moves the history a frame left into the installed chain
// (no copy), for the next frame. Answers 1, or 0 with no chain.
func FrameHistoryKeep(after *Cells) int32 {
	h := currentHistory()
	if h == nil {
		return 0
	}
	if h.cells == nil {
		h.cells = NewCells()
	}
	h.cells.V, after.V = after.V, h.cells.V[:0]
	return 1
}

// @kin:link:form:frame-job-keep: {:template "port.FrameJobKeep({0}, {1}, {2}, {3}, {4})" :import "nome/port" :arity 5}
//
// FrameJobKeep is a deferring chain's hand-over of a lowered frame (VT-172).
// No Go chain defers (its windows draw whole frames in parallel, VT-164), so
// FrameHistoryTake never answers 2 and this answers 0.
func FrameJobKeep(head, tape, data, rows, budget *Cells) int32 {
	return 0
}
