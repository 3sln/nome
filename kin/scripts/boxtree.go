package main

// Does nome build the box tree CSS Display 3 describes?
//
// A case is a document and the box tree it should become, written as nested
// parentheses so that a row reads as a shape rather than as arena indices:
//
//     block(html) > block(body) > [ block(div), anon > inline(#text) ]
//
// is written `html[body[div[]|anon[t]]]`. Terse on purpose — what is under
// test is the SHAPE, and a notation long enough to be readable as prose would
// be long enough to hide the shape in.

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"nome/boxtree"
	"nome/csstokens"
	"nome/display"
	"nome/marker"
	"nome/dom"
	nomeapi "nome/nome"
	"nome/port"
	"nome/tags"
)

type corpus struct {
	Cases []struct {
		Name string `json:"name"`
		HTML string `json:"html"`
		CSS  string `json:"css"`
		Root string `json:"root"`
		Want string `json:"want"`
		// GENERATED CONTENT, as `tag: display` pairs for `::before` and
		// `::after` (P3.19). The cascade can answer which elements have a
		// generating `content` and what `display` their pseudo-element got
		// (D732), and this gate is about the TREE -- so a case states the
		// answer rather than writing a `content` declaration and depending on
		// two more modules to read it.
		Before map[string]string `json:"before"`
		After  map[string]string `json:"after"`
		// AND WHAT IS IN THEM, as text. The host resolves a content list to
		// characters (D730 says which items there are; each item's owner
		// answers what it says) and hands the box tree a text node -- so a
		// case states the resolved text, which is the seam and not a
		// shortcut.
		BeforeText map[string]string `json:"beforeText"`
		AfterText  map[string]string `json:"afterText"`
		// AND AN ELEMENT'S OWN `content` (D736), as a word: `contents` (the
		// default and what `normal` computes to), `none`, or the resolved
		// text in quotes. A case that says nothing gets the default, which is
		// every case written before this existed.
		Content map[string]string `json:"content"`
		// AND WHAT IS IN A MARKER BOX (D749), as the resolved text -- or
		// `<img>` for an image marker, which css-lists-3 §3.2 makes two parts:
		// `an anonymous inline replaced element representing the specified
		// marker image, followed by a text run consisting of a single space`.
		// The space is the harness's to make, because the host that resolved
		// the image is the one that makes both nodes.
		//
		// A CASE STATES THE STRING RATHER THAN THE COUNTER, for the same
		// reason `beforeText` does: §3.4's marker string is a counter
		// representation with the style's prefix and suffix around it
		// (`cs-format`, `ct-value`, and `mk-part-at` for the order), and this
		// gate is about the TREE.
		MarkerText map[string]string `json:"markerText"`
	} `json:"cases"`
}

// outerInner reads a `display` value into the outer and inner types a
// generated box takes, which is `dp-parse`'s answer and not a second opinion.
func outerInner(v string) (int32, int32) {
	vb := []byte(v)
	toks := port.NewCells()
	csstokens.CssTokenize(toks, vb)
	out := port.NewCells()
	if display.DpParse(out, vb, toks, 0, port.CellsLen(toks)) != 1 {
		return display.OtNone(), display.ItNone()
	}
	return port.CellsAt(out, 0), port.CellsAt(out, 1)
}

// AND HTML 15.4'S CONDITIONS, which the corpus can reach only one of
// (D745). A gate that resolves no resources says `rp-unsaid` for every
// element, so `canvas` is the only conditional element whose other answer
// shows up in a box tree -- a bitmap comes from script and nome runs none.
// The rest of 15.4 is a question `nome.tags` answers from two numbers, so
// the cases ask it in the numbers. Each row is one sentence of the spec.
type repCase struct {
	name string
	tag  string
	rep  int32
	un   int32
	none int32
}

