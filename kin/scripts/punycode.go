// Does nome punycode the way RFC 3492 says?
//
// The corpus is the RFC's own §7.1, nineteen sample strings, extracted from
// the vendored RFC by `test/punycode/extract.py`. Every one is checked BOTH
// WAYS and then round-tripped, because encode and decode can be wrong
// together in a way that agrees with itself: a shared misreading of the bias
// adaptation gives a self-consistent encoding that no other implementation
// can read.
package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"nome/port"
	"nome/punycode"
)

type row struct {
	Name  string  `json:"name"`
	Cps   []int32 `json:"cps"`
	ASCII string  `json:"ascii"`
}

type corpus struct {
	Rows []row `json:"rows"`
}

var pass, fail int

// sameEncoding compares what nome wrote against what the RFC prints, and the
// two differ in exactly one place for exactly one reason.
//
// §7.1's Russian vector is printed `b1abfaaepdrnnbgefbaDotcwatmq2g4l`, with a
// capital D, and every other implementation -- Python's codec among them --
// writes a lowercase d. That capital is APPENDIX A'S MIXED-CASE ANNOTATION
// showing through the RFC's own sample encoder: the case of a digit may be
// used to record the case of the character it stands for. It is optional,
// IDNA does not use it, and §5 says in as many words that case is not
// significant on the way back in.
//
// So the EXTENSION is compared case-insensitively and the BASIC part is not.
// Folding the whole string would have been easier and would have hidden a
// real defect: the basic code points are copied through verbatim, capitals
// included -- vectors (D) and (J) begin with one -- and a copy that lost
// their case would still pass a case-insensitive comparison.
func sameEncoding(got, want string) bool {
	cut := func(s string) (string, string) {
		if i := strings.LastIndex(s, "-"); i >= 0 {
			return s[:i+1], s[i+1:]
		}
		return "", s
	}
	gb, ge := cut(got)
	wb, we := cut(want)
	return gb == wb && strings.EqualFold(ge, we)
}

