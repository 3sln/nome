package main

// Does nome compute a length all the way from HTML and CSS to a pixel?
//
// A case is a document, stylesheets, a viewport, one element, and what each
// named property should COMPUTE TO -- in pixels, printed to three decimal
// places because the engine's unit is 1/64 of one.
//
// THE FONT SIZE COMES FIRST AND IT COMES TOP-DOWN. `font-size: 2em` is twice
// the PARENT's computed font size and `font-size: 150%` is one and a half
// times it, so an element's own size is not knowable until its ancestors' are.
// That loop is the host's, for the reason D190 gives about the expansion loop:
// kin owns what to do with one declaration's tokens, and cannot hold a
// collection of sheets to walk between. So this walks the document in order,
// asks kin for each element's font size against its parent's, and keeps the
// answers in a map.
//
// WHICH IS WHY `em` MEANS SOMETHING HERE. Every other gate hands the length
// context a font size it made up.

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"nome/cascade"
	"nome/cmap"
	"nome/computed"
	"nome/conds"
	"nome/csstokens"
	"nome/cssvalues"
	"nome/custom"
	"nome/dom"
	"nome/fontctx"
	"nome/grammar"
	"nome/layers"
	"nome/media"
	"nome/metrics"
	nomeapi "nome/nome"
	"nome/port"
	"nome/propname"
	"nome/sheet"
	"nome/shorthand"
	"nome/slots"
	"nome/tree"
	"nome/values"
)

type corpus struct {
	Cases []struct {
		Name   string `json:"name"`
		HTML   string `json:"html"`
		Sheets []struct {
			CSS    string `json:"css"`
			Origin string `json:"origin"`
			Ctx    int32  `json:"ctx"`
		} `json:"sheets"`
		On string `json:"on"`
		// NO FONT, so that the fallback path has rows of its own. Without
		// it every row measures in the bundled face and CSS Values 4's
		// stated ratios are never exercised.
		NoFont bool              `json:"nofont"`
		Vw     int32             `json:"vw"`
		Vh     int32             `json:"vh"`
		Basis  int32             `json:"basis"`
		Want   map[string]string `json:"want"`
	} `json:"cases"`
}

// px prints 1/64 of a pixel as pixels, to three places -- enough to tell
// 1/64 (0.016) from 1/32 (0.031) and so enough to catch a rounding that went
// the wrong way, without printing a resolution the engine does not have.
func px(v int32) string {
	neg := ""
	if v < 0 {
		neg, v = "-", -v
	}
	whole := v / 64
	frac := int64(v%64) * 1000 / 64
	return fmt.Sprintf("%s%d.%03dpx", neg, whole, frac)
}

// num prints a bare number, whose unit is a millionth (`cssvalues/one`).
func num(v int32) string {
	neg := ""
	if v < 0 {
		neg, v = "-", -v
	}
	return fmt.Sprintf("%s%d.%06d", neg, v/1000000, v%1000000)
}

// deg prints an angle, which the math layer carries in DEGREES at a
// millionth -- the same scale a bare number is at, because `angle-degrees` is
// what a hue off a token is already measured in.
func deg(v int32) string {
	return num(v) + "deg"
}

// sec prints a time and dppx a resolution, in the canonical units the math
// layer carries each in -- SECONDS and DOTS PER PIXEL, both at a millionth,
// which is the same scale `num` already reads. Printing them is what makes a
// registered `<time>` or `<resolution>` observable, for the reason printing
// an angle made a registered `<angle>` one. See D559.
func sec(v int32) string {
	return num(v) + "s"
}

func dppx(v int32) string {
	return num(v) + "dppx"
}

type built struct {
	src   []byte
	rules *port.Cells
	decls *port.Cells
	sels  *port.Cells
	toks  *port.Cells
	owner *port.Cells
	// WHICH RULES THE CONDITIONS LET THROUGH, one cell per rule.
	applies *port.Cells
}

func originOf(name string) int32 {
	switch name {
	case "ua":
		return cascade.OrUa()
	case "user":
		return cascade.OrUser()
	}
	return cascade.OrAuthor()
}

