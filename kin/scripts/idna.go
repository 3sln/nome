// Does nome do UTS #46's processing the way Unicode says?
//
// The corpus is Unicode's own IdnaTestV2.txt, and the interesting part of
// this harness is what it does NOT score. A row carries the status codes a
// conformant implementation would raise, and three things can be true of
// one:
//
//   * it is governed by a flag nome sets to false -- VerifyDnsLength,
//     CheckHyphens, UseSTD3ASCIIRules -- and is not an error for nome at
//     all. `extract.py` has already removed those.
//   * it names a check nome makes. The row is scored: nome must refuse.
//   * it names a check nome has NOT written -- bidi, ContextJ, a leading
//     combining mark. nome will accept a name it should reject, so the row
//     is COUNTED and not scored, and the count is printed every run.
//
// A row whose codes are a mixture is still scored, because the check nome
// does make is enough to refuse it. That is 2826 of the 6396.
package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"nome/idna"
	"nome/port"
)

type row struct {
	Source   []int32  `json:"source"`
	Want     []int32  `json:"want"`
	Errors   []string `json:"errors"`
	Deferred []string `json:"deferred"`
}

func cells(cps []int32) *port.Cells {
	c := port.NewCells()
	for _, cp := range cps {
		port.CellsPush(c, cp)
	}
	return c
}

func text(c *port.Cells) string {
	var sb strings.Builder
	for i := int32(0); i < port.CellsLen(c); i++ {
		sb.WriteRune(rune(port.CellsAt(c, i)))
	}
	return sb.String()
}

func str(cps []int32) string {
	var sb strings.Builder
	for _, cp := range cps {
		sb.WriteRune(rune(cp))
	}
	return sb.String()
}

func main() {
	dir := os.Args[1]
	verbose := len(os.Args) > 2 && os.Args[2] == "-v"
	raw, err := os.ReadFile(filepath.Join(dir, "idna.json"))
	if err != nil {
		fmt.Println("  SKIP", err)
		return
	}
	var c struct {
		Rows []row `json:"rows"`
	}
	if err := json.Unmarshal(raw, &c); err != nil {
		fmt.Println("  FAIL", err)
		os.Exit(1)
	}

	pass, fail, deferred, shown := 0, 0, 0, 0
	note := func(what, want, got string) {
		fail++
		if verbose && shown < 12 {
			shown++
			fmt.Printf("    FAIL %s\n      wanted %s\n      got    %s\n",
				what, want, got)
		}
	}

	out, mapped, nfc := port.NewCells(), port.NewCells(), port.NewCells()
	lab, chk, tmp := port.NewCells(), port.NewCells(), port.NewCells()
	for _, r := range c.Rows {
		// A row that only a check nome has not written would catch is
		// counted, not scored.
		if len(r.Deferred) > 0 && len(r.Deferred) == len(r.Errors) {
			deferred++
			continue
		}
		in := cells(r.Source)
		ok := idna.IdnaAscii(in, 0, int32(len(r.Source)), out, mapped, nfc,
			lab, chk, tmp)
		if len(r.Errors) > 0 {
			if ok == 1 {
				note("`"+str(r.Source)+"` should be refused ["+
					strings.Join(r.Errors, " ")+"]", "a refusal", text(out))
			} else {
				pass++
			}
			continue
		}
		if ok != 1 {
			note("`"+str(r.Source)+"`", str(r.Want), "a refusal")
			continue
		}
		if got := text(out); got != str(r.Want) {
			note("`"+str(r.Source)+"`", str(r.Want), got)
		} else {
			pass++
		}
	}

	total := pass + fail
	fmt.Printf("  idna: %d of %d (%.1f%%)\n", pass, total,
		100*float64(pass)/float64(total))
	if deferred > 0 {
		fmt.Printf("    %d rows need a check nome has not written -- bidi,"+
			" ContextJ, or a leading combining mark. See README\n", deferred)
	}
	if fail > 0 {
		os.Exit(1)
	}
}
