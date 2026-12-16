// A raster backend (B27 RQ8, D1728; docs/raster-backend.md).

namespace Nome;

/// Draws raster units -- PNG pages, and the raster islands of PDF and SVG
/// pages -- from their raster tape streams. nome hands a unit to the backend when
/// the backend declares every capability the unit uses, and draws it with the
/// built-in rasteriser otherwise; `Notice` hears which, a sentence a unit.
///
/// `Render` answers `width * height * 4` bytes of PREMULTIPLIED 8-bit sRGB
/// RGBA, rows top to bottom. It may be called from several threads at once
/// (PNG pages are executor units). Anything it throws, or a wrong number of
/// bytes, fails the render with a `NomeException` named
/// `raster-backend-failed`; there is no retry on the built-in. Output identity
/// is per backend: the built-in's bytes are the reference.
public interface IRasterBackend {
    /// The backend's own name, for diagnostics.
    string Name { get; }

    /// Tape v1's capability words the backend draws; a word nome does not know is ignored.
    System.Collections.Generic.IReadOnlyList<string> Capabilities { get; }

    /// Draws one unit; `colorSpace` is `"srgb"`.
    byte[] Render(byte[] stream, int width, int height, int dpi, string colorSpace);

    /// One sentence a unit: whether this backend drew it or why the built-in did.
    void Notice(string note) { }
}

/// The reference backends.
public static class RasterBackends {
    /// Every capability word raster tape defines.
    public static System.Collections.Generic.IReadOnlyList<string> AllCapabilities() {
        var outs = new System.Collections.Generic.List<string>();
        for (int k = 0; k < Nome.Rastertape.RtCaps(); k++) {
            if (k == 18) continue;
            var b = Nome.Port.NewBytes();
            Nome.Rastertape.RtCapName(k, b);
            outs.Add(System.Text.Encoding.ASCII.GetString(Nome.Port.BytesBlob(b)));
        }
        return outs;
    }

    /// `builtin-tape`: the built-in rasteriser behind the port, drawing the v1
    /// stream it is handed. Every capability; the built-in's bytes.
    public static IRasterBackend BuiltinTape() => new TapeBackend();

    private sealed class TapeBackend : IRasterBackend {
        public string Name => "builtin-tape";
        public System.Collections.Generic.IReadOnlyList<string> Capabilities => AllCapabilities();
        public byte[] Render(byte[] stream, int width, int height, int dpi, string colorSpace) {
            var s = new Nome.Port.Cells();
            for (int i = 0; i + 3 < stream.Length; i += 4)
                Nome.Port.CellsPush(s, stream[i] | stream[i + 1] << 8 | stream[i + 2] << 16 | stream[i + 3] << 24);
            if (stream.Length % 4 != 0 || Nome.Rastertape.RtValid(s) == 0 ||
                width != Nome.Rastertape.RtField(s, 3) || height != Nome.Rastertape.RtField(s, 4))
                throw new System.ArgumentException("invalid raster tape or mismatched surface dimensions");
            int n = Nome.Rastertape.RtFontCount(s);
            var faces = new byte[n][];
            for (int f = 0; f < n; f++) {
                int len = Nome.Rastertape.RtFontAt(s, f, 0), at = Nome.Rastertape.RtFontAt(s, f, 1);
                faces[f] = len > 0 ? stream[at..(at + len)] : new byte[0];
            }
            var pixels = new Nome.Port.Cells();
            int status = Nome.Rastertape.RtFilterUnit(s) != 0
                ? Nome.Filtergraph.FqTapeRender(s, pixels, new Nome.Port.Cells())
                : Nome.Rastertape.RtRender(s, faces, pixels, new Nome.Port.Cells());
            if (status < 0)
                throw new System.InvalidOperationException("the built-in did not draw the unit");
            var output = new byte[width * height * 4];
            for (int i = 0; i < output.Length; i++) output[i] = (byte)Nome.Port.CellsAt(pixels, i + 2);
            return output;
        }
    }
}
