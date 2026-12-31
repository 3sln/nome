// A raster backend (B27 RQ8, seam v3; docs/raster-backend.md).

namespace Nome;

/// Whether a raster session's calls may overlap.
public enum RasterConcurrency {
    /// `Render` and `Notice` may run on several threads at once; `Open`, `Define` and `Dispose` never overlap.
    Concurrent,
    /// One session call at a time, in the order made.
    Serial
}

/// A device-pixel rectangle: `X0` and `Y0` inside, `X1` and `Y1` past.
public sealed record RasterRect(int X0, int Y0, int X1, int Y1);

/// A frame's changed-region hint (VT-105): the frame identified by `Previous`
/// was the last one drawn on the unit's surface, and every pixel outside
/// `Regions` (at most eight) is the same in this frame.
public sealed record RasterDamage(ulong Previous, System.Collections.Generic.IReadOnlyList<RasterRect> Regions);

/// The pixel format a raster unit is drawn and answered in (VT-102): `Sample`
/// "u8", "u16" or "f16"; `Alpha` "premultiplied" or "straight"; `Primaries`
/// "srgb", "display-p3" or "rec2020"; `Transfer` "srgb", "bt709", "pq", "hlg"
/// or "linear"; `ReferenceWhite` in nits; `Compositing` "srgb" or "linear",
/// the space blends and filters work in.
public sealed record RasterFrameFormat(string Sample, string Alpha, string Primaries, string Transfer, int ReferenceWhite, string Compositing);

/// A resource a raster unit names by id (VT-103). `Kind` is "font" (`Data`
/// the face's file bytes), "image" (`Data` straight-alpha RGBA8, `Width` x
/// `Height`, red first; `Flags` bit 0 the smooth sampling hint), "picture" or
/// "gradient" (`Data` the resource's raster tape words, little-endian) or
/// "empty" (an image of nothing).
public sealed record RasterResource(ulong Id, string Kind, int Width, int Height, int Flags, byte[] Data);

/// One unit an `IRasterSession` draws. `Kind` is "png-page", "filter-island",
/// "backdrop-island", "svg-filter-island", "conic-island" or
/// "filter-primitive"; `Index` the page, or -1. `Surface` and `Frame`
/// identify a frame of a sequence (0 outside one); `Damage` is the
/// changed-region hint, or null; `Tape` is the raster tape v3 stream
/// (little-endian words).
public sealed record RasterUnit(string Kind, int Index, int Width, int Height, int Dpi, RasterFrameFormat Format,
    ulong Surface, ulong Frame, RasterDamage Damage, byte[] Tape);

/// A backend's state for one render or scene: opened at the render's first
/// raster unit, disposed when it ends. A thrown exception fails the render
/// with a `NomeException` named `raster-backend-failed`.
public interface IRasterSession : System.IDisposable {
    /// Gives the session a resource; each id is defined once a session, before the first unit that names it.
    void Define(RasterResource resource);

    /// Draws the unit into `dst`: `Width * Height * 4` samples in the unit's
    /// format (16-bit samples little-endian), rows top to bottom. With a
    /// damage hint `dst` holds the previous frame's pixels and only the
    /// regions need drawing; otherwise it is zeroed.
    void Render(RasterUnit unit, byte[] dst);

    /// One sentence a unit: which rasteriser drew it and why.
    void Notice(string note) { }
}

/// Makes the sessions that draw raster units -- PNG pages, and the raster
/// islands of PDF and SVG pages -- from their raster tape v3 streams. nome
/// hands a unit to the backend when the `quality` setting is a fast preset
/// and the backend declares every capability the unit uses and every word of
/// its frame format; it draws the unit with the built-in rasteriser
/// otherwise, and always at `review` and `master`.
///
/// A failure (an exception, or an `Open` that gives no session) fails the
/// render with a `NomeException` named `raster-backend-failed`; there is no
/// retry on the built-in. Output identity is per backend: the built-in's
/// bytes are the reference.
public interface IRasterBackend {
    /// The backend's own name, for diagnostics.
    string Name { get; }

    /// The raster tape words (drawing and frame format) it supports; a word nome does not know is ignored.
    System.Collections.Generic.IReadOnlyList<string> Capabilities { get; }

    /// `Concurrent`, the default, or `Serial`.
    RasterConcurrency Concurrency => RasterConcurrency.Concurrent;

    /// Starts a session: one top-level render, or one scene.
    IRasterSession Open();
}

/// The reference backends.
public static class RasterBackends {
    /// Every capability word raster tape defines, in bit order.
    public static System.Collections.Generic.IReadOnlyList<string> AllCapabilities() {
        var outs = new System.Collections.Generic.List<string>();
        for (int k = 0; k < Nome.Rastertape.RtCaps(); k++) {
            if (k == 18) continue;
            outs.Add(CapName(k));
        }
        return outs;
    }

    private static string CapName(int k) {
        var b = Nome.Port.NewBytes();
        Nome.Rastertape.RtCapName(k, b);
        return System.Text.Encoding.ASCII.GetString(Nome.Port.BytesBlob(b));
    }

    /// `builtin-tape`: the built-in rasteriser behind the port, drawing the
    /// units it is handed from the resources its session was given. It gives
    /// the built-in's bytes and honours a changed-region hint.
    public static IRasterBackend BuiltinTape() => new TapeBackend();

    private sealed class TapeBackend : IRasterBackend {
        public string Name => "builtin-tape";
        public System.Collections.Generic.IReadOnlyList<string> Capabilities {
            get {
                var outs = new System.Collections.Generic.List<string>();
                for (int k = 0; k < Nome.Rastertape.RtCaps(); k++)
                    if (k != 18 && (k < 37 || k == 45)) outs.Add(CapName(k));
                return outs;
            }
        }
        public IRasterSession Open() => new TapeSession();
    }

