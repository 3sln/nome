package com._3sln.nome;

import java.nio.charset.StandardCharsets;
import java.util.HashMap;
import java.util.Map;

/**
 * A scene's media (VT6): the log the creation walk wrote, the source table,
 * the open sessions and the {@code media-bytes} memo of pictures. The clock is
 * kin's ({@code nome.vtmedia}); this loads sources, asks for pictures and keeps
 * them.
 */
final class SceneMedia {
    private static final java.nio.charset.Charset U = StandardCharsets.UTF_8;
    final Port.Cells ml = Port.newCells(), mk = Port.newCells();
    Port.Cells msrc = Port.newCells();
    final Port.Bytes mn = Port.newBytes();
    String base = "";
    boolean ready;
    final Map<Integer, MediaDecoder.Session> sessions = new HashMap<>();
    /** The memo by (source, presentation time, size); asked names a picture's key by (source, media time, size). */
    private Map<String, Pic> pictures = new HashMap<>();
    private Map<String, String> asked = new HashMap<>();
    private long bytes, clock;

    private static final class Pic {
        final Image im; final long size; long used;
        Pic(Image im, long size, long used) { this.im = im; this.size = size; this.used = used; }
    }

    /** Starts the media log on the base tree: what a {@code src} resolves against, and every media element of the base at time 0. */
    void begin(Engine.Config c, TreeBuilder t) {
        Port.Bytes b = Port.newBytes();
        Morph.vtBaseUrl(t.nodes, t.attrs, t.text, t.doc, (c.baseURL == null ? "" : c.baseURL).getBytes(U), b);
        base = new String(Port.bytesBlob(b), U);
        Vtmedia.vmBegin(t.nodes, t.attrs, t.text, t.doc, Port.bytesBlob(b), ml, mk, mn);
    }

    static String why(Throwable x) {
        String m = x.getMessage();
        return m == null ? x.toString() : m;
    }

    /** Row r's picture: from the memo, or asked of the source's session and kept under {@code media-bytes}, least recently used let go first. */
    synchronized Image picture(MediaDecoder dec, Port.Cells rows, int r) {
        int src = Port.cellsAt(rows, r + 2);
        int nw = Port.cellsAt(rows, r + 4), nh = Port.cellsAt(rows, r + 5);
        int rw = Port.cellsAt(rows, r + 6), rh = Port.cellsAt(rows, r + 7);
        Port.Bytes atb = Port.newBytes();
        Vtmedia.vmTimeText(rows, r + 8, atb);
        String at = new String(Port.bytesBlob(atb), U);
        String ask = src + "\0" + at + "\0" + rw + "x" + rh;
        clock++;
        String hit = asked.get(ask);
        if (hit != null) {
            Pic p = pictures.get(hit);
            if (p != null) { p.used = clock; return p.im; }
        }
        MediaDecoder.Session sess = sessions.get(src);
        if (sess == null) return null;
        Port.Bytes urlb = Port.newBytes();
        Vtmedia.vmLine(mn, src, urlb);
        String url = new String(Port.bytesBlob(urlb), U);
        String name = dec.name();
        MediaDecoder.Frame f;
        try {
            f = sess.frame(new MediaDecoder.Request(new Time(at), rw, rh, Encoder.FrameFormat.of("rgba8")));
        } catch (Exception x) {
            throw new IllegalStateException("media-decoder-failed: the `" + name + "` decoder failed on " + url + " at " + at + ": " + why(x));
        }
        if (f == null || f.pixels == null) return null;
        int straight = 0;
        String fmt = f.format == null ? "" : f.format;
        if (fmt.equals("rgba8-straight")) straight = 1;
        else if (!fmt.isEmpty() && !fmt.equals("rgba8"))
            throw new IllegalStateException("media-decoder-failed: the `" + name + "` decoder answered " + url + " at " + at + " in `" + fmt + "`; nome takes rgba8 and rgba8-straight");
        String pt = f.time == null ? "" : f.time.text;
        Port.Cells pts = Port.newCells();
        if (pt.isEmpty() || Vtmedia.vmParseTime(pt.getBytes(U), pts, 0) != 1)
            throw new IllegalStateException("media-decoder-failed: the `" + name + "` decoder answered " + url + " at " + at + " with the presentation time `" + pt + "`, which is not a time");
        Port.Bytes ptb = Port.newBytes();
        Vtmedia.vmTimeText(pts, 0, ptb);
        String key = src + "\0" + new String(Port.bytesBlob(ptb), U) + "\0" + f.width + "x" + f.height;
        asked.put(ask, key);
        Pic have = pictures.get(key);
        if (have != null) { have.used = clock; return have.im; }
        Port.Bytes png = Port.newBytes(), kind = Port.newBytes();
        Port.Cells info = Port.newCells();
        if (Vtmedia.vmFrameImage(f.pixels, straight, f.width, f.height, nw, nh, png, info, kind) != 1)
            throw new IllegalStateException("media-decoder-failed: the `" + name + "` decoder answered " + url + " at " + at + " with " + f.pixels.length + " bytes for " + f.width + "x" + f.height + " pixels");
        Image im = new Image();
        im.width = nw; im.height = nh; im.kind = new String(Port.bytesBlob(kind), U); im.info = info; im.bytes = Port.bytesBlob(png);
        Pic p = new Pic(im, im.bytes.length, clock);
        pictures.put(key, p);
        bytes += p.size;
        long budget = Limits.lkBound(Limits.lkMediaBytes());
        while (bytes > budget && pictures.size() > 1) {
            String oldest = null;
            long least = -1;
            for (Map.Entry<String, Pic> en : pictures.entrySet()) {
                Pic q = en.getValue();
                if (q != p && (least < 0 || q.used < least || (q.used == least && en.getKey().compareTo(oldest) < 0))) {
                    oldest = en.getKey(); least = q.used;
                }
            }
            if (oldest == null) break;
            bytes -= pictures.get(oldest).size;
            pictures.remove(oldest);
        }
        return im;
    }

    /** Closes every session; the scene renders again after it, reopening them. Answers the failures' messages. */
    synchronized String close() {
        StringBuilder errs = new StringBuilder();
        for (MediaDecoder.Session s : sessions.values()) {
            try { s.close(); } catch (Exception x) { if (errs.length() > 0) errs.append("; "); errs.append(why(x)); }
        }
        sessions.clear();
        ready = false;
        msrc = Port.newCells();
        pictures = new HashMap<>();
        asked = new HashMap<>();
        bytes = 0;
        return errs.toString();
    }
}