// value is the declaration's value as it was written, from the first token of
// the range to the end of the last, trimmed.
func (b built) value(d int32) string {
	from := sheet.DeclAt(b.decls, d, sheet.DfValue())
	to := sheet.DeclAt(b.decls, d, sheet.DfValueEnd())
	if from >= to {
		return ""
	}
	start := port.CellsAt(b.toks, from+1)
	var end int32 = start
	for i := from; i < to; i += 3 {
		if port.CellsAt(b.toks, i) >= 25 {
			continue
		}
		e := port.CellsAt(b.toks, i+1) + port.CellsAt(b.toks, i+2)
		if e > end {
			end = e
		}
	}
	return strings.TrimSpace(string(b.src[start:end]))
}

// loneIdent is a value that is ONE IDENT and nothing else, and "" otherwise.
// A keyword's computed value is the keyword, so this is the whole of the
// computed-value rule for `display: block` -- and it is deliberately not the
// declaration's text with a character test on top: `10px 20px` is text too,
// and printing text for everything would turn a gate into an echo.
//
// OVER A TOKEN RANGE RATHER THAN A DECLARATION, because after `var()`
// substitution the tokens are not the sheet's any more.
func loneIdent(src []byte, toks *port.Cells, from, to int32) string {
	var first int32 = -1
	count := 0
	for i := from; i < to; i += 3 {
		k := port.CellsAt(toks, i)
		if k == csstokens.CtWhitespace() || k == csstokens.CtComment() {
			continue
		}
		if first < 0 {
			first = i
		}
		count++
	}
	if first < 0 || count != 1 ||
		port.CellsAt(toks, first) != csstokens.CtIdent() {
		return ""
	}
	at := port.CellsAt(toks, first+1)
	return string(src[at : at+port.CellsAt(toks, first+2)])
}

// wide is which CSS-wide keyword the declaration's value is, or -1. Asked
// of `nome.values` rather than decoded here, because the empty value range a
// shorthand's omitted component carries is `initial` and four hosts should
// not each have to know that.
func (b built) wide(d int32) int32 {
	return values.DeclWide(b.src, b.toks,
		sheet.DeclAt(b.decls, d, sheet.DfValue()),
		sheet.DeclAt(b.decls, d, sheet.DfValueEnd()),
		sheet.DeclAt(b.decls, d, sheet.DfProp()))
}

