// The C# half of nome's host ports.
//
// @kin:link:ns: nome.port

namespace nome;

public static class Port {
    // @kin:link:form:utf8-len: {:template "nome.Port.Utf8Len({0})" :arity 1}
    public static int Utf8Len(string s) {
        return System.Text.Encoding.UTF8.GetByteCount(s);
    }
}
