//go:build gc && (amd64 || arm64) && (darwin || linux || windows)

package port

// goroutineKey is the running goroutine's runtime `g` pointer, read from the
// register or thread slot the Go ABI keeps it in: no system call. An execution
// frame is keyed by it (D1829): every limit and setting read looked its frame
// up by asking the kernel for the thread id, 10.5 s of a 127.6 s windowed
// render and 11% of an eager one (bulk-generators-spike §32.5).
//
// A `g` is reused once its goroutine exits, which cannot hand a stale frame to
// a new goroutine: a frame is stored only between `Enter` and its restoration,
// both on the goroutine that holds the `g` for that whole span.
func goroutineKey() uint64

// keyPinsThread: the key needs the goroutine pinned to its thread.
const keyPinsThread = false
