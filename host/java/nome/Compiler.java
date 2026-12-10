package com._3sln.nome;

/**
 * A front end (D1467): a document's bytes, in the format it reads, into a
 * built DOM for {@link Engine#expandTree}. A third-party parser implements
 * it, or simply builds a {@link TreeBuilder}; nothing needs registering.
 */
public interface Compiler {
    TreeBuilder compile(byte[] source);

    /** nome's WHATWG HTML parser. It never fails: HTML has no fatal errors. */
    Compiler HTML = source -> NomeException.guard(() -> TreeBuilder.compileHtml(source));

}

/**
 * nome's XHTML compiler when the build has it (D1468), else null: it lives in
 * its own file, {@code XhtmlCompiler.java}, which a build may leave out, so it
 * is found by name rather than linked.
 */
final class Compilers {
    private Compilers() {}
    static Compiler xhtml() {
        try {
            return (Compiler) Class.forName("com._3sln.nome.XhtmlCompiler").getDeclaredConstructor().newInstance();
        } catch (ReflectiveOperationException e) {
            return null;
        }
    }
}
