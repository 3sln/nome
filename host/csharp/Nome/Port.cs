// The C# half of nome's host ports.
//
// @kin:link:ns: nome.port

namespace nome;

public static class Port {
    // @kin:link:form:utf8-len: {:template "nome.Port.Utf8Len({0})" :arity 1}
    public static int Utf8Len(string s) {
        return System.Text.Encoding.UTF8.GetByteCount(s);
    }

    // @kin:link:form:blob-len: {:template "nome.Port.BlobLen({0})" :arity 1}
    public static int BlobLen(byte[] b) {
        return b.Length;
    }

    // @kin:link:form:blob-u8: {:template "nome.Port.BlobU8({0}, {1})" :arity 2}
    public static int BlobU8(byte[] b, int i) {
        return b[i];
    }

    // @kin:link:form:blob-u16: {:template "nome.Port.BlobU16({0}, {1})" :arity 2}
    public static int BlobU16(byte[] b, int i) {
        return (b[i] << 8) | b[i + 1];
    }

    // @kin:link:form:blob-i16: {:template "nome.Port.BlobI16({0}, {1})" :arity 2}
    public static int BlobI16(byte[] b, int i) {
        return (short) BlobU16(b, i);
    }

    // @kin:link:form:sink-i32: {:template "nome.Port.SinkI32({0}, {1})" :arity 2}
    public static void SinkI32(System.Text.StringBuilder s, int v) {
        s.Append(v).Append(' ');
    }

    // @kin:link:form:resource-get: {:template "nome.Port.ResourceGet({0})" :arity 1}
    public static byte[] ResourceGet(string url) {
        if (url.StartsWith("file:")) {
            string path = url.Substring(5);
            try {
                return System.IO.File.ReadAllBytes(path);
            } catch (System.IO.IOException e) {
                throw new System.Exception("file: " + path + ": " + e.Message);
            }
        }
        if (url.StartsWith("test:")) {
            return System.Text.Encoding.UTF8.GetBytes(url.Substring(5));
        }
        int colon = url.IndexOf(':');
        string scheme = colon < 0 ? "" : url.Substring(0, colon);
        throw new System.Exception(
            "no resolver is registered for the `" + scheme + ":` scheme in `" + url
            + "` -- register one, or correct the URL. A scheme nome does not know"
            + " is an error rather than an empty resource.");
    }

    // @kin:link:form:clock-seconds: {:template "nome.Port.ClockSeconds()" :arity 0}
    public static long ClockSeconds() {
        string v = System.Environment.GetEnvironmentVariable("NOME_FIXED_TIME");
        if (v != null) return long.Parse(v);
        return System.DateTimeOffset.UtcNow.ToUnixTimeSeconds();
    }

    // @kin:link:form:entropy-u32: {:template "nome.Port.EntropyU32({0})" :arity 1}
    public static int EntropyU32(int i) {
        string v = System.Environment.GetEnvironmentVariable("NOME_FIXED_ENTROPY");
        long seed = v != null ? long.Parse(v)
                              : System.DateTime.UtcNow.Ticks % 1000000000L;
        return Mix(seed, i);
    }

    // See the Rust half: the index is mixed BEFORE any shift.
    private static int Mix(long seed, int i) {
        unchecked {
            long z = seed + i * -7046029254386353131L;
            z = (z ^ (long)((ulong) z >> 30)) * -4658895280553007687L;
            z = (z ^ (long)((ulong) z >> 27)) * -7723592293110705685L;
            return (int)((ulong) z >> 31) & 0x7FFFFFFF;
        }
    }

    // @kin:link:form:limit-of: {:template "nome.Port.LimitOf({0})" :arity 1}
    public static int LimitOf(int kind) {
        string name = LimitName(kind);
        string v = System.Environment.GetEnvironmentVariable("NOME_LIMIT_" + name);
        if (v != null && int.TryParse(v, out int n)) return n;
        return LimitDefault(kind);
    }

    // @kin:link:form:limit-breach: {:template "nome.Port.LimitBreach({0}, {1})" :arity 2}
    public static int LimitBreach(int kind, int actual) {
        string name = LimitName(kind);
        throw new System.Exception(
            "the " + name.ToLower().Replace('_', ' ') + " limit is " + LimitOf(kind)
            + " and this document reached " + actual + ". Raise it with NOME_LIMIT_"
            + name + ", or find out why the document needs that much -- a limit is"
            + " a bound on nome, not a statement about the document.");
    }

    private static string LimitName(int kind) {
        switch (kind) {
            case 0: return "ROUNDS";
            case 1: return "DEPTH";
            case 2: return "NODES";
            case 3: return "BYTES";
            default: return "UNKNOWN";
        }
    }

    private static int LimitDefault(int kind) {
        switch (kind) {
            case 0: return 8;
            case 1: return 64;
            case 2: return 1000000;
            case 3: return 67108864;
            default: return 0;
        }
    }
}
