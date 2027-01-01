namespace Nome;

// VT6: THE MEDIADECODER PORT (SPEC-VT 4, design §4.4, VT-180..). nome
// decodes no media (owner decision): a `<video>`'s picture at media time m is
// the decoder's. The port has the raster and encoder ports' shape -- a name,
// capabilities, and an Open that starts a SESSION, one a source -- and it is
// given the bytes the Resource port loaded for the element's `src`, never a
// URL to fetch. Everything the clock means is kin's (`nome.vtmedia`): this
// file loads the sources, asks for pictures and keeps them.

/// <summary>What a decoder knows of a source once it is open. <c>Duration</c> is exact (a
/// default <see cref="Time"/> when unknown: the medium never ends or wraps); <c>Width</c>
/// and <c>Height</c> its natural picture size (0 when it has no video); <c>Fps</c> its frame
/// rate as <c>N/D</c>, "" when unknown; <c>Primaries</c> and <c>Transfer</c> its colour tags
/// ("" for sRGB, the only ones nome reads until VT-P1b).</summary>
public sealed record MediaInfo(Time Duration = default, int Width = 0, int Height = 0, string Fps = "",
    bool HasAudio = false, string Primaries = "", string Transfer = "");

/// <summary>The picture at media time <c>Time</c>: the decoder's frame with the greatest
/// presentation time &lt;= Time. <c>Width</c> and <c>Height</c> are the size nome would draw
/// it at (the preset's raster scale, never above the natural size), <c>Format</c> the pixel
/// record nome would like; both are hints -- nome scales and converts whatever arrives.</summary>
public sealed record MediaRequest(Time Time, int Width, int Height, FrameFormat Format);

/// <summary>A decoder's answer: <c>Width</c> x <c>Height</c> pixels in <c>Format</c>
/// (<c>rgba8</c>, premultiplied, or <c>rgba8-straight</c>), rows top to bottom, and the
/// frame's actual presentation time. A frame with null <c>Pixels</c> is absent: the
/// element shows its poster, or nothing.</summary>
public sealed record MediaFrame(Time Time, int Width, int Height, string Format, byte[] Pixels);

/// <summary>Opens media sources. An exception from any call fails the render that needed
/// it with <c>media-decoder-failed</c> (a <see cref="NomeException"/>); the scene stays
/// usable and asks again next time.</summary>
public interface IMediaDecoder {
    string Name { get; }
    /// <summary>Words (<c>video</c>, <c>audio-probe</c>); unknown ones are ignored.</summary>
    System.Collections.Generic.IReadOnlyList<string> Capabilities { get; }
    IMediaSession Open(byte[] blob, string url);
}

/// <summary>One open source. <see cref="Frame"/> may be called from several threads of one
/// scene, one at a time (nome serialises a session's calls).</summary>
public interface IMediaSession {
    MediaInfo Info();
    MediaFrame Frame(MediaRequest req);
    void Close();
    /// <summary>One sentence about the source (what it is, what it cost). Ignored by default.</summary>
    void Notice(string sentence) { }
}

public sealed partial class Scene : System.IDisposable {
    // A scene's media: the log the creation walk wrote, the source table, the
    // open sessions and the `media-bytes` memo of pictures.
    sealed class SceneMedia {
        internal readonly Nome.Port.Cells ml = Nome.Port.NewCells(), mk = Nome.Port.NewCells();
        internal Nome.Port.Cells msrc = Nome.Port.NewCells();
        internal readonly Nome.Port.Bytes mn = Nome.Port.NewBytes();
        internal string @base = "";
        internal byte[] baseBytes = System.Array.Empty<byte>();
        internal bool ready;
        internal readonly System.Collections.Generic.Dictionary<int, IMediaSession> sessions = new();
        internal readonly object mu = new();
        // pictures: the memo, by (source, presentation time, size); asked: the
        // request memo, by (source, media time, size), naming a picture's key.
        internal System.Collections.Generic.Dictionary<string, MediaPicture> pictures = new();
        internal System.Collections.Generic.Dictionary<string, string> asked = new();
        internal long bytes, clock;
    }

    sealed class MediaPicture {
        internal Image im;
        internal long size, used;
    }

    readonly SceneMedia media = new();

    // Starts the media log on the base tree: what a `src` resolves against,
    // and every media element of the base at time 0.
    void MediaBegin(TreeBuilder tb, Engine.Config cfg) {
        var b = Nome.Port.NewBytes();
        Nome.Morph.VtBaseUrl(tb.nodes, tb.attrs, tb.text, tb.doc, U(cfg.BaseURL ?? ""), b);
        media.baseBytes = Nome.Port.BytesBlob(b);
        media.@base = S(b);
        Nome.Vtmedia.VmBegin(tb.nodes, tb.attrs, tb.text, tb.doc, media.baseBytes, media.ml, media.mk, media.mn);
    }

