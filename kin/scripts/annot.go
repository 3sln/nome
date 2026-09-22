package main

// Does nome write and read the two expansion annotations the way SPEC 2.0.1
// says?
//
// Three questions, and the first is the one with a rule in it.
//
//  1. THE ESCAPING, both ways. A payload is written verbatim when it legally
//     can be and base64 behind a `b64:` marker when it cannot, and the choice
//     is FORCED by the payload rather than free -- so the fixture states both
//     the written form and whether it was encoded, and a rule that encoded
//     everything would fail as loudly as one that encoded nothing.
//  2. THE REGISTRY COMMENT, written from a registry the fixture registers.
//  3. A DOCUMENT read back: how many registry comments it carries, and what
//     the `nome:expanded` on a named element says.

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"nome/annot"
	"nome/dom"
	"nome/expand"
	"nome/port"
	"nome/registry"
	"nome/slots"
	"nome/tree"
)

type corpus struct {
	Payloads []struct {
		Name    string `json:"name"`
		In      string `json:"in"`
		Written string `json:"written"`
		Encoded bool   `json:"encoded"`
	} `json:"payloads"`
	Registries []struct {
		Name     string      `json:"name"`
		Register [][]*string `json:"register"`
		Written  string      `json:"written"`
	} `json:"registries"`
	// A registry comment read back into a registry, then written out
	// again. The round trip is the assertion: an entry that survives it
	// was read the way it was written, and one that does not is one of
	// them and the harness cannot say which.
	ReadBack []struct {
		Name    string `json:"name"`
		Comment string `json:"comment"`
		Written string `json:"written"`
	} `json:"readBack"`
	// The four cases of SPEC 2.0.1, each a document, what is registered
	// NOW, and what the document's registry comment recorded.
	Decisions []struct {
		Name     string      `json:"name"`
		HTML     string      `json:"html"`
		Register [][]*string `json:"register"`
		On       string      `json:"on"`
		Want     string      `json:"want"`
	} `json:"decisions"`
	// The WALK: which element the fixpoint takes next, and which one
	// forcing a named element actually runs.
	Walks []struct {
		Name     string      `json:"name"`
		HTML     string      `json:"html"`
		Register [][]*string `json:"register"`
		// `next` is the id of the first element still waiting, or "" for
		// none. `force` names an element and `outermost` the one that
		// running it starts with.
		Next      *string `json:"next"`
		// The independent waiting elements, in document order.
		Batch     []string `json:"batch"`
		Force     string  `json:"force"`
		Outermost string  `json:"outermost"`
	} `json:"walks"`
	// APPLYING AN ANSWER: the three parts an expander gives, put onto a
	// named element, and the tree that comes out -- serialized the way the
	// tree-construction corpus serializes one, so a reader can see it.
	Applies []struct {
		Name     string  `json:"name"`
		HTML     string  `json:"html"`
		On       string  `json:"on"`
		Shadow   *string `json:"shadow"`
		Children *string `json:"children"`
		State    *string `json:"state"`
		Want     string  `json:"want"`
	} `json:"applies"`
	// THE WHOLE FIXPOINT, driven the way a host drives it: `xd-next`, run
	// the expander, `xd-apply`, repeat. The expander is defined BY THE
	// DOCUMENT -- an element's `data-shadow`, `data-children` and
	// `data-state` attributes are its answer -- so the fixture needs no
	// host table and every row is a pure function of its markup.
	Runs []struct {
		Name     string      `json:"name"`
		HTML     string      `json:"html"`
		Register [][]*string `json:"register"`
		// How many expansions it should take, and the tree that comes out.
		Count int    `json:"count"`
		Want  string `json:"want"`
		// A cycle: the element to force, and the path the driver refuses
		// on, outermost first.
		Force string   `json:"force"`
		Path  []string `json:"path"`
	} `json:"runs"`
	Documents []struct {
		Name      string `json:"name"`
		HTML      string `json:"html"`
		Registries int   `json:"registries"`
		// The element whose `nome:expanded` is read, and what its state
		// decodes to. `state` absent means the element carries no
		// annotation; empty means it carries one with no state.
		On    string  `json:"on"`
		State *string `json:"state"`
	} `json:"documents"`
}

