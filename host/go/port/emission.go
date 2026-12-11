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

// Emission is one emission's sink and spill.
type Emission struct {
	Sink    func([]byte) error
	Spill   SpillStore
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