func main() {
	dir, filter, verbose := os.Args[1], os.Args[2], os.Args[3]
	raw, err := os.ReadFile(filepath.Join(dir, "absolute.json"))
	if err != nil {
		fmt.Println("  SKIP absolute.json missing")
		return
	}
	var c corpus
	if json.Unmarshal(raw, &c) != nil {
		fmt.Println("  SKIP absolute.json unreadable")
		return
	}
	loadFont(dir)
	pass, fail := 0, 0
	for _, cs := range c.Cases {
		if filter != "" && !strings.Contains(cs.Name, filter) {
			continue
		}
		hb := []byte(cs.HTML)
		nodes, attrs, text := port.NewCells(), port.NewCells(), port.NewCells()
		slotof := port.NewCells()
		root := tree.Build(hb, nodes, attrs, text, port.NewCells(),
			port.NewCells(), port.NewCells(), port.NewCells())
		slots.Assign(slotof, nodes, attrs, text)
		el := byID(nodes, attrs, text, root, cs.On)
		if el < 0 {
			fail++
			fmt.Printf("    %s: no #%s\n", cs.Name, cs.On)
			continue
		}
		docEl := docElement(nodes, root)

		var sheets []built
		cnames, ctext := port.NewCells(), port.NewCells()
		lys := map[int32]*port.Cells{}
		lyText := map[int32]*port.Cells{}
		ords := map[int32]*port.Cells{}
		for _, s := range cs.Sheets {
			sb := []byte(s.CSS)
			b := built{sb, port.NewCells(), port.NewCells(), port.NewCells(),
				port.NewCells(), port.NewCells(), port.NewCells()}
			csstokens.CssTokenize(b.toks, sb)
			// THE LEXICON, exactly as the hosts append it (see
			// `buildSheet` in host/go/nome): `nome.shorthand` reads text
			// the sheet may not contain out of the END of the blob, and
			// appending after tokenizing is what puts it there without
			// moving a byte the tokenizer already named.
			if shorthand.SynBase(sb) < 0 {
				for _, c := range shorthand.SynText {
					sb = append(sb, byte(c))
				}
				b.src = sb
			}
			sheet.Build(b.rules, b.decls, b.sels, port.NewCells(),
				port.NewCells(), port.NewCells(), sb, b.toks)
			// `@property` FIRST, before the validity pass: a descriptor is
			// not a property, so `check-sheet` drops `syntax`,
			// `initial-value` and `inherits` as unknown properties -- which
			// is right for a style rule and would leave nothing to register.
			custom.CpRegister(cnames, ctext, b.rules, b.decls, sb, b.toks)
			values.CheckSheet(port.NewCells(), port.NewCells(), port.NewCells(),
				port.NewCells(), port.NewCells(), port.NewCells(),
				port.NewCells(), port.NewCells(), port.NewCells(),
				b.rules, b.decls, sb, b.toks)
			// THE CUSTOM PROPERTIES GET THEIR KEYS, after the validity pass
			// so that a dropped declaration does not put a name in the
			// registry nothing can reach, and before the expansion because
			// a custom property is never a shorthand.
			custom.CpScan(cnames, ctext, b.decls, b.rules, sb, b.toks)
			// AND THEN THE SHORTHANDS, because a shorthand has no cascaded
			// value of its own -- it is turned into its longhands before
			// anything is collected. After the validity pass, so that an
			// invalid `margin` is dropped rather than spread over four
			// longhands.
			shorthand.ShExpand(b.rules, b.decls, port.NewCells(), b.toks,
				b.src, port.NewCells(), port.NewCells(), port.NewCells(),
				port.NewCells(), port.NewCells(), port.NewCells(),
				port.NewCells(), port.NewCells())
			b.applies = mark(b, cs.Vw, cs.Vh)
			o := originOf(s.Origin)
			if lys[o] == nil {
				lys[o], lyText[o], ords[o] = port.NewCells(), port.NewCells(),
					port.NewCells()
			}
			layers.LyScan(lys[o], lyText[o], b.owner, b.rules, sb, b.toks, -1)
			sheets = append(sheets, b)
		}
		for o, ly := range lys {
			layers.LyOrder(ly, ords[o])
		}

		var names []string
		for k := range cs.Want {
			names = append(names, k)
		}
		sort.Strings(names)
		var rows []int32
		for _, name := range names {
			nb := []byte(name)
			// A CUSTOM PROPERTY IS ASKED FOR BY ITS OWN NAME, which the
			// property table does not hold -- so `--x` looked up as a
			// standard property answered -1 and printed `?unknown
			// property`. `cn-find` is the table that does hold it, and a
			// custom key is what the cascade already collects by. It is
			// the only way to observe a registered type no standard
			// property takes: nothing in the file takes a
			// `<resolution>`. See D559.
			if strings.HasPrefix(name, "--") {
				if i := custom.CnFind(cnames, ctext, nb, 0,
					int32(len(nb))); i >= 0 {
					rows = append(rows, custom.CpKey(i))
					continue
				}
				rows = append(rows, -1)
				continue
			}
			rows = append(rows, propname.PropertyRow(nb, 0, int32(len(nb))))
		}
		// `font-size` IS ALWAYS COLLECTED, whether the case asks about it or
		// not, because every `em` in every other property depends on it. It
		// is not added to `names`, so it is collected and not printed.
		fsRow := propname.PropertyRow([]byte("font-size"), 0, 9)
		collect := append(append([]int32{}, rows...), fsRow)
		// AND EVERY CUSTOM PROPERTY, whether the case asks about one or not,
		// because a `var()` in any other declaration reads one. The same
		// shape as `font-size` above: collected, not printed.
		for i := int32(0); i < custom.CnCount(cnames); i++ {
			collect = append(collect, custom.CpKey(i))
		}

		// EVERY ELEMENT, because inheritance reads across them.
		style := port.NewCells()
		styleIndex := port.NewCells()
		reg := port.NewCells()
		// THE WRITING MODE EACH ELEMENT RESOLVES ITS LOGICAL NAMES THROUGH.
		// Both properties INHERIT, so this is a walk in document order with
		// the parent's answer standing when the element declares nothing --
		// the same shape `fontOf` below has, and for the same reason.
		wmRow := propname.PropertyRow([]byte("writing-mode"), 0, 12)
		dirRow := propname.PropertyRow([]byte("direction"), 0, 9)
		wmOf := map[int32]int32{}
		dirOf := map[int32]int32{}
		for _, e := range elements(nodes, root) {
			cand := port.NewCells()
			for i, s := range cs.Sheets {
				b := sheets[i]
				cascade.CcCollect(cand, b.rules, b.decls, b.sels, nodes, attrs,
					text, b.src, b.toks, port.NewCells(), b.owner,
					ords[originOf(s.Origin)], b.applies, e, docEl, slotof, reg, -1,
					int32(i), originOf(s.Origin), s.Ctx)
			}
			// THE `style` ATTRIBUTE IS COLLECTED LAST, which costs nothing
			// and says something: an inline declaration wins its tier on the
			// style BIT rather than on the row index, so putting it where the
			// index most favours it is the arrangement that would hide a
			// missing bit. This gate builds its own candidate arena, so the
			// engine collecting one says nothing about it. D570.
			if is := inlineStyleOf(nodes, attrs, text, e); is != nil {
				sheets = append(sheets, built{is.Src, is.Rules, is.Decls,
					is.Sels, is.Toks, is.Owner, is.Applies})
				cascade.CcInline(cand, is.Rules, is.Decls, is.At,
					int32(len(sheets)-1), 0)
			}
			// A LOGICAL NAME IS FOLDED ONTO ITS PHYSICAL ONE BEFORE ANY
			// WINNER IS ASKED FOR, which is what lets `cc-beats` compare the
			// two by declaration order -- CSS Logical 4.1's rule, got for
			// nothing. It cannot run inside the cascade that produces
			// `writing-mode`, so it runs between the collect and the
			// winners. D561.
			parent := dom.NodeAt(nodes, e, dom.NfParent())
			mode, dir := wmOf[parent], dirOf[parent]
			if w := cascade.CcWinner(cand, wmRow); w >= 0 {
				mode = wmCode(sheets[cascade.CandAt(cand, w,
					cascade.CfSheet())].value(cascade.CandAt(cand, w,
					cascade.CfDecl())))
			}
			if w := cascade.CcWinner(cand, dirRow); w >= 0 {
				dir = dirCode(sheets[cascade.CandAt(cand, w,
					cascade.CfSheet())].value(cascade.CandAt(cand, w,
					cascade.CfDecl())))
			}
			wmOf[e], dirOf[e] = mode, dir
			cascade.CcFoldLogical(cand, mode, dir)
			for _, row := range collect {
				// -1 IS THE ONLY KEY THAT MEANS NOTHING. A custom property's
				// key is negative too, so `< 0` skipped every one of them.
				if row == -1 {
					continue
				}
				// The cascade's winner, and then each origin's own winner --
				// the second kind exists only so `revert` can roll back.
				if w := cascade.CcWinner(cand, row); w >= 0 {
					add(style, sheets, e, row,
						cascade.CandAt(cand, w, cascade.CfOrigin()), 1, w, cand)
				}
				for o := int32(0); o <= cascade.OrAuthor(); o++ {
					if w := cascade.CcWinnerIn(cand, row, o); w >= 0 {
						add(style, sheets, e, row, o, 0, w, cand)
					}
				}
				// AND EACH LAYER'S OWN WINNER, which is the third kind and
				// is `revert-layer`'s. A layer is a RANK -- origin,
				// importance, context, tier and slot in one number -- so
				// "one row per layer" is one row per distinct rank, and
				// the candidate that is its own rank's winner is the one
				// to keep.
				for i := int32(0); i < cascade.CandCount(cand); i++ {
					if cascade.CandAt(cand, i, cascade.CfProp()) != row {
						continue
					}
					k := cascade.CandAt(cand, i, cascade.CfRank())
					if cascade.CcWinnerAt(cand, row, k) != i {
						continue
					}
					add(style, sheets, e, row,
						cascade.CandAt(cand, i, cascade.CfOrigin()), 2, i,
						cand)
				}
			}
		}
		// THE INDEX, BUILT ONCE THE ARENA IS FINISHED. It is an
		// optimisation and the scan is the definition, so the harness
		// asserts they agree rather than trusting the faster one.
		computed.SvIndex(style, styleIndex)
		if computed.SvAgree(style, styleIndex, port.NewCells(), cnames,
			nodes) != 1 {
			fmt.Printf("    %s: the style index and the scan disagree\n",
				cs.Name)
			os.Exit(1)
		}

		fontOf := map[int32]int32{}
		rootPx := int32(16 * 64)
		// A CONTEXT PER ELEMENT, because a declaration is computed in the
		// context of THE ELEMENT IT WAS WRITTEN ON and not of the element
		// asking. Inheritance passes the COMPUTED value: with
		// `#a { font-size: 10px; letter-spacing: 1em }` on an ancestor of a
		// `#c` whose font-size is 20px, `#c`'s letter-spacing is 10px --
		// `1em` was resolved where it was written. The style row names that
		// element, so nothing has to be remembered to get this right; it
		// only has to be asked.
		ctxOf := func(e int32) *port.Cells {
			c := port.NewCells()
			// THE FONT'S OWN METRICS when there is a font, and CSS Values 4's
			// fallbacks per metric when there is not -- `fontctx/fc-fill`
			// keys off a metric of zero, so an unread arena gives exactly the
			// behaviour `ctx-fill` gave before it existed.
			fm := theMetrics
			if cs.NoFont {
				fm = port.NewCells()
			}
			fontctx.FcFill(c, fm, fm, fontOf[e], rootPx, cs.Vw, cs.Vh, 0)
			if cs.Basis != 0 {
				port.CellsSet(c, cssvalues.CxBasis(), cs.Basis)
				port.CellsSet(c, cssvalues.CxBasisOk(), 1)
			}
			return c
		}
		// A REGISTERED CUSTOM PROPERTY'S COMPUTED VALUE DEPENDS ON ITS
		// SYNTAX, and this is the coercion: a `<length>` computes to an
		// absolute length, resolved against THE ELEMENT IT WAS WRITTEN ON
		// (D209 again), and what comes back is printed so that whatever
		// reads it through a `var()` re-parses a value with no relative
		// units left in it.
		//
		// SIX OF THE FIFTEEN TYPES, and the rest are left as specified --
		// which is correct for `<custom-ident>` and `<string>`, and is a
		// stated gap for the others. Answering `?no length` inside a
		// substitution would be worse than leaving the text alone.
		var coerceType func(row, at int32, src string) string
		coerceType = func(row, at int32, src string) string {
			t := custom.CnSyntaxType(cnames, ctext, row)
			if t < 0 {
				return src
			}
			nb := []byte(src)
			tk := port.NewCells()
			csstokens.CssTokenize(tk, nb)
			n := port.CellsLen(tk)
			ctx := ctxOf(at)
			if t == grammar.ApiTyColor() {
				out := port.NewCells()
				kind := cssvalues.ParseColorRange(out, port.NewCells(),
					port.NewCells(), port.NewCells(), ctx, nb, tk, 0, n)
				if s := showColor(out, kind); s != "" {
					return s
				}
				return src
			}
			if t != grammar.ApiTyLength() &&
				t != grammar.ApiTyLengthPercentage() &&
				t != grammar.ApiTyNumber() &&
				t != grammar.ApiTyInteger() &&
				t != grammar.ApiTyAngle() &&
				t != grammar.ApiTyTime() &&
				t != grammar.ApiTyResolution() {
				return src
			}
			stack := port.NewCells()
			switch cssvalues.AbsLength(port.NewCells(), port.NewCells(),
				stack, ctx, nb, tk, 0, n) {
			case cssvalues.EvLength():
				return px(cssvalues.MathValue(stack))
			case cssvalues.EvNumber():
				return num(cssvalues.MathValue(stack))
			case cssvalues.EvAngle():
				return deg(cssvalues.MathValue(stack))
			case cssvalues.EvTime():
				return sec(cssvalues.MathValue(stack))
			case cssvalues.EvResolution():
				return dppx(cssvalues.MathValue(stack))
			}
			return src
		}
		resolve := nomeapi.ResolverFor(style, styleIndex, nodes, cnames, ctext,
			func(which, decl int32) string {
				return sheets[which].value(decl)
			}, coerceType)
		// THE TOKENS A RESOLVED VALUE IS MADE OF. Substitution is text
		// surgery, so what comes back is a STRING -- and a string has to be
		// tokenized again before the math layer can be asked about it. A
		// declaration with no `var()` keeps the sheet's own arenas, which is
		// both cheaper and the proof that nothing changed for it.
		tokensOf := func(v nomeapi.Resolved) ([]byte, *port.Cells, int32, int32) {
			if !v.Fresh {
				b := sheets[computed.SvAt(style, v.Row, computed.VfSheet())]
				d := computed.SvAt(style, v.Row, computed.VfDecl())
				return b.src, b.toks,
					sheet.DeclAt(b.decls, d, sheet.DfValue()),
					sheet.DeclAt(b.decls, d, sheet.DfValueEnd())
			}
			nb := []byte(v.Text)
			tk := port.NewCells()
			csstokens.CssTokenize(tk, nb)
			return nb, tk, 0, port.CellsLen(tk)
		}

		// FONT SIZE FIRST, top-down, because `em` and `%` on `font-size`
		// are against the PARENT's computed size.
		for _, e := range elements(nodes, root) {
			parent := dom.NodeAt(nodes, e, dom.NfParent())
			base, ok := fontOf[parent]
			if !ok {
				base = rootPx
			}
			fontOf[e] = base
			v := resolve(e, fsRow, 0)
			if v.Initial {
				// No declaration anywhere above: `font-size` inherits, and
				// its initial value is the same sixteen pixels `base`
				// already holds -- so the parent's answer stands, which is
				// the same statement said once.
				continue
			}
			src, tk, from, to := tokensOf(v)
			// A KEYWORD FIRST, because `large` is not a length and the
			// math layer has nothing to say about it. `AbsFontSize`
			// answers -1 for everything that is not one of the ten, so
			// the fall-through below is the whole of the other case.
			if px := cssvalues.AbsFontSize(src, tk, from, to, base,
				rootPx); px >= 0 {
				fontOf[e] = px
				continue
			}
			// THE CONTEXT IS THE PARENT'S, which is what makes `2em` twice
			// the parent's size rather than twice its own. The percentage
			// basis is the parent's size too, which is what CSS Fonts says
			// a percentage on `font-size` is against.
			ctx := port.NewCells()
			cssvalues.CtxFill(ctx, base, rootPx, 0, 0, 0, 0, cs.Vw, cs.Vh, 0)
			port.CellsSet(ctx, cssvalues.CxBasis(), base)
			port.CellsSet(ctx, cssvalues.CxBasisOk(), 1)
			stack := port.NewCells()
			if cssvalues.AbsLength(port.NewCells(), port.NewCells(), stack,
				ctx, src, tk, from, to) == cssvalues.EvLength() {
				fontOf[e] = cssvalues.MathValue(stack)
			}
		}

		for k, name := range names {
			row := rows[k]
			got := "?unknown property"
			// -1 IS THE ONLY KEY THAT MEANS NOTHING, which the collect
			// loop below already says and this one did not: a custom
			// property's key is NEGATIVE, so `>= 0` called every one of
			// them an unknown property. D559.
			if row != -1 {
				got = "?no length"
				v := resolve(el, row, 0)
				if v.Initial {
					// THE PROPERTY TABLE'S OWN INITIAL VALUE, not a
					// placeholder saying there was one. `height` is `auto`
					// and the table is what says so, so printing it is one
					// more thing the gate reads end to end.
					got = initialOf(row)
				} else {
					ctx := ctxOf(v.At)
					src, tk, from, to := tokensOf(v)
					stack := port.NewCells()
					switch cssvalues.AbsLength(port.NewCells(),
						port.NewCells(), stack, ctx, src, tk,
						from, to) {
					case cssvalues.EvLength():
						got = px(cssvalues.MathValue(stack))
					case cssvalues.EvNumber():
						got = num(cssvalues.MathValue(stack))
					case cssvalues.EvAngle():
						// AND AN ANGLE, which the gate can print for the
						// same reason it prints a number: the math layer
						// answers one and a property that takes one is a
						// property this can then be asked about. It is
						// what makes a registered `<angle>` observable --
						// `hsl()` cannot take a `calc()` hue, so a colour
						// is no use for looking at one.
						got = deg(cssvalues.MathValue(stack))
					case cssvalues.EvTime():
						// AND A TIME AND A RESOLUTION, for the same
						// reason again -- the math layer has sorts for
						// them since D558, so a property that takes one
						// can be asked about here.
						got = sec(cssvalues.MathValue(stack))
					case cssvalues.EvResolution():
						got = dppx(cssvalues.MathValue(stack))
					default:
						// NOT A LENGTH IS NOT NOTHING. A colour reached
						// through the cascade resolves against THE
						// ELEMENT'S OWN CONTEXT -- the same `ctx` a
						// length gets, which is what makes
						// `color: rgb(calc(sign(1em - 10px)), 0, 0)`
						// answer here and not in `bb color`. A keyword
						// computes to itself. Anything else is still
						// `?no length`, so this widens what the gate can
						// say without widening what it will accept.
						out := port.NewCells()
						kind := cssvalues.ParseColorRange(out,
							port.NewCells(), port.NewCells(),
							port.NewCells(), ctx, src, tk, from, to)
						if s := showColor(out, kind); s != "" {
							got = s
						} else if kw := loneIdent(src, tk, from, to); kw != "" {
							got = kw
						}
					}
				}
			}
			if got == cs.Want[name] {
				pass++
				continue
			}
			fail++
			if verbose == "-v" {
				fmt.Printf("    %s: %s\n      want %q\n      got  %q\n",
					cs.Name, name, cs.Want[name], got)
			}
		}
	}
	total := pass + fail
	fmt.Printf("  absolute: %d of %d (%.1f%%)\n", pass, total,
		100*float64(pass)/float64(total))
	if fail > 0 {
		os.Exit(1)
	}
}