// intern puts a string into a text arena and answers its run.
func intern(text *port.Cells, s string) (int32, int32) {
	at := int32(len(text.V))
	for _, r := range s {
		port.CellsPush(text, int32(r))
	}
	return at, int32(len(text.V)) - at
}

func str(c *port.Cells, at, span int32) string {
	var sb strings.Builder
	for i := at; i < at+span; i++ {
		sb.WriteRune(rune(port.CellsAt(c, i)))
	}
	return sb.String()
}

func main() {
	dir, filter, verbose := os.Args[1], os.Args[2], os.Args[3]
	raw, err := os.ReadFile(filepath.Join(dir, "annot.json"))
	if err != nil {
		fmt.Println("  SKIP annot.json missing")
		return
	}
	var c corpus
	if json.Unmarshal(raw, &c) != nil {
		fmt.Println("  SKIP annot.json unreadable")
		return
	}
	pass, fail := 0, 0
	note := func(what, want, got string) {
		fail++
		if verbose == "-v" {
			fmt.Printf("    %s\n      want %q\n      got  %q\n", what, want, got)
		}
	}
	eq := func(what, want, got string) {
		if want == got {
			pass++
			return
		}
		note(what, want, got)
	}

	for _, p := range c.Payloads {
		if filter != "" && !strings.Contains(p.Name, filter) {
			continue
		}
		text := port.NewCells()
		at, span := intern(text, p.In)
		out := port.NewCells()
		enc := annot.WritePayload(out, text, at, span, 0)
		eq("written: "+p.Name, p.Written, str(out, 0, int32(len(out.V))))
		if (enc == 1) != p.Encoded {
			note("encoded: "+p.Name, fmt.Sprint(p.Encoded), fmt.Sprint(enc == 1))
		} else {
			pass++
		}
		// And back, out of an arena run, which is what every caller hands over.
		wat, wspan := intern(text, str(out, 0, int32(len(out.V))))
		back := port.NewCells()
		if annot.ReadPayload(back, text, wat, wspan) != 1 {
			note("read: "+p.Name, p.In, "(refused)")
			continue
		}
		eq("round trip: "+p.Name, p.In, str(back, 0, int32(len(back.V))))
	}

	for _, r := range c.Registries {
		if filter != "" && !strings.Contains(r.Name, filter) {
			continue
		}
		text, reg := port.NewCells(), port.NewCells()
		for _, e := range r.Register {
			if len(e) == 0 || e[0] == nil {
				continue
			}
			nb := []byte(*e[0])
			tb, tat, tlen := nb, int32(0), int32(-1)
			if len(e) > 1 && e[1] != nil {
				tb = append(append([]byte{}, nb...), []byte(*e[1])...)
				tat, tlen = int32(len(nb)), int32(len(*e[1]))
			}
			registry.Register(reg, text, tb, 0, int32(len(nb)), tat, tlen)
		}
		out := port.NewCells()
		annot.WriteRegistry(out, reg, text)
		eq("registry: "+r.Name, r.Written, str(out, 0, int32(len(out.V))))
	}

	for _, r := range c.ReadBack {
		if filter != "" && !strings.Contains(r.Name, filter) {
			continue
		}
		text, reg, tmp := port.NewCells(), port.NewCells(), port.NewCells()
		at, span := intern(text, r.Comment)
		annot.ReadRegistry(reg, tmp, text, annot.PayloadAt(text, at, span),
			annot.PayloadLen(span))
		out := port.NewCells()
		annot.WriteRegistry(out, reg, text)
		eq("read back: "+r.Name, r.Written, str(out, 0, int32(len(out.V))))
	}

	for _, d := range c.Decisions {
		if filter != "" && !strings.Contains(d.Name, filter) {
			continue
		}
		b := []byte(d.HTML)
		nodes, attrs, text := port.NewCells(), port.NewCells(), port.NewCells()
		stack, st, afe, toks := port.NewCells(), port.NewCells(), port.NewCells(), port.NewCells()
		root := tree.Build(b, nodes, attrs, text, stack, st, afe, toks)
		// What the embedder has registered NOW.
		reg := port.NewCells()
		for _, e := range d.Register {
			if len(e) == 0 || e[0] == nil {
				continue
			}
			nb := []byte(*e[0])
			tb, tat, tlen := nb, int32(0), int32(-1)
			if len(e) > 1 && e[1] != nil {
				tb = append(append([]byte{}, nb...), []byte(*e[1])...)
				tat, tlen = int32(len(nb)), int32(len(*e[1]))
			}
			registry.Register(reg, text, tb, 0, int32(len(nb)), tat, tlen)
		}
		// And what the document recorded, which is a registry of its own:
		// the staleness rule compares the two.
		was, tmp := port.NewCells(), port.NewCells()
		if rc := annot.FirstRegistry(nodes, text, root); rc >= 0 {
			at := annot.CommentAt(nodes, rc)
			span := annot.CommentLen(nodes, rc)
			annot.ReadRegistry(was, tmp, text,
				annot.PayloadAt(text, at, span), annot.PayloadLen(span))
		}
		el := byId(nodes, attrs, text, root, d.On)
		if el < 0 {
			note("element: "+d.Name, "#"+d.On, "(absent)")
			continue
		}
		eq("decide: "+d.Name, d.Want, decision(annot.Decide(reg, was, nodes, text, el)))
	}

	for _, w := range c.Walks {
		if filter != "" && !strings.Contains(w.Name, filter) {
			continue
		}
		b := []byte(w.HTML)
		nodes, attrs, text := port.NewCells(), port.NewCells(), port.NewCells()
		stack, st, afe, toks := port.NewCells(), port.NewCells(), port.NewCells(), port.NewCells()
		root := tree.Build(b, nodes, attrs, text, stack, st, afe, toks)
		reg := port.NewCells()
		for _, e := range w.Register {
			if len(e) == 0 || e[0] == nil {
				continue
			}
			nb := []byte(*e[0])
			tb, tat, tlen := nb, int32(0), int32(-1)
			if len(e) > 1 && e[1] != nil {
				tb = append(append([]byte{}, nb...), []byte(*e[1])...)
				tat, tlen = int32(len(nb)), int32(len(*e[1]))
			}
			registry.Register(reg, text, tb, 0, int32(len(nb)), tat, tlen)
		}
		was, tmp := port.NewCells(), port.NewCells()
		if rc := annot.FirstRegistry(nodes, text, root); rc >= 0 {
			at := annot.CommentAt(nodes, rc)
			span := annot.CommentLen(nodes, rc)
			annot.ReadRegistry(was, tmp, text,
				annot.PayloadAt(text, at, span), annot.PayloadLen(span))
		}
		if w.Next != nil {
			got := ""
			if n := expand.NextPending(reg, was, nodes, text, root); n >= 0 {
				got = idOf(nodes, attrs, text, n)
			}
			eq("next: "+w.Name, *w.Next, got)
		}
		if w.Batch != nil {
			var got []string
			out := port.NewCells()
			expand.XdBatch(out, reg, was, nodes, text, root)
			for i := int32(0); i < int32(len(out.V)); i++ {
				got = append(got, idOf(nodes, attrs, text, port.CellsAt(out, i)))
			}
			eq("batch: "+w.Name, strings.Join(w.Batch, ","), strings.Join(got, ","))
		}
		if w.Force != "" {
			el := byId(nodes, attrs, text, root, w.Force)
			if el < 0 {
				note("element: "+w.Name, "#"+w.Force, "(absent)")
				continue
			}
			n := expand.OutermostPending(reg, was, nodes, text, el)
			eq("outermost: "+w.Name, w.Outermost, idOf(nodes, attrs, text, n))
		}
	}

	for _, a := range c.Applies {
		if filter != "" && !strings.Contains(a.Name, filter) {
			continue
		}
		b := []byte(a.HTML)
		nodes, attrs, text := port.NewCells(), port.NewCells(), port.NewCells()
		stack, st, afe, toks := port.NewCells(), port.NewCells(), port.NewCells(), port.NewCells()
		root := tree.Build(b, nodes, attrs, text, stack, st, afe, toks)
		el := byId(nodes, attrs, text, root, a.On)
		if el < 0 {
			note("element: "+a.Name, "#"+a.On, "(absent)")
			continue
		}
		var flags int32
		sh, kd, stt := []byte{}, []byte{}, []byte{}
		if a.Shadow != nil {
			flags |= expand.XaShadow()
			sh = []byte(*a.Shadow)
		}
		if a.Children != nil {
			flags |= expand.XaChildren()
			kd = []byte(*a.Children)
		}
		if a.State != nil {
			flags |= expand.XaState()
			stt = []byte(*a.State)
		}
		expand.ApplyAnswer(nodes, attrs, text, port.NewCells(), port.NewCells(),
			port.NewCells(), port.NewCells(), port.NewCells(), el, flags,
			sh, kd, stt)
		eq("apply: "+a.Name, a.Want, show(nodes, attrs, text, el))
	}

	for _, r := range c.Runs {
		if filter != "" && !strings.Contains(r.Name, filter) {
			continue
		}
		b := []byte(r.HTML)
		nodes, attrs, text := port.NewCells(), port.NewCells(), port.NewCells()
		stack, st, afe, toks := port.NewCells(), port.NewCells(), port.NewCells(), port.NewCells()
		root := tree.Build(b, nodes, attrs, text, stack, st, afe, toks)
		reg := port.NewCells()
		for _, e := range r.Register {
			if len(e) == 0 || e[0] == nil {
				continue
			}
			nb := []byte(*e[0])
			tb, tat, tlen := nb, int32(0), int32(-1)
			if len(e) > 1 && e[1] != nil {
				tb = append(append([]byte{}, nb...), []byte(*e[1])...)
				tat, tlen = int32(len(nb)), int32(len(*e[1]))
			}
			registry.Register(reg, text, tb, 0, int32(len(nb)), tat, tlen)
		}
		was, tmp := port.NewCells(), port.NewCells()
		if rc := annot.FirstRegistry(nodes, text, root); rc >= 0 {
			at := annot.CommentAt(nodes, rc)
			span := annot.CommentLen(nodes, rc)
			annot.ReadRegistry(was, tmp, text,
				annot.PayloadAt(text, at, span), annot.PayloadLen(span))
		}
		state := port.NewCells()
		expand.XdInit(state, root)

		if r.Force != "" {
			// A FORCED EXPANSION, which is where a cycle can arise. The
			// driver is stepped once to get the outer element onto the
			// path, and then asked to force the inner one.
			el := byId(nodes, attrs, text, root, r.Force)
			if el < 0 {
				note("element: "+r.Name, "#"+r.Force, "(absent)")
				continue
			}
			expand.XdNext(state, reg, was, nodes, text)
			got := expand.XdForce(state, reg, was, nodes, text, el)
			if got != expand.XdCycle() {
				note("cycle: "+r.Name, "refused", fmt.Sprint(got))
				continue
			}
			var path []string
			for i := int32(0); i < expand.XdDepth(state); i++ {
				path = append(path, idOf(nodes, attrs, text, expand.XdAt(state, i)))
			}
			eq("path: "+r.Name, strings.Join(r.Path, ","), strings.Join(path, ","))
			continue
		}

		// THE LOOP, and it is three calls. A bound on the iterations so a
		// driver that never reached the fixpoint would fail rather than
		// hang -- which is what the EXPANSIONS limit is for in earnest,
		// and this is the harness saying the same thing.
		runs := 0
		for runs < 64 {
			el := expand.XdNext(state, reg, was, nodes, text)
			if el < 0 {
				break
			}
			runs++
			flags, sh, kd, stt := answerFor(nodes, attrs, text, el)
			expand.XdApply(state, nodes, attrs, text, stack, st, afe, toks,
				port.NewCells(), el, flags, sh, kd, stt)
		}
		if runs != r.Count {
			note("count: "+r.Name, fmt.Sprint(r.Count), fmt.Sprint(runs))
		} else {
			pass++
		}
		eq("run: "+r.Name, r.Want, show(nodes, attrs, text, docElement(nodes, root)))
	}

	for _, d := range c.Documents {
		if filter != "" && !strings.Contains(d.Name, filter) {
			continue
		}
		b := []byte(d.HTML)
		nodes, attrs, text := port.NewCells(), port.NewCells(), port.NewCells()
		stack, st, afe, toks := port.NewCells(), port.NewCells(), port.NewCells(), port.NewCells()
		root := tree.Build(b, nodes, attrs, text, stack, st, afe, toks)
		slots.Assign(port.NewCells(), nodes, attrs, text)
		got := annot.CountRegistry(nodes, text, root)
		if int(got) != d.Registries {
			note("registry count: "+d.Name, fmt.Sprint(d.Registries), fmt.Sprint(got))
		} else {
			pass++
		}
		if d.On == "" {
			continue
		}
		el := byId(nodes, attrs, text, root, d.On)
		if el < 0 {
			note("element: "+d.Name, "#"+d.On, "(absent)")
			continue
		}
		ann := annot.ExpandedAt(nodes, text, el)
		if d.State == nil {
			if ann < 0 {
				pass++
			} else {
				note("expanded: "+d.Name, "(none)", "(present)")
			}
			continue
		}
		if ann < 0 {
			note("expanded: "+d.Name, *d.State, "(none)")
			continue
		}
		at := annot.CommentAt(nodes, ann)
		span := annot.CommentLen(nodes, ann)
		out := port.NewCells()
		if annot.ReadPayload(out, text, annot.PayloadAt(text, at, span),
			annot.PayloadLen(span)) != 1 {
			note("state: "+d.Name, *d.State, "(refused)")
			continue
		}
		eq("state: "+d.Name, *d.State, str(out, 0, int32(len(out.V))))
	}

	total := pass + fail
	fmt.Printf("  annotations: %d of %d (%.1f%%)\n", pass, total,
		100*float64(pass)/float64(total))
	if fail > 0 {
		os.Exit(1)
	}
}

