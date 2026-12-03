package nome;

/**
 * Every failure an SDK entry point throws (D1484): a refusal, a limit breach, a
 * broken executor contract, a document that is not a tree, a configuration
 * nome does not have, or a bug in nome. {@link #kind()} is the same word in
 * every SDK -- {@code limit}, {@code refused}, {@code tree}, {@code config},
 * {@code executor} or {@code internal} -- and {@link #name()} the named
 * diagnostic ({@code pdf-ua-figure-alt}, {@code pixels-total}), from kin's
 * table ({@code nome.diag}). The message is the diagnostic's sentence, as nome
 * words it in every host; {@code internal} is no diagnostic nome names (a bug
 * in nome, or an embedder callback's own exception), and its cause keeps the
 * original exception and stack.
 *
 * Unchecked, as the exceptions it replaces were: nothing an entry point
 * throws is anything else.
 */
public final class NomeException extends RuntimeException {
    private static final long serialVersionUID = 1L;
    private final String kind;
    private final String name;

    NomeException(String kind, String name, String message, Throwable cause) {
        super(message, cause);
        this.kind = kind;
        this.name = name;
    }

    /** {@code limit}, {@code refused}, {@code tree}, {@code config}, {@code executor} or {@code internal}. */
    public String kind() { return kind; }

    /** The named diagnostic, or "" for one with no name. */
    public String name() { return name; }

    private static String word(int kind) {
        nome.Port.Bytes w = nome.Port.newBytes();
        nome.Diag.dgKindWord(kind, w);
        return new String(nome.Port.bytesBlob(w), java.nio.charset.StandardCharsets.UTF_8);
    }

    /** The exception a diagnostic's sentence is, by kin's table. */
    static NomeException diagnosed(String message, Throwable cause) {
        byte[] b = message.getBytes(java.nio.charset.StandardCharsets.UTF_8);
        nome.Port.Bytes n = nome.Port.newBytes();
        nome.Diag.dgName(b, n);
        String kind = word(nome.Diag.dgKind(b));
        String name = new String(nome.Port.bytesBlob(n), java.nio.charset.StandardCharsets.UTF_8);
        return new NomeException(kind, name, message, cause);
    }

    /** A configuration refusal the host words: kind {@code config}. */
    static NomeException configError(String message) {
        NomeException n = diagnosed(message, null);
        return new NomeException("config", n.name, message, null);
    }

    /** A tree refusal, worded {@code nome: tree: WHAT} as every host words one. */
    static NomeException tree(String what) {
        return new NomeException("tree", "", "nome: tree: " + what, null);
    }

    /** What an exception thrown inside the engine is. */
    static NomeException of(Throwable e) {
        if (e instanceof NomeException) return (NomeException) e;
        String msg = e.getMessage();
        // A platform exception's message alone ("Index 7 out of bounds for
        // length 3") does not say what failed; its class does.
        if (msg == null || !(e instanceof IllegalArgumentException || e instanceof IllegalStateException
                || e.getClass() == RuntimeException.class)) {
            msg = e.toString();
        }
        return diagnosed(msg, e);
    }

    /** {@link #of} for a {@code Config} setter: its refusal is a configuration error. */
    static NomeException config(Throwable e) {
        NomeException n = of(e);
        if (n.kind.equals("internal") || n.kind.equals("config")) return n;
        return new NomeException("config", n.name, n.getMessage(), n.getCause());
    }

    /** Runs an entry point's work and throws only a {@code NomeException}. */
    static <T> T guard(java.util.function.Supplier<T> work) {
        try {
            return work.get();
        } catch (RuntimeException | StackOverflowError e) {
            throw of(e);
        }
    }

    /** {@link #guard} for a {@code Config} setter. */
    static <T> T configured(java.util.function.Supplier<T> work) {
        try {
            return work.get();
        } catch (RuntimeException | StackOverflowError e) {
            throw config(e);
        }
    }
}
