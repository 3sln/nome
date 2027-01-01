// The Go half of nome's host ports.
//
// @kin:link:ns: nome.port

// Package port is the runtime nome's generated code calls. It is not part of
// the supported API: the published module places it under internal/ (D1571),
// so only nome's own packages import it.
package port

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
)

// @kin:link:form:utf8-len: {:template "port.Utf8Len({0})" :import "nome/port" :arity 1}
//
// `:import` IS GO'S ALONE, and it is why the payload is opaque to kin. Rust
// reaches a sibling module by path, and Java and C# take a fully qualified
// name, so none of the three needs a header line -- Go does, and says so here
// rather than anywhere kin would have to understand it.
func Utf8Len(s string) int32 {
	return int32(len(s))
}

// @kin:link:form:blob-len: {:template "port.BlobLen({0})" :import "nome/port" :arity 1}
func BlobLen(b []byte) int32 {
	return int32(len(b))
}

// @kin:link:form:blob-slice: {:template "port.BlobSlice({0}, {1}, {2})" :import "nome/port" :arity 3}
//
// BlobSlice is bytes `from` to `to` of a blob, shared where the target can
// (B15: a pack's entries are read where they lie).
func BlobSlice(b []byte, from, to int32) []byte {
	return b[from:to:to]
}

// @kin:link:form:blob-u8: {:template "port.BlobU8({0}, {1})" :import "nome/port" :arity 2}
func BlobU8(b []byte, i int32) int32 {
	return int32(b[i])
}

// @kin:link:form:blob-u16: {:template "port.BlobU16({0}, {1})" :import "nome/port" :arity 2}
func BlobU16(b []byte, i int32) int32 {
	return int32(b[i])<<8 | int32(b[i+1])
}

// @kin:link:form:blob-i16: {:template "port.BlobI16({0}, {1})" :import "nome/port" :arity 2}
func BlobI16(b []byte, i int32) int32 {
	return int32(int16(BlobU16(b, i)))
}

// ------------------------------------------------------------- the Cells
//
// See the Rust half for why this exists and what the rule is.
type Cells struct {
	V []int32
}

func NewCells() *Cells {
	return &Cells{}
}

// @kin:link:form:cells-len: {:template "port.CellsLen({0})" :import "nome/port" :arity 1 :view {:bind "{0}.V" :template "int32(len({0}))"}}
func CellsLen(c *Cells) int32 {
	return int32(len(c.V))
}

// @kin:link:form:cells-at: {:template "port.CellsAt({0}, {1})" :import "nome/port" :arity 2 :view {:bind "{0}.V" :template "{0}[{1}]"}}
func CellsAt(c *Cells, i int32) int32 {
	return c.V[i]
}

// @kin:link:form:cells-set: {:template "port.CellsSet({0}, {1}, {2})" :import "nome/port" :arity 3 :view {:bind "{0}.V" :template "{0}[{1}] = {2}"}}
func CellsSet(c *Cells, i int32, v int32) {
	c.V[i] = v
}

// @kin:link:form:cells-push: {:template "port.CellsPush({0}, {1})" :import "nome/port" :arity 2}
func CellsPush(c *Cells, v int32) int32 {
	if len(c.V) >= ArenaCeiling {
		ArenaRefused(int64(len(c.V)) + 1)
	}
	c.V = append(c.V, v)
	return int32(len(c.V) - 1)
}

// @kin:link:form:cells-drop: {:template "port.CellsDrop({0}, {1})" :import "nome/port" :arity 2}
func CellsDrop(c *Cells, n int32) {
	c.V = c.V[:n]
}

// @kin:link:form:cells-release: {:template "port.CellsRelease({0})" :import "nome/port" :arity 1}
//
// D1633: empty, AND its storage given back -- `cells-drop` to nought keeps
// the capacity, which is what a scratch arena reused every turn wants and
// what an arena dead for the rest of a long run does not (the text cache's
// records once the rounds settle). The arena stays usable: it grows again
// from nothing.
func CellsRelease(c *Cells) {
	c.V = nil
}

// @kin:link:form:cells-swap: {:template "port.CellsSwap({0}, {1})" :import "nome/port" :arity 2}
//
// D1654: two arenas' contents exchanged, nothing copied: the named-page flow
// keeps a laid-out model per page geometry and swaps the page's into the one
// the page reads (kin/footflow.kin), where a copy was the whole model a page.
func CellsSwap(a *Cells, b *Cells) {
	a.V, b.V = b.V, a.V
}

// @kin:link:form:cells-fill: {:template "port.CellsFill({0}, {1}, {2})" :import "nome/port" :arity 3}
//
// `n` copies of `v` pushed at once, answering the new length: what a `while`
// of `cells-push` does, in one growth instead of a doubling per power of two.
// A table cleared to -1 or 0 before use (deflate's chains, emit's glyph
// widths) is the user. No `n` above zero, no change.
func CellsFill(c *Cells, n int32, v int32) int32 {
	if n > 0 {
		at := len(c.V)
		if int64(at)+int64(n) > ArenaCeiling {
			ArenaRefused(int64(at) + int64(n))
		}
		c.V = append(c.V, make([]int32, n)...)
		if v != 0 {
			w := c.V[at:]
			for i := range w {
				w[i] = v
			}
		}
	}
	return int32(len(c.V))
}

// @kin:link:form:cells-append: {:template "port.CellsAppend({0}, {1}, {2}, {3})" :import "nome/port" :arity 4}
//
// `from`'s cells `at`..`at+n` pushed onto `c` at once, answering the new
// length: the copy loop every arena-to-arena move was, as one `memmove`. Out
// of range is the same panic the loop's `cells-at` was; no `n` above zero
// reads nothing. `c` and `from` are two arenas (Rust would refuse one twice).
func CellsAppend(c *Cells, from *Cells, at int32, n int32) int32 {
	if n > 0 {
		if int64(len(c.V))+int64(n) > ArenaCeiling {
			ArenaRefused(int64(len(c.V)) + int64(n))
		}
		c.V = append(c.V, from.V[at:at+n]...)
	}
	return int32(len(c.V))
}

// THE MOST CELLS ONE ARENA HOLDS (D1691): kin's `lk-arena-ceiling`, the
// same number in all four hosts. An arena's index is an int32 in every
// host, and C#'s Array.MaxLength (2,147,483,591) is the smallest array the
// four can make, so a Cells or Bytes that would grow past it is refused BY
// NAME here, where it grows -- never a length that wraps negative (Go's
// `int32(len)`), a row read through a wrapped index, or (Java, C#) a
// doubling that overflows. `ArenaRefused` is also the port form kin calls
// when a size it computes in 64 bits is past it (`lk-arena-room`).
const ArenaCeiling = 2147483591

// arenaRoom refuses an arena of `have` cells that `n` more would carry past
// the ceiling: the parallel stages' merges append a worker's output whole.
func arenaRoom(have int, n int) {
	if int64(have)+int64(n) > ArenaCeiling {
		ArenaRefused(int64(have) + int64(n))
	}
}

// @kin:link:form:arena-refused: {:template "port.ArenaRefused({0})" :import "nome/port" :arity 1}
func ArenaRefused(cells int64) int32 {
	panic(fmt.Sprintf("arena-ceiling: this document needs %d cells in one arena, past the %d "+
		"one arena holds in every host -- render it as smaller documents.", cells, int64(ArenaCeiling)))
}

// ------------------------------------------------------------- the Bytes
//
// HK.0's `Bytes` (`nome.lang`): an owned, growable byte run kin writes and
// reads, and views as a `Blob` (the slice itself, no copy).
type Bytes struct {
	V []byte
}

func NewBytes() *Bytes { return &Bytes{} }

func BytesLen(b *Bytes) int32 { return int32(len(b.V)) }

func BytesAt(b *Bytes, i int32) int32 { return int32(b.V[i]) }

func BytesPush(b *Bytes, v int32) int32 {
	if len(b.V) >= ArenaCeiling {
		ArenaRefused(int64(len(b.V)) + 1)
	}
	b.V = append(b.V, byte(v))
	return int32(len(b.V) - 1)
}

func BytesDrop(b *Bytes, n int32) int32 {
	b.V = b.V[:n]
	return n
}

func BytesBlob(b *Bytes) []byte { return b.V }

// @kin:link:form:sink-i32: {:template "port.SinkI32({0}, {1})" :import "nome/port" :arity 2}
func SinkI32(s *strings.Builder, v int32) {
	// DIGITS ON THE STACK, not a string per cell (D1315): a bundle is
	// millions of cells. Same text as `strconv.Itoa`.
	var buf [12]byte
	s.Write(strconv.AppendInt(buf[:0], int64(v), 10))
	s.WriteByte(' ')
}