func add(style *port.Cells, sheets []built, el, row, origin, overall,
	w int32, cand *port.Cells) {
	which := cascade.CandAt(cand, w, cascade.CfSheet())
	decl := cascade.CandAt(cand, w, cascade.CfDecl())
	computed.SvAdd(style, el, row, origin, overall, which, decl,
		sheets[which].wide(decl), cascade.CandAt(cand, w, cascade.CfRank()))
}

// THE MEDIUM AND THE LENGTH CONTEXT a condition is asked against. A print
// engine's medium is fixed for a render, which is why `nome.conds` MARKS
// rather than prunes: the same parsed sheet is asked about a page and a
// screen, and SPEC 5.3 rule 7 caches the parsed form.
func medium(vw, vh int32) *port.Cells {
	c := port.NewCells()
	for i := int32(0); i < media.MediaSize(); i++ {
		port.CellsPush(c, 0)
	}
	set := func(name string, a, b int32) {
		nb := []byte(name)
		r := media.FeatureRow(nb, 0, int32(len(nb)))
		if r >= 0 {
			port.CellsSet(c, r*media.McStride(), a)
			port.CellsSet(c, r*media.McStride()+1, b)
		}
	}
	set("width", vw, 0)
	set("height", vh, 0)
	set("device-width", vw, 0)
	set("device-height", vh, 0)
	port.CellsSet(c, media.MediaTypeSlot(), media.McScreen())
	return c
}

