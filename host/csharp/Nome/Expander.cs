// What an embedder registers against a tag name -- SPEC §2.0's stage 0.
//
// A DELEGATE, which is C#'s spelling of the same thing the other hosts take: an
// expander that needs state of its own closes over it, and a component library's
// template travels that way.

namespace nome;

public delegate nome.Answer Expander(nome.Context ctx);
