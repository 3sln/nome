namespace nome {

/// <summary>What a medium makes of a `Document` -- SPEC 8's second value, SPEC
/// 2.2's stage 2.</summary>
///
/// IT HOLDS THE STATE THE LOOP SETTLED ON, which is SPEC 2.2.1's vector: the page
/// of every box in box order, -1 for a box that produced no fragment.
public sealed class Projection {
    private readonly nome.Port.Cells svg=nome.Port.NewCells();
    private readonly nome.Port.Cells state;
    private readonly int boxes;
    private readonly int pages;
    private readonly int rounds;
    private readonly bool settled;
    private readonly nome.Port.Cells frags;
    // The fragments, for the container measure (D1323).
    internal nome.Port.Cells FragsCells() { return frags; }
    private readonly nome.Port.Cells placed;
    private readonly nome.Port.Cells windows;
    private readonly int mode;
    private readonly nome.Port.Cells texts;
    private readonly nome.Port.Cells runs;
    private readonly nome.Port.Cells uni;
    private readonly int inlineSize;
    private readonly int firstRoom;
    private readonly int nextRoom;
    private readonly nome.Port.Cells geo;
    /// <summary>The geometry arena, for emission's picture keys (CD29).</summary>
    internal nome.Port.Cells GeoCells() { return geo; }
    private readonly int prog;
    internal nome.Medium Medium;


    internal Projection(nome.Port.Cells state, int boxes, int pages, int rounds,
                        bool settled, nome.Port.Cells frags,
                        nome.Port.Cells placed, nome.Port.Cells windows,
                        int mode,
                        nome.Port.Cells texts, nome.Port.Cells runs,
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

    /// One cell of a page's geometry row: the first page's, else a left or a
    /// right page's by §3.3's parity.
    private int PageGeo(int page, int field) {
        return nome.Emitloop.EpPageGeo(geo, prog, page, field);
    }

    /// <summary>A page's page box -- its `/MediaBox` -- and where its area sits
    /// in it.</summary>
    public int BoxWidth(int page) { return PageGeo(page, nome.Pagectx.PcxGeoBoxWidth()); }
    public int BoxHeight(int page) { return PageGeo(page, nome.Pagectx.PcxGeoBoxHeight()); }
    public int AreaLeft(int page) { return PageGeo(page, nome.Pagectx.PcxGeoAreaLeft()); }
    public int AreaTop(int page) { return PageGeo(page, nome.Pagectx.PcxGeoAreaTop()); }

    /// <summary>An accepted page's logical inline size in LayoutUnits.</summary>
    public int PageWidth(int page) { return nome.Emitloop.EpPageInline(geo,prog,page,mode,inlineSize); }

    /// <summary>The TEXT stage's glyph-and-character pairs.</summary>
    public nome.Port.Cells UniPairs() { return uni; }
    internal nome.Port.Cells PlacedArena() { return placed; }
    internal nome.Port.Cells WindowsArena() { return windows; }

    /// <summary>A page's block room. THE FIRST PAGE MAY DIFFER FROM THE
    /// REST.</summary>
    public int PageHeight(int page) {
        return nome.Emitloop.EpPageRoom(geo,prog,page,mode,firstRoom,nextRoom);
    }

    public int Boxes() { return boxes; }
    public int Pages() { return pages; }
    // The missing-glyph warning (D1299): how many distinct characters no
    // face could draw, each drawn as a visible `.notdef` (css-fonts-4's last
    // resort). Nought when every character had a face; at most 256 are
    // counted. The Go host's `MissingGlyphs` has the rest.
    internal int Missing;
    internal string MissingText = "";
    // The same characters as a pack request reads them (D1473).
    internal string MissingWants = "";
    public int MissingGlyphs() { return Missing; }
    // The same warning in words: each character or run and the
    // `font-family` list its elements tried. "" when none.
    public string MissingGlyphText() { return MissingText; }
    internal string MissingHyphenationText = "";
    // The missing-dictionary warning (B15): the `lang` tags whose text asks
    // `hyphens: auto` and that no registered or built-in dictionary answers,
    // e.g. `pl, cy`; that text breaks only where the document says. "" when
    // none. nome never fetches a dictionary.
    public string MissingHyphenation() { return MissingHyphenationText; }
    internal string MissingSegmentationText = "";
    // The missing-word-list warning (B14/B15): the languages whose script the
    // text has a run of -- `lo` Lao, `km` Khmer, `my` Myanmar -- that no
    // registered segmentation dictionary answers, e.g. `lo, km`, in the order
    // the text first has them; that text breaks only where UAX #14 or
    // `overflow-wrap` lets it. Thai's is built in. "" when none.
    public string MissingSegmentation() { return MissingSegmentationText; }
    internal string PrinceCompatText = "";
    // The Prince compatibility warning (B26, SPEC 12.4): with the
    // `prince-compat` setting on, each Prince name the document's sheets use
    // that nome does not map exactly -- one that differs, is refused (SPEC
    // 12.3) or is unsupported -- once, in the order first met, a line each:
    // the name, its class, nome's nearest name and the mapping table's note
    // (docs/prince-compat.md). "" when none, and always with it off.
    public string PrinceCompat() { return PrinceCompatText; }
    /// TWO IS THE FLOOR: settling is a cycle of length one.
    public int Rounds() { return rounds; }
    /// Whether it settled rather than cycled -- ambiguous, not runaway.
    public bool Settled() { return settled; }

    /// <summary>One page's backgrounds as `nome.displaylist`'s tape, in paint
    /// order, and how many commands it wrote.</summary>
    ///
    /// THIS IS THE JOIN SPEC 2.3 CALLS `the backend contract`: `PaOrder` says
    /// what is painted first and knows nothing about pages, `RdPlacements` says
    /// where every fragment landed and knows nothing about what is painted
    /// first, and the cascade says what colour -- which no kin module may ask
    /// (D208), so the host brings it.
    ///
    /// IT IS BACKGROUNDS AND NOT YET EVERYTHING, which `nome.dlbuild` states:
    /// borders are P5.8's, glyph runs need the shaped buffer the TEXT stage
    /// holds, and images need the resource ids.
    public int DisplayList(nome.Engine e, nome.Document d, int page,
                           nome.Port.Cells tape) {
        return DisplayListWith(PaintInputsOf(e, d), page, tape);
    }

    /// What every page's display list reads and no page changes: the paint
    /// order, the background, border, radius, image and lattice arenas, and
    /// `DbIndex`'s lists over them (D1060). They are the WHOLE DOCUMENT's, so
    /// building them once a page made emission O(pages x boxes) -- `Emit`
    /// builds them once and hands them to every page.
    internal sealed class PaintInputs {
        internal nome.Port.Cells Steps, Colours, Borders, Radii, Images, Lattice, Index, Tags;
        /// <summary>How many background pictures the document's boxes have (B23).</summary>
        internal int BgCount;
    }

    internal PaintInputs PaintInputsOf(nome.Engine e, nome.Document d) {
        var pin = new PaintInputs {
            Steps = nome.Port.NewCells(), Colours = nome.Port.NewCells(),
            Borders = nome.Port.NewCells(), Radii = nome.Port.NewCells(),
            Images = nome.Port.NewCells(), Lattice = nome.Port.NewCells(),
            Index = nome.Port.NewCells(), Tags = nome.Port.NewCells(),
        };
        pin.BgCount = d.PaintInputs(e, frags, placed, texts, pin.Steps, pin.Colours, pin.Borders,
            pin.Radii, pin.Images, pin.Lattice, pin.Index, pin.Tags, geo, mode, Medium);
        return pin;
    }

    /// <summary>Every page's content stream, and off the same tapes the alphas
    /// and each face's glyphs: `EpPages` (HK.4, D1074).</summary>
    internal int EmitFile(PaintInputs pin, byte[][] pictures, int bgBase, byte[][] faces,
            nome.Port.Cells boxes, nome.Port.Cells nodes, nome.Port.Cells attrs, nome.Port.Cells text,
            byte[] t, nome.Port.Cells rows, byte[] baseurl, nome.Port.Cells links, nome.Port.Cells output, nome.Port.Cells sourceBudget, nome.Port.Cells preferences, nome.Port.Cells job,
            nome.Port.Cells kids, nome.Port.Cells pgen, nome.Port.Cells gcx) {
        nome.Port.Cells rasterBudget=nome.Port.NewCells();nome.Limits.LkBudgetCopy(sourceBudget,rasterBudget);
        return nome.Emitfile.EfEmitJob(pin.Steps, pin.Colours, pin.Borders, pin.Radii,
            pin.Images, pin.Lattice, pin.Index, placed, windows, frags, texts, runs,
            mode, geo, prog, pages, pictures, svg, bgBase, faces, uni, boxes, nodes, attrs, text,
            t, rows, baseurl, links, pin.Tags, output, rasterBudget, preferences, job, kids, pgen, gcx, state);
    }

    internal void PrepareSVG(nome.Engine e,nome.Document d) {
        var paint=PaintInputsOf(e,d); var keys=nome.Port.NewCells(); var pictures=d.EmissionPictures(e,keys,geo); var fspan=nome.Port.NewCells(); var fdesc=d.FaceTable(fspan);
        nome.Emitfile.EfSvgProject(paint.Steps,paint.Colours,paint.Borders,paint.Radii,
            paint.Images,paint.Lattice,paint.Index,placed,windows,frags,texts,runs,mode,geo,pages,pictures,nome.Emitfile.EfBgBase(keys),paint.Tags,d.FaceBlobs(),fdesc,fspan,uni,d.ProfileTable(),svg);
    }

    /// <summary>One page's display list over inputs built once.</summary>
    internal int DisplayListWith(PaintInputs pin, int page, nome.Port.Cells tape) {
        // TWO SCRATCH ARENAS AND NOT ONE, because a band is built in two steps:
        // the quadrilateral `BdSide` answers, and the path that carries a ring
        // count ahead of it. Cells only push.
        nome.Port.Cells path = nome.Port.NewCells();
        nome.Port.Cells quad = nome.Port.NewCells();
        int n = nome.Emitloop.EpTaggedPageTape(pin.Steps, placed, windows, frags, pin.Colours,
            pin.Borders, pin.Radii, texts, runs, pin.Images, pin.Lattice, page, mode,
            path, quad, tape, pin.Index, geo, pin.Tags);
        // B23: and the page's own background images, numbered after the
        // document's background pictures as emission numbers them.
        return n + nome.Emitloop.EpPageBgImages(geo, page, tape, pin.BgCount);
    }

    /// <summary>The page a box's first fragment landed on, or -1.</summary>
    public int PageOf(int b) {
        if (b < 0 || b >= boxes) {
            return -1;
        }
        return nome.Port.CellsAt(state, b);
    }
}

}