// @kin:link:form:resource-get: {:template "port.ResourceGet({0})" :import "nome/port" :arity 1 :throws true}
// RETURNS ITS FAILURE, which is Go's whole convention -- and which a
// host-linked form had no way to ask kin to generate until kin `8a4a0cb`.
// See the note in the Rust half.
func ResourceGet(url string) ([]byte, error) {
	if path, ok := strings.CutPrefix(url, "file:"); ok {
		b, err := os.ReadFile(path)
		if err != nil {
			return nil, fmt.Errorf("file: %s: %v", path, err)
		}
		return b, nil
	}
	if body, ok := strings.CutPrefix(url, "test:"); ok {
		return []byte(body), nil
	}
	scheme, _, _ := strings.Cut(url, ":")
	return nil, fmt.Errorf(
		"no resolver is registered for the `%s:` scheme in `%s` -- register one, "+
			"or correct the URL. A scheme nome does not know is an error rather "+
			"than an empty resource.", scheme, url)
}

// THE CLOCK AND THE ENTROPY ARE NOT PORTS ANY MORE (D1415). Nothing in kin
// reads a clock -- the writer takes its dates from the document -- and the
// random bytes encryption needs reach kin in the emission job, read by the
// host layer (`nome.Config.Entropy`) from the engine's own config rather than
// from a process-wide `NOME_FIXED_ENTROPY`.

// @kin:link:form:limit-of: {:template "port.LimitOf({0})" :import "nome/port" :arity 1}
func LimitOf(kind int32) int32 {
	if v, ok := configuredInput(kind, true); ok {
		return v
	}
	name, def := limitSpec(kind)
	if v, ok := os.LookupEnv("NOME_LIMIT_" + name); ok {
		n, err := strconv.Atoi(v)
		if err == nil {
			return int32(n)
		}
	}
	return def
}

// @kin:link:form:limit-breach: {:template "port.LimitBreach({0}, {1})" :import "nome/port" :arity 2}
func LimitBreach(kind int32, actual int32) int32 { return LimitBreachAt(kind, actual, LimitOf(kind)) }

// @kin:link:form:limit-breach-at: {:template "port.LimitBreachAt({0}, {1}, {2})" :import "nome/port" :arity 3}
func LimitBreachAt(kind int32, actual int32, bound int32) int32 {
	name, _ := limitSpec(kind)
	panic(fmt.Sprintf(
		"the %s limit is %d and this document reached %d. Raise it with "+
			"NOME_LIMIT_%s, or find out why the document needs that much -- a "+
			"limit is a bound on nome, not a statement about the document.",
		strings.ToLower(strings.ReplaceAll(name, "_", " ")), bound, actual, name))
}

// A SETTING IS A CHOICE AND NOT A BOUND, which is why it is a second pair of
// forms and not a seventh limit. `nome.settings` says which settings exist and
// what values each one may have; this says what each is called and what it is
// when nobody said. The environment is the low-level poke, the way
// NOME_LIMIT_DEPTH is: an embedder says `PDF/A-2a` through its own API.
//
// @kin:link:form:setting-of: {:template "port.SettingOf({0})" :import "nome/port" :arity 1}
func SettingOf(kind int32) int32 {
	// WHAT A HOST INSTALLED, FIRST. SPEC 5.5: a setting is read through the port
	// by a call that takes only its own name, so a host cannot HAND one over --
	// it installs it where the port can see it. An embedder's config wins over
	// the environment because the environment is the POKE a gate uses from
	// outside and not the surface.
	if v, ok := configuredInput(kind, false); ok {
		return v
	}
	name, def := settingSpec(kind)
	if v, ok := os.LookupEnv("NOME_SETTING_" + name); ok {
		n, err := strconv.Atoi(v)
		if err == nil {
			return int32(n)
		}
	}
	return def
}

// ---------------------------------------------------------------- the Task port
//
// SPEC 6: STRUCTURED FORK/JOIN and not a dependency-graph scheduler. Submit work
// within a scope, join before the scope closes, and let the caller's own structure
// express dependencies.
//
// AND IT IS THE HOST'S AND NOT KIN'S. The core never spawns and holds no closures, so
// there is nothing for kin to submit; what kin does is make the independent units
// NAMEABLE. The host submits them.
//
// THREE RULES, AND THE THIRD IS THE ONE THIS SIGNATURE ENFORCES: results are merged
// IN SUBMISSION ORDER, not completion order. `TaskRun` answers a slice indexed by
// submission, so a caller cannot see completion order even if it wanted to -- which
// is what makes the output independent of scheduling.
//
// THE EXECUTOR (PP0, D1472; docs/research/parallel-pages.md §2). WHERE a
// unit runs is the embedder's, through the config: a fixed parallel-for that
// calls `job(i)` exactly once for every i in [0, n), on any goroutines, and
// returns when all have returned. Nil is the serial default, which is the
// byte reference. `ParallelFor` wraps the job before handing it over, so an
// executor never sees settings, failures or results: the wrapper enters the
// caller's execution context on whatever thread runs a unit, catches the
// unit's failure into the unit's own slot and counts the unit. After the
// executor returns, a unit that ran zero or two times, or had not finished,
// is a broken executor (`executor-contract`); otherwise the LOWEST-INDEX
// failure is re-raised, the one the serial loop would have reached first.
// The thread count never reaches kin: the units are a function of the
// document, and every merge reads the slots in index order.

// Executor runs job(i) once for every i in [0, n) and returns when all have
// returned. It may run them on any goroutines, in any order, at once.
type Executor func(n int, job func(i int))

// TasksParallel is whether `NOME_TASKS=parallel` asks for the stock workers
// where no executor is configured: `bb repeat`'s and `bb tasks`'s poke from
// outside. SERIAL IS THE DEFAULT AND STAYS THE DEFAULT until a benchmark on a
// real document says otherwise (SPEC 6).
func TasksParallel() bool {
	return os.Getenv("NOME_TASKS") == "parallel"
}

// CascadeBatch is the batch `NOME_CASCADE_BATCH` asks the cascade for (EW10,
// D1912): the gates' poke from outside, as NOME_TASKS is, so every corpus
// document can be cascaded a few positions at a time and held to the whole
// list's rows. 0 (unset, or not a positive number) is kin's default
// (`cw-batch-default`).
func CascadeBatch() int32 {
	n, err := strconv.Atoi(os.Getenv("NOME_CASCADE_BATCH"))
	if err != nil || n <= 0 || n > 1<<30 {
		return 0
	}
	return int32(n)
}

// Workers is the stock executor: k goroutines, the caller's among them, pull
// indices from one atomic counter; k < 2 is the serial loop. A unit's panic
// is caught, every other unit still runs, and the lowest-index panic is
// re-raised after the join. Under `ParallelFor` each worker enters the
// caller's execution frame ONCE PER RUN, not once a unit (H3): the frame is
// read on the calling thread before the workers start.
func Workers(k int) Executor {
	if k < 2 {
		return serialExecutor
	}
	return func(n int, job func(int)) {
		workers := k
		if n < workers {
			workers = n
		}
		if workers < 2 {
			serialExecutor(n, job)
			return
		}
		var context *ExecutionContext
		if frame := currentFrame(); frame != nil {
			context = frame.owner
		}
		failures := make([]any, n)
		var next atomic.Int64
		pull := func() {
			for {
				i := int(next.Add(1) - 1)
				if i >= n {
					return
				}
				func() {
					defer func() {
						if r := recover(); r != nil {
							failures[i] = r
						}
					}()
					job(i)
				}()
			}
		}
		var wg sync.WaitGroup
		wg.Add(workers - 1)
		for w := 1; w < workers; w++ {
			go func() {
				defer wg.Done()
				if context != nil {
					leave := context.Enter()
					defer leave()
				}
				pull()
			}()
		}
		pull()
		wg.Wait()
		for _, failure := range failures {
			if failure != nil {
				panic(failure)
			}
		}
	}
}

// serialExecutor is the default: every unit, in index order, on the caller's
// thread; the first failure is re-raised after the last unit.
func serialExecutor(n int, job func(int)) {
	var first any
	for i := 0; i < n; i++ {
		func() {
			defer func() {
				if r := recover(); r != nil && first == nil {
					first = r
				}
			}()
			job(i)
		}()
	}
	if first != nil {
		panic(first)
	}
}

