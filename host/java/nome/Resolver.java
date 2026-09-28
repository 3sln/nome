package nome;

/// `var()` substitution, and the computed value of a custom property --
/// `host/go/nome/substitute.go`'s half of P7.1's slice 2.
///
/// SUBSTITUTION IS TEXT SURGERY AND IT IS THE HOST'S, for the D190 reason: a
/// `var()` in one sheet may name a custom property declared in another, so the
/// replacement tokens come from a different `Blob` -- and a token record is an
/// offset into one. kin says which `var()`, what it names and where its
/// fallback is; this splices and re-tokenizes.
///
/// AND IT WORKS IN BYTES AND NOT IN A `String`, which is the one thing a
/// translation of this file has to get right. Every offset kin hands back is a
/// BYTE offset into the sheet's blob; Java's `String.substring` counts UTF-16
/// characters, so a sheet with one non-ASCII byte in it would splice in the
/// wrong place -- and only in the sheets nobody writes a test for. The Go half
/// slices a `string` by the same byte offsets, which is the same thing there
/// and not here.
///
/// A CLASS AND NOT A CLOSURE, because `value`, `unset` and `substitute` are
/// MUTUALLY RECURSIVE: Go writes them as three closures over one environment,
/// and the same shape in Java is three methods over one object's fields.
public final class Resolver {
    /// A resolved value: a property's computed value on an element, with
    /// `var()` gone and the result re-checked.
    public static final class Resolved {
        /// The property's initial value, and nothing else is set.
        public final boolean initial;
        /// The value, with every `var()` replaced.
        public final byte[] text;
        /// Whether `text` differs from the sheet's own -- so a caller that
        /// wants TOKENS knows whether it has to make them.
        public final boolean fresh;
        /// The element the winning declaration was written on, which is what
        /// a relative length resolves against (D209).
        public final int at;
        /// The style row, or -1 when `initial`.
        public final int row;

        Resolved(boolean initial, byte[] text, boolean fresh, int at,
                 int row) {
            this.initial = initial;
            this.text = text;
            this.fresh = fresh;
            this.at = at;
            this.row = row;
        }

        static Resolved theInitial() {
            return new Resolved(true, new byte[0], false, 0, -1);
        }
    }

    /// What a declaration's text is, by (sheet, declaration) -- the callback
    /// that lets one substitution serve a `Document` and a harness that has no
    /// document, which is why the Go half takes it too.
    public interface Text {
        byte[] of(int which, int decl);
    }

    /// A registered custom property's COMPUTED value, or the source unchanged.
    /// Null is `no context`, which is what a caller with no font-size chain
    /// passes -- see `coerced`.
    public interface Coerce {
        byte[] of(int row, int at, byte[] src);
    }

    private final nome.Port.Cells style;
    private final nome.Port.Cells styleIndex;
    private final nome.Port.Cells nodes;
    private final nome.Port.Cells cnames;
    private final nome.Port.Cells ctext;
    /// WHAT A `var()` READS, when a caller wants the substitution over a
    /// resolution that is not this resolver's own -- which a PSEUDO-ELEMENT's
    /// cascade needs (D776): `--x` declared on the `::before` wins there, and one
    /// declared only on the element reaches it by the hand-over rather than by
    /// this arena. The Go half parameterises `substituter` with the same
    /// callback, which is why it is a callback at all.
    public interface Outer {
        /// The custom property's computed value, or null for none -- which is
        /// the guaranteed-invalid value, so a `var()` reading it takes its
        /// fallback.
        byte[] of(int row, int depth);
    }

    private final Text text;
    private final Coerce coerce;

    public Resolver(nome.Port.Cells style, nome.Port.Cells styleIndex,
                    nome.Port.Cells nodes, nome.Port.Cells cnames,
                    nome.Port.Cells ctext, Text text, Coerce coerce) {
        this.style = style;
        this.styleIndex = styleIndex;
        this.nodes = nodes;
        this.cnames = cnames;
        this.ctext = ctext;
        this.text = text;
        this.coerce = coerce;
    }

