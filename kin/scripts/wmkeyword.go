package main

import (
	"strings"

	"nome/wm"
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
// SECOND and third copy of the spelling, not the spelling itself. D563.
func wmCode(v string) int32 {
	switch strings.TrimSpace(v) {
	case "vertical-rl":
		return wm.WmVerticalRl()
	case "vertical-lr":
		return wm.WmVerticalLr()
	case "sideways-rl":
		return wm.WmSidewaysRl()
	case "sideways-lr":
		return wm.WmSidewaysLr()
	}
	return wm.WmHorizontalTb()
}

func dirCode(v string) int32 {
	if strings.TrimSpace(v) == "rtl" {
		return wm.WmRtl()
	}
	return wm.WmLtr()
}
