// `bb bglazy`'s box-order probe (D1667, BG2b-2): copied into the Go host's
// `nome` package by kin/scripts/bglazy, never into a release build. It sets
// `boxOrderProbe`, which `Document.BoxTree` calls on the finished box tree, to
// RENUMBER the boxes (`boxtree.BtPermute`) the way BoxOrder says:
//
//	""            nothing (the reference render)
//	"hosts"       every expanded shadow host's descendant boxes to the end of
//	              the arena, host by host -- BG2b's box mark (D1660's experiment)
//	"subtree:S"   the descendants of three boxes with children, picked by
//	              seed S, to the end
//	"shuffle:S"   every box a new number, a permutation picked by seed S
//
// Box numbers carry no document order -- the rank does (`boxtree.BxRank`) --
// so no mode may change a byte of any PDF.

package nome

import (
	"strconv"
	"strings"

	"nome/boxtree"
	"nome/expand"
	"nome/port"
)

// BoxOrder is the probe's mode, read on every box tree built.
var BoxOrder string

// BoxOrderMoved counts the boxes the last renumbering gave a new number, so a
// gate can tell a case the mode reached from one it did not.
var BoxOrderMoved int

func init() {
	boxOrderProbe = func(d *Document) int32 {
		mode, seed := BoxOrder, uint32(0)
		if i := strings.IndexByte(mode, ':'); i >= 0 {
			v, _ := strconv.Atoi(mode[i+1:])
			mode, seed = mode[:i], uint32(v)*2654435761+12345
		}
		n := boxtree.BxCount(d.boxes)
		if mode == "" || n == 0 {
			return d.boxRoot
		}
		next := func() uint32 {
			seed ^= seed << 13
			seed ^= seed >> 17
			seed ^= seed << 5
			return seed
		}
		order := port.NewCells()
		switch mode {
		case "hosts", "subtree":
			tops := port.NewCells()
			for b := int32(0); b < n; b++ {
				port.CellsPush(tops, 0)
			}
			if mode == "hosts" {
				if d.xr == nil {
					return d.boxRoot
				}
				hosts := map[int32]bool{}
				for i := int32(0); i+1 < port.CellsLen(d.xr); i += 2 {
					if f := port.CellsAt(d.xr, i+1); f >= 0 && f&expand.XaShadow() != 0 {
						hosts[port.CellsAt(d.xr, i)] = true
					}
				}
				for b := int32(0); b < n; b++ {
					if hosts[boxtree.BxAt(d.boxes, b, boxtree.BfEl())] {
						port.CellsSet(tops, b, 1)
					}
				}
			} else {
				// Three boxes that have children, picked by the seed (a
				// leaf would move nothing).
				var inner []int32
				for b := int32(0); b < n; b++ {
					if boxtree.BxAt(d.boxes, b, boxtree.BfCount()) > 0 {
						inner = append(inner, b)
					}
				}
				for k := 0; k < 3 && len(inner) > 0; k++ {
					port.CellsSet(tops, inner[next()%uint32(len(inner))], 1)
				}
			}
			boxtree.BtDescendantsLast(d.boxes, d.boxKids, tops, order)
		case "shuffle":
			for b := int32(0); b < n; b++ {
				port.CellsPush(order, b)
			}
			for i := n - 1; i > 0; i-- {
				j := int32(next() % uint32(i+1))
				a, c := port.CellsAt(order, i), port.CellsAt(order, j)
				port.CellsSet(order, i, c)
				port.CellsSet(order, j, a)
			}
		default:
			panic("bglazy: unknown box order mode " + BoxOrder)
		}
		BoxOrderMoved = 0
		for i := int32(0); i < port.CellsLen(order); i++ {
			if port.CellsAt(order, i) != i {
				BoxOrderMoved++
			}
		}
		return boxtree.BtPermute(d.boxes, d.boxKids, order, d.boxRoot)
	}
}