    /// The computed value of a property on an element.
    ///
    /// AN INVALID SUBSTITUTION IS `unset`, WHICH IS THE WHOLE OF THE RULE. CSS
    /// Variables says a declaration invalid at computed-value time takes the
    /// property's inherited value if it inherits and its initial value
    /// otherwise -- so this recurses on the PARENT rather than answering a
    /// diagnostic. Three things reach it: a cycle, a `var()` naming nothing
    /// with no fallback, and a substitution the property's grammar refuses.
    public Resolved value(int el, int row, int depth) {
        if (depth > 32) {
            return Resolved.theInitial();
        }
        int r = nome.Computed.cvSpecified(style, styleIndex, cnames, nodes,
                                         el, row);
        if (r < 0) {
            if (nome.Custom.cpIsCustom(row) == 1) {
                byte[] t = registeredInitial(row);
                if (t != null) {
                    return new Resolved(false, t, true, el, -1);
                }
            }
            return Resolved.theInitial();
        }
        int at = nome.Computed.svAt(style, r, nome.Computed.vfEl());
        byte[] raw = text.of(
            nome.Computed.svAt(style, r, nome.Computed.vfSheet()),
            nome.Computed.svAt(style, r, nome.Computed.vfDecl()));
        if (!hasVar(raw)) {
            // A REGISTERED SYNTAX IS CHECKED WHETHER OR NOT THERE WAS A
            // `var()`. The parse-time assumption CSS Variables makes is about
            // a PROPERTY's grammar; a registered custom property has no
            // grammar at parse time at all, so this is the only place its
            // syntax can be asked.
            if (!registeredOk(row, raw)) {
                return unset(el, row, depth);
            }
            byte[] t = coerced(row, at, raw);
            if (!java.util.Arrays.equals(t, raw)) {
                return new Resolved(false, t, true, at, r);
            }
            return new Resolved(false, raw, false, at, r);
        }
        // THE DEPTH TRAVELS, which is what ends a cycle: `--a: var(--b)` with
        // `--b: var(--a)` walks value -> substitute -> value, and a
        // substitution that started its own count at nought would go round for
        // ever. Both halves bound it and the first to trip ends it.
        byte[] out = substitute(at, raw, depth);
        boolean ok = out != null;
        if (ok && nome.Custom.cpIsCustom(row) != 1
                && checkText(row, out) == nome.Values.vrInvalid()) {
            ok = false;
        }
        if (ok && !registeredOk(row, out)) {
            ok = false;
        }
        if (!ok) {
            return unset(el, row, depth);
        }
        return new Resolved(false, coerced(row, at, out), true, at, r);
    }

    /// What a declaration invalid at computed-value time becomes: the
    /// property's inherited value if it inherits, its initial value otherwise
    /// -- and for a REGISTERED custom property the initial value is the one
    /// `@property` gave it.
    private Resolved unset(int el, int row, int depth) {
        // THE CUSTOM TEST COMES FIRST, because a custom property's key is
        // NEGATIVE and `propname/inherits` indexes the property table with it
        // -- which reads off the front of the table rather than answering. kin
        // does not bounds check an arena read, by design.
        if (nome.Custom.cpIsCustom(row) == 1
                || nome.Propname.inherits(row) == 1) {
            int p = nome.Dom.nodeAt(nodes, el, nome.Dom.nfParent());
            if (p >= 0) {
                return value(p, row, depth + 1);
            }
        }
        if (nome.Custom.cpIsCustom(row) == 1) {
            byte[] t = registeredInitial(row);
            if (t != null) {
                return new Resolved(false, t, true, el, -1);
            }
        }
        return Resolved.theInitial();
    }

    /// Every `var()` in a value replaced, or null when the result is invalid
    /// at computed-value time.
    ///
    /// THE DEPTH IS BOUNDED, because `--a: var(--b)` and `--b: var(--a)` is
    /// legal CSS to write and must answer invalid rather than run forever.
    private byte[] substitute(int el, byte[] src, int depth) {
        return substitute(el, src, depth, null);
    }

