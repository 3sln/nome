package com._3sln.nome;

/**
 * What a medium makes of a `Document` -- SPEC 8's second value, SPEC 2.2's stage 2.
 *
 * IT HOLDS THE STATE THE LOOP SETTLED ON, which is SPEC 2.2.1's vector: the page of
 * every box in box order, -1 for a box that produced no fragment.
 */
public final class Projection {
    private final Port.Cells svg=Port.newCells();
    private final Port.Cells state;
    private final int boxes;
    private final int pages;
    private final int rounds;
    private final boolean settled;
    private final Port.Cells frags;
    /// The fragments, for the container measure (D1323).
    Port.Cells fragsCells() { return frags; }
    private final Port.Cells placed;
    private final Port.Cells windows;
    private final int mode;
    private final Port.Cells texts;
    private final Port.Cells runs;
    private final Port.Cells uni;
    private final int inlineSize;
    private final int firstRoom;
    private final int nextRoom;
    private final Port.Cells geo;
    /** The geometry arena, for emission's picture keys (CD29). */
    Port.Cells geoCells() { return geo; }
    private final int prog;
    Medium medium;

    Projection(Port.Cells state, int boxes, int pages, int rounds,
               boolean settled, Port.Cells frags, Port.Cells placed,
               Port.Cells windows, int mode, Port.Cells texts, Port.Cells runs,
               Port.Cells uni, int inlineSize, int firstRoom,
               int nextRoom, Port.Cells geo, int prog) {
        this.state = state;
        this.boxes = boxes;
        this.pages = pages;
        this.rounds = rounds;
        this.settled = settled;
        this.frags = frags;
        this.placed = placed;
        this.windows = windows;
        this.mode = mode;
        this.texts = texts;
        this.runs = runs;
        this.uni = uni;
        this.inlineSize = inlineSize;
        this.firstRoom = firstRoom;
        this.nextRoom = nextRoom;
        this.geo = geo;
        this.prog = prog;
    }

    /** One cell of a page's geometry row: the first page's, else a left or a
     * right page's by §3.3's parity. */
    private int pageGeo(int page, int field) {
        return Emitloop.epPageGeo(geo, prog, page, field);
    }

    /** A page's page box -- its `/MediaBox` -- and where its area sits in it. */
    public int boxWidth(int page) { return pageGeo(page, Pagectx.pcxGeoBoxWidth()); }
    public int boxHeight(int page) { return pageGeo(page, Pagectx.pcxGeoBoxHeight()); }
    public int areaLeft(int page) { return pageGeo(page, Pagectx.pcxGeoAreaLeft()); }
    public int areaTop(int page) { return pageGeo(page, Pagectx.pcxGeoAreaTop()); }

    /** An accepted page's logical inline size in LayoutUnits. */
    public int pageWidth(int page) { return Emitloop.epPageInline(geo,prog,page,mode,inlineSize); }

    /** The TEXT stage's glyph-and-character pairs. */
    Port.Cells uniPairs() { return uni; }
    Port.Cells placedArena() { return placed; }
    Port.Cells windowsArena() { return windows; }

    /** A page's block room. THE FIRST PAGE MAY DIFFER FROM THE REST. */
    public int pageHeight(int page) {
        return Emitloop.epPageRoom(geo,prog,page,mode,firstRoom,nextRoom);
    }

    public int boxes() { return boxes; }
    public int pages() { return pages; }
    /// The missing-glyph warning (D1299): how many distinct characters no
    /// face could draw, each drawn as a visible `.notdef` (css-fonts-4's last
    /// resort). Nought when every character had a face; at most 256 are
    /// counted. The Go host's `MissingGlyphs` has the rest.
    int missing;
    String missingText = "";
    /// The same characters as a pack request reads them (D1473).
    String missingWants = "";
    public int missingGlyphs() { return missing; }
    /// The same warning in words: each character or run and the
    /// `font-family` list its elements tried. "" when none.
    public String missingGlyphText() { return missingText; }
    String missingHyphenation = "";
    /// The missing-dictionary warning (B15): the `lang` tags whose text asks
    /// `hyphens: auto` and that no registered or built-in dictionary answers,
    /// e.g. `pl, cy`; that text breaks only where the document says. "" when
    /// none. nome never fetches a dictionary.
    public String missingHyphenation() { return missingHyphenation; }
    String missingSegmentation = "";
    /// The missing-word-list warning (B14/B15): the languages whose script
    /// the text has a run of -- `lo` Lao, `km` Khmer, `my` Myanmar -- that no
    /// registered segmentation dictionary answers, e.g. `lo, km`, in the
    /// order the text first has them; that text breaks only where UAX #14 or
    /// `overflow-wrap` lets it. Thai's is built in. "" when none.
    public String missingSegmentation() { return missingSegmentation; }
    String princeCompat = "";
    /// The Prince compatibility warning (B26, SPEC 12.4): with the
    /// `prince-compat` setting on, each Prince name the document's sheets use
    /// that nome does not map exactly -- one that differs, is refused (SPEC
    /// 12.3) or is unsupported -- once, in the order first met, a line each:
    /// the name, its class, nome's nearest name and the mapping table's note
    /// (docs/prince-compat.md). "" when none, and always with it off.
    public String princeCompat() { return princeCompat; }
    /** TWO IS THE FLOOR: settling is a cycle of length one. */
    int rounds() { return rounds; }
    /** Whether it settled rather than cycled -- ambiguous, not runaway. */
    public boolean settled() { return settled; }

