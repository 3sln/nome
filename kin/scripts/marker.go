// What goes in a marker box, and whether there is one.
//
// css-lists-3 §3.2's four ORDERED conditions, §3.3's marker image and §3.4's
// two kinds of marker string. What is under test is the ORDER and the fourth
// condition: `content` beats an image, an image beats a type, and none of the
// three leaves no marker box at all -- which is the sentence a renderer that
// makes an empty box for every list item has never read.
package main

import (
	"fmt"
	"os"

	"nome/marker"
)

func main() {
	verbose := len(os.Args) > 3 && os.Args[3] == "-v"
	pass, fail := 0, 0
	var shown []string
	ok := func(good bool, what string) {
		if good {
			pass++
			return
		}
		fail++
		if verbose && len(shown) < 30 {
			shown = append(shown, "    "+what)
		}
	}

	item, other := int32(1), int32(0)
	has, hasnt := int32(1), int32(0)
	none, style, str := marker.LtNone(), marker.LtStyle(), marker.LtString()
	content, image := marker.MkContent(), marker.MkImage()
	text, empty := marker.MkString(), marker.MkEmpty()

	// parts is the contents as a list, which is what a caller filling the box
	// walks -- and asking for it this way is also the assertion that
	// `mk-part-count` and `mk-part-at` agree about where the end is.
	parts := func(fill, kind int32) []int32 {
		out := []int32{}
		for i := int32(0); i < marker.MkPartCount(fill, kind); i++ {
			out = append(out, marker.MkPartAt(fill, kind, i))
		}
		return out
	}
	same := func(a []int32, b ...int32) bool {
		if len(a) != len(b) {
			return false
		}
		for i := range a {
			if a[i] != b[i] {
				return false
			}
		}
		return true
	}

	// --------------------------------------------- §3.1: only list items
	//
	// `Marker boxes only exist for LIST ITEMS: on any other element, the
	// ::marker pseudo-element's content property must compute to none, which
	// suppresses its creation.` So every answer for a non-list-item is the
	// same answer, whatever the three inputs say.
	ok(marker.MkFill(other, has, has, style) == empty,
		"a non-list-item gets a marker from its own content")
	ok(marker.MkFill(other, hasnt, has, style) == empty,
		"a non-list-item gets a marker from an image")
	ok(marker.MkFill(other, hasnt, hasnt, style) == empty,
		"a non-list-item gets a marker from a type")
	ok(marker.MkGenerates(marker.MkFill(other, has, has, style)) == 0,
		"a non-list-item generates a marker box")

	// ------------------------------------------- §3.2: the four, in order
	//
	// `content on the ::marker itself is not normal` -- first, so it wins
	// over both of the others and is the only condition that can.
	ok(marker.MkFill(item, has, has, style) == content,
		"content does not beat an image and a type")
	ok(marker.MkFill(item, has, has, none) == content,
		"content does not stand on its own")
	ok(marker.MkFill(item, has, hasnt, none) == content,
		"content needs an image or a type beside it")
	// `list-style-image on the originating element defines a marker image` --
	// second, so it wins over the type. §3.4's own example says this from the
	// other side: `list-style-type: none` `suppresses the marker entirely,
	// UNLESS list-style-image is specified with a valid image`.
	ok(marker.MkFill(item, hasnt, has, style) == image,
		"an image does not beat a counter style")
	ok(marker.MkFill(item, hasnt, has, str) == image,
		"an image does not beat a string")
	ok(marker.MkFill(item, hasnt, has, none) == image,
		"an image alone is not a marker")
	// `list-style-image ... defines a marker image` is §3.3's whole question:
	// `if the <image> represents a valid image ... OTHERWISE, THE ELEMENT HAS
	// NO MARKER IMAGE`, so an invalid one is the same as `none` and the type
	// is what is left.
	ok(marker.MkFill(item, hasnt, hasnt, style) == text,
		"a type does not fill the marker when the image is not one")
	// `otherwise: the marker box has no contents and ::marker does not
	// generate a box.`
	ok(marker.MkFill(item, hasnt, hasnt, none) == empty,
		"a list item with nothing to draw still draws something")
	ok(marker.MkGenerates(marker.MkFill(item, hasnt, hasnt, none)) == 0,
		"`list-style-type: none` leaves a marker box behind")
	ok(marker.MkGenerates(content) == 1 && marker.MkGenerates(image) == 1 &&
		marker.MkGenerates(text) == 1,
		"a filling that has contents does not generate a box")

	// ------------------------------------------------------- the contents
	//
	// `The contents of the marker box are determined as defined by the
	// content property, exactly as for ::before` -- one part, and what is in
	// it is `nome.contentlist`'s.
	ok(same(parts(content, none), marker.MpContent()),
		"a content marker is not one content item")
	// `an anonymous inline replaced element representing the specified marker
	// image, FOLLOWED BY A TEXT RUN CONSISTING OF A SINGLE SPACE (U+0020
	// SPACE)` -- two parts, and the space is the one every implementation
	// forgets.
	ok(same(parts(image, none), marker.MpImage(), marker.MpSpace()),
		"an image marker is not the image and a space")
	ok(marker.MkSpaceCp() == 32, "the space after an image is not U+0020")
	// §3.4: `the result of generating a counter representation of the
	// list-item counter value using the specified <counter-style>, PREFIXED
	// BY THE PREFIX of the <counter-style>, and FOLLOWED BY THE SUFFIX`.
	ok(same(parts(text, style), marker.MpPrefix(), marker.MpNumber(),
		marker.MpSuffix()),
		"a counter-style marker is not prefix, number and suffix")
	// `<string>: the element's marker string is the specified <string>` --
	// flat. No counter is read and neither affix applies, which is why
	// `list-style-type: "Note: "` draws exactly that.
	ok(same(parts(text, str), marker.MpLiteral()),
		"a string marker is not the string alone")
	ok(marker.MkAffixes(style) == 1, "a counter style takes no affixes")
	ok(marker.MkAffixes(str) == 0, "a string takes the affixes")
	ok(marker.MkAffixes(none) == 0, "`none` takes the affixes")
	// And the empty filling has no contents, which is the other half of the
	// fourth condition.
	ok(marker.MkPartCount(empty, none) == 0, "the empty marker has contents")
	ok(len(parts(empty, style)) == 0,
		"the empty marker has contents when a type is named")

	// ------------------------------------------- and a caller who said nothing
	//
	// NOT ONE OF §3.2'S CONDITIONS, and it is here because an engine that
	// asks a host for the fill needs a way for the host to say nothing: the
	// answer has to be what was right before the question existed, which is
	// that a list item keeps the marker box. `nome.boxtree`'s `pg-marker`
	// cell holds the fill PLUS ONE so an empty arena reads as this (D748).
	ok(marker.MkGenerates(marker.MkUnsaid()) == 1,
		"an unsaid fill takes the marker box away")
	ok(marker.MkPartCount(marker.MkUnsaid(), style) == 0,
		"an unsaid fill has contents")
	ok(marker.MkPartAt(marker.MkUnsaid(), style, 0) == -1,
		"an unsaid fill has a first part")
	ok(marker.MkUnsaid() < 0,
		"the unsaid fill could be confused with a condition")

	// -------------------------------------------------- and off both ends
	ok(marker.MkPartAt(text, style, -1) == -1, "a negative part is a part")
	ok(marker.MkPartAt(text, style, 3) == -1, "a fourth part is a part")
	ok(marker.MkPartAt(image, none, 2) == -1, "a third part is a part")
	ok(marker.MkPartAt(empty, none, 0) == -1, "the empty marker has a part")

	// ------------------------------------------------- the section's examples
	//
	// `p.note { display: list-item; counter-increment: note-counter }` with
	// `p.note::marker { content: "Note " counter(note-counter) ":" }` -- the
	// first example, and a list item that is not in a list.
	ok(marker.MkFill(item, has, hasnt, style) == content,
		"§3.2's note example does not read its own content")
	// `li { list-style-type: lower-roman }` -- the second, where the marker
	// is the counter in a style, with that style's suffix after it.
	ok(same(parts(marker.MkFill(item, hasnt, hasnt, style), style),
		marker.MpPrefix(), marker.MpNumber(), marker.MpSuffix()),
		"§3.2's lower-roman example is not a numbered marker")
	// `ul { list-style-type: "★" }` -- §3.4's, a marker that is a character
	// and takes no suffix at all.
	ok(same(parts(marker.MkFill(item, hasnt, hasnt, str), str),
		marker.MpLiteral()),
		"§3.4's star example is not one literal")
	// `ul { list-style-type: none }` -- §3.4's last, `suppresses the marker
	// entirely`.
	ok(marker.MkGenerates(marker.MkFill(item, hasnt, hasnt, none)) == 0,
		"§3.4's `none` example leaves a marker box")

	total := pass + fail
	fmt.Printf("  marker: %d of %d (%.1f%%)\n", pass, total,
		100*float64(pass)/float64(total))
	for _, s := range shown {
		fmt.Println(s)
	}
	if fail > 0 {
		os.Exit(1)
	}
}
