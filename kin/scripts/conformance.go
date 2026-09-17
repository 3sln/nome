package main

// Runs the html5lib tokenizer suite against nome's tokenizer.
//
// THE MAPPING IS THE INTERESTING PART. nome emits `kind start span` triples --
// offsets into the input -- and html5lib expects a list of shaped tokens with
// their text. So this reconstructs: a text run becomes Character, a charref
// becomes the Character it denotes, an attribute name and value pair up into
// the map a StartTag carries.
//
// FOUR THINGS THE RUNNER DOES THAT LOOK LIKE CHEATING AND ARE NOT. Each is a
// consequence of the stream pointing INTO the input rather than carrying
// strings: a tokenizer that hands out offsets cannot rewrite a character it
// does not have bytes for, so anything that rewrites belongs to whoever builds
// the strings -- here, and in the tree builder later.
//
//   - adjacent Character runs are merged
//   - tag and attribute names are ASCII-lowercased
//   - a repeated attribute keeps the first, not the last
//   - NUL becomes U+FFFD in a name or a comment -- one span, nowhere to put a
//     replacement. Everywhere the tokenizer emits a STREAM instead (text,
//     attribute values) it does the replacement itself, as a reference token
//   - CR and CRLF become LF, which the spec calls preprocessing the input
//     stream and puts BEFORE the tokenizer -- it is the host's job, not the
//     tokenizer's, because it is the one rewrite that moves the offsets
//
// Adjacent Character tokens are MERGED before comparing, because html5lib
// writes them merged and a tokenizer is free to split a run wherever it likes
// -- nome splits at every reference, which is a fact about its output format
// and not about the document.

