#if !NOME_NOXHTML
namespace nome;

/// <summary>
/// THE XHTML COMPILER (D1468): XML 1.0 + Namespaces into an XML
/// <see cref="TreeBuilder"/> through kin's <c>xr-document</c>, the reader SVG
/// images already use, in its document mode. OPTIONAL: building with
/// <c>-p:DefineConstants=NOME_NOXHTML</c> leaves it out, and
/// <see cref="Engine.CompilerFor"/> answers null for <c>application/xhtml+xml</c>.
/// No DTD is loaded, no external entity fetched, entity expansion is budgeted;
/// the first well-formedness error is fatal and thrown with its line and column.
/// </summary>
public sealed class XhtmlCompiler : ICompiler {
    public TreeBuilder Compile(byte[] source) {
        var t = TreeBuilder.ForXml();
        var err = nome.Port.NewCells();
        if (nome.Xmlread.XrDocument(source, t.nodes, t.attrs, t.text, err) < 0) {
            int kind = nome.Port.CellsAt(err, 0);
            string reason = kind == nome.Xmlread.XeEncoding()
                ? "the bytes are not UTF-8 or BOM-marked UTF-16, or hold a character XML forbids"
                : kind == nome.Xmlread.XeEntityBudget() ? "entity expansion exceeds nome's budget"
                : "not well-formed or not namespace-well-formed";
            throw new System.ArgumentException("nome: not well-formed XML at line " + nome.Port.CellsAt(err, 1)
                + ", column " + nome.Port.CellsAt(err, 2) + ": " + reason);
        }
        return t;
    }
}
#endif
