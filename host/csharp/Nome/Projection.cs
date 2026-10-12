namespace nome {

/// <summary>What a medium makes of a `Document` -- SPEC 8's second value, SPEC
/// 2.2's stage 2.</summary>
///
/// IT HOLDS THE STATE THE LOOP SETTLED ON, which is SPEC 2.2.1's vector: the page
/// of every box in box order, -1 for a box that produced no fragment.
public sealed class Projection {
    private readonly nome.Port.Cells state;
    private readonly int boxes;
    private readonly int pages;
    private readonly int rounds;
    private readonly bool settled;
    /// AND THE GEOMETRY, because SPEC 8 says `emit(projection)` and a projection
    /// that could not answer where a fragment landed could not be emitted from.
    /// The state vector is what two ROUNDS are compared on; this is what a
    /// BACKEND needs, and the two are different questions about one answer.
    ///
    /// IT IS THE LAST ROUND'S AND THE STATE IS THE WINNER'S, which today is the
    /// same round: `RdBreak` is a pure function of inputs that do not change
    /// between rounds.
    private readonly nome.Port.Cells frags;
    private readonly nome.Port.Cells placed;
    /// AND EACH PLACEMENT'S LINE WINDOW (D987), `RdLineWindows`.
    private readonly nome.Port.Cells windows;
    private readonly int mode;
    /// AND THE TEXT, which is the TEXT stage's output rather than a round's.
    private readonly nome.Port.Cells texts;
    private readonly nome.Port.Cells runs;
    /// AND WHAT EVERY GLYPH STANDS FOR, for the font's ToUnicode CMap.
    private readonly nome.Port.Cells uni;
    /// AND THE MEDIUM'S GEOMETRY: a page's `/MediaBox` is its size, and SPEC 8's
    /// `emit(projection) -> bytes` takes no medium.
    private readonly int inlineSize;
    private readonly int firstRoom;
    private readonly int nextRoom;
    /// AND THE PAGE BOX AROUND THAT AREA (D959): three geometry rows, and the
    /// progression that says which a page number reads.
    private readonly nome.Port.Cells geo;
    private readonly int prog;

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
        int row = 0;
        if (page > 0) {
            row = nome.Round.RdPageLeft(page, prog) == 1 ? 1 : 2;
        }
        return nome.Port.CellsAt(geo, row * nome.Pagectx.PcxGeoStride() + field);
    }

    /// <summary>A page's page box -- its `/MediaBox` -- and where its area sits
    /// in it.</summary>
    public int BoxWidth(int page) { return PageGeo(page, nome.Pagectx.PcxGeoBoxWidth()); }
    public int BoxHeight(int page) { return PageGeo(page, nome.Pagectx.PcxGeoBoxHeight()); }
    public int AreaLeft(int page) { return PageGeo(page, nome.Pagectx.PcxGeoAreaLeft()); }
    public int AreaTop(int page) { return PageGeo(page, nome.Pagectx.PcxGeoAreaTop()); }

    /// The height a page's y is flipped against: the box's less the top margin.
    internal int Flip(int page) { return BoxHeight(page) - AreaTop(page); }

    /// <summary>A page's inline size in LayoutUnits. ONE NUMBER FOR EVERY PAGE,
    /// because a medium has one available inline size.</summary>
    public int PageWidth(int page) { return inlineSize; }

    /// <summary>The TEXT stage's glyph-and-character pairs.</summary>
    public nome.Port.Cells UniPairs() { return uni; }
    internal nome.Port.Cells PlacedArena() { return placed; }
    internal nome.Port.Cells WindowsArena() { return windows; }

    /// <summary>A page's block room. THE FIRST PAGE MAY DIFFER FROM THE
    /// REST.</summary>
    public int PageHeight(int page) {
        return page == 0 ? firstRoom : nextRoom;
    }

    public int Boxes() { return boxes; }
    public int Pages() { return pages; }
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
        internal nome.Port.Cells Steps, Colours, Borders, Radii, Images, Lattice, Index;
    }

    internal PaintInputs PaintInputsOf(nome.Engine e, nome.Document d) {
        nome.Port.Cells order = nome.Port.NewCells();
        d.PaintBoxes(e, order);
        // THE ORDER ARENA IS NOT THE BOX ARENA: `PaOrder` READS six cells a box
        // and WRITES two cells a step, so the input and the output are two
        // arenas that happen to describe one tree.
        nome.Port.Cells steps = nome.Port.NewCells();
        nome.Paint.PaOrder(order, steps);
        nome.Port.Cells colours = nome.Port.NewCells();
        d.Backgrounds(e, colours);
        // AND A GROUP AROUND EVERY BOX WHOSE `opacity` IS BELOW ONE (D918).
        for (int b = 0; b < nome.Paint.PaCount(order); b++) {
            if (nome.Dlbuild.BgOpacity(colours, b) < 255) {
                var marked = nome.Port.NewCells();
                nome.Paint.PaGroupMarks(order, steps, b, marked);
                steps = marked;
            }
        }
        nome.Port.Cells borders = nome.Port.NewCells();
        d.Borders(e, borders);
        nome.Port.Cells radii = nome.Port.NewCells();
        d.Radii(e, radii);
        nome.Port.Cells images = nome.Port.NewCells();
        d.Images(e, images);
        nome.Port.Cells lattice = nome.Port.NewCells();
        d.Lattices(e, lattice);
        nome.Port.Cells index = nome.Port.NewCells();
        nome.Dlbuild.DbIndex(steps, placed, texts, index);
        return new PaintInputs {
            Steps = steps, Colours = colours, Borders = borders, Radii = radii,
            Images = images, Lattice = lattice, Index = index,
        };
    }

    /// <summary>One page's display list over inputs built once.</summary>
    internal int DisplayListWith(PaintInputs pin, int page, nome.Port.Cells tape) {
        // TWO SCRATCH ARENAS AND NOT ONE, because a band is built in two steps:
        // the quadrilateral `BdSide` answers, and the path that carries a ring
        // count ahead of it. Cells only push.
        nome.Port.Cells path = nome.Port.NewCells();
        nome.Port.Cells quad = nome.Port.NewCells();
        return nome.Dlbuild.DbPageIx(pin.Steps, placed, windows, frags, pin.Colours,
            pin.Borders, pin.Radii, texts, runs, pin.Images, pin.Lattice, page, mode,
            path, quad, tape, pin.Index);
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