// answerFor is the fixture's expander: an element answers what its own
// `data-shadow`, `data-children` and `data-state` attributes say. Absent is
// absent and empty is empty, which is the distinction the flags carry -- so
// `data-shadow=""` attaches an empty shadow root and no attribute at all
// attaches none.
func answerFor(nodes, attrs, text *port.Cells, el int32) (int32, []byte, []byte, []byte) {
	var flags int32
	sh, kd, stt := []byte{}, []byte{}, []byte{}
	if v, ok := attrOf(nodes, attrs, text, el, "data-shadow"); ok {
		flags |= expand.XaShadow()
		sh = []byte(v)
	}
	if v, ok := attrOf(nodes, attrs, text, el, "data-children"); ok {
		flags |= expand.XaChildren()
		kd = []byte(v)
	}
	if v, ok := attrOf(nodes, attrs, text, el, "data-state"); ok {
		flags |= expand.XaState()
		stt = []byte(v)
	}
	return flags, sh, kd, stt
}

func attrOf(nodes, attrs, text *port.Cells, el int32, want string) (string, bool) {
	for a := dom.NodeAt(nodes, el, dom.NfAttrs()); a >= 0; a = dom.AttrAt(attrs, a, dom.AfNext()) {
		if str(text, dom.AttrAt(attrs, a, dom.AfName()),
			dom.AttrAt(attrs, a, dom.AfNameSpan())) == want {
			return str(text, dom.AttrAt(attrs, a, dom.AfValue()),
				dom.AttrAt(attrs, a, dom.AfValueSpan())), true
		}
	}
	return "", false
}