// lengthContext is what a relative length in a condition resolves against:
// the INITIAL font size, because a condition is asked before there is an
// element to take one from.
func lengthContext() *port.Cells {
	c := port.NewCells()
	cssvalues.CtxFill(c, 16*64, 16*64, 0, 0, 0, 0, 0, 0, 0)
	return c
}

// theFont is the bundled face, read once. Nothing here picks a font -- there
// is no `font-family` matching yet and no font set closure -- so every element
// measures in the same one, which is enough to make `ex`, `ch`, `cap` and `lh`
// mean something and is honest about being a placeholder for P2.21a.
var theFont []byte
var theMetrics = port.NewCells()

func loadFont(dir string) {
	b, err := os.ReadFile(filepath.Join(dir, "..", "fonts",
		"LiberationSansBold.ttf"))
	if err != nil {
		return
	}
	theFont = b
	// THE TWO GLYPH IDS COME FROM `cmap`, because a `ch` is the advance of
	// the glyph the font maps `0` to and an `ic` is the one it maps the water
	// ideograph to -- neither is a table lookup by name.
	metrics.FmRead(theMetrics, b, cmap.GlyphFor(b, '0'), cmap.GlyphFor(b, 0x6C34))
}

// mark is `nome.conds` with its dozen scratch arenas supplied.
func mark(b built, vw, vh int32) *port.Cells {
	applies := port.NewCells()
	conds.CdMark(applies, b.rules, b.src, b.toks,
		port.NewCells(), port.NewCells(), port.NewCells(), port.NewCells(),
		medium(vw, vh), lengthContext(),
		port.NewCells(), port.NewCells(), port.NewCells(), port.NewCells(),
		port.NewCells(), port.NewCells(), port.NewCells(), port.NewCells(),
		port.NewCells(), port.NewCells(), port.NewCells())
	return applies
}

