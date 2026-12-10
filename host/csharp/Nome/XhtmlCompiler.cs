#if !NOME_NOXHTML
namespace Nome;

/// <summary>
/// THE XHTML COMPILER (D1468): XML 1.0 + Namespaces into an XML
/// <see cref="TreeBuilder"/> through kin's <c>xr-document</c>, the reader SVG
/// images already use, in its document mode. OPTIONAL: building with
/// <c>-p:DefineConstants=NOME_NOXHTML</c> leaves it out, and
/// <see cref="Engine.CompilerFor"/> answers null for <c>application/xhtml+xml</c>.
/// No DTD is loaded, no external entity fetched, entity expansion is bounded by
/// the <c>entities</c> limit (D1478, NOME_LIMIT_ENTITIES; a breach is a
/// <see cref="NomeException"/> of kind <c>limit</c>, D1484); the first well-formedness error is fatal and thrown
/// with its line and column, in kin's words (<c>xr-error-text</c>) after the
/// <c>nome: tree: </c> every tree refusal starts with.
/// </summary>
public sealed class XhtmlCompiler : ICompiler {
    public TreeBuilder Compile(byte[] source) => NomeException.Guard(() => Read(source));

    static TreeBuilder Read(byte[] source) {
        var t = TreeBuilder.ForXml();
        var err = Nome.Port.NewCells();
        if (Nome.Xmlread.XrDocument(source, t.nodes, t.attrs, t.text, err) < 0) {
            var text = Nome.Port.NewBytes();
            Nome.Xmlread.XrErrorText(err, text);
            throw NomeException.Tree(System.Text.Encoding.UTF8.GetString(Nome.Port.BytesBlob(text)));
        }
        return t;
    }
}
#endif
