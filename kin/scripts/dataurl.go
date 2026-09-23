package main

// Does nome read a `data:` URL the way Fetch says, and decode base64 the way
// Infra says?
//
// Two corpora, both vendored verbatim from WPT's `fetch/data-urls/resources/`:
// `base64.json` is the forgiving-base64 decoder alone and `data-urls.json` is
// the whole processor -- a URL in, a serialized MIME type and a byte sequence
// out, or a failure.
//
// THE TWO ARE SCORED SEPARATELY because they fail differently. A base64 bug
// shows up in the bytes of one row; a MIME bug shows up in the type of forty.

import (
	"encoding/json"
	"fmt"
	"nome/base64"
	"nome/dataurl"
	"nome/mime"
	"nome/port"
	"nome/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

func cellsOf(b []byte) *port.Cells {
	c := port.NewCells()
	for _, x := range b {
		port.CellsPush(c, int32(x))
	}
	return c
}

func bytesOf(c *port.Cells, at, span int32) []int {
	out := []int{}
	for i := at; i < at+span; i++ {
		out = append(out, int(port.CellsAt(c, i)))
	}
	return out
}

func same(a []int, b []interface{}) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		n, ok := b[i].(float64)
		if !ok || int(n) != a[i] {
			return false
		}
	}
	return true
}

func show(a []int) string {
	parts := make([]string, len(a))
	for i, v := range a {
		parts[i] = fmt.Sprint(v)
	}
	return "[" + strings.Join(parts, ",") + "]"
}

func showWant(b []interface{}) string {
	parts := make([]string, len(b))
	for i, v := range b {
		parts[i] = fmt.Sprint(int(v.(float64)))
	}
	return "[" + strings.Join(parts, ",") + "]"
}

func main() {
	dir, filter, verbose := os.Args[1], os.Args[2], os.Args[3]
	pass, fail := 0, 0
	buckets := map[string]int{}
	shown := 0
	note := func(what, input, want, got string) {
		fail++
		buckets[what]++
		if verbose == "-v" && shown < 14 {
			shown++
			fmt.Printf("    %-14s %q\n      want %s\n      got  %s\n",
				what, input, want, got)
		}
	}

	// ---- forgiving-base64 ---------------------------------------------------
	b64pass, b64fail := 0, 0
	if raw, err := os.ReadFile(filepath.Join(dir, "base64.json")); err == nil {
		var rows [][]interface{}
		if json.Unmarshal(raw, &rows) == nil {
			for _, r := range rows {
				in, _ := r[0].(string)
				if filter != "" && !strings.Contains(in, filter) {
					continue
				}
				src := cellsOf([]byte(in))
				out := port.NewCells()
				ok := base64.Decode(out, src, 0, int32(len(src.V))) == 1
				if r[1] == nil {
					if ok {
						note("b64-accepted", in, "failure", show(bytesOf(out, 0, int32(len(out.V)))))
					} else {
						pass++
						b64pass++
					}
					continue
				}
				want := r[1].([]interface{})
				if !ok {
					note("b64-refused", in, showWant(want), "refused")
					b64fail++
					continue
				}
				got := bytesOf(out, 0, int32(len(out.V)))
				if same(got, want) {
					pass++
					b64pass++
				} else {
					note("b64-bytes", in, showWant(want), show(got))
					b64fail++
				}
			}
		}
	}

	// ---- the data: URL processor -------------------------------------------
	dupass := 0
	if raw, err := os.ReadFile(filepath.Join(dir, "data-urls.json")); err == nil {
		var rows [][]interface{}
		if json.Unmarshal(raw, &rows) == nil {
			for _, r := range rows {
				in, _ := r[0].(string)
				if filter != "" && !strings.Contains(in, filter) {
					continue
				}
				out, recs, tmp, uin := port.NewCells(), port.NewCells(),
					port.NewCells(), port.NewCells()
				// AND FIVE FOR UTS #46, which `domain to ASCII` needs
				// and kin cannot allocate for itself.
				i1, i2, i3, i4, i5 := port.NewCells(), port.NewCells(),
					port.NewCells(), port.NewCells(), port.NewCells()
				n := url.Clean(uin, []byte(in), 0, int32(len(in)))
				rec := url.Parse(out, recs, tmp, uin, 0, n, -1, i1, i2, i3, i4, i5)

				mt, ps, body, text := port.NewCells(), port.NewCells(),
					port.NewCells(), port.NewCells()
				var m int32 = -1
				if url.Field(recs, rec, url.UfValid()) == 1 {
					m = dataurl.Process(out, mt, ps, body, text, recs, rec)
				}
				if len(r) == 2 || r[1] == nil {
					if m >= 0 {
						note("du-accepted", in, "failure", "parsed")
					} else {
						pass++
						dupass++
					}
					continue
				}
				if m < 0 {
					note("du-refused", in, r[1].(string), "refused")
					continue
				}
				sink := port.NewCells()
				mime.SerializeType(sink, out, mt, ps, m)
				var sb strings.Builder
				for _, c := range sink.V {
					sb.WriteByte(byte(c))
				}
				gotMime := sb.String()
				gotBody := bytesOf(body, 0, int32(len(body.V)))
				wantMime := r[1].(string)
				wantBody := r[2].([]interface{})
				if gotMime != wantMime {
					note("du-mime", in, wantMime, gotMime)
					continue
				}
				if !same(gotBody, wantBody) {
					note("du-body", in, showWant(wantBody), show(gotBody))
					continue
				}
				pass++
				dupass++
			}
		}
	}

	total := pass + fail
	fmt.Printf("  data URLs: %d of %d (%.1f%%)\n", pass, total,
		100*float64(pass)/float64(total))
	fmt.Printf("    forgiving-base64 %d, the `data:` processor %d\n", b64pass, dupass)
	type kv struct {
		k string
		v int
	}
	var rs []kv
	for k, v := range buckets {
		rs = append(rs, kv{k, v})
	}
	sort.Slice(rs, func(i, j int) bool { return rs[i].v > rs[j].v })
	for _, x := range rs {
		fmt.Printf("    %-14s %d\n", x.k, x.v)
	}
	if fail > 0 {
		os.Exit(1)
	}
}
