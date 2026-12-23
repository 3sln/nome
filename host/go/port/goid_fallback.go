//go:build !(gc && (amd64 || arm64) && (darwin || linux || windows))

package port

// goroutineKey is the OS thread id where the runtime's `g` is not reachable
// from assembly; the caller pins the goroutine to its thread around it.
func goroutineKey() uint64 { return executionThreadID() }

const keyPinsThread = true
