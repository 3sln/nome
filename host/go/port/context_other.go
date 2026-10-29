//go:build !darwin && !linux && !windows

package port

func executionThreadID() uint64 { panic("execution-context-unsupported-platform") }