    /// That, with a `var()` read through `o` rather than through this
    /// resolver's own `value` -- PASSED DOWN THE RECURSION rather than kept in a
    /// field, so one resolver can serve two resolutions at once.
    public byte[] substituteFor(int el, byte[] src, int depth, Outer o) {
        return substitute(el, src, depth, o);
    }

    private byte[] substitute(int el, byte[] src, int depth, Outer o) {
        if (depth > 16) {
            return null;
        }
        byte[] cur = src;
        while (true) {
            nome.Port.Cells toks = nome.Port.newCells();
            nome.Csstokens.cssTokenize(toks, cur);
            int n = nome.Port.cellsLen(toks);
            int j = nome.Custom.varAt(cur, toks, 0, n);
            if (j < 0) {
                return cur;
            }
            int shut = nome.Custom.varFallbackEnd(toks, j, n);
            int from = nome.Port.cellsAt(toks, j + 1);
            int to = nome.Port.cellsAt(toks, shut + 1)
                     + nome.Port.cellsAt(toks, shut + 2);
            byte[] rep = null;
            int arg = nome.Custom.varArg(toks, j, n);
            if (arg >= 0) {
                int at = nome.Port.cellsAt(toks, arg + 1);
                byte[] nb = slice(cur, at,
                                  at + nome.Port.cellsAt(toks, arg + 2));
                int i = nome.Custom.cnFind(cnames, ctext, nb, 0, nb.length);
                if (i >= 0 && o != null) {
                    rep = o.of(nome.Custom.cpKey(i), depth + 1);
                } else if (i >= 0) {
                    Resolved v = value(el, nome.Custom.cpKey(i), depth + 1);
                    // THE GUARANTEED-INVALID VALUE, which is what an
                    // unregistered custom property's initial value is -- so a
                    // `var()` reading it takes its fallback.
                    rep = v.initial ? null : v.text;
                }
            }
            if (rep == null || trim(rep).length == 0) {
                // THE FALLBACK. CSS Variables uses it when the custom property
                // is missing or its value is the guaranteed-invalid one.
                int fb = nome.Custom.varFallback(toks, j, n);
                if (fb < 0) {
                    return null;
                }
                byte[] inner = trim(slice(cur,
                                          nome.Port.cellsAt(toks, fb + 1),
                                          nome.Port.cellsAt(toks, shut + 1)));
                byte[] r2 = substitute(el, inner, depth + 1, o);
                if (r2 == null) {
                    return null;
                }
                rep = r2;
            }
            byte[] next = new byte[from + rep.length + (cur.length - to)];
            System.arraycopy(cur, 0, next, 0, from);
            System.arraycopy(rep, 0, next, from, rep.length);
            System.arraycopy(cur, to, next, from + rep.length,
                             cur.length - to);
            cur = next;
        }
    }

    /// Whether a declaration's text contains a `var()` at all.
    ///
    /// THROUGH `custom/var-at`, which is the same test the substitution itself
    /// uses. Looking for the three letters instead would be a second rule and
    /// a wrong one: a function name is case-INSENSITIVE, so `VAR(--a)` is a
    /// `var()` and `width: VAR(--a)` substitutes.
    public static boolean hasVar(byte[] src) {
        nome.Port.Cells toks = nome.Port.newCells();
        nome.Csstokens.cssTokenize(toks, src);
        return nome.Custom.varAt(src, toks, 0,
                                 nome.Port.cellsLen(toks)) >= 0;
    }

    /// A registered custom property's `initial-value`, or null when nothing
    /// registered one.
    ///
    /// AN UNREGISTERED CUSTOM PROPERTY'S INITIAL VALUE IS THE
    /// GUARANTEED-INVALID ONE, which CSS Variables says and which is what null
    /// means here: a `var()` reading it takes its fallback, or the declaration
    /// is invalid at computed-value time.
    byte[] registeredInitial(int row) {
        int i = nome.Custom.cpIndex(row);
        if (i < 0 || i >= nome.Custom.cnCount(cnames)) {
            return null;
        }
        int at = nome.Custom.cnAt(cnames, i, nome.Custom.nfInitAt());
        int span = nome.Custom.cnAt(cnames, i, nome.Custom.nfInitSpan());
        if (at < 0 || span <= 0) {
            return null;
        }
        byte[] out = new byte[span];
        for (int k = 0; k < span; k++) {
            out[k] = (byte) nome.Port.cellsAt(ctext, at + k);
        }
        return out;
    }

