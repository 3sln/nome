// The Go arm of the limits scenario. See `kin/scripts/limits`.
package main

import (
	"fmt"
	"nome/dom"
	"nome/fixpoint"
	"nome/fragment"
	"nome/port"
	"nome/resources"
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
		msg = caught(func() { fragment.Paginate(1) })
	case "bytes", "resource":
		msg = caught(func() {
			r := resources.New("")
			r.Resolver("test", func(string) resources.Outcome {
				b := make([]byte, 100)
				return resources.Outcome{Kind: resources.Found, Bytes: b}
			})
			r.Get("test:big")
		})
	default:
		msg = "unknown scenario"
	}
	fmt.Println(msg)
}