func docElement(nodes *port.Cells, root int32) int32 {
	for c := dom.FirstChild(nodes, root); c >= 0; c = dom.NodeAt(nodes, c, dom.NfNext()) {
		if dom.NodeAt(nodes, c, dom.NfKind()) == dom.NkElement() {
			return c
		}
	}
	return root
}

// elements is every element of the document, shadow trees included, in
// document order -- which is the order a real engine would cascade them in.
func elements(nodes *port.Cells, root int32) []int32 {
	var out []int32
	var walk func(int32)
	walk = func(n int32) {
		if dom.NodeAt(nodes, n, dom.NfKind()) == dom.NkElement() {
			out = append(out, n)
		}
		if sh := dom.NodeAt(nodes, n, dom.NfShadow()); sh >= 0 {
			for c := dom.FirstChild(nodes, sh); c >= 0; c = dom.NodeAt(nodes, c, dom.NfNext()) {
				walk(c)
			}
		}
		for c := dom.FirstChild(nodes, n); c >= 0; c = dom.NodeAt(nodes, c, dom.NfNext()) {
			walk(c)
		}
	}
	walk(root)
	return out
}

func str(c *port.Cells, at, span int32) string {
	var sb strings.Builder
	for i := at; i < at+span; i++ {
		sb.WriteRune(rune(port.CellsAt(c, i)))
	}
	return sb.String()
}

func byID(nodes, attrs, text *port.Cells, root int32, want string) int32 {
	for _, e := range elements(nodes, root) {
		for a := dom.NodeAt(nodes, e, dom.NfAttrs()); a >= 0; a = dom.AttrAt(attrs, a, dom.AfNext()) {
			if str(text, dom.AttrAt(attrs, a, dom.AfName()),
				dom.AttrAt(attrs, a, dom.AfNameSpan())) != "id" {
				continue
			}
			if str(text, dom.AttrAt(attrs, a, dom.AfValue()),
				dom.AttrAt(attrs, a, dom.AfValueSpan())) == want {
				return e
			}
		}
	}
	return -1
}