func note(what, want, got string) {
	fail++
	fmt.Printf("    FAIL %s\n      wanted %s\n      got    %s\n", what, want, got)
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

func main() {
	dir := os.Args[1]
	filter := ""
	if len(os.Args) > 2 {
		filter = os.Args[2]
	}
	raw, err := os.ReadFile(filepath.Join(dir, "punycode.json"))
	if err != nil {
		fmt.Println("  SKIP", err)
		return
	}
	var c corpus
	if err := json.Unmarshal(raw, &c); err != nil {
		fmt.Println("  FAIL", err)
		os.Exit(1)
	}

	for _, r := range c.Rows {
		if filter != "" && !strings.Contains(r.Name, filter) {
			continue
		}
		// Encode.
		out := port.NewCells()
		if punycode.PyEncode(cells(r.Cps), 0, int32(len(r.Cps)), out) != 1 {
			note("("+r.Name+") encode", r.ASCII, "a refusal")
		} else if got := text(out); !sameEncoding(got, r.ASCII) {
			note("("+r.Name+") encode", r.ASCII, got)
		} else {
			pass++
		}
		// Decode.
		in := []int32{}
		for _, ch := range r.ASCII {
			in = append(in, int32(ch))
		}
		back := port.NewCells()
		if punycode.PyDecode(cells(in), 0, int32(len(in)), back) != 1 {
			note("("+r.Name+") decode", fmt.Sprint(r.Cps), "a refusal")
		} else {
			got := []int32{}
			for i := int32(0); i < port.CellsLen(back); i++ {
				got = append(got, port.CellsAt(back, i))
			}
			if fmt.Sprint(got) != fmt.Sprint(r.Cps) {
				note("("+r.Name+") decode", fmt.Sprint(r.Cps), fmt.Sprint(got))
			} else {
				pass++
			}
		}
	}

	// AND THE REFUSALS, which the RFC's vectors cannot show because every
	// one of them is valid. Each of these is a shape a hostile name can
	// take, and each must be a refusal rather than an answer.
	for _, bad := range []struct {
		what string
		src  string
	}{
		{"a digit that is not one", "abc-!!"},
		{"a delta that runs off the end", "abc-zzzzzzzzzzzzzz"},
		// NOT `abc-`, which was the first thing written here and is WRONG:
		// `abc-` is the encoding of `abc`, an all-basic string, and a
		// decoder that refused it could not read its own output.
		{"a code point that is not basic before the delimiter", "a\u00e9c-ja"},
	} {
		if filter != "" && !strings.Contains(bad.what, filter) {
			continue
		}
		in := []int32{}
		for _, ch := range bad.src {
			in = append(in, int32(ch))
		}
		out := port.NewCells()
		if punycode.PyDecode(cells(in), 0, int32(len(in)), out) == 1 {
			note("decoding `"+bad.src+"` -- "+bad.what, "a refusal", text(out))
		} else {
			pass++
		}
	}

	// AND THE DELTA'S OVERFLOW, which no vector can reach because every
	// vector is a plausible name. The delta grows by (m - n) * (h + 1), so
	// reaching an i32's ceiling takes a code point near the top of the
	// space behind enough basic ones: 2000 letters and one U+10FFFF is
	// 1113983 * 2001, which is 2.2 thousand million.
	//
	// A LABEL IS AT MOST 63 CHARACTERS, so this cannot arise in a domain
	// name at all -- the row is here because RFC 3492 §6.4 requires the
	// detection and SPEC §7.1 says a bound that keeps an intermediate
	// inside its type is load-bearing whether or not removing it changes
	// an answer. Without the row, removing it changes nothing visible.
	if filter == "" || strings.Contains("overflow", filter) {
		huge := make([]int32, 0, 2001)
		for i := 0; i < 2000; i++ {
			huge = append(huge, 'a')
		}
		huge = append(huge, 0x10FFFF)
		out := port.NewCells()
		if punycode.PyEncode(cells(huge), 0, int32(len(huge)), out) == 1 {
			note("a delta past an i32 refuses", "a refusal", text(out))
		} else {
			pass++
		}
		// And one just inside it still answers, so the bound is a bound
		// and not a ceiling that fell in.
		ok := append([]int32{}, huge[:1000]...)
		ok = append(ok, 0x10FFFF)
		out2 := port.NewCells()
		if punycode.PyEncode(cells(ok), 0, int32(len(ok)), out2) != 1 {
			note("a delta inside an i32 still answers", "an encoding", "a refusal")
		} else {
			pass++
		}
	}

	// AND THE ROUND TRIP, which is the assertion neither direction alone
	// can make: encode and decode can be wrong TOGETHER in a way that
	// agrees with itself, and a shared misreading of the bias adaptation is
	// exactly that shape -- self-consistent, and unreadable by anything
	// else. Only comparing against the RFC's own strings catches it, which
	// is what the two loops above do; this one catches the other half,
	// where a vector happens not to exercise a path.
	for _, r := range c.Rows {
		if filter != "" && !strings.Contains(r.Name, filter) {
			continue
		}
		out := port.NewCells()
		if punycode.PyEncode(cells(r.Cps), 0, int32(len(r.Cps)), out) != 1 {
			continue
		}
		back := port.NewCells()
		n := port.CellsLen(out)
		if punycode.PyDecode(out, 0, n, back) != 1 {
			note("("+r.Name+") round trip", fmt.Sprint(r.Cps), "a refusal")
			continue
		}
		got := []int32{}
		for i := int32(0); i < port.CellsLen(back); i++ {
			got = append(got, port.CellsAt(back, i))
		}
		if fmt.Sprint(got) != fmt.Sprint(r.Cps) {
			note("("+r.Name+") round trip", fmt.Sprint(r.Cps), fmt.Sprint(got))
		} else {
			pass++
		}
	}

	total := pass + fail
	fmt.Printf("  punycode: %d of %d (%.1f%%)\n", pass, total,
		100*float64(pass)/float64(total))
	if fail > 0 {
		os.Exit(1)
	}
}
