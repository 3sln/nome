package port

import "syscall"

var threadIDProc = syscall.NewLazyDLL("kernel32.dll").NewProc("GetCurrentThreadId")

func executionThreadID() uint64 { id, _, _ := threadIDProc.Call(); return uint64(id) }