// ParallelFor runs job(i) for every i in [0, n) through the running
// execution's executor: the config's; else, under `NOME_TASKS=parallel`, the
// stock workers at GOMAXPROCS; else serially. Every unit sees the caller's
// settings, limits and hyphenation in a frame of its own, so what one unit
// installs neither another unit nor the caller sees. A unit that calls
// `ParallelFor` again runs the inner loop serially (no nested parallelism).
func ParallelFor(n int, job func(i int)) {
	if n <= 0 {
		return
	}
	var executor Executor
	// ST13 (D1636): the caller's frame is looked up ONCE a call. A lookup
	// was a system call on the thread's id (D1829 keys it by goroutine,
	// without one), and the
	// serial default ran three of them and one more a unit: 5% of a Go
	// render went to them under `ZlibEach`, `RowsEach` and `TapeEach`.
	caller := currentFrame()
	if caller != nil {
		executor = caller.executor
	}
	// ONE UNIT IS NOT WORTH A GOROUTINE, and saying so here rather than at
	// every call site is the point of having one runner.
	serial := false
	if n == 1 {
		executor, serial = serialExecutor, true
	} else if executor == nil {
		executor, serial = serialExecutor, true
		if TasksParallel() {
			executor, serial = Workers(runtime.GOMAXPROCS(0)), false
		}
	}
	context := snapshotFrame(caller)
	context.executor = nil
	// The caller's thread runs in the units' context too, so the serial loop
	// and a pool that uses the caller's thread take the wrapper's fast path.
	leave, entered := context.enter()
	defer leave()
	failures := make([]any, n)
	ran := make([]atomic.Int32, n)
	executor(n, func(i int) {
		if i < 0 || i >= n {
			panic(fmt.Sprintf("executor-contract: the executor asked for unit %d of %d", i, n))
		}
		defer ran[i].Add(1)
		defer func() {
			if r := recover(); r != nil {
				failures[i] = r
			}
		}()
		// THE SERIAL LOOP runs every unit on this goroutine, whose thread
		// `enter` locked and whose frame it installed: that frame, without
		// asking the thread again.
		var frame *executionFrame
		if serial {
			frame = entered
		} else {
			frame = currentFrame()
		}
		if frame != nil && frame.owner == context {
			// A FRESH COPY A UNIT, so no unit sees another's installs.
			frame.settings = copyInputs(context.settings)
			frame.limits = copyInputs(context.limits)
			job(i)
			return
		}
		leave := context.Enter()
		defer leave()
		job(i)
	})
	for i := range ran {
		if got := ran[i].Load(); got != 1 {
			panic(fmt.Sprintf("executor-contract: unit %d of %d had run %d times when the executor returned; an executor runs every unit exactly once and returns after all have finished", i, n, got))
		}
	}
	for _, failure := range failures {
		if failure != nil {
			panic(failure)
		}
	}
}

// Zlib is `nome.deflate`'s `dz-zlib`, which the port cannot import: the
// engine layer sets it (PP1, D1479). Nil leaves `ZlibEach` answering 0, and
// kin deflates the window itself.
var Zlib func(src, out, tmp, st, head, prev, best, toks *Cells) int32

// zlibScratch is one worker's deflate arenas, reused unit after unit (D1465
// H8/H9): `dz-zlib` resets every one it writes, so a reused arena gives the
// bytes a fresh one does.
type zlibScratch struct{ src, out, tmp, st, head, prev, best, toks *Cells }

var zlibScratchPool = sync.Pool{New: func() any {
	return &zlibScratch{NewCells(), NewCells(), NewCells(), NewCells(), NewCells(), NewCells(), NewCells(), NewCells()}
}}

// @kin:link:form:zlib-each: {:template "port.ZlibEach({0}, {1}, {2}, {3})" :import "nome/port" :arity 4}
//
// ZlibEach is PP1's job form (D1479): the (start, length) spans of `raw`,
// each deflated by `dz-zlib` as an independent unit through the running
// executor (`ParallelFor`), appended to `streams` IN SPAN ORDER with each
// stream's length pushed to `lens`. Answers 1, or 0 when no deflater is
// registered and nothing was done.
func ZlibEach(raw, spans, streams, lens *Cells) int32 {
	if Zlib == nil {
		return 0
	}
	n := len(spans.V) / 2
	outs := make([][]int32, n)
	ParallelFor(n, func(i int) {
		s := zlibScratchPool.Get().(*zlibScratch)
		defer zlibScratchPool.Put(s)
		at, length := spans.V[2*i], spans.V[2*i+1]
		s.src.V = append(s.src.V[:0], raw.V[at:at+length]...)
		Zlib(s.src, s.out, s.tmp, s.st, s.head, s.prev, s.best, s.toks)
		outs[i] = append([]int32(nil), s.out.V...)
	})
	for _, o := range outs {
		arenaRoom(len(streams.V), len(o))
		streams.V = append(streams.V, o...)
		lens.V = append(lens.V, int32(len(o)))
	}
	return 1
}

// Tape is `nome.emitloop`'s `ep-tagged-page-tape`, set by the engine layer
// (PP2, D1480). Nil leaves `TapeEach` answering 0, and kin builds the tapes.
var Tape func(steps, placed, windows, frags, colours, borders, radii, texts, runs, images, lattice *Cells, page, mode int32, path, quad, tape, index, geo, tags *Cells) int32

// tapeScratch is one worker's tape arenas, reused unit after unit.
type tapeScratch struct{ path, quad, tape *Cells }

var tapeScratchPool = sync.Pool{New: func() any {
	return &tapeScratch{NewCells(), NewCells(), NewCells()}
}}

// tapeInputs is what `TapeInputs` handed over for the `TapeEach` that
// follows on the same thread: the calling thread's execution frame carries it.

// @kin:link:form:tape-inputs: {:template "port.TapeInputs({0}, {1}, {2}, {3}, {4}, {5}, {6}, {7}, {8}, {9})" :import "nome/port" :arity 10}
//
// TapeInputs hands `TapeEach` its first ten read-only inputs (a form takes at
// most ten arguments). Kept on the calling thread's execution frame; outside
// one it keeps nothing, and `TapeEach` answers 0.
func TapeInputs(steps, placed, windows, frags, colours, borders, radii, texts, runs, images *Cells) int32 {
	if frame := currentFrame(); frame != nil {
		frame.tapeInputs = []*Cells{steps, placed, windows, frags, colours, borders, radii, texts, runs, images}
	}
	return 0
}

// @kin:link:form:tape-each: {:template "port.TapeEach({0}, {1}, {2}, {3}, {4}, {5}, {6}, {7}, {8})" :import "nome/port" :arity 9}
//
// TapeEach is PP2's job form (D1480): pages `first` to `end`, each one's
// display list built by `ep-tagged-page-tape` as an independent unit through
// the running executor (`ParallelFor`), appended to `tapes` IN PAGE ORDER
// with each tape's (start, length) pushed to `spans`. Its first ten inputs
// came from `TapeInputs`; all are shared and only read. Answers 1, or 0 when
// no tape builder is registered or no inputs were handed over.
func TapeEach(lattice *Cells, first, end, mode int32, index, geo, tags, tapes, spans *Cells) int32 {
	frame := currentFrame()
	if Tape == nil || frame == nil || len(frame.tapeInputs) != 10 {
		return 0
	}
	in := frame.tapeInputs
	frame.tapeInputs = nil
	n := int(end - first)
	outs := make([][]int32, n)
	ParallelFor(n, func(i int) {
		s := tapeScratchPool.Get().(*tapeScratch)
		defer tapeScratchPool.Put(s)
		s.tape.V = s.tape.V[:0]
		Tape(in[0], in[1], in[2], in[3], in[4], in[5], in[6], in[7], in[8], in[9], lattice, first+int32(i), mode, s.path, s.quad, s.tape, index, geo, tags)
		outs[i] = append([]int32(nil), s.tape.V...)
	})
	for _, o := range outs {
		spans.V = append(spans.V, int32(len(tapes.V)), int32(len(o)))
		arenaRoom(len(tapes.V), len(o))
		tapes.V = append(tapes.V, o...)
	}
	return 1
}

// FontJob is `nome.emitloop`'s `ep-font-job`, set by the engine layer (PP3,
// D1481). Nil leaves `FontEach` answering 0, and kin prepares the faces.
var FontJob func(faces [][]byte, keeps, kspan, uni *Cells, flate, f int32, rec, out, tmp, st, head, prev, best, toks *Cells) int32

// @kin:link:form:font-each: {:template "port.FontEach({0}, {1}, {2}, {3}, {4}, {5}, {6})" :import "nome/port" :arity 7}
//
// FontEach is PP3's job form (D1481): every face's `ep-font-job` record (its
// checks, subset and compressed streams) made as an independent unit through
// the running executor (`ParallelFor`), appended to `recs` IN FACE ORDER with
// each record's (start, length) pushed to `rspans`. Every input is shared and
// only read; a unit's arenas are its own. Answers 1, or 0 when no font job is
// registered.
func FontEach(faces [][]byte, keeps, kspan, uni *Cells, flate int32, recs, rspans *Cells) int32 {
	if FontJob == nil {
		return 0
	}
	n := len(faces)
	outs := make([][]int32, n)
	ParallelFor(n, func(i int) {
		rec := NewCells()
		s := zlibScratchPool.Get().(*zlibScratch)
		defer zlibScratchPool.Put(s)
		FontJob(faces, keeps, kspan, uni, flate, int32(i), rec, s.out, s.tmp, s.st, s.head, s.prev, s.best, s.toks)
		outs[i] = rec.V
	})
	for _, o := range outs {
		rspans.V = append(rspans.V, int32(len(recs.V)), int32(len(o)))
		arenaRoom(len(recs.V), len(o))
		recs.V = append(recs.V, o...)
	}
	return 1
}

