// What is a CSS mask worth at a point?
//
// css-masking-1 §7, vendored at test/clip/css-masking-1.html, and
// filter-effects-1 §9.6 at test/clip/filter-effects-1.html.
//
// THERE IS NO PRINTED ORACLE FOR A MASK: Chrome rasterises a masked element
// into one bitmap, and a bitmap says nothing about which of two mask values
// was used to make it. So this gate is laws over the arithmetic and
// ASSERTIONS AGAINST THE VENDORED TEXT for the transcriptions -- three
// keyword sets and three used-value mappings that look like one set and one
// mapping until they are read side by side.
package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"nome/clip"
	"nome/mask"
	"nome/surface"
	"nome/transform"
)

func main() {
	repo := os.Args[1]
	verbose := len(os.Args) > 3 && os.Args[3] == "-v"
	pass, fail := 0, 0
	var shown []string
	says := func(good bool, what string) {
		if good {
			pass++
			return
		}
		fail++
		if verbose && len(shown) < 25 {
			shown = append(shown, "    "+what)
		}
	}

	// ------------------------------------------ §3's `<geometry-box>`, twice
	//
	// EIGHT VALUES FOR ONE PROPERTY AND SEVEN FOR THE OTHER: `mask-clip`
	// takes `[ <geometry-box> | no-clip ]#` and `mask-origin` takes
	// `<geometry-box>#`, because a positioning area is a rectangle and
	// `no-clip` is not one.
	boxes := []int32{mask.MaContentBox(), mask.MaPaddingBox(),
		mask.MaBorderBox(), mask.MaMarginBox(), mask.MaFillBox(),
		mask.MaStrokeBox(), mask.MaViewBox(), mask.MaNoClip()}
	seen := map[int32]bool{}
	for _, b := range boxes {
		says(!seen[b], "two geometry-box keywords share a number")
		says(b >= 0 && b < mask.MaBoxes(), "a keyword is outside the count")
		seen[b] = true
		says(mask.MaClipTakes(b) == 1, "mask-clip refused a value")
	}
	says(mask.MaOriginTakes(mask.MaNoClip()) == 0,
		"mask-origin took no-clip")
	says(mask.MaGeometryBoxes() == mask.MaBoxes()-1,
		"no-clip is not the one value that is not a geometry box")
	for i := 0; i < 7; i++ {
		says(mask.MaOriginTakes(boxes[i]) == 1,
			"mask-origin refused a geometry box")
	}
	says(mask.MaClipTakes(-1) == 0 && mask.MaClipTakes(mask.MaBoxes()) == 0,
		"a value outside the enumeration was taken")
	// THE FIRST FOUR ARE `nome.clip`'s FOUR, in the same order: a padding box
	// is a padding box, and two modules that disagreed about which number
	// meant which edge would clip a mask to one box and position it in
	// another.
	says(mask.MaContentBox() == clip.CpContent() &&
		mask.MaPaddingBox() == clip.CpPadding() &&
		mask.MaBorderBox() == clip.CpBorder() &&
		mask.MaMarginBox() == clip.CpMargin(),
		"the four CSS boxes are not nome.clip's four")

	// ------------------------------------- §7.5's and §7.6's two mappings
	//
	// BOTH INITIAL VALUES ARE THE BORDER BOX, which is not the content box a
	// reader of `background-origin` would expect -- the specification's own
	// note says `it has a different set of values, and a different` initial
	// value.
	says(mask.MaClipInitial() == mask.MaBorderBox() &&
		mask.MaOriginInitial() == mask.MaBorderBox(),
		"a mask's initial box is not the border box")
	// WITH A LAYOUT BOX, `mask-clip` KEEPS THREE EDGES AND `mask-origin`
	// KEEPS THREE -- but they are not the same three, and `fill-box` is where
	// they part: the content box for one and the border box for the other.
	says(mask.MaClipUsed(mask.MaFillBox(), 1) == mask.MaContentBox(),
		"mask-clip's fill-box is not the content box")
	says(mask.MaOriginUsed(mask.MaFillBox(), 1) == mask.MaBorderBox(),
		"mask-origin's fill-box is not the border box")
	says(mask.MaClipUsed(mask.MaFillBox(), 1) !=
		mask.MaOriginUsed(mask.MaFillBox(), 1),
		"the two mappings are one mapping")
	for _, b := range []int32{mask.MaStrokeBox(), mask.MaViewBox()} {
		says(mask.MaClipUsed(b, 1) == mask.MaBorderBox(),
			"mask-clip sent a bounding box somewhere else")
		says(mask.MaOriginUsed(b, 1) == mask.MaOriginInitial(),
			"mask-origin did not send a bounding box to its initial value")
	}
	for _, b := range []int32{mask.MaContentBox(), mask.MaPaddingBox(),
		mask.MaBorderBox(), mask.MaMarginBox()} {
		says(mask.MaClipUsed(b, 1) == b && mask.MaOriginUsed(b, 1) == b,
			"a CSS box moved for an element that has one")
	}
	// WITHOUT ONE THEY PART AGAIN, and the other way round: `mask-clip` sends
	// the two outer edges to the STROKE bounding box and `mask-origin` sends
	// all three CSS boxes to the fill box, because a positioning area has no
	// stroke to sit outside of.
	says(mask.MaClipUsed(mask.MaContentBox(), 0) == mask.MaFillBox() &&
		mask.MaClipUsed(mask.MaPaddingBox(), 0) == mask.MaFillBox(),
		"mask-clip's inner edges are not the object bounding box")
	says(mask.MaClipUsed(mask.MaBorderBox(), 0) == mask.MaStrokeBox() &&
		mask.MaClipUsed(mask.MaMarginBox(), 0) == mask.MaStrokeBox(),
		"mask-clip's outer edges are not the stroke bounding box")
	for _, b := range []int32{mask.MaContentBox(), mask.MaPaddingBox(),
		mask.MaBorderBox()} {
		says(mask.MaOriginUsed(b, 0) == mask.MaFillBox(),
			"mask-origin's CSS boxes are not the object bounding box")
	}
	says(mask.MaOriginUsed(mask.MaBorderBox(), 0) !=
		mask.MaClipUsed(mask.MaBorderBox(), 0),
		"the two mappings agree about a border box with no layout box")
	// `no-clip` IS NOT A BOX AND MAPS TO NOTHING, either way.
	says(mask.MaClipUsed(mask.MaNoClip(), 0) == mask.MaNoClip() &&
		mask.MaClipUsed(mask.MaNoClip(), 1) == mask.MaNoClip(),
		"no-clip was mapped to a box")
	// AND WHERE THE KEYWORD SETS OVERLAP, `mask-clip` AND `transform-box`
	// AGREE. css-transforms-1 §6 takes five of these seven keywords and maps
	// them the same way; `mask-origin` is the odd one out. The two modules
	// number their keywords differently, which is what this loop is for: the
	// agreement is about BOXES and not about numbers.
	shared := [][2]int32{
		{mask.MaContentBox(), transform.TfContentBox()},
		{mask.MaBorderBox(), transform.TfBorderBox()},
		{mask.MaFillBox(), transform.TfFillBox()},
		{mask.MaStrokeBox(), transform.TfStrokeBox()},
		{mask.MaViewBox(), transform.TfViewBox()},
	}
	toMask := map[int32]int32{}
	for _, p := range shared {
		toMask[p[1]] = p[0]
	}
	for _, p := range shared {
		for _, laid := range []int32{0, 1} {
			got, want := mask.MaClipUsed(p[0], laid),
				toMask[transform.TfBoxUsed(p[1], laid)]
			says(got == want,
				"mask-clip and transform-box disagree about a shared keyword")
		}
	}
	// AND `mask-origin` IS THE ODD ONE OUT, on the keyword the other two
	// agree about: `fill-box` is the content box for `mask-clip` and for
	// `transform-box`, and the border box for `mask-origin`.
	says(mask.MaOriginUsed(mask.MaFillBox(), 1) !=
		toMask[transform.TfBoxUsed(transform.TfFillBox(), 1)],
		"mask-origin agrees with transform-box about fill-box")

	// --------------------------------- §7.2's mode and §7.10.1's mask value
	//
	// `match-source` IS THE INITIAL VALUE AND MEANS ALPHA HERE, because a
	// `<mask-source>` is a reference to an SVG `mask` element and there is no
	// SVG in nome.
	says(mask.MaModeInitial() == mask.MaMatchSource(),
		"the initial mask mode is not match-source")
	says(mask.MaModeUsed(mask.MaMatchSource(), mask.MaSrcImage(),
		mask.MaLuminance()) == mask.MaAlpha(),
		"match-source on an image is not alpha")
	says(mask.MaModeUsed(mask.MaMatchSource(), mask.MaSrcMask(),
		mask.MaLuminance()) == mask.MaLuminance(),
		"match-source on a mask element does not take its mask-type")
	says(mask.MaModeUsed(mask.MaMatchSource(), mask.MaSrcMask(),
		mask.MaAlpha()) == mask.MaAlpha(),
		"match-source on a mask element ignores an alpha mask-type")
	// AND A SAID MODE OVERRIDES THE ELEMENT'S OWN: `the mask-mode property
	// will override the definition of mask-type`.
	says(mask.MaModeUsed(mask.MaLuminance(), mask.MaSrcMask(),
		mask.MaAlpha()) == mask.MaLuminance(),
		"a said luminance did not override mask-type")
	says(mask.MaModeUsed(mask.MaAlpha(), mask.MaSrcMask(),
		mask.MaLuminance()) == mask.MaAlpha(),
		"a said alpha did not override mask-type")
	says(mask.MaModes() == 3, "there are not three masking modes")

	// THE COEFFICIENTS ARE filter-effects-1's ROW and they sum to one, so an
	// opaque white is 255 exactly and not 254.
	says(mask.MaLumR()+mask.MaLumG()+mask.MaLumB() == mask.MaLumWhole(),
		"the luminance coefficients do not sum to one")
	says(mask.MaLuminanceOf(255, 255, 255) == 255,
		"white is not fully luminous")
	says(mask.MaLuminanceOf(0, 0, 0) == 0, "black is luminous")
	says(mask.MaLuminanceOf(128, 128, 128) == 128,
		"a grey is not its own luminance")
	// AND GREEN IS MOST OF IT: the three channels are not equal, which is the
	// whole reason a luminance mask is not a grey one.
	says(mask.MaLuminanceOf(0, 255, 0) > mask.MaLuminanceOf(255, 0, 0) &&
		mask.MaLuminanceOf(255, 0, 0) > mask.MaLuminanceOf(0, 0, 255),
		"the three channels weigh the same")
	// AND THESE ARE NOT PDF's COEFFICIENTS. ISO 32000-1 §11.5.3 converts with
	// `0.30 0.59 0.11`, which is `nome.surface`'s `su-luminosity` -- a
	// different number for the same pixel, and the reason a CSS luminance
	// mask is emitted as an alpha mask rather than as `/S /Luminosity`.
	apart := 0
	for v := int32(0); v <= 255; v += 5 {
		if mask.MaLuminanceOf(0, v, 0) != surface.SuLuminosity(0, v, 0) {
			apart++
		}
	}
	says(apart > 40, fmt.Sprintf("CSS's luminance and PDF's agreed about"+
		" green %d times out of 52", 52-apart))
	says(mask.MaLuminanceOf(0, 255, 0) != surface.SuLuminosity(0, 255, 0),
		"CSS's luminance and PDF's agree about green")

	// ALPHA IGNORES THE COLOUR CHANNELS, and luminance does not ignore the
	// alpha.
	says(mask.MaValue(mask.MaAlpha(), 255, 255, 255, 40) == 40 &&
		mask.MaValue(mask.MaAlpha(), 0, 0, 0, 40) == 40,
		"an alpha mask read a colour channel")
	says(mask.MaValue(mask.MaLuminance(), 255, 255, 255, 255) == 255,
		"an opaque white is not a full luminance mask")
	says(mask.MaValue(mask.MaLuminance(), 255, 255, 255, 0) == 0,
		"a transparent white masks something")
	says(mask.MaValue(mask.MaLuminance(), 255, 255, 255, 128) == 128,
		"a half-transparent white is not half a mask")
	says(mask.MaValue(mask.MaLuminance(), 0, 0, 0, 255) == 0,
		"an opaque black is not nothing")
	// `match-source` HANDED TO THE VALUE IS THE ALPHA IT RESOLVES TO.
	says(mask.MaValue(mask.MaMatchSource(), 255, 255, 255, 40) == 40,
		"match-source read as a method is not alpha")
	// AND WHAT IS NOT COVERED IS NOTHING.
	says(mask.MaOutside() == 0, "an uncovered region masks something")
	// A MASK OF WHITE IS NO MASK AT ALL, which is what makes the model
	// `multiply the alpha` rather than `replace it`.
	for a := int32(0); a <= 255; a += 5 {
		says(mask.MaThrough(255, a) == a, "a full mask value changed an alpha")
		says(mask.MaThrough(0, a) == 0, "a mask value of nothing kept an alpha")
	}

	// ------------------------------------- §7.8's four Porter-Duff operators
	says(mask.MaCompositeInitial() == mask.MaAdd(),
		"the initial compositing operator is not add")
	says(mask.MaOperators() == 4, "there are not four operators")
	opSeen := map[int32]bool{}
	for _, op := range []int32{mask.MaAdd(), mask.MaSubtract(),
		mask.MaIntersect(), mask.MaExclude()} {
		says(!opSeen[op], "two operators share a number")
		says(op >= 0 && op < mask.MaOperators(),
			"an operator is outside the count")
		opSeen[op] = true
	}
	// THE FOUR CORNERS, which is where the names either hold or do not.
	says(mask.MaComposite(mask.MaAdd(), 255, 0) == 255 &&
		mask.MaComposite(mask.MaAdd(), 0, 255) == 255,
		"add did not place the source over the destination")
	says(mask.MaComposite(mask.MaIntersect(), 255, 255) == 255 &&
		mask.MaComposite(mask.MaIntersect(), 255, 0) == 0 &&
		mask.MaComposite(mask.MaIntersect(), 0, 255) == 0,
		"intersect kept what only one of the two covered")
	says(mask.MaComposite(mask.MaSubtract(), 255, 0) == 255 &&
		mask.MaComposite(mask.MaSubtract(), 255, 255) == 0,
		"subtract did not keep the source where the destination is absent")
	says(mask.MaComposite(mask.MaExclude(), 255, 0) == 255 &&
		mask.MaComposite(mask.MaExclude(), 0, 255) == 255 &&
		mask.MaComposite(mask.MaExclude(), 255, 255) == 0,
		"exclude kept an overlap or dropped a non-overlap")
	// AND `subtract` IS NOT A SUBTRACTION. `source out` keeps the source
	// where the destination is absent, so a source of 100 under a
	// destination of 200 is 100*(1-200/255) and NOT a negative clamped to
	// zero -- the two disagree for every pair where the source is the
	// smaller.
	says(mask.MaComposite(mask.MaSubtract(), 100, 200) != 0,
		"subtract clamped a difference to nothing")
	says(mask.MaComposite(mask.MaSubtract(), 100, 200) < 100,
		"subtract kept the whole source under a destination")
	// EXCLUDE IS THE TWO SUBTRACTIONS ADDED, which is what XOR means, and the
	// operators are related rather than four independent formulas.
	for s := int32(0); s <= 255; s += 17 {
		for d := int32(0); d <= 255; d += 23 {
			says(mask.MaComposite(mask.MaExclude(), s, d) ==
				mask.MaComposite(mask.MaSubtract(), s, d)+
					mask.MaComposite(mask.MaSubtract(), d, s),
				"exclude is not the two source-outs added")
			says(mask.MaComposite(mask.MaAdd(), s, d) >= s &&
				mask.MaComposite(mask.MaAdd(), s, d) >= d,
				"add lost some of a layer")
			says(mask.MaComposite(mask.MaIntersect(), s, d) <= s &&
				mask.MaComposite(mask.MaIntersect(), s, d) <= d,
				"intersect kept more than both layers")
			for _, op := range []int32{mask.MaAdd(), mask.MaSubtract(),
				mask.MaIntersect(), mask.MaExclude()} {
				v := mask.MaComposite(op, s, d)
				says(v >= 0 && v <= 255, "an operator left the range")
			}
		}
	}
	// AN EMPTY DESTINATION IS THE SOURCE for three of the four, which is what
	// makes the bottom layer a seed whatever operator sits above it.
	for s := int32(0); s <= 255; s += 13 {
		says(mask.MaComposite(mask.MaAdd(), s, 0) == s &&
			mask.MaComposite(mask.MaSubtract(), s, 0) == s &&
			mask.MaComposite(mask.MaExclude(), s, 0) == s,
			"an operator over nothing changed the source")
		says(mask.MaComposite(mask.MaIntersect(), s, 0) == 0,
			"intersect with nothing kept something")
	}

	// AND THE BOTTOM LAYER'S OPERATOR IS IGNORED: `if there is no further
	// mask layer, the compositing operator must be ignored`. The
	// specification's own examples are two layers with two operators and
	// three layers with two.
	says(mask.MaComposites(0, 2) == 1 && mask.MaComposites(1, 2) == 0,
		"two layers did not use exactly one operator")
	says(mask.MaComposites(0, 3) == 1 && mask.MaComposites(1, 3) == 1 &&
		mask.MaComposites(2, 3) == 0,
		"three layers did not use exactly two operators")
	says(mask.MaComposites(0, 1) == 0,
		"one layer used a compositing operator")
	says(mask.MaComposites(0, 0) == 0, "no layers used an operator")
	used := 0
	for l := int32(0); l < 5; l++ {
		used += int(mask.MaComposites(l, 5))
	}
	says(used == 4, "five layers did not use four operators")

	// ------------------------------------------- §7.10.2's layering of lists
	//
	// A `none` STILL MAKES A LAYER, so the count is a count of values.
	says(mask.MaLayers(3) == 3 && mask.MaLayers(1) == 1,
		"a layer count is not a count of values")
	says(mask.MaLayers(0) == 0 && mask.MaLayers(-1) == 0,
		"a negative count of values made layers")
	// A SHORTER LIST REPEATS AND A LONGER ONE IS CUT, which is one function.
	says(mask.MaLayerValue(0, 2) == 0 && mask.MaLayerValue(1, 2) == 1 &&
		mask.MaLayerValue(2, 2) == 0 && mask.MaLayerValue(3, 2) == 1,
		"a list of two values did not repeat")
	says(mask.MaLayerValue(1, 5) == 1,
		"a list longer than the layers was not cut from the first value")
	says(mask.MaLayerValue(0, 1) == 0 && mask.MaLayerValue(7, 1) == 0,
		"one value did not serve every layer")
	says(mask.MaLayerValue(3, 0) == 0,
		"a property with no values answered something")

	// ------------------------------- and what the vendored specifications say
	for _, c := range []struct {
		file  string
		says  string
		times int
	}{
		// §3's grammar, and the two properties' own value lines.
		{"test/clip/css-masking-1.html",
			"<geometry-box>=<shape-box>|fill-box|stroke-box|view-box", 1},
		// TWICE: `mask-clip`'s own line and the property index that closes
		// the document. The `mask` shorthand's grammar has the same bracket
		// without the `#`, which is why the hash is in the needle.
		{"test/clip/css-masking-1.html", "[<geometry-box>|no-clip]#", 2},
		// §7.5's pair of mappings, the second of which names margin-box.
		{"test/clip/css-masking-1.html",
			"ForSVGelementswithoutassociatedCSSlayoutbox,theusedvaluesfor" +
				"content-boxandpadding-boxcomputetofill-boxandfor" +
				"border-boxandmargin-boxcomputetostroke-box", 1},
		{"test/clip/css-masking-1.html",
			"ForelementswithassociatedCSSlayoutbox,theusedvaluesfor" +
				"fill-boxcomputetocontent-boxandforstroke-boxand" +
				"view-boxcomputetoborder-box", 1},
		// §7.6's pair, which is not that pair.
		{"test/clip/css-masking-1.html",
			"ForSVGelementswithoutassociatedCSSlayoutbox,thevalues" +
				"content-box,padding-boxandborder-boxcomputetofill-box", 1},
		{"test/clip/css-masking-1.html",
			"ForelementswithassociatedCSSlayoutbox,thevaluesfill-box," +
				"stroke-boxandview-boxcomputetotheinitialvalueof" +
				"mask-origin", 1},
		{"test/clip/css-masking-1.html",
			"Themask-originpropertyissimilartothebackground-origin" +
				"property[CSS3BG],butithasadifferentsetofvalues,anda" +
				"differentinitialvalue", 1},
		// §7.2's match-source and its override.
		{"test/clip/css-masking-1.html",
			"<masking-mode>=alpha|luminance|match-source", 1},
		{"test/clip/css-masking-1.html",
			"Ifthe<mask-reference>ofthemask-imagepropertyisoftype<image>" +
				"thealphavaluesofthemasklayerimageshouldbeusedasthemask" +
				"values", 1},
		{"test/clip/css-masking-1.html",
			"Themask-modepropertywilloverridethedefinitionofmask-typeto" +
				"luminance", 1},
		// §7.10.1's two methods, and the sentence that says what a mask does.
		{"test/clip/css-masking-1.html",
			"Thecolorchannelsdonotcontributetothemaskvalue", 1},
		{"test/clip/css-masking-1.html",
			"applytheluminance-to-alphacoefficients(asdefinedinthe" +
				"feColorMatrixfilterprimitive[SVG11])toconverttheRGBcolor" +
				"valuestoluminancevalues", 1},
		{"test/clip/css-masking-1.html",
			"Multiplythecomputedluminancevaluebythecorrespondingalpha" +
				"valuetoproducethemaskvalue", 1},
		{"test/clip/css-masking-1.html",
			"usingnon-premultipliedRGBcolorvalues", 1},
		{"test/clip/css-masking-1.html",
			"Theeffectofamaskisidenticaltowhatwouldhavehappenedifthere" +
				"werenomaskbutinsteadthealphachannelofthegivenobjectwere" +
				"multipliedwiththemask'sresultingmaskvalues", 1},
		{"test/clip/css-masking-1.html",
			"Regionsnotcoveredbyamaskimagearetreatedastransparentblack." +
				"Themaskvalueis0", 1},
		// AND THE LINEARISATION IS CONDITIONAL, which is the sentence the
		// decision log had wrong.
		{"test/clip/css-masking-1.html",
			"Ifthecomputedvalueofcolor-interpolationonthemaskelementis" +
				"linearRGB", 1},
		// §7.8's operators and the sentence that drops one of them.
		{"test/clip/css-masking-1.html",
			"<compositing-operator>=add|subtract|intersect|exclude", 1},
		{"test/clip/css-masking-1.html",
			"Thesourceisplaced,whereitfallsoutsideofthedestination", 1},
		{"test/clip/css-masking-1.html",
			"Ifthereisnofurthermasklayer,thecompositingoperatormustbe" +
				"ignored", 1},
		{"test/clip/css-masking-1.html",
			"Allmasklayersbelowthecurrentmasklayermustbecompositedbefore" +
				"applyingthecompositingoperationforthecurrentmasklayer", 1},
		// §7.10.2's layering.
		{"test/clip/css-masking-1.html",
			"Avalueofnoneinalistofvalueswithother<mask-reference>sstill" +
				"createsalayer", 1},
		{"test/clip/css-masking-1.html",
			"excessvaluesattheendarenotused", 1},
		{"test/clip/css-masking-1.html",
			"theUAmustcalculateitsusedvaluebyrepeatingthelistofvalues" +
				"untilthereareenough", 1},
		// And filter-effects-1's own row, which is where the three numbers
		// come from.
		{"test/clip/filter-effects-1.html", "0.21260.71520.0722", 1},
	} {
		raw, err := os.ReadFile(filepath.Join(repo, c.file))
		if err != nil {
			says(false, "the vendored "+c.file+" is missing")
			continue
		}
		flat := strings.Join(strings.Fields(stripTags(string(raw))), "")
		short := c.says
		if len(short) > 44 {
			short = short[:44] + "..."
		}
		says(strings.Count(flat, c.says) == c.times,
			c.file+" no longer says `"+short+"` "+
				strconv.Itoa(c.times)+" times")
	}

	for _, sh := range shown {
		fmt.Println(sh)
	}
	total := pass + fail
	fmt.Printf("  mask: %d of %d (%.1f%%)\n", pass, total,
		100*float64(pass)/float64(total))
	if fail > 0 {
		os.Exit(1)
	}
}

