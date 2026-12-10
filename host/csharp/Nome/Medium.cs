namespace Nome {

/// <summary>What a `Document` is projected ONTO -- SPEC 8: "`Document`,
/// `Projection` and the medium are values."</summary>
///
/// FIVE NUMBERS, AND THEY ARE THE DEFAULT PAGE (D959): a document's `@page` rules
/// are applied over them -- `size` replaces them and the margins place the page
/// area inside. SPEC 2.2.
public sealed class Medium {
    public readonly int Inline;
    public readonly int FirstRoom;
    public readonly int NextRoom;
    /// The PAGE's writing mode, not an element's -- the cascade's `wmd` holds each element's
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
