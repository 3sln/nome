package com._3sln.nome;

/// Where an expander's `acquire` goes -- SPEC §2.0.2, and dependency injection
/// for expanders.
///
/// CALLED `Provider` RATHER THAN ANYTHING NARROWER because what it hands back
/// is opaque to nome: a font a component wants measured, a database handle, a
/// clock -- the engine never looks inside one. It is not `ResourceProvider`,
/// because `resource` already means URL in this API and that is not this.
public interface Provider {
    /// Something for a key, with options the embedder and the expander agree
    /// about. Whatever it answers travels back to the expander untouched.
    Object acquire(String key, Object options);

    /// Give one back. Called once per acquisition, at a release or at the end
    /// of the run -- never twice, which is what the acquisition's own flag is
    /// for.
    void release(Object thing);
}
