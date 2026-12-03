// The Go arm of the limits scenario. See `kin/scripts/limits`.
package main

import (
	"fmt"
	"nome/adjoin"
	"nome/blocklayout"
	"nome/dom"
	"nome/expand"
	"nome/fixpoint"
	"nome/limits"
	"nome/lu"
	"nome/nome"
	"nome/port"
	"nome/registry"
	"nome/resources"
	"nome/round"
	"nome/tree"
	"os"
	"path/filepath"
)

func caught(f func()) (msg string) {
	defer func() {
		if r := recover(); r != nil {
			msg = fmt.Sprint(r)
		} else {
			msg = "no breach"
		}
	}()
	f()
	return
}

// expandSetup builds the two-sibling document, registers both tags, starts
// the driver and steps it once -- so the caller has the first element with it
// already on the path.
func expandSetup() (*port.Cells, *port.Cells, *port.Cells, *port.Cells, int32) {
	b := []byte("<x-a></x-a><x-b></x-b>")
	nodes, attrs, text := port.NewCells(), port.NewCells(), port.NewCells()
	root := tree.Build(b, nodes, attrs, text, port.NewCells(), port.NewCells(),
		port.NewCells(), port.NewCells())
	reg := port.NewCells()
	registry.Register(reg, text, []byte("x-a"), 0, 3, 0, -1)
	registry.Register(reg, text, []byte("x-b"), 0, 3, 0, -1)
	state := port.NewCells()
	expand.XdInit(state, root)
	el := expand.XdNext(state, reg, port.NewCells(), nodes, text)
	return nodes, text, state, reg, el
}

// A ROOT AND THREE BLOCKS OF 50px, by hand and with no DOM: `rd-break` takes
// box-indexed arenas, and building a tree to reach them would drag `bt-build`
// into a bound that is about pages.
func pageDoc() (*port.Cells, *port.Cells, *port.Cells, *port.Cells) {
	boxes, kids := port.NewCells(), port.NewCells()
	facts, model := port.NewCells(), port.NewCells()
	for i := int32(0); i < 4; i++ {
		count, auto, root, size := int32(0), int32(0), int32(0), int32(3200)
		if i == 0 {
			count, auto, root, size = 3, 1, 1, lu.LuNone()
		}
		port.CellsPush(boxes, 0)
		port.CellsPush(boxes, 0)
		port.CellsPush(boxes, 0)
		port.CellsPush(boxes, 0)
		port.CellsPush(boxes, 0)
		port.CellsPush(boxes, count)
		port.CellsPush(boxes, -1)
		adjoin.AfPush(facts, 1, 1, 0, 0, 0, auto, 0, 1, 0, 0, root, 0)
		blocklayout.BmPush(model, 0, 0, 0, 0, 0, 0, 0, 0, size, lu.LuNone())
	}
	port.CellsPush(kids, 1)
	port.CellsPush(kids, 2)
	port.CellsPush(kids, 3)
	return boxes, kids, facts, model
}

func main() {
	var msg string
	switch os.Args[1] {
	case "catalog":
		msg = caught(func() {
			for k := int32(0); k < limits.LkCount(); k++ {
				if port.LimitOf(k) != limits.LkDefault(k) {
					panic(fmt.Sprintf("default mismatch for kind %d", k))
				}
			}
		})
	case "rounds":
		msg = caught(func() { fixpoint.Settle(100) })
	case "nodes":
		msg = caught(func() {
			c := port.NewCells()
			for i := 0; i < 50; i++ {
				dom.NewNode(c, 1, 0, 0)
			}
		})
	// AND THE PAGE LOOP IS WHAT COUNTS PAGES. `rd-break` lays a document out
	// against a room and asks for another page while the token says the
	// document is not finished, which is the loop SPEC 5.5's bound is about.
	// It drove `pagespike` until D691 -- the P1.1 spike, which is not the
	// engine and never was.
	case "pages":
		msg = caught(func() {
			boxes, kids, facts, model := pageDoc()
			round.RdBreak(port.NewCells(), port.NewCells(), port.NewCells(),
				port.NewCells(), port.NewCells(), port.NewCells(),
				port.NewCells(), port.NewCells(), port.NewCells(),
				port.NewCells(), port.NewCells(), port.NewCells(),
				boxes, kids, facts, model,
				port.NewCells(), port.NewCells(), port.NewCells(),
				port.NewCells(),
				0, 12800, 3200, 0, 0)
		})
	case "carried":
		// TWO REGISTRIES AND ONE BUDGET, which is SPEC 5.5's "total resource
		// bytes is total FOR THE DOCUMENT". Each fetch is 6 bytes and the
		// bound is set to 10, so neither registry breaches alone and the
		// pair does -- and only if the total is CARRIED between them.
		//
		// WHY THIS CASE EXISTS: the resolve phase may run in ROUNDS (SPEC
		// 2.0.3) and `ctx.resource` builds a registry of its own, so a total
		// living on the registry hands the document a fresh budget every
		// time. A bound that resets is not a bound.
		msg = caught(func() {
			carried := int64(0)
			for i := 0; i < 2; i++ {
				r := resources.New("")
				r.ChargeFrom(carried)
				r.Resolver("test", func(string) resources.Outcome {
					return resources.Outcome{Kind: resources.Found,
						Bytes: make([]byte, 6)}
				})
				r.Get(fmt.Sprintf("test:%d", i))
				carried = r.Charged()
			}
		})
	// D1478: THE XHTML COMPILER'S ENTITY BUDGET, a limit: sixteen code
	// points of replacement text against a bound of ten.
	case "entities":
		msg = caught(func() {
			nome.CompilerFor("application/xhtml+xml").Compile([]byte("<!DOCTYPE a [<!ENTITY x '0123456789ABCDEF'>]><a>&x;</a>"))
		})
	case "bytes", "resource":
		msg = caught(func() {
			r := resources.New("")
			r.Resolver("test", func(string) resources.Outcome {
				b := make([]byte, 100)
				return resources.Outcome{Kind: resources.Found, Bytes: b}
			})
			r.Get("test:big")
		})
	// TWO SIBLINGS, ONE REGISTERED EACH. Nesting the expansion path needs an
	// expander that forces something OUTSIDE its own subtree -- forcing
	// inside it finds the ancestor already on the path and answers a cycle,
	// which is the point of the ordering rule and not a way to get deep.
	case "depth":
		msg = caught(func() {
			nodes, text, state, reg, el := expandSetup()
			sib := dom.NodeAt(nodes, el, dom.NfNext())
			expand.XdForce(state, reg, port.NewCells(), nodes, text, sib)
		})
	case "expansions":
		msg = caught(func() {
			nodes, text, state, reg, el := expandSetup()
			apply := func(n int32) {
				expand.XdApply(state, nodes, port.NewCells(), text,
					port.NewCells(), port.NewCells(), port.NewCells(),
					port.NewCells(), port.NewCells(), n, 0, nil, nil, nil)
			}
			apply(el)
			apply(expand.XdNext(state, reg, port.NewCells(), nodes, text))
		})
	default:
		msg = caught(func() {
			root := os.Args[2]
			b, err := os.ReadFile(filepath.Join(root, os.Args[1]+".html"))
			if err != nil {
				panic(err)
			}
			c := nome.NewConfig()
			c.Setting("pdf-ua", "no")
			c.Resolver("file", resources.Files(root, resources.FileOptions{}))
			e := nome.New(c)
			e.Render(string(b), nome.Medium{Inline: 19200, FirstRoom: 12800, NextRoom: 16000})
		})
	}
	fmt.Println(msg)
}
