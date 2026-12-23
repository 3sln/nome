//go:build gc && (darwin || linux || windows)

#include "textflag.h"

// func goroutineKey() uint64
TEXT ·goroutineKey(SB), NOSPLIT, $0-8
	MOVQ (TLS), AX
	MOVQ AX, ret+0(FP)
	RET