// RasterJob is `nome.emitfile`'s `ef-raster-job`, set by the engine layer
// (D1714). Nil leaves `RasterEach` answering 0, and kin rasterises the pages.
var RasterJob func(tapes, spans *Cells, faces [][]byte, data, rows *Cells, bgbase, dpi, page int32, out *Cells) int32

// @kin:link:form:raster-each: {:template "port.RasterEach({0}, {1}, {2}, {3}, {4}, {5}, {6}, {7}, {8}, {9})" :import "nome/port" :arity 10}
//
// RasterEach is D1714's job form: pages 0 to n of a window, each one's
// `ef-raster-job` (its rasterisation under a budget of its own and its PNG
// datastream) made as an independent unit through the running executor
// (`ParallelFor`), appended to `outs` IN PAGE ORDER with each stream's
// (start, length) pushed to `ospans`. Every input is shared and only read.
// Answers 1, or 0 when no raster job is registered.
func RasterEach(tapes, spans *Cells, faces [][]byte, data, rows *Cells, bgbase, dpi, n int32, outs, ospans *Cells) int32 {
	if RasterJob == nil {
		return 0
	}
	res := make([][]int32, n)
	ParallelFor(int(n), func(i int) {
		out := NewCells()
		RasterJob(tapes, spans, faces, data, rows, bgbase, dpi, int32(i), out)
		res[i] = out.V
	})
	for _, o := range res {
		ospans.V = append(ospans.V, int32(len(outs.V)), int32(len(o)))
		arenaRoom(len(outs.V), len(o))
		outs.V = append(outs.V, o...)
	}
	return 1
}

// ------------------------------------------------- the raster port (seam v3)
//
// B27 RQ8, VT-100..VT-106: an embedder-supplied raster backend draws the
// raster units (PNG pages; PDF/SVG raster islands; filter primitives) that
// `nome.rasterroute` routes to it -- by the `quality` setting's tier, the
// capabilities and frame formats it declares -- from the unit lowered to
// raster tape v3 (`nome.rastertape`, docs/raster-backend.md). The resources
// a unit names (fonts, images, pictures, gradients) are defined on the
// backend's session once, by content id, before the first unit that names
// them. Thin plumbing: words out as little-endian bytes, the backend's
// samples back in, a failure raised by name.

// RasterFrameFormat is the pixel format a unit is drawn and answered in (VT-102,
// `nome.frameformat`): Sample "u8" | "u16" | "f16"; Alpha "premultiplied" |
// "straight"; Primaries "srgb" | "display-p3" | "rec2020"; Transfer "srgb" |
// "bt709" | "pq" | "hlg" | "linear"; ReferenceWhite in nits; Compositing
// "srgb" | "linear", the space blends and filters work in.
type RasterFrameFormat struct {
	Sample, Alpha, Primaries, Transfer string
	ReferenceWhite                     int
	Compositing                        string
}

// RasterRect is a device-pixel rectangle, x0 and y0 inside, x1 and y1 past.
type RasterRect struct{ X0, Y0, X1, Y1 int }

// RasterDamage is a frame's changed-region hint (VT-105): the frame
// identified by Previous was the last one drawn on this unit's surface, and
// every pixel outside Regions is the same in this frame.
type RasterDamage struct {
	Previous uint64
	Regions  []RasterRect
}

// RasterUnit is one unit to draw. Kind is "png-page", "filter-island",
// "backdrop-island", "svg-filter-island", "conic-island" or
// "filter-primitive"; Index the page (or -1). Surface and Frame identify a
// frame of a sequence (0 outside one). Tape is the raster tape v3 stream.
type RasterUnit struct {
	Kind                       string
	Index, Width, Height, DPI  int
	Format                     RasterFrameFormat
	Surface, Frame             uint64
	Damage                     *RasterDamage
	Tape                       []byte
}

// RasterResource is a resource a unit names by id (VT-103). Kind "font"
// (Data the font file), "image" (Data straight RGBA8, Width x Height, red
// first; Flags 1 smooth sampling), "picture" or "gradient" (Data the
// resource's raster tape words, little-endian), or "empty" (an image of
// nothing, Width x Height).
type RasterResource struct {
	ID                   uint64
	Kind                 string
	Width, Height, Flags int
	Data                 []byte
}

// RasterBackend makes sessions that draw raster units.
type RasterBackend interface {
	// Name is the backend's own name, for diagnostics.
	Name() string
	// Capabilities are the raster tape words (drawing and frame format)
	// the backend supports; a word nome does not know is ignored.
	Capabilities() []string
	// Concurrency is "concurrent" (a session's Render and notices may run
	// on several goroutines at once; Open, Define and Close never overlap
	// each other) or "serial" (one session call at a time, in the order
	// made). A backend bound to one thread (a GPU context) owns that thread
	// and forwards its calls to it.
	Concurrency() string
	// Open starts a session: one top-level render, or one scene.
	Open() (RasterSession, error)
}

// RasterSession holds a backend's state for one render or scene.
type RasterSession interface {
	// Define gives the session a resource; each id is defined once.
	Define(r RasterResource) error
	// Render draws the unit into dst, Width x Height x 4 samples in the
	// unit's format. With a Damage hint dst holds the previous frame's
	// pixels and only the regions need drawing; otherwise it is zeroed.
	Render(u RasterUnit, dst []byte) error
	// Close releases the session; nothing is called on it after.
	Close() error
}

// RasterNoticer is an optional RasterSession method: one sentence a unit,
// saying which rasteriser drew it and why. It may be called concurrently.
type RasterNoticer interface {
	RasterNotice(note string)
}

// RasterInstall is a backend with its capability bits (kin's `rt-cap-of`
// of each word, which the engine layer computes).
type RasterInstall struct {
	Backend RasterBackend
	Caps    int64
	Serial  bool
}

// rasterRun is a top-level execution's use of a backend: the session,
// opened at its first unit and closed when the execution ends, and the ids
// it holds.
type rasterRun struct {
	install *RasterInstall
	mu      sync.Mutex
	session RasterSession
	opened  bool
	failed  error
	defined map[uint64]bool
	// serial is a serial backend's one-call-at-a-time lock.
	serial sync.Mutex
}

func newRasterRun(r *RasterInstall) *rasterRun {
	if r == nil {
		return nil
	}
	return &rasterRun{install: r, defined: map[uint64]bool{}}
}

// call runs f as the backend's concurrency allows: one call at a time for
// a serial backend, and for a concurrent one's opening, defining and
// closing (`exclusive`); a concurrent backend's Render and notices run as
// they come.
func (run *rasterRun) call(exclusive bool, f func()) {
	if run.install.Serial {
		run.serial.Lock()
		defer run.serial.Unlock()
	}
	if exclusive {
		run.mu.Lock()
		defer run.mu.Unlock()
	}
	f()
}

func guarded(f func() error) (err error) {
	defer func() {
		if p := recover(); p != nil {
			err = fmt.Errorf("it panicked: %v", p)
		}
	}()
	return f()
}

func (run *rasterRun) open(w, h int32) RasterSession {
	run.call(true, func() {
		if run.opened {
			return
		}
		run.opened = true
		run.failed = guarded(func() error {
			s, err := run.install.Backend.Open()
			run.session = s
			if err == nil && s == nil {
				err = fmt.Errorf("it opened no session")
			}
			return err
		})
	})
	if run.failed != nil {
		RasterBackendFailed(run.install.Backend.Name(), w, h, run.failed.Error())
	}
	return run.session
}

// close ends the run's session, when one was opened.
func (run *rasterRun) close() {
	if run == nil {
		return
	}
	run.call(true, func() {
		if run.session != nil {
			guarded(run.session.Close)
			run.session = nil
		}
	})
}

// EnvRasterBackend answers the backend `NOME_RASTER_BACKEND` names when no
// config installed one -- the gates' poke from outside, as NOME_SETTING_*
// is: `builtin-tape` (the built-in behind the port) is the only value; set
// by the engine layer, which owns the built-in's kin.
var EnvRasterBackend func(name string) *RasterInstall

// RasterWord is the engine layer's `rr-unit-word` (field -1) and
// `ff-word` (fields 0..5): a unit kind's or a format code's word.
var RasterWord func(field, code int32) string

var envRasterOnce sync.Once
var envRaster *RasterInstall

func envRasterInstall() *RasterInstall {
	envRasterOnce.Do(func() {
		if name := os.Getenv("NOME_RASTER_BACKEND"); name != "" && EnvRasterBackend != nil {
			envRaster = EnvRasterBackend(name)
		}
	})
	return envRaster
}

func currentRaster() *rasterRun {
	if frame := currentFrame(); frame != nil {
		return frame.raster
	}
	return nil
}

// @kin:link:form:raster-backend-caps: {:template "port.RasterBackendCaps()" :import "nome/port" :arity 0}
//
// RasterBackendCaps is the installed backend's capability bits, or -1 when
// none is installed (the built-in draws every unit).
func RasterBackendCaps() int64 {
	if r := currentRaster(); r != nil {
		return r.install.Caps
	}
	return -1
}

