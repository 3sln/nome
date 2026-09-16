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
}
