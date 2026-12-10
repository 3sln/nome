package com._3sln.nome;

/**
 * What a `Document` is projected ONTO -- SPEC 8: "`Document`, `Projection` and the
 * medium are values."
 *
 * FIVE NUMBERS, AND THEY ARE THE DEFAULT PAGE (D959): a document's `@page` rules
 * are applied over them -- `size` replaces them and the margins place the page
 * area inside. SPEC 2.2.
 */
public final class Medium {
    public final int inline;
    public final int firstRoom;
    public final int nextRoom;
    /**
     * The PAGE's writing mode, not an element's -- the cascade's `wmd` holds each element's and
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
