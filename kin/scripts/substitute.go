package nome

// `var()` substitution and the computed value of a custom property -- THE GO
// RESOLVER EVERY HOST RAN UNTIL D1106 moved it into kin (`nome.substitute`,
// HK.6), kept here as the harnesses' reference.
//
// `bb computed` holds `nome.substitute` to this on every element, property
// and pseudo-element of its corpus, the way `kin/scripts/cascadewalk.go`
// holds `nome.cascadeloop` to the hosts' old full walk; and `bb absolute`
// still resolves through it, because it asks the one thing the engine does
// not do -- COERCE a registered custom property's value to an absolute
// length in a context the harness builds (D484) -- and that is a parameter
// here (`coerce`). It was `host/go/nome/substitute.go` from D485 to D1106.

import (
	"nome/computed"
	"nome/csstokens"
	"nome/cssvalues"
	"nome/custom"
	"nome/dom"
	"nome/grammar"
	"nome/port"
	"nome/props"
	"nome/propname"
	"nome/values"
	"strings"
)

// substituter answers a function from (element, declaration text) to the text
// with every `var()` replaced -- and false when the result is invalid at
// computed-value time.
//
// THE DEPTH IS BOUNDED, because `--a: var(--b)` and `--b: var(--a)` is legal
// CSS to write and must answer invalid rather than run forever. CSS Variables
// calls a cycle invalid at computed-value time, which is what false means.
func substituter(cnames, ctext *port.Cells,
	valueOf func(el, row int32, depth int) (string, bool),
) func(el int32, src string, depth int) (string, bool) {
	var substitute func(el int32, src string, depth int) (string, bool)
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

// HasVar answers whether a declaration's text contains a `var()` at all.
//
// THROUGH `custom/var-at`, which is the same test the substitution itself
// uses. Looking for the three letters instead would be a second rule and a
// wrong one: a function name is case-INSENSITIVE, so `VAR(--a)` is a `var()`
// and `width: VAR(--a)` substitutes.
func HasVar(src string) bool {
	sb := []byte(src)
	toks := port.NewCells()
	csstokens.CssTokenize(toks, sb)
	return custom.VarAt(sb, toks, 0, port.CellsLen(toks)) >= 0
}

// registeredInitial is a registered custom property's `initial-value`, and
// false when nothing registered one.
//
// AN UNREGISTERED CUSTOM PROPERTY'S INITIAL VALUE IS THE GUARANTEED-INVALID
// ONE, which CSS Variables says and which is what false means here: a `var()`
// reading it takes its fallback, or the declaration is invalid at
// computed-value time. `@property` is what gives it something else.
func registeredInitial(cnames, ctext *port.Cells, row int32) (string, bool) {
	i := custom.CpIndex(row)
	if i < 0 || i >= custom.CnCount(cnames) {
		return "", false
	}
	at := custom.CnAt(cnames, i, custom.NfInitAt())
	span := custom.CnAt(cnames, i, custom.NfInitSpan())
	if at < 0 || span <= 0 {
		return "", false
	}
	var sb strings.Builder
	for k := int32(0); k < span; k++ {
		sb.WriteByte(byte(port.CellsAt(ctext, at+k)))
	}
	return sb.String(), true
}

// checkEntry checks a value against a GRAMMAR ENTRY, which is `@property`'s
// question: a registered custom property's declarations are checked against
// the syntax it registered, and that syntax names an entry rather than a
// property.
func checkNode(node int32, src string) int32 {
	sb := []byte(src)
	toks := port.NewCells()
	csstokens.CssTokenize(toks, sb)
	return values.CheckNode(port.NewCells(), port.NewCells(),
		port.NewCells(), port.NewCells(), port.NewCells(), port.NewCells(),
		port.NewCells(), port.NewCells(), sb, toks, 0,
		port.CellsLen(toks), node)
}

// checkText re-validates a substituted value against its property's grammar.
//
// CSS VARIABLES ASKS FOR THIS IN SO MANY WORDS: a declaration containing a
// `var()` has its grammar ASSUMED valid at parse time, because what the
// `var()` stands for is not known yet, and is syntax-checked at
// computed-value time instead. `values/check-value` is the same pass the
// stylesheet went through, asked again with the text the substitution
// produced.
//
// ONLY A DECLARATION THAT HAD A `var()` is re-checked. Every other one was
// checked at parse time by the same function, and asking twice could only
// disagree with itself.
func checkText(row int32, src string) int32 {
	sb := []byte(src)
	toks := port.NewCells()
	csstokens.CssTokenize(toks, sb)
	return values.CheckValue(port.NewCells(), port.NewCells(),
		port.NewCells(), port.NewCells(), port.NewCells(), port.NewCells(),
		port.NewCells(), port.NewCells(), sb, toks, 0,
		port.CellsLen(toks), row)
}

// A Resolved value: a property's computed value on an element, with `var()`
// gone and the result re-checked.
type Resolved struct {
	// Initial: the property's initial value, and nothing else is set.
	Initial bool
	// Text: the value, with every `var()` replaced.
	Text string
	// Fresh: whether `Text` differs from the sheet's own -- so a caller that
	// wants TOKENS knows whether it has to make them.
	Fresh bool
	// At: the element the winning declaration was written on, which is what
	// a relative length resolves against (D209).
	At int32
	// Row: the style row, or -1 when `Initial`.
	Row int32
}

// ResolverFor answers a function from (element, property) to that.
//
// AN INVALID SUBSTITUTION IS `unset`, WHICH IS THE WHOLE OF THE RULE. CSS
// Variables says a declaration invalid at computed-value time takes the
// property's inherited value if it inherits and its initial value otherwise
// -- which is `unset`, and is why this recurses on the PARENT rather than
// answering a diagnostic. Three things reach it: a cycle, a `var()` naming
// nothing with no fallback, and a substitution the property's grammar
// refuses.
//
// A `cannot say` KEEPS THE VALUE, which is D175's rule one step later:
// dropping a declaration nome cannot fault would be nome deciding it by
// silence.
//
// AND IT IS THE HOST'S, like the substitution itself. The specified-value
// walk cannot know: substitution is text surgery across sheets, so whether a
// declaration survives it is not a question the walk can be asked.
func ResolverFor(style, styleIndex, nodes, cnames, ctext *port.Cells,
	text func(which, decl int32) string,
	coerce func(row, at int32, src string) string,
) func(el, row int32, depth int) Resolved {
	var value, unset func(el, row int32, depth int) Resolved
	// THE `var()` A CUSTOM PROPERTY READS IS ITS COMPUTED VALUE, which is
	// this same walk and not a shortcut past it. The first draft read the
	// declaration's text straight out of the sheet, which skipped the
	// registered syntax and the `unset` rule -- so `--w: red` under
	// `syntax: "<length>"` substituted `red` into whatever read it. The two
	// are mutually recursive, and the depth bound is what ends a cycle.
	substitute := substituter(cnames, ctext,
		func(el, row int32, depth int) (string, bool) {
			v := value(el, row, depth)
			if v.Initial {
				// THE GUARANTEED-INVALID VALUE, which is what an
				// unregistered custom property's initial value is -- so a
				// `var()` reading it takes its fallback.
				return "", false
			}
			return v.Text, true
		})
	value = func(el, row int32, depth int) Resolved {
		if depth > 32 {
			return Resolved{Initial: true, Row: -1}
		}
		r := computed.CvSpecified(style, styleIndex, cnames, nodes, el, row)
		if r < 0 {
			if custom.CpIsCustom(row) == 1 {
				if t, ok := registeredInitial(cnames, ctext, row); ok {
					return Resolved{Text: t, Fresh: true, At: el, Row: -1}
				}
			}
			return Resolved{Initial: true, Row: -1}
		}
		at := computed.SvAt(style, r, computed.VfEl())
		raw := text(computed.SvAt(style, r, computed.VfSheet()),
			computed.SvAt(style, r, computed.VfDecl()))
		if !HasVar(raw) {
			// A REGISTERED SYNTAX IS CHECKED WHETHER OR NOT THERE WAS A
			// `var()`. The parse-time assumption CSS Variables makes is
			// about a PROPERTY's grammar; a registered custom property has
			// no grammar at parse time at all, because `nome.values` keeps
			// every custom property whatever its value says -- so this is
			// the only place the syntax can be asked.
			if !registeredOk(cnames, ctext, row, raw) {
				return unset(el, row, depth)
			}
			if t := coerced(coerce, row, at, raw); t != raw {
				return Resolved{Text: t, Fresh: true, At: at, Row: r}
			}
			return Resolved{Text: raw, At: at, Row: r}
		}
		// THE DEPTH TRAVELS, which is what ends a cycle: `--a: var(--b)`
		// with `--b: var(--a)` walks value -> substitute -> value, and a
		// substitution that started its own count at nought would go round
		// for ever. Both halves bound it and the first to trip ends it.
		out, ok := substitute(at, raw, depth)
		if ok && custom.CpIsCustom(row) != 1 &&
			checkText(row, out) == values.VrInvalid() {
			ok = false
		}
		if ok && !registeredOk(cnames, ctext, row, out) {
			ok = false
		}
		if !ok {
			return unset(el, row, depth)
		}
		// B24 (D1394): a declaration that is ONE `var()` of a custom
		// property registered `<length>` or `<length-percentage>` takes the
		// computed value of that property, so its writer -- where its
		// relative units resolve -- is the custom property's. Not for
		// `font-size`, whose writer is read as the size it inherits.
		writer := at
		if custom.CpIsCustom(row) != 1 && row != props.PropFontSize() {
			// B24 (D1400): or any value whose every `var()` is such a
			// property with one writer, its own tokens holding no unit a
			// writer changes.
			if keys, ok := registeredLengths(cnames, ctext, raw); ok {
				w := int32(-1)
				for _, key := range keys {
					v := value(at, key, depth+1)
					if v.Initial || (w >= 0 && v.At != w) {
						w = -1
						break
					}
					w = v.At
				}
				if w >= 0 {
					writer = w
				}
			}
		}
		return Resolved{Text: coerced(coerce, row, at, out), Fresh: true,
			At: writer, Row: r}
	}
	// unset is what a declaration invalid at computed-value time becomes:
	// the property's inherited value if it inherits, its initial value
	// otherwise -- and for a REGISTERED custom property the initial value is
	// the one `@property` gave it.
	unset = func(el, row int32, depth int) Resolved {
		// THE CUSTOM TEST COMES FIRST, because a custom property's key is
		// NEGATIVE and `propname/inherits` indexes the property table with
		// it -- which reads off the front of the table rather than
		// answering. kin does not bounds check an arena read, by design.
		if custom.CpIsCustom(row) == 1 || propname.Inherits(row) == 1 {
			if p := dom.NodeAt(nodes, el, dom.NfParent()); p >= 0 {
				return value(p, row, depth+1)
			}
		}
		if custom.CpIsCustom(row) == 1 {
			if t, ok := registeredInitial(cnames, ctext, row); ok {
				return Resolved{Text: t, Fresh: true, At: el, Row: -1}
			}
		}
		return Resolved{Initial: true, Row: -1}
	}
	return value
}

// registeredLengths answers the keys of the custom properties a
// declaration's `var()`s name, when every one is registered `<length>` or
// `<length-percentage>` and the tokens outside them hold no unit whose worth
// is the writer's -- a font-relative one of the element's own font or a
// container unit (B24, D1394; D1400 beyond the lone `var()`).
func registeredLengths(cnames, ctext *port.Cells, raw string) ([]int32, bool) {
	b := []byte(raw)
	toks := port.NewCells()
	csstokens.CssTokenize(toks, b)
	n := port.CellsLen(toks)
	var keys []int32
	for k := int32(0); k < n; {
		j := custom.VarAt(b, toks, k, n)
		stop := n
		if j >= 0 {
			stop = j
		}
		for ; k < stop; k += 3 {
			if port.CellsAt(toks, k) != csstokens.CtDimension() {
				continue
			}
			kind := cssvalues.DimKindOf(b, toks, k)
			if cssvalues.IsCq(kind) == 1 || kind == cssvalues.LkEm() ||
				kind == cssvalues.LkEx() || kind == cssvalues.LkCh() ||
				kind == cssvalues.LkCap() || kind == cssvalues.LkIc() ||
				kind == cssvalues.LkLh() {
				return nil, false
			}
		}
		if j < 0 {
			break
		}
		shut := custom.VarFallbackEnd(toks, j, n)
		arg := custom.VarArg(toks, j, n)
		if arg < 0 {
			return nil, false
		}
		at := port.CellsAt(toks, arg+1)
		i := custom.CnFind(cnames, ctext, b, at, at+port.CellsAt(toks, arg+2))
		if i < 0 {
			return nil, false
		}
		key := custom.CpKey(i)
		ty := custom.CnSyntaxType(cnames, ctext, key)
		if ty != grammar.ApiTyLength() && ty != grammar.ApiTyLengthPercentage() {
			return nil, false
		}
		keys = append(keys, key)
		k = shut + 3
	}
	return keys, len(keys) > 0
}

// coerced is a registered custom property's COMPUTED value.
//
// css-properties-values-api MAKES THE COMPUTED VALUE DEPEND ON THE SYNTAX: a
// registered `<length>` computes to an ABSOLUTE length and a
// `<custom-ident>` computes to itself. That matters because inheritance and
// `var()` pass the computed value, so `--w: 2em` declared where the font is
// 10px is twenty pixels wherever it is read -- where an unregistered `--w`
// carries the text `2em` and resolves against whoever reads it.
//
// AND IT NEEDS A LENGTH CONTEXT, which is why it is a callback: `bb absolute`
// has one per element and `bb computed` -- the SPECIFIED-value gate -- has
// none, so it passes nil and sees the value as written. The one gate that can
// compute a length is the one that checks this.
func coerced(coerce func(row, at int32, src string) string,
	row, at int32, src string) string {
	if coerce == nil || custom.CpIsCustom(row) != 1 {
		return src
	}
	return coerce(row, at, src)
}

// registeredOk asks a registered custom property's own syntax about a value.
//
// TRUE FOR EVERYTHING NOT REGISTERED, for the universal syntax, and for a
// syntax nome cannot turn into one grammar entry -- which is a CANNOT SAY and
// not a refusal, so a registration nome cannot check leaves its declarations
// exactly where an unregistered property's are. D175's rule, again.
func registeredOk(cnames, ctext *port.Cells, row int32, src string) bool {
	if custom.CpIsCustom(row) != 1 {
		return true
	}
	e := custom.CnSyntaxNode(cnames, ctext, row)
	if e < 0 {
		return true
	}
	return checkNode(e, src) != values.VrInvalid()
}

// Substituter, CheckText and RegisteredInitial are this reference's own
// pieces, exported so `bb computed` can state the old pseudo-element path
// (`pseudoResolve` and its hand-over, which lived in the host's document.go)
// beside `nome.substitute`'s (D1106).
func Substituter(cnames, ctext *port.Cells,
	valueOf func(el, row int32, depth int) (string, bool),
) func(el int32, src string, depth int) (string, bool) {
	return substituter(cnames, ctext, valueOf)
}

func CheckText(row int32, src string) int32 { return checkText(row, src) }

func RegisteredInitial(cnames, ctext *port.Cells, row int32) (string, bool) {
	return registeredInitial(cnames, ctext, row)
}