func replacedCases() []repCase {
	return []repCase{
		// 15.4.2's first branch, and the one every box tree built before
		// this question was asked already got.
		{"an img representing an image is replaced", "img",
			tags.RpResource(), tags.UnReplaced(), 0},
		{"and so is one whose host did not say", "img",
			tags.RpUnsaid(), tags.UnReplaced(), 0},
		// `an img element that represents SOME TEXT ... a NON-REPLACED
		// phrasing element whose content is the text` -- 15.4.2's third
		// branch and the only one of its five that is not a replaced box.
		{"an img representing some text is not replaced", "img",
			tags.RpText(), tags.UnUnusual(), 0},
		// `an img element that represents nothing ... a replaced element
		// whose natural dimensions are 0` -- the fourth branch, which a
		// reader expects to be the non-replaced one and is not.
		{"an img representing nothing is a replaced box of no size", "img",
			tags.RpNothing(), tags.UnReplaced(), 0},
		// `If the element is an input element that does not represent an
		// image ... a replaced element consisting of a button`. Every
		// branch 15.4.2 gives an `input` is a replaced one.
		{"an input is replaced whatever it represents", "input",
			tags.RpText(), tags.UnReplaced(), 0},
		{"and representing nothing does not change that", "input",
			tags.RpNothing(), tags.UnReplaced(), 0},
		// `An object element that represents an image, plugin, or its
		// content navigable ... Other object elements are expected to be
		// treated as ORDINARY ELEMENTS in the rendering model.`
		{"an object representing its resource is replaced", "object",
			tags.RpResource(), tags.UnReplaced(), 0},
		{"an object showing its fallback is an ordinary element", "object",
			tags.RpNothing(), tags.UnUnusual(), 0},
		{"and text is not an object's resource either", "object",
			tags.RpText(), tags.UnUnusual(), 0},
		{"an object nobody resolved keeps the name's answer", "object",
			tags.RpUnsaid(), tags.UnReplaced(), 0},
		// `the contents of such elements are the element's BITMAP`, which
		// has one source. A caller claiming one is overruled, because the
		// claim cannot be true in an engine with no script.
		{"a canvas is an ordinary element, said or unsaid", "canvas",
			tags.RpUnsaid(), tags.UnUnusual(), 0},
		{"and a caller cannot claim a bitmap there is no script to make",
			"canvas", tags.RpResource(), tags.UnUnusual(), 0},
		// `The audio element, WHEN IT IS EXPOSING A USER INTERFACE, is
		// expected to be treated as a replaced element ... When an audio
		// element is not exposing a user interface, the user agent is
		// expected to force its display property to compute to none,
		// IRRESPECTIVE OF CSS RULES.`
		{"an audio exposing a user interface is replaced", "audio",
			tags.RpResource(), tags.UnReplaced(), 0},
		{"and one that is not has display forced to none", "audio",
			tags.RpNothing(), tags.UnUnusual(), 1},
		{"which a host that said nothing does not get", "audio",
			tags.RpUnsaid(), tags.UnReplaced(), 0},
		// `The embed, iframe, and video elements are expected to be treated
		// as replaced elements` -- no condition, so nothing a caller says
		// about them is heard.
		{"a video with no frame to show is still replaced", "video",
			tags.RpNothing(), tags.UnReplaced(), 0},
		{"an embed is too", "embed",
			tags.RpNothing(), tags.UnReplaced(), 0},
		{"and an iframe", "iframe",
			tags.RpText(), tags.UnReplaced(), 0},
		// AND THE OTHER TWO ANSWERS ARE NOT CONDITIONAL AT ALL: Appendix
		// B's row that 15.4 does not name, and an element in neither list.
		{"a br is unusual and never replaced", "br",
			tags.RpResource(), tags.UnUnusual(), 0},
		{"a select is not replaced by claiming a resource", "select",
			tags.RpResource(), tags.UnUnusual(), 0},
		{"and a div is neither", "div",
			tags.RpResource(), tags.UnNone(), 0},
	}
}

func replacedPass(filter, verbose string) (int, int) {
	pass, fail := 0, 0
	for _, c := range replacedCases() {
		if filter != "" && !strings.Contains(c.name, filter) {
			continue
		}
		nt := port.NewCells()
		for _, ch := range []byte(c.tag) {
			port.CellsPush(nt, int32(ch))
		}
		n := int32(len(c.tag))
		un := tags.UnEffective(tags.UnusualOf(nt, 0, n),
			tags.UnusualCond(nt, 0, n), c.rep)
		none := tags.UnForcesNone(tags.UnusualCond(nt, 0, n), c.rep)
		if un == c.un && none == c.none {
			pass++
			continue
		}
		fail++
		if verbose == "-v" {
			fmt.Printf("    %s\n      want un %d none %d\n      got  un %d none %d\n",
				c.name, c.un, c.none, un, none)
		}
	}
	return pass, fail
}

