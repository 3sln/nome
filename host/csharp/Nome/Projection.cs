namespace Nome {

/// <summary>What a medium makes of a `Document` -- SPEC 8's second value, SPEC
/// 2.2's stage 2.</summary>
///
/// IT HOLDS THE STATE THE LOOP SETTLED ON, which is SPEC 2.2.1's vector: the page
/// of every box in box order, -1 for a box that produced no fragment.
public sealed class Projection {
    private readonly Nome.Port.Cells svg=Nome.Port.NewCells();
    private readonly Nome.Port.Cells state;
    private readonly int boxes;
    private readonly int pages;
    private readonly int rounds;
    private readonly bool settled;
    private readonly Nome.Port.Cells frags;
    // The fragments, for the container measure (D1323).
    internal Nome.Port.Cells FragsCells() { return frags; }
    private readonly Nome.Port.Cells placed;
    private readonly Nome.Port.Cells windows;
    private readonly int mode;
    private readonly Nome.Port.Cells texts;
    private readonly Nome.Port.Cells runs;
    private readonly Nome.Port.Cells uni;
    private readonly int inlineSize;
    private readonly int firstRoom;
    private readonly int nextRoom;
    private readonly Nome.Port.Cells geo;
    /// <summary>The geometry arena, for emission's picture keys (CD29).</summary>
    internal Nome.Port.Cells GeoCells() { return geo; }
    private readonly int prog;
    internal Nome.Medium Medium;


    internal Projection(Nome.Port.Cells state, int boxes, int pages, int rounds,
                        bool settled, Nome.Port.Cells frags,
                        Nome.Port.Cells placed, Nome.Port.Cells windows,
                        int mode,
                        Nome.Port.Cells texts, Nome.Port.Cells runs,
                        Nome.Port.Cells uni, int inlineSize, int firstRoom,
                        int nextRoom, Nome.Port.Cells geo, int prog) {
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
        return Nome.Emitloop.EpPageGeo(geo, prog, page, field);
    }

    /// <summary>A page's page box -- its `/MediaBox` -- and where its area sits
    /// in it.</summary>
    public int BoxWidth(int page) { return PageGeo(page, Nome.Pagectx.PcxGeoBoxWidth()); }
    public int BoxHeight(int page) { return PageGeo(page, Nome.Pagectx.PcxGeoBoxHeight()); }
    public int AreaLeft(int page) { return PageGeo(page, Nome.Pagectx.PcxGeoAreaLeft()); }
    public int AreaTop(int page) { return PageGeo(page, Nome.Pagectx.PcxGeoAreaTop()); }

    /// <summary>An accepted page's logical inline size in LayoutUnits.</summary>
    public int PageWidth(int page) { return Nome.Emitloop.EpPageInline(geo,prog,page,mode,inlineSize); }

    /// <summary>The TEXT stage's glyph-and-character pairs.</summary>
    internal Nome.Port.Cells UniPairs() { return uni; }
    internal Nome.Port.Cells PlacedArena() { return placed; }
    internal Nome.Port.Cells WindowsArena() { return windows; }

    /// <summary>A page's block room. THE FIRST PAGE MAY DIFFER FROM THE
    /// REST.</summary>
    public int PageHeight(int page) {
        return Nome.Emitloop.EpPageRoom(geo,prog,page,mode,firstRoom,nextRoom);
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
    internal int Rounds() { return rounds; }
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
    internal int DisplayList(Nome.Engine e, Nome.Document d, int page,
                           Nome.Port.Cells tape) {
        return DisplayListWith(PaintInputsOf(e, d, 0), page, tape);
    }

    /// What every page's display list reads and no page changes: the paint
    /// order, the background, border, radius, image and lattice arenas, and
    /// `DbIndex`'s lists over them (D1060). They are the WHOLE DOCUMENT's, so
    /// building them once a page made emission O(pages x boxes) -- `Emit`
    /// builds them once and hands them to every page.
    internal sealed class PaintInputs {
        internal Nome.Port.Cells Steps, Colours, Borders, Radii, Images, Lattice, Index, Tags, Plan;
        /// <summary>How many background pictures the document's boxes have (B23).</summary>
        internal int BgCount;
    }

    internal PaintInputs PaintInputsOf(Nome.Engine e, Nome.Document d, int filePages) {
        var pin = new PaintInputs {
            Steps = Nome.Port.NewCells(), Colours = Nome.Port.NewCells(),
            Borders = Nome.Port.NewCells(), Radii = Nome.Port.NewCells(),
            Images = Nome.Port.NewCells(), Lattice = Nome.Port.NewCells(),
            Index = Nome.Port.NewCells(), Tags = Nome.Port.NewCells(), Plan = Nome.Port.NewCells(),
        };
        pin.BgCount = d.PaintInputs(e, frags, placed, texts, pin.Steps, pin.Colours, pin.Borders,
            pin.Radii, pin.Images, pin.Lattice, pin.Index, pin.Tags, geo, mode, Medium, filePages, pin.Plan);
        return pin;
    }

    /// <summary>Every page's content stream, and off the same tapes the alphas
    /// and each face's glyphs: `EpPages` (HK.4, D1074).</summary>
    internal int EmitFile(PaintInputs pin, byte[][] pictures, int bgBase, byte[][] faces,
            Nome.Port.Cells boxes, Nome.Port.Cells nodes, Nome.Port.Cells attrs, Nome.Port.Cells text,
            byte[] t, Nome.Port.Cells rows, byte[] baseurl, Nome.Port.Cells links, Nome.Port.Cells output, Nome.Port.Cells sourceBudget, Nome.Port.Cells preferences, Nome.Port.Cells job,
            Nome.Port.Cells kids, Nome.Port.Cells pgen, Nome.Port.Cells gcx, Nome.Port.Cells sizes, Nome.Port.Cells lens, Nome.Engine.GenWindow win) {
        // D1884: a window writes into its held file's prefix, which kin keeps
        // after a window that is not the last when the file is held; the last
        // window's `EfSinkRest` drains it. The caller's `output` stays empty.
        if (win == null) win = new Nome.Engine.GenWindow(); else output = win.held;
        Nome.Port.Cells rasterBudget=Nome.Port.NewCells();Nome.Limits.LkBudgetCopy(sourceBudget,rasterBudget);
        return Nome.Emitfile.EfStep(pin.Steps, pin.Colours, pin.Borders, pin.Radii,
            pin.Images, pin.Lattice, pin.Index, placed, windows, frags, texts, runs,
            mode, geo, prog, pages, pictures, svg, bgBase, faces, uni, boxes, nodes, attrs, text,
            t, rows, baseurl, links, pin.Tags, output, rasterBudget, preferences, job, kids, pgen, gcx, state, pin.Plan, sizes, lens,
            win.st, win.index, win.sizes, win.sheets, win.xref, win.pics, win.seen, win.pairs, win.map,
            win.carry, win.marks, win.mbytes, win.hs, win.links, win.lbytes, win.plain,
            win.fwd, win.fids);
    }

    // The glyph pairs the projection's text pass wrote (EW5's plain-glyph
    // verdict, D1898).
    internal Nome.Port.Cells UniCells() { return uni; }

    internal void PrepareSVG(Nome.Engine e,Nome.Document d) {
        var paint=PaintInputsOf(e,d,0); var keys=Nome.Port.NewCells(); var pictures=d.EmissionPictures(e,keys,geo); var fspan=Nome.Port.NewCells(); var fdesc=d.FaceTable(fspan);
        Nome.Emitfile.EfSvgProject(paint.Steps,paint.Colours,paint.Borders,paint.Radii,
            paint.Images,paint.Lattice,paint.Index,placed,windows,frags,texts,runs,mode,geo,pages,pictures,Nome.Emitfile.EfBgBase(keys),paint.Tags,d.FaceBlobs(),fdesc,fspan,uni,d.ProfileTable(),svg);
    }

    /// <summary>One page's display list over inputs built once.</summary>
    internal int DisplayListWith(PaintInputs pin, int page, Nome.Port.Cells tape) {
        // TWO SCRATCH ARENAS AND NOT ONE, because a band is built in two steps:
        // the quadrilateral `BdSide` answers, and the path that carries a ring
        // count ahead of it. Cells only push.
        Nome.Port.Cells path = Nome.Port.NewCells();
        Nome.Port.Cells quad = Nome.Port.NewCells();
        int n = Nome.Emitloop.EpTaggedPageTape(pin.Steps, placed, windows, frags, pin.Colours,
            pin.Borders, pin.Radii, texts, runs, pin.Images, pin.Lattice, page, mode,
            path, quad, tape, pin.Index, geo, pin.Tags);
        // B23: and the page's own background images, numbered after the
        // document's background pictures as emission numbers them.
        return n + Nome.Emitloop.EpPageBgImages(geo, page, tape, pin.BgCount);
    }

    /// <summary>The page a box's first fragment landed on, or -1.</summary>
    public int PageOf(int b) {
        if (b < 0 || b >= boxes) {
            return -1;
        }
        return Nome.Port.CellsAt(state, b);
    }
}

}
