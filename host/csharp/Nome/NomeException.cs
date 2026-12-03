namespace nome;

/// <summary>
/// Every failure an SDK entry point throws (D1484): a refusal, a limit breach, a
/// broken executor contract, a document that is not a tree, a configuration nome
/// does not have, or a bug in nome. <see cref="Kind"/> is the same word in every
/// SDK -- <c>limit</c>, <c>refused</c>, <c>tree</c>, <c>config</c>,
/// <c>executor</c> or <c>internal</c> -- and <see cref="Name"/> the named
/// diagnostic (<c>pdf-ua-figure-alt</c>, <c>pixels-total</c>), from kin's table
/// (<c>nome.diag</c>). The message is the diagnostic's sentence, as nome words it
/// in every host; <c>internal</c> is no diagnostic nome names (a bug in nome, or
/// an embedder callback's own exception), and its inner exception keeps the
/// original one and its stack.
/// </summary>
public sealed class NomeException : System.Exception {
    /// <summary><c>limit</c>, <c>refused</c>, <c>tree</c>, <c>config</c>, <c>executor</c> or <c>internal</c>.</summary>
    public string Kind { get; }

    /// <summary>The named diagnostic, or "" for one with no name.</summary>
    public string Name { get; }

    internal NomeException(string kind, string name, string message, System.Exception inner)
        : base(message, inner) {
        Kind = kind;
        Name = name;
    }

    static string Word(int kind) {
        var w = nome.Port.NewBytes();
        nome.Diag.DgKindWord(kind, w);
        return System.Text.Encoding.UTF8.GetString(nome.Port.BytesBlob(w));
    }

    /// <summary>The exception a diagnostic's sentence is, by kin's table.</summary>
    internal static NomeException Diagnosed(string message, System.Exception inner) {
        var b = System.Text.Encoding.UTF8.GetBytes(message);
        var n = nome.Port.NewBytes();
        nome.Diag.DgName(b, n);
        string kind = Word(nome.Diag.DgKind(b));
        string name = System.Text.Encoding.UTF8.GetString(nome.Port.BytesBlob(n));
        return new NomeException(kind, name, message, inner);
    }

    /// <summary>A configuration refusal the host words: kind <c>config</c>.</summary>
    internal static NomeException ConfigError(string message) =>
        new NomeException("config", Diagnosed(message, null).Name, message, null);

    /// <summary>A tree refusal, worded <c>nome: tree: WHAT</c> as every host words one.</summary>
    internal static NomeException Tree(string what) =>
        new NomeException("tree", "", "nome: tree: " + what, null);

    /// <summary>What an exception thrown inside the engine is.</summary>
    internal static NomeException Of(System.Exception e) {
        if (e is NomeException n) return n;
        // A platform exception's message alone ("Index was outside the bounds of
        // the array.") does not say what failed; its type does.
        string msg = e is System.ArgumentException || e is System.InvalidOperationException
                     || e.GetType() == typeof(System.Exception)
            ? (e is System.ArgumentException a && a.ParamName == null ? a.Message : e.Message)
            : e.GetType().FullName + ": " + e.Message;
        return Diagnosed(msg, e);
    }

    /// <summary><see cref="Of"/> for a <c>Config</c> setter: its refusal is a configuration error.</summary>
    internal static NomeException Config(System.Exception e) {
        var n = Of(e);
        if (n.Kind == "internal" || n.Kind == "config") return n;
        return new NomeException("config", n.Name, n.Message, n.InnerException);
    }

    /// <summary>Runs an entry point's work and throws only a <c>NomeException</c>.</summary>
    internal static T Guard<T>(System.Func<T> work) {
        try {
            return work();
        } catch (System.Exception e) when (e is not System.OutOfMemoryException) {
            throw Of(e);
        }
    }

    /// <summary><see cref="Guard"/> for a <c>Config</c> setter.</summary>
    internal static T Configured<T>(System.Func<T> work) {
        try {
            return work();
        } catch (System.Exception e) when (e is not System.OutOfMemoryException) {
            throw Config(e);
        }
    }
}
