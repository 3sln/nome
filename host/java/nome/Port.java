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

    // @kin:link:form:sink-i32: {:template "nome.Port.sinkI32({0}, {1})" :arity 2}
    public static void sinkI32(StringBuilder s, int v) {
        s.append(v).append(' ');
    }

    // @kin:link:form:resource-get: {:template "nome.Port.resourceGet({0})" :arity 1}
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
}
