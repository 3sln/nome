// Where a page attribute's value comes from, and what the extract says.
//
// ISO 32000-1 §7.7.3. Two halves: a tree of nodes with attributes on it, walked
// for each of the seven keys §7.7.3.4's two fallbacks are about -- and the
// vendored extract read back, so the four inheritable keys and the three
// default links are asserted rather than trusted.
package main

import (
	"fmt"
	"os"
	"regexp"
	"strings"

	"nome/pdfpage"
	"nome/port"
)

// node pushes one row: a parent and the keys it carries an entry for.
func node(tree *port.Cells, parent int32, keys ...int32) int32 {
	row := pdfpage.PpCount(tree)
	bits := int32(0)
	for _, k := range keys {
		bits |= pdfpage.PpBit(k)
	}
	port.CellsPush(tree, parent)
	port.CellsPush(tree, bits)
	return row
}

func main() {
	repo := os.Args[1]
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

	res, media := pdfpage.PpResources(), pdfpage.PpMediaBox()
	crop, rotate := pdfpage.PpCropBox(), pdfpage.PpRotate()
	bleed, trim, art := pdfpage.PpBleedBox(), pdfpage.PpTrimBox(), pdfpage.PpArtBox()

	// ------------------------------------------- §7.7.3.4: up the tree
	//
	// A root with the required attributes, a middle node that overrides the
	// rotation, and three pages: one bare, one with its own media box, and one
	// under the root directly.
	tree := port.NewCells()
	root := node(tree, -1, res, media, rotate)
	mid := node(tree, root, rotate)
	bare := node(tree, mid)
	own := node(tree, mid, media)
	direct := node(tree, root)

	ok(pdfpage.PpSource(tree, bare, res) == root,
		"a bare page's resources do not come from the root")
	ok(pdfpage.PpSourceKey(tree, bare, res) == res,
		"and they are its Resources and not another key")
	ok(pdfpage.PpSource(tree, bare, rotate) == mid,
		"the NEAREST node wins, not the highest")
	ok(pdfpage.PpSource(tree, own, media) == own,
		"a page that carries the attribute is its own source")
	ok(pdfpage.PpSource(tree, direct, rotate) == root,
		"a page under the root skips the middle node")
	ok(pdfpage.PpSource(tree, direct, res) == root,
		"and still inherits the resources")

	// --------------------------------- and the default chain, which is not
	//
	// `CropBox`'s default is `the value of MediaBox`, so a tree with no crop
	// box anywhere answers the media box's node AND the media box's key.
	ok(pdfpage.PpSourceKey(tree, bare, crop) == media,
		"a missing CropBox does not fall back to the MediaBox")
	ok(pdfpage.PpSource(tree, bare, crop) == root,
		"and not to the node the MediaBox is on")
	ok(pdfpage.PpSourceKey(tree, own, crop) == media &&
		pdfpage.PpSource(tree, own, crop) == own,
		"a page with its own MediaBox supplies its own CropBox default")
	// AND THE CHAIN ALTERNATES: `BleedBox` is not inheritable, so it is looked
	// for on the page alone; its default `CropBox` is, so THAT step walks up.
	ok(pdfpage.PpSourceKey(tree, bare, bleed) == media,
		"a BleedBox falls through CropBox to MediaBox")
	ok(pdfpage.PpSourceKey(tree, bare, trim) == media, "and a TrimBox")
	ok(pdfpage.PpSourceKey(tree, bare, art) == media, "and an ArtBox")
	// A `BleedBox` ON A NODE ABOVE IS NOT INHERITED, which is the sentence the
	// whole alternation comes from: the page's own answer is the default chain
	// and not the ancestor's entry.
	{
		t2 := port.NewCells()
		r2 := node(t2, -1, media, bleed)
		p2 := node(t2, r2)
		ok(pdfpage.PpSource(t2, r2, bleed) == r2,
			"a node's own BleedBox is its own")
		ok(pdfpage.PpSourceKey(t2, p2, bleed) == media,
			"but a child does NOT inherit it -- it takes the default chain")
		ok(pdfpage.PpNearest(t2, p2, bleed) == -1,
			"and the walk for a non-inheritable key stops at the node")
	}
	// A required attribute nothing supplies is a malformed file, and an
	// optional one falling through is ordinary.
	{
		t3 := port.NewCells()
		r3 := node(t3, -1)
		p3 := node(t3, r3)
		ok(pdfpage.PpMissing(t3, p3, media) == 1,
			"a page with no MediaBox anywhere is not reported")
		ok(pdfpage.PpMissing(t3, p3, res) == 1, "nor a missing Resources")
		ok(pdfpage.PpMissing(t3, p3, rotate) == 0,
			"while a missing Rotate is ordinary")
		ok(pdfpage.PpMissing(t3, p3, bleed) == 0, "and a missing BleedBox")
		ok(pdfpage.PpSourceKey(t3, p3, rotate) == -1,
			"and its chain answers nothing rather than a key")
	}

	// ------------------------------------------- Table 29's /Count
	//
	// `The number of LEAF NODES (page objects) that are descendants of this
	// node` -- not a count of children, which a flat tree cannot tell apart.
	ok(pdfpage.PpLeaves(tree, root) == 3,
		"the root of a five-node tree does not have three leaves")
	ok(pdfpage.PpLeaves(tree, mid) == 2, "the middle node has two")
	ok(pdfpage.PpLeaves(tree, bare) == 1, "and a leaf has itself")
	ok(pdfpage.PpIsLeaf(tree, mid) == 0 && pdfpage.PpIsLeaf(tree, bare) == 1,
		"a node with children is not a leaf")
	// AND THE TWO NUMBERS PART AT THE SECOND LEVEL: the root has two children
	// and three descendant leaves, which is the whole of why /Count is not a
	// child count.
	{
		kids := 0
		for i := int32(0); i < pdfpage.PpCount(tree); i++ {
			if pdfpage.PpParent(tree, i) == root {
				kids++
			}
		}
		ok(kids == 2 && pdfpage.PpLeaves(tree, root) == 3,
			"the root's children and its leaves are the same number")
	}
	// §7.7.3.2: `Parent ... prohibited in the root node`.
	ok(pdfpage.PpParent(tree, root) == -1, "the root has a parent")
	ok(pdfpage.PpParent(tree, 99) == -1, "a node past the end has one")

	// ------------------------------- and what the vendored extract says
	//
	// Table 30 marks four attributes inheritable and gives three of the boxes
	// a default that is another entry. Both are transcribed in
	// `nome.pdfpage`; this is where the transcription is checked.
	raw, err := os.ReadFile(repo + "/test/pdf/iso32000-extract.txt")
	if err != nil {
		fmt.Printf("  FAIL the extract is missing: %v\n", err)
		os.Exit(1)
	}
	text := string(raw)
	from := strings.Index(text, "Table 30 –  Entries in a page object")
	to := strings.Index(text, "7.7.3.4 Inheritance of Page Attributes")
	if from < 0 || to < 0 || to < from {
		fmt.Println("  FAIL the extract no longer holds Table 30")
		os.Exit(1)
	}
	table := text[from:to]
	inh := regexp.MustCompile(`(?m)^([A-Z][A-Za-z]+) +[a-z]+ +\((Required|Optional); inheritable\)`)
	found := map[string]bool{}
	for _, m := range inh.FindAllStringSubmatch(table, -1) {
		found[m[1]] = true
	}
	want := map[string]int32{"Resources": res, "MediaBox": media,
		"CropBox": crop, "Rotate": rotate}
	ok(len(found) == len(want),
		fmt.Sprintf("Table 30 marks %d attributes inheritable, not %d",
			len(found), len(want)))
	for name, key := range want {
		ok(found[name], "Table 30 no longer marks "+name+" inheritable")
		ok(pdfpage.PpInherits(key) == 1, name+" is not inheritable here")
	}
	// AND NOTHING ELSE IS. Every other key this module knows answers 0, which
	// is Table 30's last sentence: `Attributes that are not explicitly
	// identified in the table as inheritable shall not be inherited`.
	for _, k := range []int32{bleed, trim, art} {
		ok(pdfpage.PpInherits(k) == 0, "a box that is not inheritable is")
	}
	// The default links, read the same way. The extract breaks words across
	// line ends, so the needle is matched with the spaces squeezed out.
	squeezed := strings.Join(strings.Fields(table), "")
	for _, c := range []struct {
		of   int32
		to   int32
		says string
	}{
		{crop, media, "CropBox"},
		{bleed, crop, "BleedBox"},
		{trim, crop, "TrimBox"},
		{art, crop, "ArtBox"},
	} {
		target := "MediaBox"
		if c.to == crop {
			target = "CropBox"
		}
		ok(strings.Contains(squeezed, "Defaultvalue:thevalueof"+target),
			"the extract no longer gives a default of "+target)
		ok(pdfpage.PpDefaultsTo(c.of) == c.to,
			c.says+" does not default to "+target)
	}
	// AND `Rotate`'s DEFAULT IS A NUMBER, not a key -- `Default value: 0`.
	ok(strings.Contains(squeezed, "Defaultvalue:0"),
		"the extract no longer gives Rotate a default of 0")
	ok(pdfpage.PpDefaultsTo(rotate) == -1, "Rotate defaults to a key")
	ok(pdfpage.PpDefaultsTo(res) == -1, "Resources defaults to a key")

	total := pass + fail
	fmt.Printf("  pdfpage: %d of %d (%.1f%%)\n", pass, total,
		100*float64(pass)/float64(total))
	for _, s := range shown {
		fmt.Println(s)
	}
	if fail > 0 {
		os.Exit(1)
	}
}
