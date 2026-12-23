//go:build gc && (darwin || linux || windows)

#include "textflag.h"

// func goroutineKey() uint64
TEXT ·goroutineKey(SB), NOSPLIT, $0-8
	MOVD g, R0
	MOVD R0, ret+0(FP)
	RET
