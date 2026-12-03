package nome;

/**
 * What a medium makes of a `Document` -- SPEC 8's second value, SPEC 2.2's stage 2.
 *
 * IT HOLDS THE STATE THE LOOP SETTLED ON, which is SPEC 2.2.1's vector: the page of
 * every box in box order, -1 for a box that produced no fragment.
 */
public final class Projection {
    private final nome.Port.Cells svg=nome.Port.newCells();
    private final nome.Port.Cells state;
    private final int boxes;
    private final int pages;
    private final int rounds;
    private final boolean settled;
    private final nome.Port.Cells frags;
    /// The fragments, for the container measure (D1323).
    nome.Port.Cells fragsCells() { return frags; }
    private final nome.Port.Cells placed;
    private final nome.Port.Cells windows;
    private final int mode;
    private final nome.Port.Cells texts;
    private final nome.Port.Cells runs;
    private final nome.Port.Cells uni;
    private final int inlineSize;
    private final int firstRoom;
    private final int nextRoom;
    private final nome.Port.Cells geo;
    /** The geometry arena, for emission's picture keys (CD29). */
    nome.Port.Cells geoCells() { return geo; }
    private final int prog;
    nome.Medium medium;

    Projection(nome.Port.Cells state, int boxes, int pages, int rounds,
               boolean settled, nome.Port.Cells frags, nome.Port.Cells placed,
               nome.Port.Cells windows, int mode, nome.Port.Cells texts, nome.Port.Cells runs,
               nome.Port.Cells uni, int inlineSize, int firstRoom,
               int nextRoom, nome.Port.Cells geo, int prog) {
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
        return nome.Emitloop.epPageGeo(geo, prog, page, field);
    }

    /** A page's page box -- its `/MediaBox` -- and where its area sits in it. */
    public int boxWidth(int page) { return pageGeo(page, nome.Pagectx.pcxGeoBoxWidth()); }
    public int boxHeight(int page) { return pageGeo(page, nome.Pagectx.pcxGeoBoxHeight()); }
    public int areaLeft(int page) { return pageGeo(page, nome.Pagectx.pcxGeoAreaLeft()); }
    public int areaTop(int page) { return pageGeo(page, nome.Pagectx.pcxGeoAreaTop()); }

    /** An accepted page's logical inline size in LayoutUnits. */
    public int pageWidth(int page) { return nome.Emitloop.epPageInline(geo,prog,page,mode,inlineSize); }

    /** The TEXT stage's glyph-and-character pairs. */
    public nome.Port.Cells uniPairs() { return uni; }
    nome.Port.Cells placedArena() { return placed; }
    nome.Port.Cells windowsArena() { return windows; }

    /** A page's block room. THE FIRST PAGE MAY DIFFER FROM THE REST. */
    public int pageHeight(int page) {
        return nome.Emitloop.epPageRoom(geo,prog,page,mode,firstRoom,nextRoom);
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
    public int rounds() { return rounds; }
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
    public int displayList(nome.Engine e, nome.Document d, int page,
                           nome.Port.Cells tape) {
        return displayListWith(paintInputs(e, d), page, tape);
    }

    /**
     * What every page's display list reads and no page changes: the paint
     * order, the background, border, radius, image and lattice arenas, and
     * `dbIndex`'s lists over them (D1060). They are the WHOLE DOCUMENT's, so
     * building them once a page made emission O(pages x boxes) -- `emit` builds
     * them once and hands them to every page.
     */
    static final class PaintInputs {
        nome.Port.Cells steps, colours, borders, radii, images, lattice, index, tags;
        /** How many background pictures the document's boxes have (B23). */
        int bgCount;
    }

    PaintInputs paintInputs(nome.Engine e, nome.Document d) {
        PaintInputs in = new PaintInputs();
        in.steps = nome.Port.newCells(); in.colours = nome.Port.newCells();
        in.borders = nome.Port.newCells(); in.radii = nome.Port.newCells();
        in.images = nome.Port.newCells(); in.lattice = nome.Port.newCells();
        in.index = nome.Port.newCells(); in.tags = nome.Port.newCells();
        in.bgCount = d.paintInputs(e, frags, placed, texts, in.steps, in.colours, in.borders, in.radii,
            in.images, in.lattice, in.index, in.tags, geo, mode, medium);
        return in;
    }

    /** Every page's content stream, and off the same tapes the alphas and
     * each face's glyphs: {@code epPages} (HK.4, D1074). */
    int emitFile(PaintInputs in, byte[][] pictures, int bgBase, byte[][] faces,
            nome.Port.Cells boxes, nome.Port.Cells nodes, nome.Port.Cells attrs, nome.Port.Cells text,
            byte[] t, nome.Port.Cells rows, byte[] baseurl, nome.Port.Cells links, nome.Port.Cells out, nome.Port.Cells sourceBudget, nome.Port.Cells preferences, nome.Port.Cells job,
            nome.Port.Cells kids, nome.Port.Cells pgen, nome.Port.Cells gcx) {
        nome.Port.Cells rasterBudget=nome.Port.newCells();nome.Limits.lkBudgetCopy(sourceBudget,rasterBudget);
        return nome.Emitfile.efEmitJob(in.steps, in.colours, in.borders, in.radii,
            in.images, in.lattice, in.index, placed, windows, frags, texts, runs,
            mode, geo, prog, pages, pictures, svg, bgBase, faces, uni, boxes, nodes, attrs, text,
            t, rows, baseurl, links, in.tags, out, rasterBudget, preferences, job, kids, pgen, gcx, state);
    }

    void prepareSVG(nome.Engine e,nome.Document d) {
        PaintInputs paint=paintInputs(e,d); nome.Port.Cells keys=nome.Port.newCells(); byte[][] pictures=d.emissionPictures(e,keys,geo); nome.Port.Cells fspan=nome.Port.newCells(); byte[] fdesc=d.faceTable(fspan);
        nome.Emitfile.efSvgProject(paint.steps,paint.colours,paint.borders,paint.radii,
            paint.images,paint.lattice,paint.index,placed,windows,frags,texts,runs,mode,geo,pages,pictures,nome.Emitfile.efBgBase(keys),paint.tags,d.faceBlobs(),fdesc,fspan,uni,d.profileTable(),svg);
    }

    /** One page's display list over inputs built once. */
    int displayListWith(PaintInputs in, int page, nome.Port.Cells tape) {
        // TWO SCRATCH ARENAS AND NOT ONE, because a band is built in two steps:
        // the quadrilateral `bdSide` answers, and the path that carries a ring
        // count ahead of it. Cells only push.
        nome.Port.Cells path = nome.Port.newCells();
        nome.Port.Cells quad = nome.Port.newCells();
        int n = nome.Emitloop.epTaggedPageTape(in.steps, placed, windows, frags, in.colours,
            in.borders, in.radii, texts, runs, in.images, in.lattice, page, mode,
            path, quad, tape, in.index, geo, in.tags);
        // B23: and the page's own background images, numbered after the
        // document's background pictures as emission numbers them.
        return n + nome.Emitloop.epPageBgImages(geo, page, tape, in.bgCount);
    }

    /** The page a box's first fragment landed on, or -1 (SPEC 2.2.1). */
    public int pageOf(int b) {
        if (b < 0 || b >= boxes) {
            return -1;
        }
        return nome.Port.cellsAt(state, b);
    }
}
