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

/// <summary>The frame format names an encoder takes, best first, whether it keeps alpha (false: a
/// frame with transparency adds <c>vt-alpha-dropped</c>, once) and whether it takes audio (false:
/// a scene with sound adds <c>vt-audio-dropped</c>, once, and the plan's sources carry no bytes).</summary>
public sealed record EncoderCapabilities(System.Collections.Generic.IReadOnlyList<string> Formats, bool Alpha, bool Audio);

/// <summary>A sequence's sound (SPEC-VT 4, design 4.5, VT-200..): nome mixes nothing, so this is what
/// the encoder mixes. Segments are maximal stretches of one media element playing one source at one
/// rate, volume and muted state, clipped to the sequence. Times are exact; <c>At</c>, <c>Length</c>,
/// <c>From</c> and <c>To</c> are sample indices at <c>Rate</c> by one absolute mapping,
/// s(t) = floor(t*Rate + 1/2), so segments tile exactly. <c>Samples</c> is the output's length.
/// <c>Json</c> is the plan as <c>nome.vtaudio</c> writes it, the same bytes on every host.</summary>
public sealed record AudioPlan(int Rate, int Channels, string Layout, Time Start, Time Duration, long Samples,
    System.Collections.Generic.IReadOnlyList<AudioSource> Sources,
    System.Collections.Generic.IReadOnlyList<AudioSegment> Segments, string Json);

/// <summary>One source the segments play: its URL (no fragment), the file name the plan gives it
/// (<c>source-0.wav</c>), and its bytes as the Resource port loaded them (null unless the encoder
/// takes audio).</summary>
public sealed record AudioSource(string Url, string File, byte[] Blob);

/// <summary>One stretch of sound: media element <c>Element</c> (the scene's media elements numbered
/// first seen first; <c>Tag</c> <c>video</c> or <c>audio</c>, <c>Id</c> its id attribute) plays
/// <c>Sources[Source]</c> from media time <c>In</c> to <c>Out</c> while the timeline runs from
/// <c>Start</c> to <c>End</c>, at <c>Rate</c> (exact decimal) and <c>Gain</c> (the volume, 0 to 1). A
/// <c>Muted</c> segment is silent: it is in the plan for editors, and a mixer plays none of it.
/// <c>At</c> and <c>Length</c> place it in the output, <c>From</c> and <c>To</c> its media, in
/// samples at the plan's rate.</summary>
public sealed record AudioSegment(int Element, string Tag, string Id, int Source, bool Muted,
    Time Start, Time End, Time In, Time Out, string Rate, string Gain, long At, long Length, long From, long To);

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

/// <summary>What an encoder is opened with.</summary>
public sealed record StreamInfo(int Width, int Height, string Fps, Time Start, Time Duration, int Frames,
    int Pictures, int Dpi, FrameFormat Format, AudioPlan Audio);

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
        public EncoderCapabilities Capabilities => new(new[] { "rgba8" }, kind != Nome.Vtenc.VeGif(), false);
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
