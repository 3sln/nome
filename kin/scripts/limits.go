// The Go arm of the limits scenario. See `kin/scripts/limits`.
package main

import (
	"fmt"
	"nome/dom"
	"nome/expand"
	"nome/fixpoint"
	"nome/pagespike"
	"nome/port"
	"nome/registry"
	"nome/resources"
	"nome/tree"
	"os"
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

func main() {
	var msg string
	switch os.Args[1] {
	case "rounds":
		msg = caught(func() { fixpoint.Settle(100) })
	case "nodes":
		msg = caught(func() {
			c := port.NewCells()
			for i := 0; i < 50; i++ {
				dom.NewNode(c, 1, 0, 0)
			}
		})
	case "pages":
		msg = caught(func() { pagespike.Paginate(1) })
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
		msg = "unknown scenario"
	}
	fmt.Println(msg)
}
