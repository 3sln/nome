package port

import "sync"

// CellsReserve grows the backing storage without changing any live cells:
// `nome.lang`'s `cells-reserve`, room for `want` cells in all (D1758: every
// target's now, not Go's alone).
func CellsReserve(c *Cells, want int32) {
	if int(want) > cap(c.V) {
		next := make([]int32, len(c.V), want)
		copy(next, c.V)
		c.V = next
	}
}

// CellsTrim is `nome.lang`'s `cells-trim` (D1758): the storage cut to the
// length, for an arena whose growth is over; no cell changes. A copy here (Go
// frees nothing in place), so only where an eighth or more of it is unused:
// `append`'s own growth past 256 elements leaves at most a quarter.
func CellsTrim(c *Cells) {
	n := len(c.V)
	if cap(c.V)-n < 1024 || cap(c.V)-n < cap(c.V)/8 {
		return
	}
	next := make([]int32, n)
	copy(next, c.V)
	c.V = next
}

// A scratch frame gives each local arena its own buffer. The emission site
// identifies which arenas are likely to be the same size on the next call.
type ScratchFrame struct {
	Cells []Cells
	pool  chan *ScratchFrame
}

type scratchSite struct {
	name  string
	count int
}

var scratchFrames sync.Map

// BorrowScratch leases an empty frame to one function activation.
func BorrowScratch(site string, count int) *ScratchFrame {
	key := scratchSite{site, count}
	pool, ok := scratchFrames.Load(key)
	if !ok {
		pool, _ = scratchFrames.LoadOrStore(key, make(chan *ScratchFrame, 8))
	}
	available := pool.(chan *ScratchFrame)
	select {
	case frame := <-available:
		return frame
	default:
		return &ScratchFrame{Cells: make([]Cells, count), pool: available}
	}
}

// Release makes every arena logically empty and bounds retention per site.
// Cells contain integers and every push or fill writes its own values.
func (frame *ScratchFrame) Release() {
	const maxCells = 1 << 15
	const maxFrameCells = 1 << 17
	retained := 0
	for i := range frame.Cells {
		c := &frame.Cells[i]
		size := cap(c.V)
		if size > maxCells || retained+size > maxFrameCells {
			c.V = nil
		} else {
			c.V = c.V[:0]
			retained += size
		}
	}
	select {
	case frame.pool <- frame:
	default:
	}
}
