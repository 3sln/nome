package nome

// `bb bg-stream`'s overlay of the Go `nome` package (D1715; copied
// into the gate's trees only, never into a release): after every projection,
// the window plan's summary (`nome.pjwindow`: what keeps a page window from
// being projected on its own, the windows, the most boxes a window carries in
// and lays out of its own) on stderr.

import (
	"fmt"
	"os"

	"nome/port"
	"nome/projloop"
)

func init() {
	projectionProbe = func(info *port.Cells) {
		fmt.Fprintf(os.Stderr, "  window reasons=%d windows=%d carried=%d own=%d pages=%d\n",
			projloop.PjWindowReasons(info), projloop.PjWindowCount(info), projloop.PjWindowCarried(info),
			projloop.PjWindowOwn(info), port.CellsAt(info, projloop.PjInfoPages()))
	}
}