// stripTags is the crudest possible HTML reader and is enough: the sentences
// this gate looks for are prose, and the tags around them become spaces which
// the squeeze then removes. A `>` with no tag open is a CHARACTER, since a
// specification writes `&lt;geometry-box>` with the `<` escaped and the `>`
// not.
func stripTags(in string) string {
	out := make([]byte, 0, len(in))
	depth := 0
	for i := 0; i < len(in); i++ {
		switch in[i] {
		case '<':
			depth++
			out = append(out, ' ')
		case '>':
			if depth > 0 {
				depth--
				out = append(out, ' ')
			} else {
				out = append(out, '>')
			}
		default:
			if depth == 0 {
				out = append(out, in[i])
			}
		}
	}
	return unescape(string(out))
}

// unescape turns the entities and the typographic apostrophes back into the
// characters they stand for. `&amp;` is done LAST, because doing it first
// would turn `&amp;lt;` into `<`.
func unescape(in string) string {
	for _, p := range [][2]string{{"&lt;", "<"}, {"&gt;", ">"},
		{"&quot;", "\""}, {"&#39;", "'"}, {"&#x27;", "'"},
		{"’", "'"}, {"‘", "'"}, {"&#8217;", "'"},
		{"&amp;", "&"}} {
		in = strings.ReplaceAll(in, p[0], p[1])
	}
	return in
}
