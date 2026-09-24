package main

import (
	"nome/cssvalues"
	"nome/media"
	"nome/port"
	"nome/srcset"
)

// THE MEDIUM NOME ACTUALLY RENDERS FOR, so that a harness standing in for
// the engine asks what the engine asks.
//
// SHARED BECAUSE THREE HARNESSES BUILD A CASCADE and each had written its
// own -- `bb cascade`, `bb computed` and `bb absolute` -- and all three had
// drifted from `host/go/nome`'s in the same two ways: they filled every
// absent slot with ZERO, which is the bug the host's own comment records
// fixing, and they said SCREEN where the engine says PRINT. SPEC 1 says
// nome is parity with Chromium's PRINT path, so print is not a default
// here, it is what nome is. Neither divergence could be seen until
// `bb driverdocs` put the harness's answer beside the engine's, which is
// what a harness that re-states a fact rather than sharing one costs.
//
// `bb media` KEEPS ITS OWN AND SHOULD: its corpus is WPT's media-query
// suite, which describes a SCREEN, and what it gates is the evaluator
// against a stated hypothetical medium rather than nome's own.
//
// THE BODY IS `host/go/nome/document.go`'s `medium`, with the three config
// numbers passed instead of read. That file is the definition; if the two
// drift, `bb driverdocs cascade` reports an unexplained disagreement,
// which is the gate this file exists to keep honest.

