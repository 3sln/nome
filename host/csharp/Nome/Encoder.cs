namespace Nome;

// VT5: THE ENCODER PORT (SPEC-VT 5, design §7.2). A scene's frame sequence
// goes to an encoder, which writes a file to the caller's stream: a name,
// capabilities, and Open, which starts a session taking the pictures in
// order. nome ships three in kin -- gif, apng and png (Encoders.Builtin) --
// byte-identical on every host; anything else is the embedder's. An
// exception from any call fails the encode with `encoder-failed`; nome
// never retries.

/// <summary>A frame sequence: <c>Range</c> <c>A..B</c> (times, <c>f</c> frames or marks;
/// either end may be left out; empty is the whole scene) and <c>Fps</c> (<c>30</c>,
/// <c>24000/1001</c>, <c>29.97</c>; empty is the timeline's, else 30).</summary>
public sealed record Sequence(string Range = "", string Fps = "");

/// <summary>The frame format names an encoder takes, best first, and whether it keeps alpha.</summary>
public sealed record EncoderCapabilities(System.Collections.Generic.IReadOnlyList<string> Formats, bool Alpha);

/// <summary>A frame format record (VT-55): <c>rgba8</c> (premultiplied) or <c>rgba8-straight</c>.</summary>
public sealed record FrameFormat(string Name, string Layout, string Sample, int Depth, string Alpha,
    string Primaries, string Transfer, int ReferenceWhite, int Peak) {
    internal static FrameFormat Of(string name) {
        var o = Nome.Port.NewBytes();
        if (Nome.Vtenc.VeFormat(System.Text.Encoding.UTF8.GetBytes(name), o) != 1) return null;
        var w = System.Text.Encoding.UTF8.GetString(Nome.Port.BytesBlob(o)).Split(' ');
        return new FrameFormat(name, w[0], w[1], int.Parse(w[2]), w[3], w[4], w[5], int.Parse(w[6]), int.Parse(w[7]));
    }
}

/// <summary>What an encoder is opened with (Audio: VT7; always empty in VT5).</summary>
public sealed record StreamInfo(int Width, int Height, string Fps, Time Start, Time Duration, int Frames,
    int Pictures, int Dpi, FrameFormat Format) {
    public System.Collections.Generic.IReadOnlyList<object> Audio { get; } = System.Array.Empty<object>();
}

/// <summary>One picture: sequence frames <c>Index</c> to <c>Index + Span - 1</c>, the first
/// at <c>Time</c>; <c>Damage</c>, when not null, the regions outside which the pixels are the
/// previous picture's (a hint, VT-105).</summary>
public sealed record Picture(int Index, int Span, Time Time, int Width, int Height, byte[] Pixels, RasterRect[] Damage);

/// <summary>Makes a file of a frame sequence.</summary>
public interface IEncoder {
    string Name { get; }
    EncoderCapabilities Capabilities { get; }
    IEncoderSession Open(StreamInfo info, System.IO.Stream output);
}

/// <summary>One stream: Frame once a picture, in order, then Finish once (the bytes written).</summary>
public interface IEncoderSession {
    void Frame(Picture p);
    long Finish();
    /// <summary>One sentence about the stream. Ignored by default.</summary>
    void Notice(string sentence) { }
}

/// <summary>nome's kin encoders.</summary>
public static class Encoders {
    /// <summary><c>gif</c>, <c>apng</c> or <c>png</c> (a PNG datastream a sequence frame).</summary>
    public static IEncoder Builtin(string name) {
        int kind = Nome.Vtenc.VeKind(System.Text.Encoding.UTF8.GetBytes(name));
        if (kind < 0) throw NomeException.Of(new System.ArgumentException("`" + name + "` is not a built-in encoder nome knows. Say one of: gif, apng, png."));
        return new BuiltinEncoder(name, kind);
    }

    sealed class BuiltinEncoder : IEncoder {
        readonly int kind;
        public string Name { get; }
        internal BuiltinEncoder(string name, int kind) { Name = name; this.kind = kind; }
        public EncoderCapabilities Capabilities => new(new[] { "rgba8" }, kind != Nome.Vtenc.VeGif());
        public IEncoderSession Open(StreamInfo info, System.IO.Stream output) {
            var s = new Session(kind, output);
            var r = info.Fps.Split('/');
            var rf = Nome.Port.NewBytes();
            if (Nome.Vtenc.VeOpen(kind, s.st, info.Width, info.Height, int.Parse(r[0]), int.Parse(r[1]),
                    info.Pictures, info.Dpi, s.o, rf) != 0)
                throw new System.InvalidOperationException(System.Text.Encoding.UTF8.GetString(Nome.Port.BytesBlob(rf)));
            s.Flush();
            return s;
        }
    }

    sealed class Session : IEncoderSession {
        readonly int kind;
        readonly System.IO.Stream output;
        internal readonly Nome.Port.Cells st = Nome.Port.NewCells(), o = Nome.Port.NewCells();
        long written;
        internal Session(int kind, System.IO.Stream output) { this.kind = kind; this.output = output; }
        internal void Flush() {
            int n = Nome.Port.CellsLen(o);
            var b = new byte[n];
            for (int i = 0; i < n; i++) b[i] = (byte) Nome.Port.CellsAt(o, i);
            output.Write(b, 0, n);
            written += n;
        }
        public void Frame(Picture p) {
            var d = Nome.Port.NewCells();
            if (p.Damage == null) Nome.Port.CellsPush(d, -1);
            else {
                Nome.Port.CellsPush(d, p.Damage.Length);
                foreach (var q in p.Damage) { Nome.Port.CellsPush(d, q.X0); Nome.Port.CellsPush(d, q.Y0); Nome.Port.CellsPush(d, q.X1); Nome.Port.CellsPush(d, q.Y1); }
            }
            var rf = Nome.Port.NewBytes();
            if (Nome.Vtenc.VeFrame(kind, st, p.Index, p.Span, p.Pixels, d, o, rf) != 0)
                throw new System.InvalidOperationException(System.Text.Encoding.UTF8.GetString(Nome.Port.BytesBlob(rf)));
            Flush();
        }
        public long Finish() {
            var rf = Nome.Port.NewBytes();
            if (Nome.Vtenc.VeFinish(kind, st, o, rf) != 0)
                throw new System.InvalidOperationException(System.Text.Encoding.UTF8.GetString(Nome.Port.BytesBlob(rf)));
            Flush();
            return written;
        }
    }
}
