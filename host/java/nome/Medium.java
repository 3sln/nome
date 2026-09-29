package nome;

/**
 * What a `Document` is projected ONTO -- SPEC 8: "`Document`, `Projection` and the
 * medium are values."
 *
 * FIVE NUMBERS AND NOT A PAGE BOX YET, a stated boundary rather than a
 * simplification: `@page`'s geometry is P4's and nothing in a host reads it.
 */
public final class Medium {
    public final int inline;
    public final int firstRoom;
    public final int nextRoom;
    /**
     * The PAGE's writing mode, not an element's -- `wmOf` holds each element's and
     * that is what sizes a box. A `Projection` carries PAGES and this decides
     * fragment GEOMETRY, so nothing can yet observe it.
     */
    public final int mode;
    public final int dir;

    public Medium(int inline, int firstRoom, int nextRoom, int mode, int dir) {
        this.inline = inline;
        this.firstRoom = firstRoom;
        this.nextRoom = nextRoom;
        this.mode = mode;
        this.dir = dir;
    }
}
