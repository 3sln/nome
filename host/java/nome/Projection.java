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

    Projection(nome.Port.Cells state, int boxes, int pages, int rounds,
               boolean settled) {
        this.state = state;
        this.boxes = boxes;
        this.pages = pages;
        this.rounds = rounds;
        this.settled = settled;
    }

    public int boxes() { return boxes; }
    public int pages() { return pages; }
    /** TWO IS THE FLOOR: settling is a cycle of length one. */
    public int rounds() { return rounds; }
    /** Whether it settled rather than cycled -- ambiguous, not runaway. */
    public boolean settled() { return settled; }

    /** The page a box's first fragment landed on, or -1 (SPEC 2.2.1). */
    public int pageOf(int b) {
        if (b < 0 || b >= boxes) {
            return -1;
        }
        return nome.Port.cellsAt(state, b);
    }
}
