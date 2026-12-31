package com._3sln.nome;

/** The SDK's session behind the port's: header words become a {@link RasterUnit},
 *  as Go's `rasterUnitOf`. Package-private: what the engine hands the port. */
final class RasterPortAdapter implements Port.RasterPortSession {
    private static String rasterWord(int field, int code) {
        Port.Bytes out = Port.newBytes();
        if (field < 0) Rasterroute.rrUnitWord(code, out); else Frameformat.ffWord(field, code, out);
        return new String(Port.bytesBlob(out), java.nio.charset.StandardCharsets.UTF_8);
    }

    private final RasterSession session;
    RasterPortAdapter(RasterSession session) { this.session = session; }

    public void define(long id, String kind, int w, int h, int flags, byte[] data) throws Exception {
        session.define(new RasterResource(id, kind, w, h, flags, data));
    }

    public void render(int[] c, byte[] tape, byte[] dst) throws Exception {
        RasterFrameFormat format = new RasterFrameFormat(rasterWord(0, c[5]), rasterWord(1, c[6]), rasterWord(2, c[7]),
            rasterWord(3, c[8]), c[9], rasterWord(5, c[10]));
        RasterDamage damage = null;
        if (c[17] >= 0) {
            java.util.List<RasterRect> regions = new java.util.ArrayList<>();
            for (int i = 0; i < c[17]; i++)
                regions.add(new RasterRect(c[18 + 4 * i], c[19 + 4 * i], c[20 + 4 * i], c[21 + 4 * i]));
            damage = new RasterDamage(Port.rasterId(c[15], c[16]), regions);
        }
        session.render(new RasterUnit(rasterWord(-1, c[0]), c[1], c[2], c[3], c[4], format,
            Port.rasterId(c[11], c[12]), Port.rasterId(c[13], c[14]), damage, tape), dst);
    }

    public void notice(String note) { session.notice(note); }

    public void close() throws Exception { session.close(); }
}
