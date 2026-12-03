// The executor's types (PP0, D1472); `Config.Executor` and `Config.Threads`
// are in nome.go.

package nome

import "nome/port"

// Executor is where a render's independent units run (PP0, D1472; SPEC §6;
// docs/research/parallel-pages.md §2): a fixed parallel-for that calls
// job(i) exactly once for every i in [0, n), on any goroutines and in any
// order, and returns when all have returned. nome wraps each job before the
// executor sees it: the unit runs in the engine's execution context on
// whatever thread runs it, its panic is caught into its own slot, and the
// lowest-index failure is re-raised after the join. An executor that skips,
// repeats or abandons a unit is refused with `executor-contract`. THE THREAD
// COUNT NEVER CHANGES A BYTE: the units are a function of the document and
// every merge reads them in index order. Adapting a pool is a few lines, e.g.
// an `errgroup` with `SetLimit(k)` calling `g.Go` once an index.
type Executor = port.Executor

// Workers is the stock executor: k goroutines pulling unit indices from one
// counter, the calling goroutine among them, each entering the engine's
// execution context once per run. k < 2 is the serial loop.
func Workers(k int) Executor { return port.Workers(k) }
