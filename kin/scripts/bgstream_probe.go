package nome

// `bb bg-stream`'s overlay of the Go `nome` package (D1715, D1716; copied
// into the gate's trees only, never into a release): after every projection,
// the window plan's summary (`nome.pjwindow`: what keeps a page window from
// being projected on its own, the windows, the most boxes a window carries in
// and lays out of its own) on stderr, and a FAIL when the projection gave the
// text cache back before its loop (`pj-one-layout`: one round can settle)
// and the loop then laid out again and broke text against an empty cache --
// a guess that cost time, never bytes, but a wrong guess all the same.

import (
	"fmt"
	"os"

	"nome/port"
	"nome/projloop"
)

func init() {
	projectionProbe = func(info *port.Cells) {
		fmt.Fprintf(os.Stderr, "  window reasons=%d windows=%d carried=%d own=%d cache-early=%d text-final=%d pages=%d\n",
			projloop.PjWindowReasons(info), projloop.PjWindowCount(info), projloop.PjWindowCarried(info),
			projloop.PjWindowOwn(info), projloop.PjCacheEarly(info), projloop.PjTextFinal(info),
			port.CellsAt(info, projloop.PjInfoPages()))
		if projloop.PjCacheMissed(info) > 0 {
			fmt.Fprintf(os.Stderr, "  FAIL window: the text cache was given back before a loop that laid out %d more round(s)\n",
				projloop.PjCacheMissed(info))
		}
	}
}
