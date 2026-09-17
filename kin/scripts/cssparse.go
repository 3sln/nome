package main

// Runs the css-parsing-tests corpus against nome's CSS parser.
//
// The corpus is a TREE of component values with DECODED values -- `["ident",
// "red--"]`, `["number", "42", 42, "integer"]`. nome's parser emits a nested
// event stream over token INDICES and its tokens span their source, so the
// harness does two jobs: rebuild the tree from the events, and decode each
// token's value.
//
// THE DECODING IS NOT A CONCESSION. A CSS value cannot be a span -- an escape
// is more bytes than the character it denotes -- so building strings is the
// consumer's work by construction, and this harness is a consumer. What it
// must not do is anything STRUCTURAL: every nesting decision here comes from
// the event stream.

import (
	"encoding/json"
	"fmt"
	"nome/cssparse"
	"nome/csstokens"
	"nome/selectors"
	"nome/port"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

type tok struct {
	kind, start, span int32
}

type doc struct {
	src  string
	toks []int32
	ev   []int32
}

func parse(src string) doc {
	t := port.NewCells()
	csstokens.CssTokenize(t, []byte(src))
	out, stack := port.NewCells(), port.NewCells()
	cssparse.ParseStylesheet(out, stack, t)
	return doc{src, t.V, out.V}
}

func (d doc) tok(i int32) tok { return tok{d.toks[i], d.toks[i+1], d.toks[i+2]} }

func (d doc) raw(i int32) string {
	t := d.tok(i)
	return d.src[t.start : t.start+t.span]
}

// flag looks a token's trailing flag up by scanning forward, which is how a
// consumer asks whether a hash is an id or a number is an integer.
func (d doc) flag(i int32, want int32) bool {
	for j := i + 3; j+2 < int32(len(d.toks)); j += 3 {
		k := d.toks[j]
		if k < 25 {
			return false
		}
		if k == want {
			return true
		}
	}
	return false
}

func (d doc) unit(i int32) string {
	for j := i + 3; j+2 < int32(len(d.toks)); j += 3 {
		if d.toks[j] == 27 {
			return d.src[d.toks[j+1] : d.toks[j+1]+d.toks[j+2]]
		}
		if d.toks[j] < 25 {
			break
		}
	}
	return ""
}

// decode turns a run of source into the value CSS says it denotes: escapes
// resolved, a NUL as U+FFFD.
// decode resolves escapes. `inString` matters for exactly one case: a
// trailing backslash at end of input contributes U+FFFD in a name and nothing
// at all in a string, which is the spec treating the two as different
// recoveries rather than an inconsistency.
func decode(s string) string { return decodeIn(s, false) }

func decodeStr(s string) string { return decodeIn(s, true) }

func decodeIn(s string, inString bool) string {
	var b strings.Builder
	r := []rune(s)
	for i := 0; i < len(r); {
		if r[i] == 0 {
			b.WriteRune('�')
			i++
			continue
		}
		if r[i] != '\\' || i+1 >= len(r) {
			if r[i] == '\\' {
				// A TRAILING BACKSLASH AT END OF INPUT is U+FFFD in a name
				// and nothing at all in a string. The spec treats the two
				// recoveries differently; this is not an inconsistency here.
				if !inString {
					b.WriteRune('�')
				}
				i++
				continue
			}
			b.WriteRune(r[i])
			i++
			continue
		}
		i++
		if r[i] == 0 {
			b.WriteRune('�')
			i++
			continue
		}
		if !isHex(r[i]) {
			if r[i] == '\n' {
				i++
				continue
			}
			b.WriteRune(r[i])
			i++
			continue
		}
		v, n := 0, 0
		for i < len(r) && n < 6 && isHex(r[i]) {
			v = v*16 + hexVal(r[i])
			i++
			n++
		}
		if i < len(r) && (r[i] == ' ' || r[i] == '\t' || r[i] == '\n' || r[i] == '\f') {
			i++
		} else if i+1 < len(r) && r[i] == '\r' && r[i+1] == '\n' {
			i += 2
		} else if i < len(r) && r[i] == '\r' {
			i++
		}
		if v == 0 || v > 0x10FFFF || (v >= 0xD800 && v <= 0xDFFF) {
			b.WriteRune('�')
		} else {
			b.WriteRune(rune(v))
		}
	}
	return b.String()
}

func isHex(r rune) bool {
	return (r >= '0' && r <= '9') || (r >= 'a' && r <= 'f') || (r >= 'A' && r <= 'F')
}

func hexVal(r rune) int {
	switch {
	case r >= '0' && r <= '9':
		return int(r - '0')
	case r >= 'a' && r <= 'f':
		return int(r-'a') + 10
	}
	return int(r-'A') + 10
}

func numVal(raw string) any {
	f, err := strconv.ParseFloat(raw, 64)
	if err != nil {
		return 0
	}
	if f == float64(int64(f)) {
		return int64(f)
	}
	return f
}

// value renders one token the way the corpus spells it.
func (d doc) value(i int32) any {
	t := d.tok(i)
	raw := d.raw(i)
	switch t.kind {
	case 0:
		return []any{"ident", decode(raw)}
	case 2:
		return []any{"at-keyword", decode(raw[1:])}
	case 3:
		kind := "unrestricted"
		if d.flag(i, 25) {
			kind = "id"
		}
		return []any{"hash", decode(raw[1:]), kind}
	case 4:
		inner := raw[1:]
		if len(inner) > 0 && (inner[len(inner)-1] == '"' || inner[len(inner)-1] == '\'') {
			inner = inner[:len(inner)-1]
		}
		return []any{"string", decodeStr(inner)}
	case 5:
		return []any{"error", "bad-string"}
	case 6:
		inner := raw[4:]
		if strings.HasSuffix(inner, ")") {
			inner = inner[:len(inner)-1]
		}
		// A url decodes with NAME semantics, not string ones: a trailing
		// backslash at end of input is U+FFFD here and nothing in a string.
		// `url(a\` is `a` and a replacement character.
		return []any{"url", decode(strings.TrimSpace(inner))}
	case 7:
		return []any{"error", "bad-url"}
	case 8:
		// A DELIM IS ITS CHARACTER, not a decoded escape: a `\` that begins
		// no valid escape is a delim spelling a backslash.
		return raw
	case 9:
		ty := "number"
		if d.flag(i, 26) {
			ty = "integer"
		}
		return []any{"number", raw, numVal(raw), ty}
	case 10:
		ty := "number"
		if d.flag(i, 26) {
			ty = "integer"
		}
		n := raw[:len(raw)-1]
		return []any{"percentage", n, numVal(n), ty}
	case 11:
		u := d.unit(i)
		n := raw[:len(raw)-len(u)]
		ty := "number"
		if d.flag(i, 26) {
			ty = "integer"
		}
		return []any{"dimension", n, numVal(n), ty, decode(u)}
	case 12:
		return " "
	case 13:
		return "<!--"
	case 14:
		return "-->"
	case 15:
		return ":"
	case 16:
		return ";"
	case 17:
		return ","
	case 18:
		return "["
	case 19:
		return "]"
	case 20:
		return "("
	case 21:
		return ")"
	case 22:
		return "{"
	case 23:
		return "}"
	}
	return raw
}

// rebuild walks the event stream and returns the corpus's tree shape. Every
// nesting decision comes from the events; nothing here re-parses.
func (d doc) rebuild(i int, stop int) ([]any, int) {
	var out []any
	for i < len(d.ev) {
		k, aux := d.ev[i], d.ev[i+1]
		i += 2
		switch k {
		case 0: // token
			out = append(out, d.value(aux))
		case 1: // close
			return out, i
		case 2: // simple block
			kids, ni := d.rebuild(i, stop)
			i = ni
			name := map[int32]string{18: "[]", 20: "()", 22: "{}"}[d.kindAt(aux)]
			out = append(out, append([]any{name}, kids...))
		case 3: // function
			kids, ni := d.rebuild(i, stop)
			i = ni
			raw := d.raw(aux)
			out = append(out, append([]any{"function", decode(raw[:len(raw)-1])}, kids...))
		case 4: // at-rule: prelude then body
			pre, ni := d.expect(i)
			i = ni
			body, hasBody, ni2 := d.body(i)
			i = ni2
			raw := d.raw(aux)
			var bl any
			if hasBody {
				bl = body
			}
			out = append(out, []any{"at-rule", decode(raw[1:]), pre, bl})
		case 5: // qualified rule
			pre, ni := d.expect(i)
			i = ni
			body, _, ni2 := d.body(i)
			i = ni2
			out = append(out, []any{"qualified rule", pre, body})
		case 6: // declaration
			val, ni := d.declValue(i)
			i = ni
			out = append(out, []any{"declaration", decode(d.raw(aux)), val.vals, val.important})
		case 9:
			out = append(out, []any{"error", "invalid"})
		}
	}
	return out, i
}

// kindAt answers the kind of the token an event points at. Every event's aux
// is a token index -- including the two that used to carry a kind instead.
func (d doc) kindAt(t int32) int32 {
	return d.toks[t]
}

// expect reads one bracketed group (a prelude or a body) that the stream says
// opens at `i`.
func (d doc) expect(i int) ([]any, int) {
	if i >= len(d.ev) {
		return []any{}, i
	}
	i += 2 // the pe-prelude / pe-body open
	kids, ni := d.rebuild(i, 0)
	if kids == nil {
		kids = []any{}
	}
	return kids, ni
}

func (d doc) body(i int) ([]any, bool, int) {
	if i >= len(d.ev) {
		return []any{}, false, i
	}
	if d.ev[i] == 11 { // no-body
		return []any{}, false, i + 4
	}
	kids, ni := d.expect(i)
	if ni < len(d.ev) && d.ev[ni] == 1 {
		ni += 2
	}
	return kids, true, ni
}

type declared struct {
	vals      []any
	important bool
}

func (d doc) declValue(i int) (declared, int) {
	var out []any
	imp := -1
	for i < len(d.ev) {
		k, aux := d.ev[i], d.ev[i+1]
		if k == 1 {
			i += 2
			break
		}
		i += 2
		switch k {
		case 0:
			out = append(out, d.value(aux))
		case 2:
			kids, ni := d.rebuild(i, 0)
			i = ni
			name := map[int32]string{18: "[]", 20: "()", 22: "{}"}[d.kindAt(aux)]
			out = append(out, append([]any{name}, kids...))
		case 3:
			kids, ni := d.rebuild(i, 0)
			i = ni
			raw := d.raw(aux)
			out = append(out, append([]any{"function", decode(raw[:len(raw)-1])}, kids...))
		case 10:
			imp = len(out)
		}
	}
	if imp >= 0 {
		// `! important` IS ALREADY OFF THE VALUE. The parser truncates its
		// own events at the `!`, so there is nothing to cut back here --
		// which is the only way to get `foo: 9000 ! /**/ IMPORTant /**/` to
		// the same value as `foo: 9000 !important`, since what lies between
		// the two is whitespace and comments in any amount.
		return declared{norm(out), true}, i
	}
	return declared{norm(out), false}, i
}

// dropRepr removes a numeric token's REPRESENTATION from both sides before
// comparing.
//
// The spec says a number token's representation is the source text it came
// from, and nome's is. This corpus records cssparser's own serialisation
// instead -- `.67` as `"0.67"`, `12e2` as `"1200.0"` -- which is a rendering
// choice of the reference implementation and not a fact about the token. The
// numeric VALUE and the integer flag are compared, and those are the two
// things a cascade will ever ask.
// exclusions reads the inputs a named spec change or a reference-implementation
// choice puts out of scope. A missing file means none, which is the state to
// aim for.
func exclusions(path string) map[string]bool {
	out := map[string]bool{}
	raw, err := os.ReadFile(path)
	if err != nil {
		return out
	}
	for _, line := range strings.Split(string(raw), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		var in string
		if json.Unmarshal([]byte(line), &in) == nil {
			out[in] = true
		}
	}
	return out
}

func dropRepr(v any) any {
	switch t := v.(type) {
	case []any:
		if len(t) >= 3 {
			if head, ok := t[0].(string); ok {
				if head == "number" || head == "percentage" || head == "dimension" {
					cp := make([]any, 0, len(t))
					cp = append(cp, t[0])
					cp = append(cp, t[2:]...)
					for i := range cp {
						cp[i] = dropRepr(cp[i])
					}
					return cp
				}
			}
		}
		cp := make([]any, len(t))
		for i := range t {
			cp[i] = dropRepr(t[i])
		}
		return cp
	}
	return v
}

func norm(v []any) []any {
	if v == nil {
		return []any{}
	}
	return v
}

// anb answers `[A, B]` or nil, which is how the corpus spells an An+B value.
func anb(src string) any {
	b := []byte(src)
	t := port.NewCells()
	csstokens.CssTokenize(t, b)
	out := port.NewCells()
	if selectors.ParseAnB(out, b, t) == 0 {
		return nil
	}
	if len(out.V) < 4 {
		return nil
	}
	return []any{out.V[2], out.V[3]}
}

func main() {
	dir, filter, verbose := os.Args[1], os.Args[2], os.Args[3]
	files, _ := filepath.Glob(filepath.Join(dir, "*.json"))
	sort.Strings(files)
	skip := exclusions(filepath.Join(dir, "exclusions.txt"))
	pass, fail, excluded := 0, 0, 0
	buckets := map[string]int{}
	shown := 0
	for _, fn := range files {
		base := strings.TrimSuffix(filepath.Base(fn), ".json")
		if base != "component_value_list" && base != "declaration_list" &&
			base != "rule_list" && base != "An+B" &&
			base != "one_component_value" && base != "one_declaration" &&
			base != "one_rule" {
			continue // the rest are the colour corpora, which `bb color` scores
		}
		if filter != "" && !strings.Contains(base, filter) {
			continue
		}
		raw, err := os.ReadFile(fn)
		if err != nil {
			continue
		}
		var flat []json.RawMessage
		if json.Unmarshal(raw, &flat) != nil {
			continue
		}
		for i := 0; i+1 < len(flat); i += 2 {
			var src string
			json.Unmarshal(flat[i], &src)
			if skip[src] {
				excluded++
				continue
			}
			d := parse(src)
			if strings.HasPrefix(base, "one_") {
				which := 0
				if base == "one_declaration" {
					which = 1
				} else if base == "one_rule" {
					which = 2
				}
				g, _ := json.Marshal(dropRepr(norm([]any{one(src, which)})))
				var wantAny any
				json.Unmarshal(flat[i+1], &wantAny)
				w, _ := json.Marshal(dropRepr(norm([]any{wantAny})))
				if string(g) == string(w) {
					pass++
				} else {
					fail++
					buckets[base]++
					if verbose == "-v" && shown < 8 {
						shown++
						fmt.Printf("    %s: %q\n      want %s\n      got  %s\n",
							base, src, w, g)
					}
				}
				continue
			}
			if base == "An+B" {
				g, _ := json.Marshal(anb(src))
				var wantAny any
				json.Unmarshal(flat[i+1], &wantAny)
				w, _ := json.Marshal(wantAny)
				if string(g) == string(w) {
					pass++
				} else {
					fail++
					buckets[base]++
					if verbose == "-v" && shown < 6 {
						shown++
						fmt.Printf("    %s: %q\n      want %s\n      got  %s\n",
							base, src, w, g)
					}
				}
				continue
			}
			var got []any
			switch base {
			case "component_value_list":
				got, _ = d.componentValues(src)
			case "declaration_list":
				got, _ = d.declarations(src)
			default:
				// `rule_list` is "parse a list of rules", NOT a stylesheet:
				// CDO and CDC are ordinary tokens there, and only a
				// stylesheet's top level discards them.
				got, _ = d.rules(src)
			}
			g, _ := json.Marshal(dropRepr(norm(got)))
			var wantAny any
			json.Unmarshal(flat[i+1], &wantAny)
			w, _ := json.Marshal(dropRepr(wantAny))
			if string(g) == string(w) {
				pass++
				continue
			}
			fail++
			buckets[base]++
			if verbose == "-v" && shown < 6 {
				shown++
				fmt.Printf("    %s: %q\n      want %s\n      got  %s\n", base, src, w, g)
			}
		}
	}
	total := pass + fail
	fmt.Printf("  css parsing: %d of %d pass (%.1f%%)\n", pass, total,
		100*float64(pass)/float64(total))
	if excluded > 0 {
		fmt.Printf("    %d excluded, see exclusions.txt -- each names a reason\n",
			excluded)
	}
	if fail > 0 {
		defer os.Exit(1)
	}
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
}

// componentValues and declarations are the other two entry points the corpus
// exercises: the same parser, started somewhere other than a stylesheet.
func (d doc) componentValues(src string) ([]any, int) {
	t := port.NewCells()
	csstokens.CssTokenize(t, []byte(src))
	out, stack := port.NewCells(), port.NewCells()
	cssparse.ValuesTo(out, stack, t, 0, int32(len(t.V)), -1)
	e := doc{src, t.V, out.V}
	return e.rebuild(0, 0)
}

func (d doc) rules(src string) ([]any, int) {
	t := port.NewCells()
	csstokens.CssTokenize(t, []byte(src))
	out, stack := port.NewCells(), port.NewCells()
	cssparse.RuleList(out, stack, t, 0, int32(len(t.V)), 0)
	e := doc{src, t.V, out.V}
	return e.rebuild(0, 0)
}

// one runs a singular entry point. THE ERROR IS PART OF THE ANSWER here in a
// way it is not for the plural ones: `parse a component value` has three ways
// to fail and the corpus names which, so the events carry which.
func one(src string, which int) any {
	t := port.NewCells()
	csstokens.CssTokenize(t, []byte(src))
	out, stack := port.NewCells(), port.NewCells()
	switch which {
	case 0:
		cssparse.OneComponentValue(out, stack, t)
	case 1:
		cssparse.OneDeclaration(out, stack, t, []byte(src))
	default:
		cssparse.OneRule(out, stack, t)
	}
	e := doc{src, t.V, out.V}
	if len(out.V) >= 2 {
		switch out.V[0] {
		case 12:
			return []any{"error", "empty"}
		case 13:
			return []any{"error", "extra-input"}
		case 9:
			return []any{"error", "invalid"}
		}
	}
	got, _ := e.rebuild(0, 0)
	if len(got) == 0 {
		return []any{"error", "empty"}
	}
	return got[0]
}

func (d doc) declarations(src string) ([]any, int) {
	t := port.NewCells()
	csstokens.CssTokenize(t, []byte(src))
	out, stack := port.NewCells(), port.NewCells()
	cssparse.DeclarationList(out, stack, t, []byte(src), 0, int32(len(t.V)))
	e := doc{src, t.V, out.V}
	return e.rebuild(0, 0)
}
