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
	eng := nomeapi.New(nomeapi.NewConfig())
	pass, fail := 0, 0
	for _, cs := range c.Cases {
		if filter != "" && !strings.Contains(cs.Name, filter) {
			continue
		}
		src := "<html><head><style>" + cs.CSS + "</style></head><body>" +
			cs.HTML + "</body></html>"
		d := eng.Expand(src)

		// THE DISPLAY ARENA IS THE HOST'S, three cells per node — kin cannot
		// hold a collection of stylesheets and a computed value is text
		// until something parses it (D208).
		disp := port.NewCells()
		els := d.Elements()
		max := int32(0)
		for _, el := range els {
			if el > max {
				max = el
			}
		}
		for i := int32(0); i <= max; i++ {
			port.CellsPush(disp, display.OtBlock())
			port.CellsPush(disp, display.ItFlow())
			port.CellsPush(disp, 0)
			port.CellsPush(disp, tags.UnNone())
		}
		out := port.NewCells()
		for _, el := range els {
			v := d.Value(el, "display")
			if v == "" {
				continue
			}
			vb := []byte(v)
			toks := port.NewCells()
			csstokens.CssTokenize(toks, vb)
			if display.DpParse(out, vb, toks, 0, port.CellsLen(toks)) != 1 {
				continue
			}
			for f := int32(0); f < display.DpSize(); f++ {
				port.CellsSet(disp, el*display.DpSize()+f,
					port.CellsAt(out, f))
			}
			// WHICH KIND OF UNUSUAL ELEMENT, which is the host's to say
			// because it is about the element and `dp-parse` is handed a
			// token range. `nome.tags` holds the table; the name comes out
			// of the document's own arena.
			nb := []byte(d.TagName(el))
			nt := port.NewCells()
			for _, ch := range nb {
				port.CellsPush(nt, int32(ch))
			}
			port.CellsSet(disp, el*display.DpSize()+display.DpReplaced(),
				tags.UnusualOf(nt, 0, int32(len(nb))))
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
		contentNode := func(text string) int32 {
			if text == "<img>" {
				return imageNode("img")
			}
			if text == "" {
				return -1
			}
			return textNode(text)
		}
		for _, el := range els {
			tag := d.TagName(el)
			set := func(which int32, disp, text string) {
				o, in := outerInner(disp)
				base := el*boxtree.PgStride() + which*boxtree.PgSize()
				port.CellsSet(pgen, base, o)
				port.CellsSet(pgen, base+1, in)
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
	if el == boxtree.BxMarker() {
		return "marker"
	}
	// A GENERATED BOX CARRIES ITS OWN DISPLAY, and the notation says so when
	// it is not the common `flow`: `before` is an inline or block box in flow
	// and `before(flow-root)` is an inline-block one, which is a different box
	// to lay out and would otherwise be invisible here (P3.19).
	if el == boxtree.BxBefore() || el == boxtree.BxAfter() {
		name = "before"
		if el == boxtree.BxAfter() {
			name = "after"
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
			t := strings.Join(strings.Fields(d.ChildTextOf(el)), "")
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
