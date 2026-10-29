package main

// Does nome read its property table correctly?
//
// THIS IS NOT CONFORMANCE EVIDENCE AND DOES NOT CLAIM TO BE. The table is
// generated from mdn/data and committed; `drift` is what proves the committed
// copy is what the data says, and the identity gate is what proves four
// languages read it the same. What this scores is the READING: the binary
// search over five hundred names, the case folding, the escape decoding, and
// the worklist that expands a shorthand.
//
// So every assertion here is derived from the vendored data rather than from
// a browser, and each one states a property of the CODE that the data alone
// does not give:
//
//   * every name in the table is found by the search, and found as itself;
//   * found the same way when written in a different case, and when written
//     with a CSS escape in it;
//   * a name that is not in the table is not found;
//   * every shorthand expands, in a finite number of steps, to a set of
//     properties none of which is a shorthand;
//   * a longhand expands to itself.

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"nome/port"
	"nome/propname"
	"nome/props"
 "nome/settings"
)

func row(name string) int32 {
	b := []byte(name)
	return propname.PropertyRow(b, 0, int32(len(b)))
}

// THE ROW WIDTH IS DERIVED, NOT TYPED. It was written as 7 in three places
// here, and when a `shape` field took the row to 8 this harness walked 565
// rows of a 495-row table and panicked. The last field's index plus one is
// the width, and `nome.propname` declares the fields -- so there is no second
// copy of the number to fall out of step.
// THE LAST FIELD, not a number and not a middle one. This said
// `PfShape() + 1` and shape stopped being last when the slashed shape
// gained its two -- which walked off the end of the table rather than
// reading the wrong field, so it was loud. A harness that derives a
// stride has to derive it from the field that is actually last.
var stride = propname.PfMust() + 1

func nameOf(r int32) string {
	at := props.PropRows[r*stride+propname.PfName()]
	n := props.PropRows[r*stride+propname.PfNameLen()]
	var sb strings.Builder
	for i := int32(0); i < n; i++ {
		sb.WriteByte(byte(props.PropNameBytes[at+i]))
	}
	return sb.String()
}

// escaped writes one character of a name as a CSS hex escape, which a
// stylesheet may do anywhere and which the lookup has to see through.
func escaped(name string) string {
	if len(name) == 0 {
		return name
	}
	return fmt.Sprintf("\\%x ", name[0]) + name[1:]
}

func alternateCase(name string) string {
	out := []byte(name)
	for i := range out {
		if i%2 == 0 && out[i] >= 'a' && out[i] <= 'z' {
			out[i] -= 32
		}
	}
	return string(out)
}

func main() {
 port.InstallSetting(settings.SkExtensions(), 1, true)
 defer port.InstallSetting(settings.SkExtensions(), 0, false)
	dir, filter, verbose := os.Args[1], os.Args[2], os.Args[3]
	raw, err := os.ReadFile(filepath.Join(dir, "properties.json"))
	if err != nil {
		fmt.Println("  SKIP properties.json missing")
		return
	}
	var data map[string]json.RawMessage
	if json.Unmarshal(raw, &data) != nil {
		fmt.Println("  SKIP properties.json unreadable")
		return
	}
	n := int32(len(props.PropRows)) / stride
	pass, fail := 0, 0
	buckets := map[string]int{}
	shown := 0
	note := func(kind, what, want, got string) {
		fail++
		buckets[kind]++
		if verbose == "-v" && shown < 10 {
			shown++
			fmt.Printf("    %-22s %s\n      want %s, got %s\n", kind, what, want, got)
		}
	}
	check := func(kind, what string, ok bool, want, got string) {
		if ok {
			pass++
		} else {
			note(kind, what, want, got)
		}
	}
	for r := int32(0); r < n; r++ {
		name := nameOf(r)
		if filter != "" && !strings.Contains(name, filter) {
			continue
		}
		check("lookup", name, row(name) == r, fmt.Sprint(r), fmt.Sprint(row(name)))
		up := alternateCase(name)
		check("case-folded", up, row(up) == r, fmt.Sprint(r), fmt.Sprint(row(up)))
		esc := escaped(name)
		check("escaped", esc, row(esc) == r, fmt.Sprint(r), fmt.Sprint(row(esc)))

		out := port.NewCells()
		got := propname.Expand(out, r)
		if got <= 0 {
			note("expand", name, ">0", fmt.Sprint(got))
			continue
		}
		allLong := true
		for i := int32(0); i < got; i++ {
			if propname.IsShorthand(port.CellsAt(out, i)) == 1 {
				allLong = false
			}
		}
		check("expands-to-longhands", name, allLong, "no shorthand left", "a shorthand left")
		if propname.IsShorthand(r) == 0 {
			check("longhand-is-itself", name,
				got == 1 && port.CellsAt(out, 0) == r, "itself", "something else")
		}
	}
	// A name the table does not have is not found -- which the search has to
	// answer as well as it answers the names it does have.
	for _, bad := range []string{"", "marginn", "margi", "zzz", "-webkit-box",
		"colour", "Margin-Top!"} {
		if filter != "" && !strings.Contains(bad, filter) {
			continue
		}
		check("absent", fmt.Sprintf("%q", bad), row(bad) < 0, "-1", fmt.Sprint(row(bad)))
	}
	total := pass + fail
	fmt.Printf("  properties: %d of %d over %d names (%.1f%%)\n", pass, total, n,
		100*float64(pass)/float64(total))
	type kv struct {
		k string
		v int
	}
	var rs []kv
	for k, v := range buckets {
		rs = append(rs, kv{k, v})
	}
	sort.Slice(rs, func(i, j int) bool { return rs[i].v > rs[j].v })
	for _, r := range rs {
		fmt.Printf("    %-26s %d\n", r.k, r.v)
	}
	if fail > 0 {
		os.Exit(1)
	}
}
