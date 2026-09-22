package main

// Runs the WPT html5lib tree-construction corpus against nome's parser.
//
// The .dat format is one test per blank-line-separated block: `#data` is the
// input, `#document` the expected tree in html5lib's indented notation. A
// block with `#document-fragment` parses in a context element, which nome has
// no entry point for yet, so those are counted separately rather than failed.
//
// The serializer here is the interesting half: it walks nome's three integer
// arrays and prints them in the corpus's notation, which is the only way to
// compare a DOM built in four languages against a fixture written in none.

import (
	"fmt"
	"nome/dom"
	"nome/port"
	"nome/flat"
	"nome/slots"
	"nome/tags"
	"nome/tree"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

type doc struct {
	nodes, attrs, text *port.Cells
	slotof             *port.Cells
	root               int32
}

// context turns a `#document-fragment` line into the tag id and namespace the
// fragment algorithm wants. `svg path` and `math mi` name a namespace; a bare
// name is HTML.
func context(spec string) (int32, int32) {
	space := dom.NsHtml()
	name := spec
	if a, b, ok := strings.Cut(spec, " "); ok {
		name = b
		switch a {
		case "svg":
			space = dom.NsSvg()
		case "math":
			space = dom.NsMathml()
		}
	}
	return tags.TagIdBlob([]byte(name), 0, int32(len(name))), space
}

// mode picks the tokenizer state a context element implies -- `innerHTML` on a
// <title> reads RCDATA, on a <script> script data. Same door tokenize-in
// already opens for the tokenizer suite.
func modeFor(tag int32, space int32) int32 {
	if space != dom.NsHtml() {
		return 0
	}
	switch tag {
	case tags.TagTitle(), tags.TagTextarea():
		return 1
	case tags.TagStyle(), tags.TagXmp(), tags.TagIframe(), tags.TagNoembed(),
		tags.TagNoframes():
		return 2
	case tags.TagScript():
		return 3
	case tags.TagPlaintext():
		return 4
	}
	return 0
}

func parseIn(src string, ctx string) doc {
	b := []byte(src)
	toks := port.NewCells()
	d := doc{port.NewCells(), port.NewCells(), port.NewCells(), port.NewCells(), 0}
	stack, st, afe := port.NewCells(), port.NewCells(), port.NewCells()
	if ctx == "" {
		// One pass: Build tokenizes as it parses, because after a start tag
		// the next step's content model depends on what the tree did with it.
		d.root = tree.Build(b, d.nodes, d.attrs, d.text, stack, st, afe, toks)
		slots.Assign(d.slotof, d.nodes, d.attrs, d.text)
		return d
	}
	tag, space := context(ctx)
	d.root = tree.BuildFragment(b, d.nodes, d.attrs, d.text, stack, st, afe,
		toks, tag, space, modeFor(tag, space), 0)
	slots.Assign(d.slotof, d.nodes, d.attrs, d.text)
	return d
}

func (d doc) str(at, span int32) string {
	if span <= 0 {
		return ""
	}
	var sb strings.Builder
	for i := at; i < at+span; i++ {
		sb.WriteRune(rune(port.CellsAt(d.text, i)))
	}
	return sb.String()
}

func (d doc) field(n, f int32) int32 { return dom.NodeAt(d.nodes, n, f) }

// assignedTo answers the nodes a slot took, in tree order -- which is the
// host's children whose assignment is this slot. Derived rather than stored,
// the same way `nome.slots` derives it.
func (d doc) assignedTo(slot int32) []int32 {
	var out []int32
	if slots.SlotOf(d.slotof, slot) != -1 {
		return out
	}
	// The host is the shadow root's parent, and the shadow root is whatever
	// ancestor of the slot is one.
	root := slot
	for root >= 0 && d.field(root, dom.NfKind()) != dom.NkShadow() {
		root = d.field(root, dom.NfParent())
	}
	if root < 0 {
		return out
	}
	host := d.field(root, dom.NfParent())
	if host < 0 {
		return out
	}
	for c := dom.FirstChild(d.nodes, host); c >= 0; c = d.field(c, dom.NfNext()) {
		if slots.SlotOf(d.slotof, c) == slot {
			out = append(out, c)
		}
	}
	return out
}

func (d doc) walk(n, depth int32, out *strings.Builder) {
	d.self(n, depth, out)
	// A SLOT PRINTS WHAT WAS ASSIGNED TO IT, by reference. The assignment is
	// not tree structure -- the nodes are still the host's children and are
	// printed there too -- so nome's notation puts them under an `assigned`
	// line beneath the slot. See test/shadowdom/README.md.
	if d.field(n, dom.NfKind()) == dom.NkElement() && d.slotof != nil {
		if kids := d.assignedTo(n); len(kids) > 0 {
			fmt.Fprintf(out, "| %sassigned\n",
				strings.Repeat("  ", int(depth)+1))
			for _, k := range kids {
				d.walk(k, depth+2, out)
			}
		}
	}
	next := depth
	if d.field(n, dom.NfKind()) != dom.NkDocument() {
		next++
	}
	// A template's contents hang off it by a second edge rather than being
	// its children, so they are rendered explicitly -- a tree walk cannot
	// reach them, which is the point.
	if s := d.field(n, dom.NfShadow()); s >= 0 {
		d.walk(s, next, out)
	}
	for c := dom.FirstChild(d.nodes, n); c >= 0; c = d.field(c, dom.NfNext()) {
		d.walk(c, next, out)
	}
}

func (d doc) self(n, depth int32, out *strings.Builder) {
	if d.field(n, dom.NfKind()) == dom.NkDocument() {
		return
	}
	pad := "| " + strings.Repeat("  ", int(depth))
	name := d.str(d.field(n, dom.NfStart()), d.field(n, dom.NfSpan()))
	switch d.field(n, dom.NfKind()) {
	case dom.NkElement():
		// html5lib prints a foreign element with its namespace prefix.
		switch d.field(n, dom.NfNs()) {
		case dom.NsMathml():
			name = "math " + name
		case dom.NsSvg():
			name = "svg " + name
		}
		fmt.Fprintf(out, "%s<%s>\n", pad, name)
		var as []string
		for a := d.field(n, dom.NfAttrs()); a >= 0; a = dom.AttrAt(d.attrs, a, dom.AfNext()) {
			// A NAMESPACED ATTRIBUTE PRINTS ITS PREFIX AND A SPACE, which is
			// html5lib's spelling for one: `xlink href="..."`. The bare
			// `xmlns` attribute is in the XMLNS namespace with no prefix, so
			// the prefix is empty there and the name stands alone.
			name := d.str(dom.AttrAt(d.attrs, a, dom.AfName()), dom.AttrAt(d.attrs, a, dom.AfNameSpan()))
			switch dom.AttrAt(d.attrs, a, dom.AfNs()) {
			case dom.AnXlink():
				name = "xlink " + name
			case dom.AnXml():
				name = "xml " + name
			case dom.AnXmlns():
				if name != "xmlns" {
					name = "xmlns " + name
				}
			}
			as = append(as, fmt.Sprintf("%s  %s=\"%s\"\n", pad, name,
				d.str(dom.AttrAt(d.attrs, a, dom.AfValue()), dom.AttrAt(d.attrs, a, dom.AfValueSpan()))))
		}
		sort.Strings(as)
		for _, a := range as {
			out.WriteString(a)
		}
	case dom.NkText():
		fmt.Fprintf(out, "%s\"%s\"\n", pad, name)
	case dom.NkComment():
		fmt.Fprintf(out, "%s<!-- %s -->\n", pad, name)
	case dom.NkDoctype():
		pub := d.str(d.field(n, dom.NfPublic()), d.field(n, dom.NfPublicSpan()))
		sys := d.str(d.field(n, dom.NfSystem()), d.field(n, dom.NfSystemSpan()))
		if d.field(n, dom.NfPublicSpan()) >= 0 || d.field(n, dom.NfSystemSpan()) >= 0 {
			fmt.Fprintf(out, "%s<!DOCTYPE %s \"%s\" \"%s\">\n", pad, name, pub, sys)
		} else {
			fmt.Fprintf(out, "%s<!DOCTYPE %s>\n", pad, name)
		}
	case dom.NkPi():
		fmt.Fprintf(out, "%s<?%s %s?>\n", pad, name,
			d.str(d.field(n, dom.NfData()), d.field(n, dom.NfDataSpan())))
	case dom.NkFragment():
		// A template's content prints as a bare `content` line.
		fmt.Fprintf(out, "%scontent\n", pad)
	case dom.NkShadow():
		// nome's own notation: html5lib has none for a shadow root, so the
		// mode is spelled out, and the flags after it. See
		// test/shadowdom/README.md.
		mode := "open"
		if d.field(n, dom.NfShadowMode()) == dom.SrClosed() {
			mode = "closed"
		}
		flags := d.field(n, dom.NfShadowFlags())
		for _, f := range []struct {
			bit  int32
			name string
		}{
			{dom.SrDelegatesFocus(), "delegatesfocus"},
			{dom.SrSerializable(), "serializable"},
			{dom.SrClonable(), "clonable"},
			{dom.SrManualSlots(), "manualslots"},
			{dom.SrScopedRegistry(), "scopedregistry"},
		} {
			if flags&f.bit != 0 {
				mode += " " + f.name
			}
		}
		fmt.Fprintf(out, "%sshadow %s\n", pad, mode)
	}
}

type tcase struct {
	data, want string
	flat       string
	fragment   string
	scriptOn   bool
}

// flatWalk prints the FLATTENED tree -- what layout walks, where a host is
// replaced by its shadow tree and a slot by what was assigned to it, or by
// its own children when nothing was. nome's notation: html5lib has none,
// because html5lib predates shadow trees. See test/shadowdom/README.md.
func (d doc) flatWalk(n, depth int32, out *strings.Builder) {
	if d.field(n, dom.NfKind()) != dom.NkDocument() {
		d.self(n, depth, out)
		depth++
	}
	kids, stack := port.NewCells(), port.NewCells()
	got := flat.FlatChildren(kids, stack, d.nodes, d.slotof, n)
	for i := int32(0); i < got; i++ {
		d.flatWalk(port.CellsAt(kids, i), depth, out)
	}
}

func cases(src string) []tcase {
	var out []tcase
	for _, block := range strings.Split(src, "\n\n#data\n") {
		block = strings.TrimPrefix(block, "#data\n")
		di := strings.Index(block, "\n#errors")
		if di < 0 {
			continue
		}
		t := tcase{data: block[:di]}
		if k := strings.Index(block, "\n#document-fragment\n"); k >= 0 {
			rest := block[k+len("\n#document-fragment\n"):]
			t.fragment, _, _ = strings.Cut(rest, "\n")
		}
		t.scriptOn = strings.Contains(block, "\n#script-on\n")
		if k := strings.Index(block, "\n#flat\n"); k >= 0 {
			rest := block[k+len("\n#flat\n"):]
			t.flat = strings.TrimRight(rest, "\n")
			if j := strings.Index(t.flat, "\n#"); j >= 0 {
				t.flat = t.flat[:j]
			}
		}
		if k := strings.Index(block, "\n#document\n"); k >= 0 {
			t.want = strings.TrimRight(block[k+len("\n#document\n"):], "\n")
			// A `#document` runs to the next section, which until `#flat`
			// there never was one of -- so it used to run to the end.
			if j := strings.Index(t.want, "\n#"); j >= 0 {
				t.want = t.want[:j]
			}
		}
		out = append(out, t)
	}
	return out
}

func main() {
	dir, filter, verbose := os.Args[1], os.Args[2], os.Args[3]
	var files []string
	for _, d := range strings.Split(dir, ":") {
		more, _ := filepath.Glob(filepath.Join(d, "*.dat"))
		files = append(files, more...)
	}
	sort.Strings(files)
	pass, fail, skip := 0, 0, 0
	worst := map[string]int{}
	shown := 0
	for _, fn := range files {
		base := strings.TrimSuffix(filepath.Base(fn), ".dat")
		if filter != "" && !strings.Contains(base, filter) {
			continue
		}
		raw, err := os.ReadFile(fn)
		if err != nil {
			continue
		}
		for _, t := range cases(string(raw)) {

			if t.scriptOn {
				// NOT APPLICABLE rather than failing: nome never runs
				// script, which SPEC 4 makes a boundary and not a gap. A
				// `#script-on` test asks what a parser does when it does.
				skip++
				continue
			}
			var got strings.Builder
			func() {
				defer func() {
					if r := recover(); r != nil {
						got.WriteString(fmt.Sprintf("PANIC %v\n", r))
					}
				}()
				d := parseIn(t.data, t.fragment)
				if t.fragment == "" {
					d.walk(d.root, 0, &got)
				} else {
					// A fragment's #document is the CHILDREN of the root, at
					// depth zero -- the root itself is scaffolding.
					for c := dom.FirstChild(d.nodes, d.root); c >= 0; c = d.field(c, dom.NfNext()) {
						d.walk(c, 0, &got)
					}
				}
				// A `#flat` SECTION IS AN EXTRA ASSERTION on the same parse,
				// not a different one: the case still says what the tree is
				// and then says what the flattened tree is.
				if t.flat != "" {
					got.WriteString("#flat\n")
					d.flatWalk(d.root, 0, &got)
				}
			}()
			want := t.want
			if t.flat != "" {
				want = want + "\n#flat\n" + t.flat
			}
			g := strings.TrimRight(got.String(), "\n")
			if g == want {
				pass++
				continue
			}
			fail++
			worst[base]++
			if verbose == "-v" && shown < 8 {
				shown++
				where := ""
				if t.fragment != "" {
					where = " [in " + t.fragment + "]"
				}
				fmt.Printf("    %s: %q%s\n      want\n%s\n      got\n%s\n",
					base, t.data, where, indent(want), indent(g))
			}
		}
	}
	total := pass + fail
	fmt.Printf("  wpt tree construction: %d of %d pass (%.1f%%)\n",
		pass, total, 100*float64(pass)/float64(total))
	if skip > 0 {
		fmt.Printf("    %d `#script-on` tests not applicable -- nome runs no script (SPEC 4)\n",
			skip)
	}
	type kv struct {
		k string
		v int
	}
	var rs []kv
	for k, v := range worst {
		rs = append(rs, kv{k, v})
	}
	sort.Slice(rs, func(i, j int) bool { return rs[i].v > rs[j].v })
	for i, r := range rs {
		if i == 12 {
			fmt.Printf("    ... and %d more files\n", len(rs)-12)
			break
		}
		fmt.Printf("    %-34s %d\n", r.k, r.v)
	}
	// A GATE, now that it is green. It was not one while it was not, on the
	// same terms P2.6e settled for the tokenizer suite: a corpus covering the
	// whole tree construction algorithm cannot pass until the implementation
	// does, and vendoring only the files that pass would make it green and
	// measure nothing.
	//
	// AN EMPTY RUN FAILS TOO. Without that, a corpus that went missing would
	// be a green light -- zero failures out of zero tests.
	if fail > 0 || (total == 0 && filter == "") {
		os.Exit(1)
	}
}

func indent(s string) string {
	if s == "" {
		return "        (nothing)"
	}
	return "        " + strings.ReplaceAll(s, "\n", "\n        ")
}