    // The session: the store, the faces, and a read/write lock over them.
    private sealed class TapeSession : IRasterSession {
        private readonly System.Threading.ReaderWriterLockSlim gate = new();
        private readonly Nome.Port.Cells store = new();
        private readonly System.Collections.Generic.List<byte[]> faces = new();
        private byte[][] faceArray = new byte[0][];

        private static Nome.Port.Cells WordsOf(byte[] b) {
            var c = new Nome.Port.Cells();
            for (int i = 0; i + 3 < b.Length; i += 4)
                Nome.Port.CellsPush(c, b[i] | b[i + 1] << 8 | b[i + 2] << 16 | b[i + 3] << 24);
            return c;
        }

        public void Define(RasterResource r) {
            int kind = r.Kind switch { "empty" => 0, "font" => 1, "image" => 2, "picture" => 3, "gradient" => 4, _ => -1 };
            if (kind < 0 || (r.Data.Length % 4 != 0 && r.Kind != "font"))
                throw new System.ArgumentException("not a raster resource");
            int hi = (int)(r.Id >> 32), lo = (int)(uint)r.Id;
            gate.EnterWriteLock();
            try {
                if (r.Kind == "font") {
                    faces.Add(r.Data);
                    faceArray = faces.ToArray();
                    Nome.Rastertape.RtStorePut(store, kind, hi, lo, faces.Count - 1, 0, 0, new Nome.Port.Cells());
                } else {
                    Nome.Rastertape.RtStorePut(store, kind, hi, lo, r.Width, r.Height, r.Flags, WordsOf(r.Data));
                }
            } finally { gate.ExitWriteLock(); }
        }

        public void Render(RasterUnit u, byte[] dst) {
            var t = WordsOf(u.Tape);
            if (u.Tape.Length % 4 != 0 || Nome.Rastertape.RtValid(t) == 0 || u.Width != t.V[3] || u.Height != t.V[4]
                || dst.Length != u.Width * u.Height * 4)
                throw new System.ArgumentException("not a raster tape stream in a format builtin-tape answers");
            gate.EnterReadLock();
            try {
                var pixels = new Nome.Port.Cells();
                int status;
                if (Nome.Rastertape.RtFilterUnit(t) != 0) {
                    status = Nome.Filtergraph.FqTapeRender(t, pixels, new Nome.Port.Cells());
                } else if (u.Damage != null) {
                    Nome.Port.CellsPush(pixels, u.Width);
                    Nome.Port.CellsPush(pixels, u.Height);
                    foreach (var b in dst) Nome.Port.CellsPush(pixels, b);
                    var regions = new Nome.Port.Cells();
                    foreach (var r in u.Damage.Regions) {
                        Nome.Port.CellsPush(regions, r.X0); Nome.Port.CellsPush(regions, r.Y0);
                        Nome.Port.CellsPush(regions, r.X1); Nome.Port.CellsPush(regions, r.Y1);
                    }
                    status = Nome.Rastertape.RtRenderRegions(t, store, faceArray, regions, pixels, new Nome.Port.Cells());
                } else {
                    status = Nome.Rastertape.RtRender(t, store, faceArray, pixels, new Nome.Port.Cells());
                }
                if (status < 0 || Nome.Port.CellsLen(pixels) != dst.Length + 2)
                    throw new System.InvalidOperationException("the built-in did not draw the unit");
                for (int i = 0; i < dst.Length; i++) dst[i] = (byte)Nome.Port.CellsAt(pixels, i + 2);
            } finally { gate.ExitReadLock(); }
        }

        public void Dispose() { gate.Dispose(); }
    }
}

// The SDK's session behind the port's: header words become a `RasterUnit`,
// as Go's `rasterUnitOf`. Internal: what the engine hands the port.
internal sealed class RasterPortAdapter : Nome.Port.IRasterPortSession {
    private static string RasterWord(int field, int code) {
        var o = Nome.Port.NewBytes();
        if (field < 0) Nome.Rasterroute.RrUnitWord(code, o); else Nome.Frameformat.FfWord(field, code, o);
        return System.Text.Encoding.UTF8.GetString(Nome.Port.BytesBlob(o));
    }

    private readonly Nome.IRasterSession session;
    internal RasterPortAdapter(Nome.IRasterSession session) { this.session = session; }

    public void Define(ulong id, string kind, int w, int h, int flags, byte[] data) =>
        session.Define(new Nome.RasterResource(id, kind, w, h, flags, data));

    public void Render(int[] c, byte[] tape, byte[] dst) {
        var format = new Nome.RasterFrameFormat(RasterWord(0, c[5]), RasterWord(1, c[6]), RasterWord(2, c[7]),
            RasterWord(3, c[8]), c[9], RasterWord(5, c[10]));
        Nome.RasterDamage damage = null;
        if (c[17] >= 0) {
            var regions = new System.Collections.Generic.List<Nome.RasterRect>();
            for (int i = 0; i < c[17]; i++)
                regions.Add(new Nome.RasterRect(c[18 + 4 * i], c[19 + 4 * i], c[20 + 4 * i], c[21 + 4 * i]));
            damage = new Nome.RasterDamage(Nome.Port.RasterId(c[15], c[16]), regions);
        }
        session.Render(new Nome.RasterUnit(RasterWord(-1, c[0]), c[1], c[2], c[3], c[4], format,
            Nome.Port.RasterId(c[11], c[12]), Nome.Port.RasterId(c[13], c[14]), damage, tape), dst);
    }

    public void Notice(string note) => session.Notice(note);

    public void Close() => session.Dispose();
}