// RasterBackendFailed raises the named failure (`raster-backend-failed`):
// the backend returned an error, panicked, or answered the wrong number of
// bytes. The SDK's boundary turns it into an *Error like every refusal.
func RasterBackendFailed(name string, w, h int32, why string) {
	panic(fmt.Sprintf("raster-backend-failed: the raster backend %q failed on a %dx%d unit: %s", name, w, h, why))
}

func rasterID(hi, lo int32) uint64 { return uint64(uint32(hi))<<32 | uint64(uint32(lo)) }

// @kin:link:form:raster-backend-has: {:template "port.RasterBackendHas({0}, {1})" :import "nome/port" :arity 2}
//
// RasterBackendHas answers 1 when the session holds resource (hi, lo).
func RasterBackendHas(hi, lo int32) int32 {
	r := currentRaster()
	if r == nil {
		return 0
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.defined[rasterID(hi, lo)] {
		return 1
	}
	return 0
}

func (run *rasterRun) define(res RasterResource) {
	s := run.open(int32(res.Width), int32(res.Height))
	var err error
	run.call(true, func() {
		if run.defined[res.ID] {
			return
		}
		err = guarded(func() error { return s.Define(res) })
		if err == nil {
			run.defined[res.ID] = true
		}
	})
	if err != nil {
		RasterBackendFailed(run.install.Backend.Name(), int32(res.Width), int32(res.Height), "defining a "+res.Kind+": "+err.Error())
	}
}

var rasterKinds = []string{"empty", "font", "image", "picture", "gradient"}

// @kin:link:form:raster-backend-define: {:template "port.RasterBackendDefine({0}, {1}, {2}, {3}, {4}, {5}, {6})" :import "nome/port" :arity 7}
//
// RasterBackendDefine defines an image, picture, gradient or empty resource
// on the session: an image's words are straight RGBA, red in the low byte;
// any other resource's words cross as they are.
func RasterBackendDefine(kind, hi, lo, w, h, flags int32, words *Cells) int32 {
	r := currentRaster()
	if r == nil || kind < 0 || int(kind) >= len(rasterKinds) {
		RasterBackendFailed("", w, h, "no raster backend is installed")
	}
	data := make([]byte, 4*len(words.V))
	for i, v := range words.V {
		u := uint32(v)
		data[4*i], data[4*i+1], data[4*i+2], data[4*i+3] = byte(u), byte(u>>8), byte(u>>16), byte(u>>24)
	}
	r.define(RasterResource{ID: rasterID(hi, lo), Kind: rasterKinds[kind], Width: int(w), Height: int(h), Flags: int(flags), Data: data})
	return 0
}

// @kin:link:form:raster-backend-define-font: {:template "port.RasterBackendDefineFont({0}, {1}, {2})" :import "nome/port" :arity 3}
//
// RasterBackendDefineFont defines a font resource: the face's file bytes.
func RasterBackendDefineFont(hi, lo int32, face []byte) int32 {
	r := currentRaster()
	if r == nil {
		RasterBackendFailed("", 0, 0, "no raster backend is installed")
	}
	r.define(RasterResource{ID: rasterID(hi, lo), Kind: "font", Data: face})
	return 0
}

func rasterWord(field, code int32) string {
	if RasterWord == nil {
		return ""
	}
	return RasterWord(field, code)
}

// rasterUnitOf reads `nome.rasterroute`'s unit header (words 0..17, the
// regions) and its stream.
func rasterUnitOf(c []int32) (RasterUnit, int, bool) {
	if len(c) < 18 {
		return RasterUnit{}, 0, false
	}
	u := RasterUnit{Kind: rasterWord(-1, c[0]), Index: int(c[1]), Width: int(c[2]), Height: int(c[3]), DPI: int(c[4]),
		Format: RasterFrameFormat{Sample: rasterWord(0, c[5]), Alpha: rasterWord(1, c[6]), Primaries: rasterWord(2, c[7]),
			Transfer: rasterWord(3, c[8]), ReferenceWhite: int(c[9]), Compositing: rasterWord(5, c[10])},
		Surface: rasterID(c[11], c[12]), Frame: rasterID(c[13], c[14])}
	at := 18
	if n := int(c[17]); n >= 0 {
		if 18+4*n > len(c) {
			return RasterUnit{}, 0, false
		}
		d := &RasterDamage{Previous: rasterID(c[15], c[16])}
		for i := 0; i < n; i++ {
			r := c[18+4*i:]
			d.Regions = append(d.Regions, RasterRect{int(r[0]), int(r[1]), int(r[2]), int(r[3])})
		}
		u.Damage = d
		at = 18 + 4*n
	}
	sample := 1
	if c[5] != 0 {
		sample = 2
	}
	tape := make([]byte, 4*(len(c)-at))
	for i, v := range c[at:] {
		x := uint32(v)
		tape[4*i], tape[4*i+1], tape[4*i+2], tape[4*i+3] = byte(x), byte(x>>8), byte(x>>16), byte(x>>24)
	}
	u.Tape = tape
	return u, sample, true
}

// @kin:link:form:raster-backend-draw: {:template "port.RasterBackendDraw({0}, {1})" :import "nome/port" :arity 2}
//
// RasterBackendDraw hands the session a unit (`nome.rasterroute`'s words)
// and leaves its w x h x 4 samples in `out`, one cell each (a u16 or f16
// sample its 16 bits). `out` arrives holding the previous frame's samples
// when the unit carries regions. Answers 0; any failure is
// `raster-backend-failed`.
func RasterBackendDraw(unit, out *Cells) int32 {
	r := currentRaster()
	u, sample, ok := rasterUnitOf(unit.V)
	w, h := int32(u.Width), int32(u.Height)
	if r == nil {
		RasterBackendFailed("", w, h, "no raster backend is installed")
	}
	if !ok {
		RasterBackendFailed(r.install.Backend.Name(), w, h, "the unit is malformed")
	}
	s := r.open(w, h)
	n := int64(u.Width) * int64(u.Height) * 4
	dst := make([]byte, n*int64(sample))
	if u.Damage != nil && int64(len(out.V)) == n {
		for i, v := range out.V {
			if sample == 1 {
				dst[i] = byte(v)
			} else {
				dst[2*i], dst[2*i+1] = byte(v), byte(v>>8)
			}
		}
	}
	var err error
	r.call(false, func() { err = guarded(func() error { return s.Render(u, dst) }) })
	if err != nil {
		RasterBackendFailed(r.install.Backend.Name(), w, h, err.Error())
	}
	out.V = out.V[:0]
	arenaRoom(0, int(n))
	if sample == 1 {
		for _, b := range dst {
			out.V = append(out.V, int32(b))
		}
	} else {
		for i := 0; i+1 < len(dst); i += 2 {
			out.V = append(out.V, int32(uint32(dst[i])|uint32(dst[i+1])<<8))
		}
	}
	clampAnswer(out.V)
	return 0
}

// clampAnswer makes a backend's answer premultiplied 8-bit samples as
// `su-set` would (VT-172): each sample at most 255, each colour at most its
// pixel's alpha. `rr-answer` takes the answer as the surface's samples.
func clampAnswer(v []int32) {
	for i := 0; i+3 < len(v); i += 4 {
		a := min(max(v[i+3], 0), 255)
		v[i+3] = a
		for k := i; k < i+3; k++ {
			v[k] = min(max(v[k], 0), 255, a)
		}
	}
}

// @kin:link:form:raster-backend-note: {:template "port.RasterBackendNote({0})" :import "nome/port" :arity 1}
//
// RasterBackendNote gives the session a unit's sentence, when it takes them
// (`RasterNoticer`); before the session's first unit, there is none to tell.
func RasterBackendNote(line []byte) int32 {
	r := currentRaster()
	if r == nil {
		return 0
	}
	s := r.open(0, 0)
	if n, ok := s.(RasterNoticer); ok {
		r.call(false, func() { guarded(func() error { n.RasterNotice(string(line)); return nil }) })
	}
	return 0
}

// RowsJob is `nome.paintfill`'s `pf-rows-job`, set by the engine layer (PP3,
// D1487). Nil leaves `RowsEach` answering 0, and kin runs the units itself.
var RowsJob func(boxes, nodes *Cells, t []byte, rows, sizes, lens, dims *Cells, i int32, rec *Cells) int32

// @kin:link:form:rows-each: {:template "port.RowsEach({0}, {1}, {2}, {3}, {4}, {5}, {6}, {7}, {8}, {9})" :import "nome/port" :arity 10}
//
// RowsEach is PP3's paint-row job form (D1487): `units` runs of boxes, each
// one's background, border and radii rows made by `pf-rows-job` as an
// independent unit through the running executor (`ParallelFor`), appended
// to `recs` IN UNIT ORDER with each record's (start, length) pushed to
// `rspans`. Every input is shared and only read; a unit's record is its own.
// Answers 1, or 0 when no row job is registered.
func RowsEach(boxes, nodes *Cells, t []byte, rows, sizes, lens, dims *Cells, units int32, recs, rspans *Cells) int32 {
	if RowsJob == nil {
		return 0
	}
	n := int(units)
	outs := make([][]int32, n)
	ParallelFor(n, func(i int) {
		rec := NewCells()
		RowsJob(boxes, nodes, t, rows, sizes, lens, dims, int32(i), rec)
		outs[i] = rec.V
	})
	// D1758: `recs` held at every unit's rows summed, at once.
	total := len(recs.V)
	for _, o := range outs {
		total += len(o)
	}
	arenaRoom(0, total)
	CellsReserve(recs, int32(total))
	for _, o := range outs {
		rspans.V = append(rspans.V, int32(len(recs.V)), int32(len(o)))
		arenaRoom(len(recs.V), len(o))
		recs.V = append(recs.V, o...)
	}
	return 1
}

// TextJob is `nome.textpass`'s `tp-lift-job`, set by the engine layer (PP4,
// D1496). Nil leaves `TextEach` answering 0, and the walk breaks every
// paragraph itself.
var TextJob func(boxes, kids, nodes, attrs, text *Cells, t []byte, rows, sizes, lens *Cells, faces [][]byte,
	ff, fnm, ftx, cover, ranges, memo, facts, model, lns, texts, intr, bands, auto, widths, lmetrics,
	lastBase, up, bparents, ubidi, bface, seen, owidths, lifted *Cells, root, rmode, u int32,
	wmemo, wpd, wwc, out *Cells) int32

// textScratch is one worker's caches for one `TextEach` call: the memo copy,
// the positioning digests and the word-shape cache. A fresh pool each call,
// so nothing a worker cached reaches another pass or document.
type textScratch struct{ memo, pd, wc, out *Cells }

// @kin:link:form:text-inputs: {:template "port.TextInputs({0}, {1}, {2}, {3}, {4}, {5}, {6}, {7}, {8}, {9})" :import "nome/port" :arity 10}
//
// TextInputs hands `TextEach` ten more of its thirty arenas, in order (a form
// takes at most ten arguments). Kept on the calling thread's execution frame;
// outside one it keeps nothing, and `TextEach` answers 0.
func TextInputs(a0, a1, a2, a3, a4, a5, a6, a7, a8, a9 *Cells) int32 {
	if frame := currentFrame(); frame != nil {
		if len(frame.textInputs) >= 30 {
			frame.textInputs = nil
		}
		frame.textInputs = append(frame.textInputs, a0, a1, a2, a3, a4, a5, a6, a7, a8, a9)
	}
	return 0
}

// ParallelConfigured reports whether this execution has a parallel executor:
// the config's, or `NOME_TASKS=parallel`'s. A job form whose merge costs
// something at one thread (PP4) runs its jobs only then.
func ParallelConfigured() bool {
	if frame := currentFrame(); frame != nil && frame.executor != nil {
		return true
	}
	return TasksParallel()
}

// @kin:link:form:text-each: {:template "port.TextEach({0}, {1}, {2}, {3}, {4}, {5}, {6}, {7})" :import "nome/port" :arity 8}
//
// TextEach is PP4's job form (D1496): `units` runs of the text pass's lifted
// paragraphs, each broken by `tp-lift-job` as an independent unit through the
// running executor (`ParallelFor`), the records appended to `outs` IN UNIT
// ORDER with each unit's (start, length) pushed to `ospans`. Its first thirty
// arenas came from three `TextInputs`; the job writes only its own
// paragraphs' rows of the shared ones (the race detector checks it,
// `TestTextJobsGiveKinsBytes`). Answers 1, or 0 when no job is registered,
// nothing was handed over or the executor is serial: the walk then breaks
// every paragraph itself, which is the byte reference. A negative `units`
// only asks whether it would run jobs (1) or not (0), and keeps the inputs.
func TextEach(lifted *Cells, t []byte, faces [][]byte, root, rmode, units int32, outs, ospans *Cells) int32 {
	if units < 0 {
		if TextJob != nil && ParallelConfigured() {
			return 1
		}
		return 0
	}
	frame := currentFrame()
	if frame == nil {
		return 0
	}
	in := frame.textInputs
	frame.textInputs = nil
	if TextJob == nil || len(in) != 30 || !ParallelConfigured() {
		return 0
	}
	n := int(units)
	res := make([][]int32, n)
	pool := sync.Pool{New: func() any { return &textScratch{NewCells(), NewCells(), NewCells(), NewCells()} }}
	ParallelFor(n, func(i int) {
		s := pool.Get().(*textScratch)
		defer pool.Put(s)
		s.out.V = s.out.V[:0]
		TextJob(in[0], in[1], in[2], in[3], in[4], t, in[5], in[6], in[7], faces,
			in[8], in[9], in[10], in[11], in[12], in[13], in[14], in[15], in[16], in[17], in[18], in[19],
			in[20], in[21], in[22], in[23], in[24], in[25], in[26], in[27], in[28], in[29], lifted,
			root, rmode, int32(i), s.memo, s.pd, s.wc, s.out)
		res[i] = append([]int32(nil), s.out.V...)
	})
	for _, o := range res {
		ospans.V = append(ospans.V, int32(len(outs.V)), int32(len(o)))
		arenaRoom(len(outs.V), len(o))
		outs.V = append(outs.V, o...)
	}
	return 1
}

// FactsJob is `nome.layoutfill`'s `lo-facts-job`, set by the engine layer
// (PP5, D1501). Nil leaves `FactsEach` answering 0, and kin runs the units
// itself (or, asked first, the loop).
var FactsJob func(boxes, kids, nodes, source, rows, sizes, lens, imgs, wmd, present, parents *Cells, t []byte, dims *Cells, i int32, rec *Cells) int32

// @kin:link:form:facts-inputs: {:template "port.FactsInputs({0}, {1}, {2}, {3}, {4}, {5}, {6}, {7}, {8}, {9})" :import "nome/port" :arity 10}
//
// FactsInputs hands `FactsEach` its first ten read-only inputs (a form takes
// at most ten arguments). Kept on the calling thread's execution frame;
// outside one it keeps nothing, and `FactsEach` answers 0.
func FactsInputs(boxes, kids, nodes, source, rows, sizes, lens, imgs, wmd, present *Cells) int32 {
	if frame := currentFrame(); frame != nil {
		frame.factsInputs = []*Cells{boxes, kids, nodes, source, rows, sizes, lens, imgs, wmd, present}
	}
	return 0
}

// @kin:link:form:facts-each: {:template "port.FactsEach({0}, {1}, {2}, {3}, {4}, {5})" :import "nome/port" :arity 6}
//
// FactsEach is PP5's job form (D1501): `units` runs of boxes, each one's
// layout facts and box-model rows made by `lo-facts-job` as an independent
// unit through the running executor (`ParallelFor`), appended to `recs` IN
// UNIT ORDER with each record's (start, length) pushed to `rspans`. Its first
// ten inputs came from `FactsInputs`; all are shared and only read, and a
// unit's record is its own. Answers 1, or 0 when no job is registered,
// nothing was handed over or the executor is serial. A negative `units` only
// asks whether it would run jobs (1) or not (0): with the serial default
// kin's loop is the byte reference and nothing is planned.
func FactsEach(parents *Cells, t []byte, dims *Cells, units int32, recs, rspans *Cells) int32 {
	if units < 0 {
		if FactsJob != nil && ParallelConfigured() {
			return 1
		}
		return 0
	}
	frame := currentFrame()
	if frame == nil {
		return 0
	}
	in := frame.factsInputs
	frame.factsInputs = nil
	if FactsJob == nil || len(in) != 10 || !ParallelConfigured() {
		return 0
	}
	n := int(units)
	outs := make([][]int32, n)
	ParallelFor(n, func(i int) {
		rec := NewCells()
		FactsJob(in[0], in[1], in[2], in[3], in[4], in[5], in[6], in[7], in[8], in[9], parents, t, dims, int32(i), rec)
		outs[i] = rec.V
	})
	for _, o := range outs {
		rspans.V = append(rspans.V, int32(len(recs.V)), int32(len(o)))
		arenaRoom(len(recs.V), len(o))
		recs.V = append(recs.V, o...)
	}
	return 1
}

// TaskRun runs n independent units through `ParallelFor` and answers their
// results IN SUBMISSION ORDER.
//
// SLOTS AND NOT A CHANNEL, which is rule 3 made structural: a channel would
// deliver in completion order and the merge would have to sort it back, and a
// merge that CAN see completion order is a merge that can be got wrong. Each
// task writes its own slot and nothing reads another's.
func TaskRun(n int, f func(int) any) []any {
	out := make([]any, n)
	ParallelFor(n, func(i int) { out[i] = f(i) })
	return out
}

// Unscoped installed inputs are retained for low-level diagnostics. SDK calls
// use their engine's execution context; these defaults cannot change a render.
var installed = map[int32]int32{}
var installedLimits = map[int32]int32{}

func InstallLimit(kind int32, value int32, ok bool)   { installInput(kind, value, ok, true) }
func InstallSetting(kind int32, value int32, ok bool) { installInput(kind, value, ok, false) }

// ExecutionContext stores configured port inputs. Each SDK execution enters a
// fresh thread-local frame; the context itself is immutable and shareable.
// Scheduling and thread-local storage are host I/O; settings/limits policy is Kin's.
type ExecutionContext struct {
	settings map[int32]int32
	limits   map[int32]int32
	// hyph is the engine's hyphenation dictionaries (B15): what it
	// registered, and the bundled ones after them; read-only once the context
	// exists.
	hyph *Hyphenation
	// executor is where `ParallelFor`'s units run (PP0, D1472): the
	// engine's config's, nil for the serial default.
	executor Executor
	// raster is the engine's raster backend (D1728), nil for the built-in.
	raster *RasterInstall
	// run is the running execution's use of it (VT-104), which a worker's
	// context shares; nil makes a run of its own when entered.
	run *rasterRun
}
type executionFrame struct {
	owner    *ExecutionContext
	settings map[int32]int32
	limits   map[int32]int32
	hyph     *Hyphenation
	executor Executor
	// raster is the execution's raster backend session (VT-104), nil for
	// the built-in.
	raster *rasterRun
	// tapeInputs is `TapeInputs`' hand-over to the next `TapeEach` (PP2).
	tapeInputs []*Cells
	// textInputs is `TextInputs`' hand-over to the next `TextEach` (PP4).
	textInputs []*Cells
	// factsInputs is `FactsInputs`' hand-over to the next `FactsEach` (PP5).
	factsInputs []*Cells
	// emission is the running emission's sink and spill (BG1a, D1623).
	emission *Emission
	// history is a scene's changed-region chain (VT5, VT-164): what the
	// next frame drawn on this thread follows.
	history *FrameHistory
}

// Hyphenation is an engine's registry blob (B15), built when a paragraph
// first asks for it: the dictionaries the engine registered
// (`nome.hyphenreg`'s packed blob) followed by the bundled ones
// (`HyphenationBundled`), merged by `HyphenationMerge`. With nothing
// registered it is the bundled blob itself, shared by every engine.
type Hyphenation struct {
	once sync.Once
	user []byte
	blob []byte
}

// HyphenationBundled answers the bundled dictionaries' registry blob
// (kin/hyphdefaults.kin), building it once; nil in a slim build, which
// leaves the bundled dictionaries out (SPEC "Bundled dictionaries").
var HyphenationBundled func() []byte

// HyphenationMerge is `nome.hyphenreg`'s `hr-merge`, which the port cannot
// import: two registry blobs as one, the first's dictionaries first.
var HyphenationMerge func(first, then []byte) []byte

// Blob is the registry, built on first use.
func (h *Hyphenation) Blob() []byte {
	if h == nil {
		return nil
	}
	h.once.Do(func() {
		h.blob = h.user
		if HyphenationBundled != nil {
			bundled := HyphenationBundled()
			if len(h.user) == 0 {
				h.blob = bundled
			} else if len(bundled) > 0 {
				h.blob = HyphenationMerge(h.user, bundled)
			}
		}
	})
	return h.blob
}

// executionFrames maps a goroutine (D1829; an OS thread before it) to its active frame. B21: a
// copy-on-write map behind an atomic pointer, not a sync.Map, because every
// setting and limit a stage reads looks its frame up here (dom's node bound
// once a node: 620,000 reads a 192-chapter book), and sync.Map boxed the
// thread id into an interface on every Load -- an allocation that, with the
// map's own indirections, made a read cost ~0.5 us on Darwin. Frames change
// only when an execution enters or leaves, under executionFramesMu.
var executionFrames atomic.Pointer[map[uint64]*executionFrame]
var executionFramesMu sync.Mutex

func loadFrame(id uint64) (*executionFrame, bool) {
	m := executionFrames.Load()
	if m == nil {
		return nil, false
	}
	f, ok := (*m)[id]
	return f, ok
}

func storeFrame(id uint64, f *executionFrame) {
	executionFramesMu.Lock()
	defer executionFramesMu.Unlock()
	next := map[uint64]*executionFrame{}
	if m := executionFrames.Load(); m != nil {
		for k, v := range *m {
			next[k] = v
		}
	}
	if f == nil {
		delete(next, id)
	} else {
		next[id] = f
	}
	executionFrames.Store(&next)
}

var executionFrameCount atomic.Int64
var installedMu sync.RWMutex

func copyInputs(in map[int32]int32) map[int32]int32 {
	out := make(map[int32]int32, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}
func NewExecutionContext(settings, limits map[int32]int32) *ExecutionContext {
	return &ExecutionContext{settings: copyInputs(settings), limits: copyInputs(limits)}
}

// WithHyphenation is the same context with an engine's registered
// hyphenation dictionaries (B15): `nome.hyphenreg`'s packed blob, which the
// text pass reads through `HyphenationPack`. The blob is shared, never copied
// or written.
func (c *ExecutionContext) WithHyphenation(pack []byte) *ExecutionContext {
	return c.withHyphenation(&Hyphenation{user: pack})
}

func (c *ExecutionContext) withHyphenation(h *Hyphenation) *ExecutionContext {
	out := &ExecutionContext{settings: c.settings, limits: c.limits, hyph: h, executor: c.executor, raster: c.raster, run: c.run}
	if h != nil && (len(h.user) > 0 || HyphenationBundled != nil) {
		hyphenationEver.Store(true)
	}
	return out
}

// WithExecutor is the same context with an engine's executor (PP0, D1472):
// where `ParallelFor`'s units run; nil is the serial default.
func (c *ExecutionContext) WithExecutor(e Executor) *ExecutionContext {
	return &ExecutionContext{settings: c.settings, limits: c.limits, hyph: c.hyph, executor: e, raster: c.raster, run: c.run}
}

// WithRaster is the same context with an engine's raster backend (D1728);
// nil is the built-in.
func (c *ExecutionContext) WithRaster(r *RasterInstall) *ExecutionContext {
	return &ExecutionContext{settings: c.settings, limits: c.limits, hyph: c.hyph, executor: c.executor, raster: r}
}

// hyphenationEver is whether any context has carried a registered or
// bundled dictionary: until one has, `HyphenationPack` answers without
// looking up the thread's frame, so a slim process that registers none pays
// one atomic load a hyphenating paragraph.
var hyphenationEver atomic.Bool
var installedHyph *Hyphenation

// @kin:link:form:hyphenation-pack: {:template "port.HyphenationPack()" :import "nome/port" :arity 0}
//
// HyphenationPack is the running engine's registered hyphenation
// dictionaries (B15), empty when it registered none. A job input like a
// setting: read through the port because the text pass is too deep in the
// call graph for a host to hand it down.
func HyphenationPack() []byte {
	if !hyphenationEver.Load() {
		return nil
	}
	if frame := currentFrame(); frame != nil {
		return frame.hyph.Blob()
	}
	installedMu.RLock()
	h := installedHyph
	installedMu.RUnlock()
	return h.Blob()
}

// PublishDefaults preserves the legacy unscoped diagnostic installation. It
// never changes an active execution, including one that constructs another engine.
func (c *ExecutionContext) PublishDefaults() {
	installedMu.Lock()
	defer installedMu.Unlock()
	for k, v := range c.settings {
		installed[k] = v
	}
	for k, v := range c.limits {
		installedLimits[k] = v
	}
	installedHyph = c.hyph
}
func currentFrame() *executionFrame {
	if executionFrameCount.Load() == 0 {
		return nil
	}
	// Without the goroutine key, pin even for an unscoped caller: the goroutine
	// cannot migrate between identifying its thread and loading its frame.
	if keyPinsThread {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
	}
	value, ok := loadFrame(goroutineKey())
	if !ok {
		return nil
	}
	return value
}

// Enter is a structured scope; the returned restoration must be deferred.
// Nested SDK calls on the same engine retain the current frame. Other engines,
// workers and concurrent executions each receive independent mutable copies.
func (c *ExecutionContext) Enter() func() {
	leave, _ := c.enter()
	return leave
}

// enter is `Enter`, answering the frame the calling thread now runs in.
func (c *ExecutionContext) enter() (func(), *executionFrame) {
	runtime.LockOSThread()
	entered := false
	defer func() {
		if !entered {
			runtime.UnlockOSThread()
		}
	}()
	id := goroutineKey()
	previous, had := loadFrame(id)
	if had && previous.owner == c {
		entered = true
		return runtime.UnlockOSThread, previous
	}
	frame := &executionFrame{owner: c, settings: copyInputs(c.settings), limits: copyInputs(c.limits), hyph: c.hyph, executor: c.executor, raster: c.run}
	// VT-104: an execution that is not a worker's has a run of its own --
	// the config's backend, or the gates' poke -- whose session ends with it.
	var own *rasterRun
	if frame.raster == nil {
		install := c.raster
		if install == nil {
			install = envRasterInstall()
		}
		own = newRasterRun(install)
		frame.raster = own
	}
	if !had {
		executionFrameCount.Add(1)
	}
	storeFrame(id, frame)
	entered = true
	return func() {
		own.close()
		if had {
			storeFrame(id, previous)
		} else {
			storeFrame(id, nil)
			executionFrameCount.Add(-1)
		}
		runtime.UnlockOSThread()
	}, frame
}
func snapshotExecution() *ExecutionContext {
	return snapshotFrame(currentFrame())
}

// snapshotFrame is `snapshotExecution` of a frame already looked up.
func snapshotFrame(frame *executionFrame) *ExecutionContext {
	if frame != nil {
		out := NewExecutionContext(frame.settings, frame.limits).withHyphenation(frame.hyph).WithExecutor(frame.executor)
		if frame.raster != nil {
			out.raster, out.run = frame.raster.install, frame.raster
		}
		return out
	}
	installedMu.RLock()
	defer installedMu.RUnlock()
	return NewExecutionContext(installed, installedLimits).withHyphenation(installedHyph)
}
func configuredInput(kind int32, limit bool) (int32, bool) {
	if frame := currentFrame(); frame != nil {
		if limit {
			v, ok := frame.limits[kind]
			return v, ok
		}
		v, ok := frame.settings[kind]
		return v, ok
	}
	installedMu.RLock()
	defer installedMu.RUnlock()
	if limit {
		v, ok := installedLimits[kind]
		return v, ok
	}
	v, ok := installed[kind]
	return v, ok
}
func installInput(kind, value int32, present, limit bool) {
	var target map[int32]int32
	if frame := currentFrame(); frame != nil {
		if limit {
			target = frame.limits
		} else {
			target = frame.settings
		}
	} else {
		installedMu.Lock()
		defer installedMu.Unlock()
		if limit {
			target = installedLimits
		} else {
			target = installed
		}
	}
	if present {
		target[kind] = value
	} else {
		delete(target, kind)
	}
}

// AND THE ONE WAY A SETTING CAN FAIL IS A VALUE THAT IS NOT ONE OF ITS VALUES.
// Like a breach, this never returns: a host that passed 7 for a three-valued
// setting has a bug, and treating it as the default would hide the bug behind
// a document that looks finished.
//
// @kin:link:form:setting-refused: {:template "port.SettingRefused({0}, {1})" :import "nome/port" :arity 2}
func SettingRefused(kind int32, actual int32) int32 {
	name, _ := settingSpec(kind)
	panic(fmt.Sprintf(
		"%d is not a value of the %s setting. Set NOME_SETTING_%s to one of "+
			"its own values -- a setting nome does not recognise is an error "+
			"rather than a default, because the alternative is a document "+
			"that looks finished.",
		actual, strings.ToLower(strings.ReplaceAll(name, "_", " ")), name))
}

func settingSpec(kind int32) (string, int32) {
	switch kind {
	case 0:
		return "EXTENSIONS", 0
	case 1:
		return "PROFILE_PART", 0
	case 2:
		return "PROFILE_LEVEL", 0
	case 3:
		return "PROFILE_UA", 0
	case 4:
		return "IMPOSE_MODE", 0
	case 5:
		return "IMPOSE_UP", 1
	case 6:
		return "DUPLEX", 0
	case 7:
		return "FONT_SOURCES", 0
	case 8:
		return "FORMS", 0
	case 9:
		return "OUTPUT_FORMAT", 0
	case 10:
		return "RASTER_DPI", 96
	case 11:
		return "SVG_TEXT", 0
	case 12:
		return "PRINCE_COMPAT", 0
	case 13:
		return "FILTER_DPI", 300
	case 14:
		return "EAGER_WINDOW_PAGES", 128
	case 15:
		return "SCENE", 0
	case 16:
		return "QUALITY", 0
	}
	return "UNKNOWN", 0
}

func limitSpec(kind int32) (string, int32) {
	switch kind {
	case 0:
		return "ROUNDS", 8
	case 1:
		return "DEPTH", 64
	case 2:
		return "NODES", 100000000
	case 3:
		return "BYTES", 67108864
	case 4:
		return "PAGES", 100000
	case 5:
		return "RESOURCE", 33554432
	case 6:
		return "EXPANSIONS", 100000
	case 7:
		return "PIXELS", 67108864
	case 8:
		return "PIXELS_TOTAL", 268435456
	case 9:
		return "FETCHES", 1024
	case 10:
		return "TREE_DEPTH", 128
	case 11:
		return "IMPORT_DEPTH", 32
	case 12:
		return "STAGE_MS", 300000
	case 13:
		return "ENTITIES", 1048576
	case 14:
		return "WORK", 8
	case 15:
		return "GENERATED_BYTES", 1073741824
	case 16:
		return "FRAMES", 1000000
	case 17:
		return "FRAME_WINDOW_BYTES", 1073741824
	case 18:
		return "MEDIA_BYTES", 1073741824
	}
	return "UNKNOWN", 0
}

// Directory facts and bounded file I/O only; kin owns the index and font policy.
// @kin:link:form:font-scan: {:template "port.FontScan({0}, {1})" :import "nome/port" :arity 2}
func FontScan(paths, stamp *Bytes) int32 {
	roots := []string{}
	if v, ok := os.LookupEnv("NOME_FONT_PATH"); ok {
		if v != "" {
			roots = filepath.SplitList(v)
		}
	} else {
		home, _ := os.UserHomeDir()
		switch runtime.GOOS {
		case "darwin":
			roots = []string{"/System/Library/Fonts", "/Library/Fonts", filepath.Join(home, "Library/Fonts")}
		case "windows":
			roots = []string{filepath.Join(os.Getenv("WINDIR"), "Fonts"), filepath.Join(os.Getenv("LOCALAPPDATA"), "Microsoft/Windows/Fonts")}
		default:
			roots = []string{"/usr/share/fonts", "/usr/local/share/fonts", filepath.Join(home, ".local/share/fonts"), filepath.Join(home, ".fonts")}
		}
	}
	facts, files := []string{}, []string{}
	for _, root := range roots {
		facts = append(facts, root+"\x00")
		filepath.WalkDir(root, func(path string, e os.DirEntry, err error) error {
			if err != nil {
				return nil
			}
			info, err := os.Stat(path)
			if err != nil {
				return nil
			}
			facts = append(facts, path+"\x00"+strconv.FormatInt(info.ModTime().UnixNano(), 10)+":"+strconv.FormatInt(info.Size(), 10)+"\x00")
			if !info.IsDir() {
				files = append(files, path)
			}
			return nil
		})
	}
	sort.Strings(facts)
	sort.Strings(files)
	for _, f := range facts {
		stamp.V = append(stamp.V, []byte(f)...)
	}
	for _, f := range files {
		paths.V = append(paths.V, []byte(f)...)
		paths.V = append(paths.V, 0)
	}
	return int32(len(files))
}

// @kin:link:form:font-read: {:template "port.FontRead({0}, {1}, {2})" :import "nome/port" :arity 3}
func FontRead(path []byte, most int32, out *Bytes) int32 {
	f, err := os.Open(string(path))
	if err != nil {
		return 0
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, int64(most)+1))
	if err != nil || len(b) > int(most) {
		return 0
	}
	out.V = append(out.V, b...)
	return 1
}

// R1 (D1286): A FACE THE RESOLVE STAGE LEFT PENDING was asked for. Kin's
// face selection calls this where it would have needed a bundled face that no
// used `font-family` list reached; the host notices the count moved, fills
// the pending faces asked for and runs the stage again. A process-wide
// counter, not a per-document one: another document's want can only cost
// this one a spurious refill, never a missed one.
var faceWants atomic.Int64

// FACE WANTS BY INDEX (B21): the count at which each face index was last
// asked for, so a host fills only the faces a stage asked for since it began
// -- not every pending face (16 MB a registered CJK pack face). An index past
// the table, or an overflow, is a want of every face. Raised with a
// compare-and-swap so a slower writer never lowers a later want.
const faceWantSlots = 4096

var faceWantAt [faceWantSlots + 1]atomic.Int64

func raiseWant(slot *atomic.Int64, n int64) {
	for {
		was := slot.Load()
		if was >= n || slot.CompareAndSwap(was, n) {
			return
		}
	}
}

// @kin:link:form:face-pending: {:template "port.FacePending({0})" :import "nome/port" :arity 1}
func FacePending(face int32) int32 {
	n := faceWants.Add(1)
	if face >= 0 && face < faceWantSlots {
		raiseWant(&faceWantAt[face], n)
	} else {
		raiseWant(&faceWantAt[faceWantSlots], n)
	}
	return 0
}

// FaceWants is how many times kin has asked for a pending face so far.
func FaceWants() int64 { return faceWants.Load() }

// FaceWantedSince is whether face index `face` was asked for after the
// count was `since` (or an index past the table was, which wants them all).
func FaceWantedSince(face int, since int64) bool {
	if faceWantAt[faceWantSlots].Load() > since {
		return true
	}
	return face >= 0 && face < faceWantSlots && faceWantAt[face].Load() > since
}