// docElement is the document element, which is what a run's expectation is
// written against -- the document node itself has no name to print.
func docElement(nodes *port.Cells, root int32) int32 {
	for c := dom.FirstChild(nodes, root); c >= 0; c = dom.NodeAt(nodes, c, dom.NfNext()) {
		if dom.NodeAt(nodes, c, dom.NfKind()) == dom.NkElement() {
			return c
		}
	}
	return root
}

// show serializes one element the way the tree-construction corpus does:
// `name{attrs}[children]`, with a shadow root written as `#shadow[...]` so
// that the edge which is not a child reads as the edge it is.
func show(nodes, attrs, text *port.Cells, n int32) string {
	switch dom.NodeAt(nodes, n, dom.NfKind()) {
	case dom.NkText():
		return "\"" + str(text, dom.NodeAt(nodes, n, dom.NfStart()),
			dom.NodeAt(nodes, n, dom.NfSpan())) + "\""
	case dom.NkComment():
		return "<!--" + str(text, dom.NodeAt(nodes, n, dom.NfStart()),
			dom.NodeAt(nodes, n, dom.NfSpan())) + "-->"
	}
	var sb strings.Builder
	sb.WriteString(str(text, dom.NodeAt(nodes, n, dom.NfStart()),
		dom.NodeAt(nodes, n, dom.NfSpan())))
	if sh := dom.NodeAt(nodes, n, dom.NfShadow()); sh >= 0 {
		sb.WriteString("#shadow[")
		first := true
		for c := dom.FirstChild(nodes, sh); c >= 0; c = dom.NodeAt(nodes, c, dom.NfNext()) {
			if !first {
				sb.WriteString(" ")
			}
			first = false
			sb.WriteString(show(nodes, attrs, text, c))
		}
		sb.WriteString("]")
	}
	if dom.FirstChild(nodes, n) < 0 {
		return sb.String()
	}
	sb.WriteString("[")
	first := true
	for c := dom.FirstChild(nodes, n); c >= 0; c = dom.NodeAt(nodes, c, dom.NfNext()) {
		if !first {
			sb.WriteString(" ")
		}
		first = false
		sb.WriteString(show(nodes, attrs, text, c))
	}
	sb.WriteString("]")
	return sb.String()
}

