package nome;

/**
 * THE XHTML COMPILER (D1468): XML 1.0 + Namespaces into an XML
 * {@link TreeBuilder} through kin's {@code xr-document}, the reader SVG images
 * already use, in its document mode. OPTIONAL: a build that leaves this one
 * file out (the Maven {@code noxhtml} profile) has no XHTML compiler, and
 * {@link Engine#compilerFor} answers null for {@code application/xhtml+xml}.
 * No DTD is loaded, no external entity fetched, entity expansion is bounded by
 * the {@code entities} limit (D1478, NOME_LIMIT_ENTITIES; a breach throws, as
 * every limit's does); the first well-formedness error is fatal and thrown
 * with its line and column, in kin's words ({@code xr-error-text}) after the
 * {@code nome: tree: } every tree refusal starts with.
 */
public final class XhtmlCompiler implements Compiler {
    @Override
    public TreeBuilder compile(byte[] source) { return NomeException.guard(() -> read(source)); }

    private static TreeBuilder read(byte[] source) {
        TreeBuilder t = TreeBuilder.forXml();
        nome.Port.Cells err = nome.Port.newCells();
        if (nome.Xmlread.xrDocument(source, t.nodes, t.attrs, t.text, err) < 0) {
            nome.Port.Bytes text = nome.Port.newBytes();
            nome.Xmlread.xrErrorText(err, text);
            throw NomeException.tree(""
                + new String(nome.Port.bytesBlob(text), java.nio.charset.StandardCharsets.UTF_8));
        }
        return t;
    }
}