func main() {
	dir, filter, verbose := os.Args[1], os.Args[2], os.Args[3]
	raw, err := os.ReadFile(filepath.Join(dir, "boxtree.json"))
	if err != nil {
		fmt.Println("  SKIP boxtree.json missing")
		return
	}
	var c corpus
	if json.Unmarshal(raw, &c) != nil {
		fmt.Println("  SKIP boxtree.json unreadable")
		return
	}
	// HTML'S USER-AGENT SHEET, which `NewConfig` now carries — this gate
	// used to supply four rules of its own because nome had none, and the
	// initial value of `display` is `inline`, so without a sheet every
	// element in every one of these documents is an inline box and the
	// whole corpus tests nothing.
	//
	// The corpus did not change when the real sheet replaced the stand-in,
	// and that is worth one sentence: the stand-in said `html, body, div,
	// p { display: block }` and `head { display: none }`, and HTML's sheet
	// says both of those among four hundred other things. A row that moved
	// would have meant the stand-in was wrong, not that the sheet is.
	eng := mustNome(nomeapi.New(nomeapi.NewConfig()))
	pass, fail := replacedPass(filter, verbose)
	for _, cs := range c.Cases {
		if filter != "" && !strings.Contains(cs.Name, filter) {
			continue
		}
		src := "<html><head><style>" + cs.CSS + "</style></head><body>" +
			cs.HTML + "</body></html>"
		d := mustNome(eng.Expand(src))

		// THE DISPLAY ARENA IS THE HOST'S, and since D777 it is the host's
		// FUNCTION: `Display` is the forty lines this gate used to carry, and
		// the driver another copy of them. What is still this gate's is the
		// arena for the nodes IT makes -- a case states its generated content
		// in fields, so the harness makes the nodes and gives each its row.
		disp := d.Display(eng)
		els := d.Elements()
		max := int32(0)
		for _, el := range els {
			if el > max {
				max = el
			}
		}
		// AND THE GENERATED BOXES, `pg-stride` cells per node and every
		// cell `ot-none` unless the case says otherwise -- which is the
		// arena reading as "no generated content" that lets every other
		// case stay as it was.
		pgen := port.NewCells()
		for i := int32(0); i <= max; i++ {
			for f := int32(0); f < boxtree.PgStride(); f++ {
				port.CellsPush(pgen, display.OtNone())
			}
		}
		// THE GENERATED TEXT IS A NODE THE HOST MAKES (D735): the characters
		// go on the end of the document's own text arena and a text node
		// points at them, which is how every other text box finds its text.
		// Nothing appends the node to the tree, so nothing that walks the
		// document reaches it -- the generated content is not in the document.
		textNode := func(str string) int32 {
			at := port.CellsLen(d.Text)
			for _, r := range str {
				port.CellsPush(d.Text, int32(r))
			}
			return dom.NewNode(d.Nodes, dom.NkText(), at,
				port.CellsLen(d.Text)-at)
		}
		// AND AN IMAGE ITEM IS AN ELEMENT NODE (D737), because an image is a
		// REPLACED box and replacedness is a fact about a node that `disp`
		// carries. A case writes `<img>` for one; the host that resolved the
		// content list would make the same node.
		imageNode := func(tag string) int32 {
			at := port.CellsLen(d.Text)
			for _, r := range tag {
				port.CellsPush(d.Text, int32(r))
			}
			el := dom.NewElement(d.Nodes, at, port.CellsLen(d.Text)-at, 0, 0)
			for port.CellsLen(pgen) < (el+1)*boxtree.PgStride() {
				port.CellsPush(pgen, display.OtNone())
			}
			for port.CellsLen(disp) < (el+1)*display.DpSize() {
				port.CellsPush(disp, display.OtNone())
			}
			port.CellsSet(disp, el*display.DpSize(), display.OtInline())
			port.CellsSet(disp, el*display.DpSize()+1, display.ItFlowRoot())
			port.CellsSet(disp, el*display.DpSize()+display.DpReplaced(),
				tags.UnReplaced())
			return el
		}
		// ONE SENTINEL FOR THE ONE ITEM THAT IS NOT TEXT: a case writes
		// `<img>` where the resolved content is an image, and anything else
		// is characters. The host resolving a real content list makes the
		// same two kinds of node (D737).
		//
		// AND `|` SEPARATES A LIST (D779), because a `content` value may hold
		// more than one item that is not text: `a|<img>|b` is three nodes and
		// three boxes, which is what `content: "a" url(x) "b"` generates. The
		// nodes are CHAINED by `nf-next` and the slot names the first, which
		// is the arena's own way of saying `and then this one` -- so a case
		// states the list and this makes it the way a host would.
		//
		// CONSECUTIVE STRINGS ARE ONE NODE in the host, which is why a case
		// does not write `a|b` for `content: "a" "b"`: the corpus states the
		// resolved NODES, and two strings resolve to one.
		contentNode := func(text string) int32 {
			if text == "" {
				return -1
			}
			first, prev := int32(-1), int32(-1)
			for _, part := range strings.Split(text, "|") {
				n := int32(-1)
				if part == "<img>" {
					n = imageNode("img")
				} else {
					n = textNode(part)
				}
				if first < 0 {
					first = n
				} else {
					dom.NodePut(d.Nodes, prev, dom.NfNext(), n)
				}
				prev = n
			}
			return first
		}
		// AND THE MARKER'S FILL (D748), which is `nome.marker`'s four ordered
		// conditions and the HOST's to answer: they are about a cascaded
		// `content` on the ::marker, a RESOLVED marker image and a computed
		// `list-style-type`, and the box tree has none of the three.
		//
		// THIS GATE CAN ANSWER TWO OF THEM NOW. The type is a computed value
		// it has; an image would have to be resolved and it resolves none,
		// which §3.3 makes the same answer as `none` (`if the <image>
		// represents a valid image ... otherwise, the element has no marker
		// image`); and the ::marker's own `content` WANTED A CASCADE FOR A
		// PSEUDO-ELEMENT THE DOCUMENT API DID NOT EXPOSE -- which it does
		// since D773, so this asks it (D775). `bb marker` is still where all
		// four conditions and their order are proved.
		for _, el := range els {
			if port.CellsAt(disp, el*display.DpSize()+display.DpMarker()) != 1 {
				continue
			}
			kind := marker.LtStyle() // the initial value is `disc`
			switch v := strings.TrimSpace(d.Value(el, "list-style-type")); {
			case v == "none":
				kind = marker.LtNone()
			case strings.HasPrefix(v, `"`), strings.HasPrefix(v, "'"):
				kind = marker.LtString()
			}
			// AND THE FIRST CONDITION IS THE CASCADE'S: `content` on the
			// ::marker computing to something other than `normal` is what
			// makes a marker box hold what the author wrote rather than what
			// the counter says -- and it beats a `list-style-type: none` that
			// would otherwise suppress the box entirely.
			own := int32(0)
			if mc := strings.TrimSpace(
				d.PseudoWinner(eng, el, "marker", "content")); mc != "" &&
				mc != "normal" && mc != "none" {
				own = 1
			}
			fill := marker.MkFill(1, own, 0, kind)
			base := el*boxtree.PgStride() + boxtree.PgMarker()*boxtree.PgSize()
			port.CellsSet(pgen, base, fill+1)
			// AND WHAT IS IN IT, when the case says (D749). The primary node
			// is the third cell, as it is for a ::before, and the second cell
			// is the image marker's trailing space -- a node, because a text
			// box finds its characters through one.
			t, ok := cs.MarkerText[d.TagName(el)]
			if !ok {
				continue
			}
			// AND §3.2's IMAGE FILLING IS A CHAIN OF TWO (D779): the
			// replaced element and then the single space, which is the same
			// list shape every other slot holds. It had a cell of its own
			// until a slot could hold a list.
			if t == "<img>" {
				t = "<img>| "
			}
			if n := contentNode(t); n >= 0 {
				port.CellsSet(pgen, base+2, n+1)
			}
		}
		for _, el := range els {
			tag := d.TagName(el)
			set := func(which int32, disp, text string) {
				o, in := outerInner(disp)
				base := el*boxtree.PgStride() + which*boxtree.PgSize()
				port.CellsSet(pgen, base, o)
				port.CellsSet(pgen, base+1, in)
				// AND `<contents>` IS THE ELEMENT'S DESCENDANTS (D780), which
				// is `content: contents` on the pseudo-element: the cell is
				// -1, which no node and no empty arena can be. The element's
				// own slot has to say it does not keep them, which a case
				// writes as `content: none` -- once per element is the
				// CALLER's rule, and here the caller is the corpus.
				if text == "<contents>" {
					port.CellsSet(pgen, base+2, -1)
					return
				}
				// THE NODE PLUS ONE, because zero is the document node and an
				// unset cell has to mean nothing.
				if n := contentNode(text); n >= 0 {
					port.CellsSet(pgen, base+2, n+1)
				}
			}
			if v, ok := cs.Before[tag]; ok {
				set(boxtree.PgBefore(), v, cs.BeforeText[tag])
			}
			if v, ok := cs.After[tag]; ok {
				set(boxtree.PgAfter(), v, cs.AfterText[tag])
			}
			if v, ok := cs.Content[tag]; ok {
				base := el*boxtree.PgStride() +
					boxtree.PgSelf()*boxtree.PgSize()
				switch v {
				case "contents":
					port.CellsSet(pgen, base, boxtree.PgKeeps())
				case "none":
					port.CellsSet(pgen, base, boxtree.PgEmpty())
				default:
					port.CellsSet(pgen, base, boxtree.PgText())
					if n := contentNode(v); n >= 0 {
						port.CellsSet(pgen, base+2, n+1)
					}
				}
			}
		}

		boxes, kids := port.NewCells(), port.NewCells()
		root := boxtree.BtBuild(boxes, kids, port.NewCells(),
			port.NewCells(), port.NewCells(), d.Nodes, d.SlotOf, d.Text,
			disp, pgen, d.DocumentElement())
		got := show(d, boxes, kids, root)
		// THE ROOT BOX'S OWN DISPLAY, when a case asks for it. CSS Display
		// 3 §2.8 gives the root three rules that the shape notation cannot
		// show — they are about one box's outer and inner types and not
		// about the tree — so a case that is about them says so in a field
		// of its own rather than the notation growing a mark every row
		// would have to carry.
		if cs.Root != "" {
			o := boxtree.BxAt(boxes, root, boxtree.BfOuter())
			i := boxtree.BxAt(boxes, root, boxtree.BfInner())
			if g := outerName(o) + "/" + innerName(i); g != cs.Root {
				fail++
				if verbose == "-v" {
					fmt.Printf("    %s\n      root want %s\n      root got  %s\n",
						cs.Name, cs.Root, g)
				}
				continue
			}
		}
		if got == cs.Want {
			pass++
			continue
		}
		fail++
		if verbose == "-v" {
			fmt.Printf("    %s\n      want %s\n      got  %s\n",
				cs.Name, cs.Want, got)
		}
	}
	total := pass + fail
	fmt.Printf("  boxtree: %d of %d (%.1f%%)\n", pass, total,
		100*float64(pass)/float64(total))
	if fail > 0 {
		os.Exit(1)
	}
}