func engineMedium(vw, vh, dpr int32) *port.Cells {
	c := port.NewCells()
	// EVERY SLOT STARTS ABSENT, AND ABSENT IS -1. `media/feature-truth`
	// says so in as many words -- "a medium with no value for a feature
	// answers -1, and every test against it is false rather than unknown"
	// -- and this had been filling them with ZERO, which is a VALUE.
	//
	// Zero is a different answer for every kind and wrong in each: a
	// keyword feature answered the spec's FIRST alternative, so
	// `(orientation: portrait)` was true on a landscape page; a boolean
	// answered false, so `(color)` said a colour engine was monochrome;
	// and a length answered a zero-width device.
	for i := int32(0); i < media.MediaSize(); i++ {
		port.CellsPush(c, -1)
	}
	set := func(name string, v int32) {
		nb := []byte(name)
		if r := media.FeatureRow(nb, 0, int32(len(nb))); r >= 0 {
			port.CellsSet(c, r*media.McStride(), v)
		}
	}
	// A KEYWORD IS NAMED, NOT NUMBERED. A medium supplies a keyword by its
	// POSITION in the spec's own list, which is what keeps the word from
	// being spelled on both sides -- but a position typed here would drift
	// the moment webref reordered an alternative, silently and in a
	// direction nothing would notice.
	key := func(name, word string) {
		nb := []byte(name)
		r := media.FeatureRow(nb, 0, int32(len(nb)))
		if r < 0 {
			return
		}
		wb := []byte(word)
		k := media.KeywordCode(wb, 0, int32(len(wb)), r)
		if k < 0 {
			return
		}
		port.CellsSet(c, r*media.McStride(), k)
	}
	// A RATIO IS A QUOTIENT AND NOT A PAIR, at a millionth, for the reason
	// `ratio-at` gives: cross-multiplying two ratios at any useful scale
	// does not fit an i32. In int64 here and narrowed once, because
	// 800px at a sixty-fourth times a million is eleven digits.
	ratio := func(name string, w, h int32) {
		if h <= 0 {
			return
		}
		nb := []byte(name)
		if r := media.FeatureRow(nb, 0, int32(len(nb))); r >= 0 {
			q := int64(w) * 1000000 / int64(h)
			port.CellsSet(c, r*media.McStride(), int32(q))
		}
	}
	w, h := vw, vh
	set("width", w)
	set("height", h)
	set("device-width", w)
	set("device-height", h)
	// DERIVED FROM THE TWO ABOVE, because they are the same fact asked a
	// different way -- and an engine that answered `portrait` for an
	// 800x600 page while answering 800 for its width would be disagreeing
	// with itself.
	ratio("aspect-ratio", w, h)
	ratio("device-aspect-ratio", w, h)
	if w > h {
		key("orientation", "landscape")
	} else {
		key("orientation", "portrait")
	}
	// THE RESOLUTION IS THE CONFIG'S DEVICE PIXEL RATIO, which is the same
	// number `srcset` and `image-set()` choose against. They had disagreed:
	// a two-times config picked the 2x image and answered `false` to
	// `(min-resolution: 2dppx)`, which is one config value contradicting
	// itself in one document.
	// AND THE TWO COUNT IT DIFFERENTLY, which is the part to get right:
	// `srcset` holds a density at a MILLIONTH and `media/res-dppx` reads
	// one in 1024ths of a dot per pixel, so the number has to be converted
	// rather than passed. Handing `srcset`'s across unchanged makes a
	// two-times device answer two THOUSAND dots per pixel, and every
	// `min-resolution` query true.
	if dpr <= 0 {
		dpr = srcset.SsOne()
	}
	set("resolution", int32(int64(dpr)*1024/int64(srcset.SsOne())))
	// WHAT NOME IS: a colour engine that paints pages and runs no script.
	// Each of these is a fact about the engine rather than a default, and
	// every one of them is wrong as zero -- `(color)` false says
	// monochrome, and `(scripting)` zero is whatever the spec listed first.
	set("color", 8)
	set("color-index", 0)
	set("monochrome", 0)
	set("grid", 0)
	set("horizontal-viewport-segments", 1)
	set("vertical-viewport-segments", 1)
	key("update", "none")
	key("overflow-block", "paged")
	key("overflow-inline", "none")
	key("scripting", "none")
	key("hover", "none")
	key("any-hover", "none")
	key("pointer", "none")
	key("any-pointer", "none")
	key("color-gamut", "srgb")
	key("video-color-gamut", "srgb")
	key("dynamic-range", "standard")
	key("video-dynamic-range", "standard")
	key("forced-colors", "none")
	key("inverted-colors", "none")
	key("environment-blending", "opaque")
	key("nav-controls", "none")
	key("prefers-color-scheme", "light")
	key("ua-color-scheme", "light")
	key("prefers-contrast", "no-preference")
	key("prefers-reduced-data", "no-preference")
	key("prefers-reduced-motion", "no-preference")
	key("prefers-reduced-transparency", "no-preference")
	// AND `scan` AND `display-mode` ARE LEFT ABSENT, deliberately: `scan`
	// applies to tv and nome is not one, `display-mode` is a web app
	// manifest's answer. Absent is the right answer for both and is what
	// they now get -- every test against them is false, which is the
	// example `feature-truth`'s own comment uses.
	port.CellsSet(c, media.MediaTypeSlot(), media.McPrint())
	return c
}

// medium is what the three cascade harnesses call: the engine's medium at
// the corpus's viewport and at one device pixel per CSS pixel, which is
// what `Config`'s own default is.
func medium(vw, vh int32) *port.Cells {
	return engineMedium(vw, vh, srcset.SsOne())
}

// lengthContext is what a relative length in a CONDITION resolves against,
// and it is here for the reason `medium` is: the three cascade harnesses
// each wrote their own and each passed a ZERO VIEWPORT where the engine
// passes the real one, so `@media (min-width: 200vw)` was true in the
// harness -- 200 times nothing -- and false in the engine. Nothing was red,
// because no corpus row had ever used a viewport unit in a condition; the
// row that does is in `test/cascade` now and was red before this line.
//
// THE INITIAL FONT SIZE AND NOT AN ELEMENT'S, which is the part that was
// always right: a condition is asked before there is an element to take a
// font from, so the root size stands for both. `Config`'s own default is
// 16px, and 64ths is the layout unit.
func lengthContext(vw, vh int32) *port.Cells {
	c := port.NewCells()
	cssvalues.CtxFill(c, 16*64, 16*64, 0, 0, 0, 0, vw, vh, 0)
	return c
}
