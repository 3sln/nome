package main

// Does nome find the document's base URL the way HTML says?
//
// A case is a document, a config base URL, and the base URL the document
// should end up with — serialized, so a row reads as a URL and not as a record
// offset.
//
// THE URL PARSER IS NOT UNDER TEST HERE. `bb urls` stands over it with the
// WHATWG suite. What this stands over is WHICH element the base comes from,
// what happens when there is not one, and that a `<base href>` resolves
// against the config's base rather than against itself.

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"nome/docurl"
	"nome/port"
	"nome/tree"
	"nome/url"
)

type corpus struct {
	Cases []struct {
		Name   string `json:"name"`
		HTML   string `json:"html"`
		Config string `json:"config"`
		Want   string `json:"want"`
	} `json:"cases"`
}

// cps is a string as the code points the URL parser reads.
func cps(out *port.Cells, s string) (int32, int32) {
	at := port.CellsLen(out)
	for _, r := range s {
		port.CellsPush(out, int32(r))
	}
	return at, port.CellsLen(out)
}

func main() {
	dir, filter, verbose := os.Args[1], os.Args[2], os.Args[3]
	raw, err := os.ReadFile(filepath.Join(dir, "docurl.json"))
	if err != nil {
		fmt.Println("  SKIP docurl.json missing")
		return
	}
	var c corpus
	if json.Unmarshal(raw, &c) != nil {
		fmt.Println("  SKIP docurl.json unreadable")
		return
	}
	pass, fail := 0, 0
	for _, cs := range c.Cases {
		if filter != "" && !strings.Contains(cs.Name, filter) {
			continue
		}
		hb := []byte(cs.HTML)
		nodes, attrs, text := port.NewCells(), port.NewCells(), port.NewCells()
		root := tree.Build(hb, nodes, attrs, text, port.NewCells(),
			port.NewCells(), port.NewCells(), port.NewCells())

		out, recs, tmp := port.NewCells(), port.NewCells(), port.NewCells()
		in := port.NewCells()
		// AND FIVE FOR UTS #46, which `domain to ASCII` needs and kin
		// cannot allocate for itself.
		i1, i2, i3, i4, i5 := port.NewCells(), port.NewCells(),
			port.NewCells(), port.NewCells(), port.NewCells()
		ca, cb := cps(in, cs.Config)
		config := url.Parse(out, recs, tmp, in, ca, cb, -1, i1, i2, i3, i4, i5)

		got := "?config did not parse"
		if port.CellsAt(recs, config+url.UfValid()) == 1 {
			r := docurl.DocumentBase(out, recs, tmp, in, nodes, attrs, text,
				root, config, i1, i2, i3, i4, i5)
			sink := port.NewCells()
			url.Serialize(sink, out, recs, r)
			var sb strings.Builder
			for _, ch := range sink.V {
				sb.WriteByte(byte(ch))
			}
			got = sb.String()
		}
		if got == cs.Want {
			pass++
			continue
		}
		fail++
		if verbose == "-v" {
			fmt.Printf("    %s\n      want %q\n      got  %q\n",
				cs.Name, cs.Want, got)
		}
	}
	total := pass + fail
	fmt.Printf("  docurl: %d of %d (%.1f%%)\n", pass, total,
		100*float64(pass)/float64(total))
	if fail > 0 {
		os.Exit(1)
	}
}
