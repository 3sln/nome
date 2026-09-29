namespace nome {

/// <summary>What a `Document` is projected ONTO -- SPEC 8: "`Document`,
/// `Projection` and the medium are values."</summary>
///
/// FIVE NUMBERS AND NOT A PAGE BOX YET, a stated boundary rather than a
/// simplification: `@page`'s geometry is P4's and nothing in a host reads it.
public sealed class Medium {
    public readonly int Inline;
    public readonly int FirstRoom;
    public readonly int NextRoom;
    /// The PAGE's writing mode, not an element's -- `wmOfEl` holds each element's
    /// and that is what sizes a box. A `Projection` carries PAGES and this decides
    /// fragment GEOMETRY, so nothing can yet observe it.
    public readonly int Mode;
    public readonly int Dir;

    public Medium(int inline, int firstRoom, int nextRoom, int mode, int dir) {
        Inline = inline;
        FirstRoom = firstRoom;
        NextRoom = nextRoom;
        Mode = mode;
        Dir = dir;
    }
}

}
