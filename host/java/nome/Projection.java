package nome;

/**
 * What a medium makes of a `Document` -- SPEC 8's second value, SPEC 2.2's stage 2.
 *
 * IT HOLDS THE STATE THE LOOP SETTLED ON, which is SPEC 2.2.1's vector: the page of
 * every box in box order, -1 for a box that produced no fragment.
 */
public final class Projection {
    private final nome.Port.Cells state;
    private final int boxes;
    private final int pages;
    private final int rounds;
    private final boolean settled;
    /**
     * AND THE GEOMETRY, because SPEC 8 says `emit(projection)` and a projection
     * that could not answer where a fragment landed could not be emitted from.
     * The state vector is what two ROUNDS are compared on; this is what a BACKEND
     * needs, and the two are different questions about one answer.
     *
     * IT IS THE LAST ROUND'S AND THE STATE IS THE WINNER'S, which today is the
     * same round: `rdBreak` is a pure function of inputs that do not change
     * between rounds.
     */
    private final nome.Port.Cells frags;
    private final nome.Port.Cells placed;
    /** AND EACH PLACEMENT'S LINE WINDOW (D987), `rdLineWindows`. */
    private final nome.Port.Cells windows;
    private final int mode;
    /** AND THE TEXT, which is the TEXT stage's output rather than a round's. */
    private final nome.Port.Cells texts;
    private final nome.Port.Cells runs;
    /** AND WHAT EVERY GLYPH STANDS FOR, for the font's ToUnicode CMap. */
    private final nome.Port.Cells uni;
    /** AND THE MEDIUM'S GEOMETRY: a page's `/MediaBox` is its size, and SPEC 8's
     * `emit(projection) -> bytes` takes no medium. */
    private final int inlineSize;
    private final int firstRoom;
    private final int nextRoom;
    /** AND THE PAGE BOX AROUND THAT AREA (D959): three geometry rows, and the
     * progression that says which a page number reads. */
    private final nome.Port.Cells geo;
    private final int prog;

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
        int row = 0;
        if (page > 0) {
            row = nome.Round.rdPageLeft(page, prog) == 1 ? 1 : 2;
        }
        return nome.Port.cellsAt(geo, row * nome.Pagectx.pcxGeoStride() + field);
    }

    /** A page's page box -- its `/MediaBox` -- and where its area sits in it. */
    public int boxWidth(int page) { return pageGeo(page, nome.Pagectx.pcxGeoBoxWidth()); }
    public int boxHeight(int page) { return pageGeo(page, nome.Pagectx.pcxGeoBoxHeight()); }
    public int areaLeft(int page) { return pageGeo(page, nome.Pagectx.pcxGeoAreaLeft()); }
    public int areaTop(int page) { return pageGeo(page, nome.Pagectx.pcxGeoAreaTop()); }

    /** The height a page's y is flipped against: the box's less the top margin. */
    int flip(int page) { return boxHeight(page) - areaTop(page); }

    /** A page's inline size in LayoutUnits. ONE NUMBER FOR EVERY PAGE, because a
     * medium has one available inline size -- the FIRST page's area (D959). */
    public int pageWidth(int page) { return inlineSize; }

    /** The TEXT stage's glyph-and-character pairs. */
    public nome.Port.Cells uniPairs() { return uni; }
    nome.Port.Cells placedArena() { return placed; }
    nome.Port.Cells windowsArena() { return windows; }

    /** A page's block room. THE FIRST PAGE MAY DIFFER FROM THE REST. */
    public int pageHeight(int page) {
        return page == 0 ? firstRoom : nextRoom;
    }

    public int boxes() { return boxes; }
    public int pages() { return pages; }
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
    }

    PaintInputs paintInputs(nome.Engine e, nome.Document d) {
        PaintInputs in = new PaintInputs();
        in.steps = nome.Port.newCells(); in.colours = nome.Port.newCells();
        in.borders = nome.Port.newCells(); in.radii = nome.Port.newCells();
        in.images = nome.Port.newCells(); in.lattice = nome.Port.newCells();
        in.index = nome.Port.newCells(); in.tags = nome.Port.newCells();
        d.paintInputs(e, placed, texts, in.steps, in.colours, in.borders, in.radii,
            in.images, in.lattice, in.index, in.tags);
        return in;
    }

    /** Every page's content stream, and off the same tapes the alphas and
     * each face's glyphs: {@code epPages} (HK.4, D1074). */
    int emitPages(PaintInputs in, nome.Port.Cells imgrows, int bgBase, byte[][] faces,
            nome.Port.Cells streams, nome.Port.Cells index, nome.Port.Cells sizes,
            nome.Port.Cells patterns, nome.Port.Cells gforms, nome.Port.Cells gbytes,
            nome.Port.Cells alphas, nome.Port.Cells keeps, nome.Port.Cells kspan) {
        return nome.Emitloop.epPages(in.steps, in.colours, in.borders, in.radii,
            in.images, in.lattice, in.index, placed, windows, frags, texts, runs,
            mode, geo, prog, pages, imgrows, bgBase, faces, streams, index, sizes,
            patterns, gforms, gbytes, alphas, keeps, kspan, in.tags);
    }

    /** One page's display list over inputs built once. */
    int displayListWith(PaintInputs in, int page, nome.Port.Cells tape) {
        // TWO SCRATCH ARENAS AND NOT ONE, because a band is built in two steps:
        // the quadrilateral `bdSide` answers, and the path that carries a ring
        // count ahead of it. Cells only push.
        nome.Port.Cells path = nome.Port.newCells();
        nome.Port.Cells quad = nome.Port.newCells();
        return nome.Emitloop.epTaggedPageTape(in.steps, placed, windows, frags, in.colours,
            in.borders, in.radii, texts, runs, in.images, in.lattice, page, mode,
            path, quad, tape, in.index, geo, in.tags);
    }

    /** The page a box's first fragment landed on, or -1 (SPEC 2.2.1). */
    public int pageOf(int b) {
        if (b < 0 || b >= boxes) {
            return -1;
        }
        return nome.Port.cellsAt(state, b);
    }
}