func outerName(o int32) string {
	switch o {
	case display.OtBlock():
		return "block"
	case display.OtInline():
		return "inline"
	case display.OtContents():
		return "contents"
	case display.OtNone():
		return "none"
	}
	return "?"
}

func innerName(i int32) string {
	switch i {
	case display.ItFlow():
		return "flow"
	case display.ItFlowRoot():
		return "flow-root"
	case display.ItNone():
		return "none"
	case display.ItTable():
		return "table"
	case display.ItFlex():
		return "flex"
	case display.ItGrid():
		return "grid"
	}
	return "?"
}

// anonName is what an anonymous box is called in a row. `anon` on its own
// is a block, which is the one that was here first and the one that reads
// best unqualified.
func anonName(inner int32) string {
	switch inner {
	case display.ItTable():
		return "anon-table"
	case display.ItTableRow():
		return "anon-row"
	case display.ItTableCell():
		return "anon-cell"
	case display.ItFlowRoot():
		return "anon-wrap"
	}
	return "anon"
}

// show writes a box tree as `name[child|child]`. A text box is its text with
// whitespace squeezed out, because what is under test is the tree and not the
// parser's whitespace handling — which `bb treeconf` already stands over.
func show(d *nomeapi.Document, boxes, kids *port.Cells, b int32) string {
	if b < 0 {
		return "-"
	}
	el := boxtree.BxAt(boxes, b, boxtree.BfEl())
	// AN ANONYMOUS BOX IS NAMED BY ITS INNER TYPE, because the table fixup
	// makes five different ones and a tree of `anon[anon[anon[…]]]` says
	// nothing about which rule made which.
	name := anonName(boxtree.BxAt(boxes, b, boxtree.BfInner()))
	// A MARKER BOX HAS CONTENTS NOW (D749), so this falls through to the
	// child walk as a generated box does: `marker['1.']` is a box with its
	// marker string in it and `marker[]` is one with nothing, which is a
	// different box and used to print the same.
	if el == boxtree.BxMarker() {
		name = "marker"
		// A GENERATED BOX CARRIES ITS OWN DISPLAY, and the notation says so
		// when it is not the common `flow`: `before` is an inline or block box
		// in flow and `before(flow-root)` is an inline-block one, which is a
		// different box to lay out and would otherwise be invisible (P3.19).
	} else if el == boxtree.BxBefore() || el == boxtree.BxAfter() {
		name = "before"
		if el == boxtree.BxAfter() {
			name = "after"
		}
		// AND A CONTINUATION FRAGMENT GETS A PRIME HERE TOO (D781), because a
		// generated box may be split: an inline `::before` that holds the
		// element's descendants is broken around a block like any other inline
		// box, and `before[…] p[…] before[…]` reads as two `::before` boxes --
		// a tree no document can have.
		if sp := boxtree.BxAt(boxes, b, boxtree.BfSplit()); sp >= 0 && sp != b {
			name = name + "'"
		}
		if in := boxtree.BxAt(boxes, b, boxtree.BfInner()); in != display.ItFlow() {
			name = name + "(" + innerName(in) + ")"
		}
		// AND IT FALLS THROUGH TO THE CHILD WALK, because a generated box has
		// children now (D735): `before['Q']` is a box with its text in it, and
		// a notation that stopped at the box would show the same row whether
		// the content arrived or not.
	} else if el >= 0 {
		if dom.NodeAt(d.Nodes, el, dom.NfKind()) == dom.NkText() {
			raw := d.ChildTextOf(el)
			t := strings.Join(strings.Fields(raw), "")
			// A TEXT BOX OF NOTHING BUT SPACE IS STILL A BOX (D749), and the
			// notation has to be able to say so: css-lists-3 §3.2 gives an
			// image marker `a text run consisting of a single space (U+0020
			// SPACE)`, and a notation that collapsed it would show the same row
			// whether that run was there or not. Source whitespace between
			// tags is the same box and prints the same way.
			if t == "" && raw != "" {
				return "' '"
			}
			if t == "" {
				return ""
			}
			return "'" + t + "'"
		}
		name = d.TagName(el)
		// A CONTINUATION FRAGMENT gets a prime. Without it `span[…] p[…]
		// span[…]` reads as two sibling spans, which is a different tree
		// from one span broken around a block — and the notation exists to
		// tell trees apart.
		if sp := boxtree.BxAt(boxes, b, boxtree.BfSplit()); sp >= 0 && sp != b {
			name = name + "'"
		}
	}
	n := boxtree.BxAt(boxes, b, boxtree.BfCount())
	var parts []string
	for k := int32(0); k < n; k++ {
		s := show(d, boxes, kids, boxtree.BxKid(boxes, kids, b, k))
		if s != "" {
			parts = append(parts, s)
		}
	}
	return name + "[" + strings.Join(parts, "|") + "]"
}


// mustNome is the old panicking call over nome's error-returning entry
// points (D1484), for a harness whose checks recover a refusal.
func mustNome[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}
