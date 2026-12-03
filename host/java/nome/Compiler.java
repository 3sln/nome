package nome;

/**
 * A front end (D1467): a document's bytes, in the format it reads, into a
 * built DOM for {@link Engine#expandTree}. A third-party parser implements
 * it, or simply builds a {@link TreeBuilder}; nothing needs registering.
 */
public interface Compiler {
    TreeBuilder compile(byte[] source);

    /** nome's WHATWG HTML parser. It never fails: HTML has no fatal errors. */
    Compiler HTML = TreeBuilder::compileHtml;

}

/** D1468 puts nome's XHTML compiler here; a build without it answers null. */
final class Compilers {
    private Compilers() {}
    static Compiler xhtml() { return null; }
}
