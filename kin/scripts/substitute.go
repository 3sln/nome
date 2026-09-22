package main

// `var()` substitution, shared by `bb computed` and `bb absolute`.
//
// SUBSTITUTION IS TEXT SURGERY AND IT IS THE HOST'S, for the D190 reason: a
// `var()` in one sheet may name a custom property declared in another, so the
// replacement tokens come from a different `Blob` -- and a token record is an
// offset into one. kin says which `var()`, what it names and where its
// fallback is; this splices and re-tokenizes.
//
// ONE COPY, because the two gates ask the same question of the same arenas:
// `bb computed` prints the substituted text and `bb absolute` computes it,
// and a second copy would be a second set of rules about cycles and
// fallbacks. The only thing they differ in is how to read a declaration's
// text, so that is the parameter.

import (
	"nome/computed"
	"nome/csstokens"
	"nome/custom"
	"nome/port"
	"strings"
)

// substituter answers a function from (element, declaration text) to the text
// with every `var()` replaced -- and false when the result is invalid at
// computed-value time.
//
// THE DEPTH IS BOUNDED, because `--a: var(--b)` and `--b: var(--a)` is legal
// CSS to write and must answer invalid rather than run forever. CSS Variables
// calls a cycle invalid at computed-value time, which is what false means.
func substituter(style, styleIndex, nodes, cnames, ctext *port.Cells,
	text func(which, decl int32) string,
) func(el int32, src string, depth int) (string, bool) {
	var substitute func(el int32, src string, depth int) (string, bool)
	valueOf := func(el, row int32, depth int) (string, bool) {
		r := computed.CvSpecified(style, styleIndex, nodes, el, row)
		if r < 0 {
			return "", false
		}
		return substitute(computed.SvAt(style, r, computed.VfEl()),
			text(computed.SvAt(style, r, computed.VfSheet()),
				computed.SvAt(style, r, computed.VfDecl())), depth)
	}
	substitute = func(el int32, src string, depth int) (string, bool) {
		if depth > 16 {
			return "", false
		}
		for {
			sb := []byte(src)
			toks := port.NewCells()
			csstokens.CssTokenize(toks, sb)
			n := port.CellsLen(toks)
			j := custom.VarAt(sb, toks, 0, n)
			if j < 0 {
				return src, true
			}
			shut := custom.VarFallbackEnd(toks, j, n)
			from := port.CellsAt(toks, j+1)
			to := port.CellsAt(toks, shut+1) + port.CellsAt(toks, shut+2)
			rep, ok := "", false
			if arg := custom.VarArg(toks, j, n); arg >= 0 {
				at := port.CellsAt(toks, arg+1)
				nb := []byte(src[at : at+port.CellsAt(toks, arg+2)])
				if i := custom.CnFind(cnames, ctext, nb, 0,
					int32(len(nb))); i >= 0 {
					rep, ok = valueOf(el, custom.CpKey(i), depth+1)
				}
			}
			if !ok || strings.TrimSpace(rep) == "" {
				// THE FALLBACK. CSS Variables uses it when the custom
				// property is missing or its value is the
				// guaranteed-invalid one.
				fb := custom.VarFallback(toks, j, n)
				if fb < 0 {
					return "", false
				}
				r2, ok2 := substitute(el, strings.TrimSpace(
					src[port.CellsAt(toks, fb+1):port.CellsAt(toks, shut+1)]),
					depth+1)
				if !ok2 {
					return "", false
				}
				rep = r2
			}
			src = src[:from] + rep + src[to:]
		}
	}
	return substitute
}