    // The creation walk's apply, which also writes the media log.
    bool Record(State w, int to, Nome.Port.Bytes diag, Nome.Port.Bytes rf) =>
        Nome.Morph.VtApplyMedia(w.nodes, w.attrs, w.text, doc, body, t, hd, cue, order,
            w.count, to, w.org, w.undo, diag, strict, rf, media.ml, media.mk, media.mn) >= 0;

    static string UrlOf(SceneMedia m, int line) {
        var u = Nome.Port.NewBytes();
        Nome.Vtmedia.VmLine(m.mn, line, u);
        return S(u);
    }

    // Opens every source the log names, once a scene (VT-181): the Resource
    // port loads its bytes and the decoder opens them. With no decoder nothing
    // is loaded. A decoder that fails is `media-decoder-failed` and the setup
    // runs again at the next render.
    void MediaSetup(FrameEngine se) {
        var m = media;
        if (m.ready) return;
        using var scope = se.e.Scope();
        var dec = e.Cfg.Decoder;
        var srcs = Nome.Port.NewCells();
        Nome.Vtmedia.VmSources(m.ml, srcs);
        if (dec != null && Nome.Port.CellsLen(srcs) > 0) {
            var res = new Nome.Resources(m.@base);
            for (int i = 0; i < e.Cfg.ResolverScheme.Count; i++) res.Resolver(e.Cfg.ResolverScheme[i], e.Cfg.ResolverFn[i]);
            for (int i = 0; i < Nome.Port.CellsLen(srcs); i++) {
                int line = Nome.Port.CellsAt(srcs, i);
                if (m.sessions.ContainsKey(line)) continue;
                string url = UrlOf(m, line);
                var o = res.Get(url);
                if (o.Kind != Nome.Resources.FOUND) {
                    Nome.Vtmedia.VmSourcePut(m.msrc, line, Nome.Vtmedia.VsFailed(), o.Kind, System.Array.Empty<byte>(), 0, 0, 0);
                    continue;
                }
                string name = dec.Name;
                IMediaSession sess;
                try { sess = dec.Open(o.Bytes, url); }
                catch (System.Exception x) when (x is not System.OutOfMemoryException) {
                    throw Refuse("media-decoder-failed: the `" + name + "` decoder could not open " + url + ": " + x.Message);
                }
                if (sess == null)
                    throw Refuse("media-decoder-failed: the `" + name + "` decoder opened " + url + " as nothing");
                m.sessions[line] = sess;
                MediaInfo info;
                try { info = sess.Info(); }
                catch (System.Exception x) when (x is not System.OutOfMemoryException) {
                    throw Refuse("media-decoder-failed: the `" + name + "` decoder could not open " + url + ": " + x.Message);
                }
                string dur = info.Duration.text ?? "";
                if (Nome.Vtmedia.VmSourcePut(m.msrc, line, Nome.Vtmedia.VsOpen(), 0, U(dur), info.Width, info.Height,
                        info.HasAudio ? 1 : 0) != 1)
                    throw Refuse("media-decoder-failed: the `" + name + "` decoder gave " + url + " the duration `" + dur + "`, which is not a time");
            }
        }
        var notes = Nome.Port.NewBytes();
        Nome.Vtmedia.VmNotes(m.ml, m.msrc, m.mn, notes);
        diags.AddRange(ParseDiagnostics(S(notes)));
        m.ready = true;
    }

    // The pictures of time t at raster dpi (`vm-frames`): a row a connected
    // `<video>` with a source. The rows are the frame's media fingerprint.
    Nome.Port.Cells MediaRows(Time at, int dpi) {
        var rows = Nome.Port.NewCells();
        var (tn, td) = AnimRun.Rational(at.text);
        Nome.Vtmedia.VmFrames(media.ml, media.msrc, tn, td, dpi, rows);
        return rows;
    }

    static int FrameDpi(FrameEngine se) =>
        se.e.Cfg.Settings.TryGetValue(Nome.Settings.SkRasterDpi(), out var v) ? v : 96;

    // Gives each `<video>` of rows its picture in d (SPEC-VT 4.3): the poster
    // while the show-poster flag is set and it has one, else the decoder's
    // frame at its position, else the poster, else nothing.
    void AttachMedia(Document d, Nome.Port.Cells rows) {
        int stride = Nome.Vtmedia.VfStride();
        for (int r = 0; r + stride <= Nome.Port.CellsLen(rows); r += stride) {
            int el = Nome.Port.CellsAt(rows, r);
            if (Nome.Port.CellsAt(rows, r + 3) != 1) continue;
            var have = d.MediaImageOf(el);
            if (Nome.Port.CellsAt(rows, r + 1) == 1 && have != null && have.Kind != "") continue;
            var im = Picture(rows, r);
            if (im == null) continue;
            d.SetImage(el, im, Nome.Srcset.SsOne());
        }
    }

