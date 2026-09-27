package nome;

/// One image the resolve phase reached -- `host/go/nome`'s `Image`.
///
/// A DATA HOLDER AND NOT A PHASE, for the reason `Face` gives.
///
/// AND THE BYTES TRAVEL WITH THE SIZE, which is SPEC §9.1's ask: a bundle
/// carries `parsed faces and encoded images`, and its first promise is that a
/// `Document` opens nothing and reads nothing -- a document that kept only the
/// size would have to FETCH again to paint.
public final class Image {
    public int width;
    public int height;
    /// "png" or "jpeg", and "" for bytes neither reader recognised -- which is
    /// a fetched resource that is not an image, and is a different answer from
    /// one that was never fetched.
    public String kind = "";
    /// The image as it was fetched, ENCODED. Nothing here decodes.
    public byte[] bytes = new byte[0];
}
