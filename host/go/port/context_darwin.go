package port

import "syscall"

func executionThreadID() uint64 {
	id, _, err := syscall.RawSyscall(syscall.SYS_THREAD_SELFID, 0, 0, 0)
	if err != 0 {
		panic(err)
	}
	return uint64(id)
}
