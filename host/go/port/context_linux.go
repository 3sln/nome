package port

import "syscall"

func executionThreadID() uint64 { return uint64(syscall.Gettid()) }
