package main

import (
	"nome/usedtext"
)

// wmCode and dirCode read the two keywords a logical fold needs from the
// text of a winning declaration.
//
// A SHARED FILE BECAUSE THREE GATES RUN THEIR OWN CASCADE. `bb absolute`,
// `bb computed` and the engine each build their own candidate arena, so each
// has to fold for itself -- and the first two are harnesses that can share a
// file the way `bb color` shares `valuefmt.go`. The third is the host, in a
// different package, and keeps its own copy.
//
// THE HOST SPELLS THE KEYWORD AND KIN OWNS THE CODE, which is the division
// D518 settled for a medium: a POSITION typed by hand drifts when a table is
// reordered, and a CSS keyword does not. What was worth removing is the
// SECOND and third copy of the spelling, not the spelling itself -- and now
// (HK.1) the spelling itself too: `nome.usedtext`'s `UtWritingModeOf`/
// `UtDirectionOf` read the keyword straight off the declaration's own bytes,
// the same primitive the host's `wmCode`/`dirCode` call. D563, D1034.
func wmCode(v string) int32 {
	b := []byte(v)
	return usedtext.UtWritingModeOf(b, 0, int32(len(b)))
}

func dirCode(v string) int32 {
	b := []byte(v)
	return usedtext.UtDirectionOf(b, 0, int32(len(b)))
}