    // Row r's picture: from the memo, or asked of the source's session and
    // kept under `media-bytes`, least recently used let go first.
    Image Picture(Nome.Port.Cells rows, int r) {
        var m = media;
        lock (m.mu) {
            int src = Nome.Port.CellsAt(rows, r + 2);
            int nw = Nome.Port.CellsAt(rows, r + 4), nh = Nome.Port.CellsAt(rows, r + 5);
            int rw = Nome.Port.CellsAt(rows, r + 6), rh = Nome.Port.CellsAt(rows, r + 7);
            var atb = Nome.Port.NewBytes();
            Nome.Vtmedia.VmTimeText(rows, r + 8, atb);
            string at = S(atb);
            string ask = src + "\0" + at + "\0" + rw + "x" + rh;
            m.clock++;
            if (m.asked.TryGetValue(ask, out var k0) && m.pictures.TryGetValue(k0, out var hit)) {
                hit.used = m.clock;
                return hit.im;
            }
            if (!m.sessions.TryGetValue(src, out var sess) || sess == null) return null;
            string name = e.Cfg.Decoder?.Name ?? "";
            string url = UrlOf(m, src);
            MediaFrame f;
            try { f = sess.Frame(new MediaRequest(new Time(at), rw, rh, FrameFormat.Of("rgba8"))); }
            catch (System.Exception x) when (x is not System.OutOfMemoryException) {
                throw Refuse("media-decoder-failed: the `" + name + "` decoder failed on " + url + " at " + at + ": " + x.Message);
            }
            if (f == null || f.Pixels == null) return null;
            int straight = 0;
            switch (f.Format ?? "") {
            case "": case "rgba8": break;
            case "rgba8-straight": straight = 1; break;
            default:
                throw Refuse("media-decoder-failed: the `" + name + "` decoder answered " + url + " at " + at + " in `" + f.Format + "`; nome takes rgba8 and rgba8-straight");
            }
            var pts = Nome.Port.NewCells();
            string ptsIn = f.Time.text ?? "";
            if (ptsIn == "" || Nome.Vtmedia.VmParseTime(U(ptsIn), pts, 0) != 1)
                throw Refuse("media-decoder-failed: the `" + name + "` decoder answered " + url + " at " + at + " with the presentation time `" + ptsIn + "`, which is not a time");
            var ptsText = Nome.Port.NewBytes();
            Nome.Vtmedia.VmTimeText(pts, 0, ptsText);
            string key = src + "\0" + S(ptsText) + "\0" + f.Width + "x" + f.Height;
            m.asked[ask] = key;
            if (m.pictures.TryGetValue(key, out var same)) {
                same.used = m.clock;
                return same.im;
            }
            var png = Nome.Port.NewBytes();
            var info = Nome.Port.NewCells();
            var kind = Nome.Port.NewBytes();
            if (Nome.Vtmedia.VmFrameImage(f.Pixels, straight, f.Width, f.Height, nw, nh, png, info, kind) != 1)
                throw Refuse("media-decoder-failed: the `" + name + "` decoder answered " + url + " at " + at + " with " + f.Pixels.Length + " bytes for " + f.Width + "x" + f.Height + " pixels");
            var blob = Nome.Port.BytesBlob(png);
            var im = new Image { Width = nw, Height = nh, Kind = S(kind), Bytes = blob };
            im.Info = info;
            var p = new MediaPicture { im = im, size = blob.Length, used = m.clock };
            m.pictures[key] = p;
            m.bytes += p.size;
            long budget = Nome.Limits.LkBound(Nome.Limits.LkMediaBytes());
            while (m.bytes > budget && m.pictures.Count > 1) {
                string oldest = null;
                long least = -1;
                foreach (var kv in m.pictures) {
                    var q = kv.Value;
                    if (q == p) continue;
                    if (least < 0 || q.used < least || (q.used == least && string.CompareOrdinal(kv.Key, oldest) < 0)) {
                        oldest = kv.Key; least = q.used;
                    }
                }
                if (oldest == null) break;
                m.bytes -= m.pictures[oldest].size;
                m.pictures.Remove(oldest);
            }
            return im;
        }
    }

    /// <summary>Closes the scene's media sessions (a scene made with a <c>MediaDecoder</c>
    /// holds one a source); the scene renders again after it, reopening them. A session
    /// that fails to close is <c>media-decoder-failed</c>, after the rest are closed.</summary>
    public void Close() => NomeException.Guard<int>(() => {
        lock (mu) {
            var errs = new System.Collections.Generic.List<string>();
            foreach (var kv in media.sessions) {
                try { kv.Value.Close(); }
                catch (System.Exception x) when (x is not System.OutOfMemoryException) { errs.Add(x.Message); }
            }
            media.sessions.Clear();
            media.ready = false;
            media.msrc = Nome.Port.NewCells();
            lock (media.mu) {
                media.pictures = new();
                media.asked = new();
                media.bytes = 0;
            }
            if (errs.Count > 0) throw Refuse("media-decoder-failed: closing: " + string.Join("; ", errs));
            return 0;
        }
    });

    /// <summary>Closes the media sessions like <see cref="Close"/>, without throwing.</summary>
    void System.IDisposable.Dispose() {
        try { Close(); } catch (NomeException) { }
    }
}
