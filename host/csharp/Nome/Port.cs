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
}
