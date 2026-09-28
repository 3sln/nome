package nome;

/// What an embedder registers against a tag name -- SPEC §2.0's stage 0.
///
/// AN INTERFACE AND NOT A LAMBDA TYPE, so that an expander may hold state of
/// its own: a component library's expander is usually an object with a
/// template, and Java's functional interfaces accept a lambda anyway.
public interface Expander {
    nome.Answer expand(nome.Context ctx);
}