// decision names what `annot.Decide` answered.
func decision(v int32) string {
	switch v {
	case annot.XdUntouched():
		return "untouched"
	case annot.XdRun():
		return "run"
	case annot.XdStale():
		return "stale"
	case annot.XdSkip():
		return "skip"
	}
	return "?"
}

// idOf answers an element's `id`, which is how the fixture names one.
func idOf(nodes, attrs, text *port.Cells, n int32) string {
	for a := dom.NodeAt(nodes, n, dom.NfAttrs()); a >= 0; a = dom.AttrAt(attrs, a, dom.AfNext()) {
		if str(text, dom.AttrAt(attrs, a, dom.AfName()),
			dom.AttrAt(attrs, a, dom.AfNameSpan())) == "id" {
			return str(text, dom.AttrAt(attrs, a, dom.AfValue()),
				dom.AttrAt(attrs, a, dom.AfValueSpan()))
		}
	}
	return ""
}

// byId finds an element by its `id`, which is how the fixture names one.
func byId(nodes, attrs, text *port.Cells, root int32, want string) int32 {
	found := int32(-1)
	var walk func(int32)
	walk = func(n int32) {
		if found >= 0 {
			return
		}
		if dom.NodeAt(nodes, n, dom.NfKind()) == dom.NkElement() {
			for a := dom.NodeAt(nodes, n, dom.NfAttrs()); a >= 0; a = dom.AttrAt(attrs, a, dom.AfNext()) {
				if str(text, dom.AttrAt(attrs, a, dom.AfName()),
					dom.AttrAt(attrs, a, dom.AfNameSpan())) != "id" {
					continue
				}
				if str(text, dom.AttrAt(attrs, a, dom.AfValue()),
					dom.AttrAt(attrs, a, dom.AfValueSpan())) == want {
					found = n
					return
				}
			}
		}
		// THROUGH THE SHADOW EDGE TOO, because a fixture that asks about an
		// element inside a declarative shadow root has to be able to name
		// it. `nf-shadow` is a second edge out of an element (D80), so a
		// walk over `first-child` alone never sees one.
		if sh := dom.NodeAt(nodes, n, dom.NfShadow()); sh >= 0 {
			walk(sh)
		}
		for c := dom.FirstChild(nodes, n); c >= 0; c = dom.NodeAt(nodes, c, dom.NfNext()) {
			walk(c)
		}
	}
	walk(root)
	return found
}
