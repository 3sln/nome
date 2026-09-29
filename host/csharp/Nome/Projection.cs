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

    internal Projection(nome.Port.Cells state, int boxes, int pages, int rounds,
                        bool settled) {
        this.state = state;
        this.boxes = boxes;
        this.pages = pages;
        this.rounds = rounds;
        this.settled = settled;
    }

    public int Boxes() { return boxes; }
    public int Pages() { return pages; }
    /// TWO IS THE FLOOR: settling is a cycle of length one.
    public int Rounds() { return rounds; }
    /// Whether it settled rather than cycled -- ambiguous, not runaway.
    public bool Settled() { return settled; }

    /// <summary>The page a box's first fragment landed on, or -1.</summary>
    public int PageOf(int b) {
        if (b < 0 || b >= boxes) {
            return -1;
        }
        return nome.Port.CellsAt(state, b);
    }
}

}
