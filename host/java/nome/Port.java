// The Java half of nome's host ports.
//
// @kin:link:ns: nome.port

package nome;

import java.nio.charset.StandardCharsets;

public final class Port {
    // @kin:link:form:utf8-len: {:template "nome.Port.utf8Len({0})" :arity 1}
    public static int utf8Len(String s) {
        return s.getBytes(StandardCharsets.UTF_8).length;
    }

    // @kin:link:form:blob-len: {:template "nome.Port.blobLen({0})" :arity 1}
    public static int blobLen(byte[] b) {
        return b.length;
    }

    // @kin:link:form:blob-u8: {:template "nome.Port.blobU8({0}, {1})" :arity 2}
    //
    // `& 0xFF` IS JAVA'S ALONE. Its `byte` is signed, so `b[i]` is -1 where
    // every other target reads 255 -- and a kin source that had to know that
    // would be a kin source that knew which language it was.
    public static int blobU8(byte[] b, int i) {
        return b[i] & 0xFF;
    }

    // @kin:link:form:blob-u16: {:template "nome.Port.blobU16({0}, {1})" :arity 2}
    public static int blobU16(byte[] b, int i) {
        return ((b[i] & 0xFF) << 8) | (b[i + 1] & 0xFF);
    }

    // @kin:link:form:blob-i16: {:template "nome.Port.blobI16({0}, {1})" :arity 2}
    public static int blobI16(byte[] b, int i) {
        return (short) blobU16(b, i);
    }

    // ---------------------------------------------------------- the Cells
    //
    // See the Rust half for why this exists and what the rule is.
    public static final class Cells {
        int[] v = new int[16];
        int n = 0;
    }

    public static Cells newCells() {
        return new Cells();
    }

    // @kin:link:form:cells-len: {:template "nome.Port.cellsLen({0})" :arity 1}
    public static int cellsLen(Cells c) {
        return c.n;
    }

    // @kin:link:form:cells-at: {:template "nome.Port.cellsAt({0}, {1})" :arity 2}
    public static int cellsAt(Cells c, int i) {
        if (i < 0 || i >= c.n) {
            throw new IndexOutOfBoundsException(i);
        }
        return c.v[i];
    }

    // @kin:link:form:cells-set: {:template "nome.Port.cellsSet({0}, {1}, {2})" :arity 3}
    public static void cellsSet(Cells c, int i, int v) {
        if (i < 0 || i >= c.n) {
            throw new IndexOutOfBoundsException(i);
        }
        c.v[i] = v;
    }

    // @kin:link:form:cells-push: {:template "nome.Port.cellsPush({0}, {1})" :arity 2}
    public static int cellsPush(Cells c, int v) {
        if (c.n == c.v.length) {
            int[] w = new int[c.v.length * 2];
            System.arraycopy(c.v, 0, w, 0, c.n);
            c.v = w;
        }
        c.v[c.n] = v;
        return c.n++;
    }

    // @kin:link:form:cells-drop: {:template "nome.Port.cellsDrop({0}, {1})" :arity 2}
    public static void cellsDrop(Cells c, int n) {
        if (n < 0 || n > c.n) {
            throw new IndexOutOfBoundsException(n);
        }
        c.n = n;
    }

    // @kin:link:form:sink-i32: {:template "nome.Port.sinkI32({0}, {1})" :arity 2}
    public static void sinkI32(StringBuilder s, int v) {
        s.append(v).append(' ');
    }

    // @kin:link:form:resource-get: {:template "nome.Port.resourceGet({0})" :arity 1 :throws true}
    // THROWS, which on the JVM is the whole of what `:throws true` asks for:
    // an exception unwinds and kin generates nothing at the call. Rust and Go
    // need the propagation written out; here the language already carries it.
    public static byte[] resourceGet(String url) {
        if (url.startsWith("file:")) {
            String path = url.substring(5);
            try {
                return java.nio.file.Files.readAllBytes(java.nio.file.Path.of(path));
            } catch (java.io.IOException e) {
                throw new RuntimeException("file: " + path + ": " + e.getMessage());
            }
        }
        if (url.startsWith("test:")) {
            return url.substring(5).getBytes(StandardCharsets.UTF_8);
        }
        int colon = url.indexOf(':');
        String scheme = colon < 0 ? "" : url.substring(0, colon);
        throw new RuntimeException(
            "no resolver is registered for the `" + scheme + ":` scheme in `" + url
            + "` -- register one, or correct the URL. A scheme nome does not know"
            + " is an error rather than an empty resource.");
    }

    // @kin:link:form:clock-seconds: {:template "nome.Port.clockSeconds()" :arity 0}
    public static long clockSeconds() {
        String v = System.getenv("NOME_FIXED_TIME");
        if (v != null) return Long.parseLong(v);
        return System.currentTimeMillis() / 1000L;
    }

    // @kin:link:form:entropy-u32: {:template "nome.Port.entropyU32({0})" :arity 1}
    public static int entropyU32(int i) {
        String v = System.getenv("NOME_FIXED_ENTROPY");
        long seed = v != null ? Long.parseLong(v) : System.nanoTime() % 1000000000L;
        return mix(seed, i);
    }

    // See the Rust half: the index is mixed BEFORE any shift.
    private static int mix(long seed, int i) {
        long z = seed + i * -7046029254386353131L;
        z = (z ^ (z >>> 30)) * -4658895280553007687L;
        z = (z ^ (z >>> 27)) * -7723592293110705685L;
        return (int) (z >>> 31) & 0x7FFFFFFF;
    }

    // @kin:link:form:limit-of: {:template "nome.Port.limitOf({0})" :arity 1}
    public static int limitOf(int kind) {
        String name = limitName(kind);
        String v = System.getenv("NOME_LIMIT_" + name);
        if (v != null) { try { return Integer.parseInt(v); } catch (NumberFormatException e) {} }
        return limitDefault(kind);
    }

    // @kin:link:form:limit-breach: {:template "nome.Port.limitBreach({0}, {1})" :arity 2}
    public static int limitBreach(int kind, int actual) {
        String name = limitName(kind);
        throw new RuntimeException(
            "the " + name.toLowerCase().replace('_', ' ') + " limit is " + limitOf(kind)
            + " and this document reached " + actual + ". Raise it with NOME_LIMIT_"
            + name + ", or find out why the document needs that much -- a limit is"
            + " a bound on nome, not a statement about the document.");
    }

    private static String limitName(int kind) {
        switch (kind) {
            case 0: return "ROUNDS";
            case 1: return "DEPTH";
            case 2: return "NODES";
            case 3: return "BYTES";
            case 4: return "PAGES";
            case 5: return "RESOURCE";
            case 6: return "EXPANSIONS";
            default: return "UNKNOWN";
        }
    }

    private static int limitDefault(int kind) {
        switch (kind) {
            case 0: return 8;
            case 1: return 64;
            case 2: return 1000000;
            case 3: return 67108864;
            case 4: return 100000;
            case 5: return 33554432;
            case 6: return 100000;
            default: return 0;
        }
    }
}
