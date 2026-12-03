package nome;

/**
 * THE XHTML COMPILER (D1468): XML 1.0 + Namespaces into an XML
 * {@link TreeBuilder} through kin's {@code xr-document}, the reader SVG images
 * already use, in its document mode. OPTIONAL: a build that leaves this one
 * file out (the Maven {@code noxhtml} profile) has no XHTML compiler, and
 * {@link Engine#compilerFor} answers null for {@code application/xhtml+xml}.
 * No DTD is loaded, no external entity fetched, entity expansion is budgeted;
 * the first well-formedness error is fatal and thrown with its line and column.
 */
public final class XhtmlCompiler implements Compiler {
    @Override
    public TreeBuilder compile(byte[] source) {
        TreeBuilder t = TreeBuilder.forXml();
        nome.Port.Cells err = nome.Port.newCells();
        if (nome.Xmlread.xrDocument(source, t.nodes, t.attrs, t.text, err) < 0) {
            int kind = nome.Port.cellsAt(err, 0);
            String reason = kind == nome.Xmlread.xeEncoding()
                ? "the bytes are not UTF-8 or BOM-marked UTF-16, or hold a character XML forbids"
                : kind == nome.Xmlread.xeEntityBudget() ? "entity expansion exceeds nome's budget"
                : "not well-formed or not namespace-well-formed";
            throw new IllegalArgumentException("nome: not well-formed XML at line " + nome.Port.cellsAt(err, 1)
                + ", column " + nome.Port.cellsAt(err, 2) + ": " + reason);
        }
        return t;
    }
}
