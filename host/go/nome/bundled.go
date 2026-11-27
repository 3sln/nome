//go:build !nome_slim

package nome

// THE BUNDLED HYPHENATION DICTIONARIES (B15, SPEC "Bundled dictionaries"):
// Danish, Dutch, French, German, Hungarian, Italian, Portuguese, Spanish,
// Swedish and Turkish, precompiled into `nome.hyphdefaults` and answered as
// though every engine had registered them before anything it registers
// itself. A slim build (`go build -tags nome_slim`) leaves this file out, and
// with it the 0.6 MB of tries: those languages are then missing until an
// embedder registers a pack (`Config.Pack`) or a dictionary.

import (
	"sync"

	"nome/hyphdefaults"
	"nome/port"
)

var bundledOnce sync.Once
var bundledBlob []byte

func init() {
	port.HyphenationBundled = func() []byte {
		bundledOnce.Do(func() {
			out := port.NewBytes()
			hyphdefaults.HdPack(out)
			bundledBlob = out.V
		})
		return bundledBlob
	}
}