    /// A value checked against a GRAMMAR ENTRY, which is `@property`'s
    /// question: a registered custom property's declarations are checked
    /// against the syntax it registered, and that syntax names an entry rather
    /// than a property.
    private static int checkNode(int node, byte[] src) {
        nome.Port.Cells toks = nome.Port.newCells();
        nome.Csstokens.cssTokenize(toks, src);
        return nome.Values.checkNode(nome.Port.newCells(),
            nome.Port.newCells(), nome.Port.newCells(), nome.Port.newCells(),
            nome.Port.newCells(), nome.Port.newCells(), nome.Port.newCells(),
            nome.Port.newCells(), src, toks, 0,
            nome.Port.cellsLen(toks), node);
    }

    /// A substituted value re-validated against its property's grammar.
    ///
    /// CSS VARIABLES ASKS FOR THIS IN SO MANY WORDS: a declaration containing a
    /// `var()` has its grammar ASSUMED valid at parse time, because what the
    /// `var()` stands for is not known yet, and is syntax-checked at
    /// computed-value time instead. ONLY a declaration that had a `var()` is
    /// re-checked -- every other one was checked at parse time by the same
    /// function, and asking twice could only disagree with itself.
    static int checkText(int row, byte[] src) {
        nome.Port.Cells toks = nome.Port.newCells();
        nome.Csstokens.cssTokenize(toks, src);
        return nome.Values.checkValue(nome.Port.newCells(),
            nome.Port.newCells(), nome.Port.newCells(), nome.Port.newCells(),
            nome.Port.newCells(), nome.Port.newCells(), nome.Port.newCells(),
            nome.Port.newCells(), src, toks, 0,
            nome.Port.cellsLen(toks), row);
    }

    /// A registered custom property's COMPUTED value.
    ///
    /// css-properties-values-api MAKES THE COMPUTED VALUE DEPEND ON THE SYNTAX:
    /// a registered `<length>` computes to an ABSOLUTE length and a
    /// `<custom-ident>` computes to itself. It needs a length context, which is
    /// why it is a callback: a gate with one per element has it and the
    /// specified-value gate has none, so it passes null and sees the value as
    /// written.
    private byte[] coerced(int row, int at, byte[] src) {
        if (coerce == null || nome.Custom.cpIsCustom(row) != 1) {
            return src;
        }
        return coerce.of(row, at, src);
    }

    /// A registered custom property's own syntax asked about a value.
    ///
    /// TRUE FOR EVERYTHING NOT REGISTERED, for the universal syntax, and for a
    /// syntax nome cannot turn into one grammar entry -- which is a CANNOT SAY
    /// and not a refusal, so a registration nome cannot check leaves its
    /// declarations exactly where an unregistered property's are.
    private boolean registeredOk(int row, byte[] src) {
        if (nome.Custom.cpIsCustom(row) != 1) {
            return true;
        }
        int e = nome.Custom.cnSyntaxNode(cnames, ctext, row);
        if (e < 0) {
            return true;
        }
        return checkNode(e, src) != nome.Values.vrInvalid();
    }

    /// `src[from:to]`, in bytes.
    static byte[] slice(byte[] src, int from, int to) {
        if (from < 0) {
            from = 0;
        }
        if (to > src.length) {
            to = src.length;
        }
        if (to < from) {
            to = from;
        }
        byte[] out = new byte[to - from];
        System.arraycopy(src, from, out, 0, to - from);
        return out;
    }

    /// ASCII whitespace trimmed from both ends -- CSS's own set, which is what
    /// every value here is made of.
    static byte[] trim(byte[] src) {
        int a = 0;
        int b = src.length;
        while (a < b && space(src[a])) {
            a++;
        }
        while (b > a && space(src[b - 1])) {
            b--;
        }
        return slice(src, a, b);
    }

    private static boolean space(byte c) {
        return c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == '\f'
               || c == 0x0b;
    }
}