    /**
     * One page's backgrounds as `nome.displaylist`'s tape, in paint order, and
     * how many commands it wrote.
     *
     * THIS IS THE JOIN SPEC 2.3 CALLS `the backend contract`: `paOrder` says what
     * is painted first and knows nothing about pages, `rdPlacements` says where
     * every fragment landed and knows nothing about what is painted first, and
     * the cascade says what colour -- which no kin module may ask (D208), so the
     * host brings it.
     *
     * IT IS BACKGROUNDS AND NOT YET EVERYTHING, which `nome.dlbuild` states:
     * borders are P5.8's, glyph runs need the shaped buffer the TEXT stage holds,
     * and images need the resource ids.
     */
    int displayList(Engine e, Document d, int page,
                           Port.Cells tape) {
        return displayListWith(paintInputs(e, d, 0), page, tape);
    }

    /**
     * What every page's display list reads and no page changes: the paint
     * order, the background, border, radius, image and lattice arenas, and
     * `dbIndex`'s lists over them (D1060). They are the WHOLE DOCUMENT's, so
     * building them once a page made emission O(pages x boxes) -- `emit` builds
     * them once and hands them to every page.
     */
    static final class PaintInputs {
        Port.Cells steps, colours, borders, radii, images, lattice, index, tags, plan;
        /** How many background pictures the document's boxes have (B23). */
        int bgCount;
    }

    PaintInputs paintInputs(Engine e, Document d, int filePages) {
        PaintInputs in = new PaintInputs();
        in.steps = Port.newCells(); in.colours = Port.newCells();
        in.borders = Port.newCells(); in.radii = Port.newCells();
        in.images = Port.newCells(); in.lattice = Port.newCells();
        in.index = Port.newCells(); in.tags = Port.newCells(); in.plan = Port.newCells();
        in.bgCount = d.paintInputs(e, frags, placed, texts, in.steps, in.colours, in.borders, in.radii,
            in.images, in.lattice, in.index, in.tags, geo, mode, medium, filePages, in.plan);
        return in;
    }

    /** Every page's content stream, and off the same tapes the alphas and
     * each face's glyphs: {@code epPages} (HK.4, D1074). */
    int emitFile(PaintInputs in, byte[][] pictures, int bgBase, byte[][] faces,
            Port.Cells boxes, Port.Cells nodes, Port.Cells attrs, Port.Cells text,
            byte[] t, Port.Cells rows, byte[] baseurl, Port.Cells links, Port.Cells out, Port.Cells sourceBudget, Port.Cells preferences, Port.Cells job,
            Port.Cells kids, Port.Cells pgen, Port.Cells gcx, Port.Cells sizes, Port.Cells lens, Engine.GenWindow win) {
        // D1884: a window writes into its held file's prefix, which kin keeps
        // after a window that is not the last when the file is held; the last
        // window's `efSinkRest` drains it. The caller's `out` stays empty.
        if (win == null) win = new Engine.GenWindow(); else out = win.held;
        Port.Cells rasterBudget=Port.newCells();Limits.lkBudgetCopy(sourceBudget,rasterBudget);
        return Emitfile.efStep(in.steps, in.colours, in.borders, in.radii,
            in.images, in.lattice, in.index, placed, windows, frags, texts, runs,
            mode, geo, prog, pages, pictures, svg, bgBase, faces, uni, boxes, nodes, attrs, text,
            t, rows, baseurl, links, in.tags, out, rasterBudget, preferences, job, kids, pgen, gcx, state, in.plan, sizes, lens,
            win.st, win.index, win.sizes, win.sheets, win.xref, win.pics, win.seen, win.pairs, win.map,
            win.carry, win.marks, win.mbytes, win.hs, win.links, win.lbytes, win.plain,
            win.fwd, win.fids);
    }

    /// The glyph pairs the projection's text pass wrote (EW5's plain-glyph
    /// verdict, D1898).
    Port.Cells uniCells() { return uni; }

    void prepareSVG(Engine e,Document d) {
        PaintInputs paint=paintInputs(e,d,0); Port.Cells keys=Port.newCells(); byte[][] pictures=d.emissionPictures(e,keys,geo); Port.Cells fspan=Port.newCells(); byte[] fdesc=d.faceTable(fspan);
        Emitfile.efSvgProject(paint.steps,paint.colours,paint.borders,paint.radii,
            paint.images,paint.lattice,paint.index,placed,windows,frags,texts,runs,mode,geo,pages,pictures,Emitfile.efBgBase(keys),paint.tags,d.faceBlobs(),fdesc,fspan,uni,d.profileTable(),svg);
    }

    /** One page's display list over inputs built once. */
    int displayListWith(PaintInputs in, int page, Port.Cells tape) {
        // TWO SCRATCH ARENAS AND NOT ONE, because a band is built in two steps:
        // the quadrilateral `bdSide` answers, and the path that carries a ring
        // count ahead of it. Cells only push.
        Port.Cells path = Port.newCells();
        Port.Cells quad = Port.newCells();
        int n = Emitloop.epTaggedPageTape(in.steps, placed, windows, frags, in.colours,
            in.borders, in.radii, texts, runs, in.images, in.lattice, page, mode,
            path, quad, tape, in.index, geo, in.tags);
        // B23: and the page's own background images, numbered after the
        // document's background pictures as emission numbers them.
        return n + Emitloop.epPageBgImages(geo, page, tape, in.bgCount);
    }

    /** The page a box's first fragment landed on, or -1 (SPEC 2.2.1). */
    public int pageOf(int b) {
        if (b < 0 || b >= boxes) {
            return -1;
        }
        return Port.cellsAt(state, b);
    }
}