import (
	"encoding/json"
	"fmt"
	"nome/port"
	"nome/tokens"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

type suite struct {
	Tests []struct {
		Description   string          `json:"description"`
		Input         string          `json:"input"`
		Output        []any           `json:"output"`
		InitialStates []string        `json:"initialStates"`
		LastStartTag  string          `json:"lastStartTag"`
		DoubleEscaped bool            `json:"doubleEscaped"`
		Errors        json.RawMessage `json:"errors"`
	} `json:"tests"`
}

// fix applies the rewrites the stream shape leaves to its consumer.
func fix(s string) string { return strings.ReplaceAll(s, "\x00", "\uFFFD") }

func lower(s string) string { return fix(strings.ToLower(s)) }

// modes are nome's, and match special-table: see tokenize-in.
var modes = map[string]int32{
	"Data state":          0,
	"RCDATA state":        1,
	"RAWTEXT state":       2,
	"Script data state":   3,
	"PLAINTEXT state":     4,
	"CDATA section state": 5,
}

func run(src string, mode int32, tag string) []any {
	src = strings.ReplaceAll(src, "\r\n", "\n")
	src = strings.ReplaceAll(src, "\r", "\n")
	c := port.NewCells()
	tokens.TokenizeIn(c, []byte(src), mode, []byte(tag))
	f := c.V
	var out []any
	var pendingTag []any
	attrs := map[string]any{}
	name := ""
	inTag := false
	flush := func() {
		if name != "" {
			t := []any{"StartTag", name, attrs}
			if len(pendingTag) > 0 {
				t = append(t, true)
			}
			out = append(out, t)
			name, attrs, pendingTag = "", map[string]any{}, nil
		}
		inTag = false
	}
	lastAttr := ""
	// An attribute's value arrives as a run of value and charref tokens, the
	// same way a text run does, so it is appended to rather than assigned.
	add := func(v string) bool {
		if !inTag || lastAttr == "" {
			return false
		}
		attrs[lastAttr] = attrs[lastAttr].(string) + v
		return true
	}
	for i := 0; i+2 < len(f); i += 3 {
		k, st, sp := int(f[i]), int(f[i+1]), int(f[i+2])
		switch k {
		case 0:
			flush()
			out = append(out, []any{"Character", src[st : st+sp]})
		case 1:
			flush()
			name = lower(src[st : st+sp])
			attrs = map[string]any{}
			inTag = true
			lastAttr = ""
		case 2:
			flush()
			out = append(out, []any{"EndTag", lower(src[st : st+sp])})
			inTag = true
			lastAttr = ""
		case 3:
			lastAttr = lower(src[st : st+sp])
			if _, dup := attrs[lastAttr]; dup {
				lastAttr = ""
			} else {
				attrs[lastAttr] = ""
			}
		case 4:
			add(src[st : st+sp])
		case 5:
			pendingTag = []any{true}
		case 6:
			if add(string(rune(st))) {
				break
			}
			flush()
			out = append(out, []any{"Character", string(rune(st))})
		case 15:
			// `<![CDATA[…]]>` as written -- a comment, in HTML content.
			flush()
			out = append(out, []any{"Comment", fix(src[st : st+sp])})
		case 7:
			flush()
			out = append(out, []any{"Comment", fix(src[st : st+sp])})
		case 8:
			flush()
			var nm any
			if sp >= 0 {
				nm = lower(src[st : st+sp])
			}
			out = append(out, []any{"DOCTYPE", nm, nil, nil, true})
		case 13:
			// A processing instruction. html5lib's token shapes predate it
			// entirely, so this is a shape of our own -- which only ever
			// shows up in a diff for a test the exclusions file names.
			flush()
			out = append(out, []any{"ProcessingInstruction", src[st : st+sp], ""})
		case 14:
			if len(out) > 0 {
				if d, ok := out[len(out)-1].([]any); ok && d[0] == "ProcessingInstruction" {
					d[2] = src[st : st+sp]
				}
			}
		case 10, 11, 12:
			// The three tokens that trail a DOCTYPE and fill in its fields.
			d := out[len(out)-1].([]any)
			switch k {
			case 10:
				d[2] = fix(src[st : st+sp])
			case 11:
				d[3] = fix(src[st : st+sp])
			case 12:
				d[4] = false
			}
		case 9:
			flush()
			out = append(out, []any{"Character", src[st : st+sp]})
		}
	}
	flush()
	out = merge(out)
	if out == nil {
		out = []any{}
	}
	return out
}

func merge(in []any) []any {
	var out []any
	for _, t := range in {
		a := t.([]any)
		if a[0] == "Character" && len(out) > 0 {
			p := out[len(out)-1].([]any)
			if p[0] == "Character" {
				out[len(out)-1] = []any{"Character", p[1].(string) + a[1].(string)}
				continue
			}
		}
		out = append(out, t)
	}
	return out
}

func norm(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}

func main() {
	dir := os.Args[1]
	skip := exclusions(filepath.Join(os.Args[1], "exclusions.txt"))
	verbose := ""
	if len(os.Args) > 2 {
		verbose = os.Args[2]
	}
	shown := map[string]int{}
	files, _ := filepath.Glob(filepath.Join(dir, "*.test"))
	sort.Strings(files)
	pass, fail, excluded := 0, 0, 0
	reasons := map[string]int{}
	for _, fn := range files {
		raw, err := os.ReadFile(fn)
		if err != nil {
			continue
		}
		var s suite
		if json.Unmarshal(raw, &s) != nil {
			continue
		}
		for _, t := range s.Tests {
			states := t.InitialStates
			if len(states) == 0 {
				states = []string{"Data state"}
			}
			in, out := t.Input, t.Output
			if t.DoubleEscaped {
				// The suite escapes inputs that would otherwise be raw
				// control characters or lone surrogates in the JSON.
				in = unescape(in)
				out = unescapeAll(out).([]any)
			}
			if _, ex := skip[t.Input]; ex {
				excluded++
				continue
			}
			for _, st := range states {
				mode, known := modes[st]
				if !known {
					fail++
					reasons["unknown initial state: "+st]++
					continue
				}
				got := norm(run(in, mode, t.LastStartTag))
				want := norm(out)
				if got == want {
					pass++
					continue
				}
				fail++
				c := classify(out, in)
				if mode != 0 {
					c = st
				}
				reasons[c]++
				if verbose != "" && strings.HasPrefix(c, verbose) && shown[c] < 6 {
					shown[c]++
					fmt.Printf("    %s [%s]\n      in   %q\n      want %s\n      got  %s\n",
						t.Description, st, in, want, got)
				}
			}
		}
	}
	total := pass + fail
	fmt.Printf("  html5lib tokenizer: %d of %d pass (%.1f%%)\n", pass, total,
		100*float64(pass)/float64(total))
	if excluded > 0 {
		fmt.Printf("    %d excluded, see exclusions.txt -- each names a spec change\n",
			excluded)
	}
	type kv struct {
		k string
		v int
	}
	var rs []kv
	for k, v := range reasons {
		rs = append(rs, kv{k, v})
	}
	sort.Slice(rs, func(i, j int) bool { return rs[i].v > rs[j].v })
	for _, r := range rs {
		fmt.Printf("    %-34s %d\n", r.k, r.v)
	}
	// A GATE, now that it is green. It was not one while it was not: a suite
	// covering the whole spec cannot pass until the implementation does, and
	// vendoring only the tests that pass would make it green and measure
	// nothing.
	if fail > 0 {
		os.Exit(1)
	}
}

// exclusions reads the inputs that predate a named spec change. A missing
// file means none, which is the state to aim for.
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

func unescape(s string) string {
	q, err := strconv.Unquote(`"` + strings.ReplaceAll(s, `"`, `\"`) + `"`)
	if err != nil {
		return s
	}
	return q
}

func unescapeAll(v any) any {
	switch t := v.(type) {
	case string:
		return unescape(t)
	case []any:
		for i := range t {
			t[i] = unescapeAll(t[i])
		}
		return t
	case map[string]any:
		m := map[string]any{}
		for k, x := range t {
			m[unescape(k)] = unescapeAll(x)
		}
		return m
	}
	return v
}

func classify(out []any, in string) string {
	for _, t := range out {
		if a, ok := t.([]any); ok && len(a) > 0 && a[0] == "DOCTYPE" {
			return "doctype"
		}
	}
	if strings.Contains(in, "&") {
		return "character reference"
	}
	if strings.Contains(in, "<!") {
		return "comment or declaration"
	}
	return "other"
}
