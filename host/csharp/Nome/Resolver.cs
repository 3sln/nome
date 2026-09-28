// The substitution: a declaration's text with every `var()` replaced, and the
// answer re-checked -- `host/go/nome/substitute.go`, in C#'s spelling and in the
// same order, because two hosts that decide anything differently are two answers
// to a question SPEC §7 says has one.
//
// A CLASS BECAUSE ITS THREE FUNCTIONS ARE MUTUALLY RECURSIVE: a value reads a
// `var()`, a `var()` reads a value, and a fallback reads both -- so they share
// the arenas rather than passing six of them round.

namespace nome;

public sealed class Resolver {
    // A resolved value: a property's computed value on an element, with `var()`
    // gone and the result re-checked.
    public sealed class Resolved {
        // The property's initial value, and nothing else is set.
        public readonly bool Initial;
        // The value, with every `var()` replaced.
        public readonly byte[] Text;
        // Whether `Text` differs from the sheet's own -- so a caller that wants
        // TOKENS knows whether it has to make them.
        public readonly bool Fresh;
        // The element the winning declaration was written on, which is what a
        // relative length resolves against (D209).
        public readonly int At;
        // The style row, or -1 when `Initial`.
        public readonly int Row;

        internal Resolved(bool initial, byte[] text, bool fresh, int at,
                          int row) {
            Initial = initial;
            Text = text;
            Fresh = fresh;
            At = at;
            Row = row;
        }

        internal static Resolved TheInitial() {
            return new Resolved(true, new byte[0], false, 0, -1);
        }
    }

    // What a declaration's text is, by (sheet, declaration) -- the callback that
    // lets one substitution serve a `Document` and a harness that has no
    // document, which is why the other hosts take it too.
    public delegate byte[] TextOf(int which, int decl);

    // A registered custom property's COMPUTED value, or the source unchanged.
    // Null is `no context`, which is what a caller with no font-size chain
    // passes.
    public delegate byte[] CoerceOf(int row, int at, byte[] src);

    // WHAT A `var()` READS, when a caller wants the substitution over a
    // resolution that is not this resolver's own -- which a PSEUDO-ELEMENT's
    // cascade needs (D776).
    public delegate byte[] OuterOf(int row, int depth);

    private readonly nome.Port.Cells style;
    private readonly nome.Port.Cells styleIndex;
    private readonly nome.Port.Cells nodes;
    private readonly nome.Port.Cells cnames;
    private readonly nome.Port.Cells ctext;
    private readonly TextOf text;
    private readonly CoerceOf coerce;

    public Resolver(nome.Port.Cells style, nome.Port.Cells styleIndex,
                    nome.Port.Cells nodes, nome.Port.Cells cnames,
                    nome.Port.Cells ctext, TextOf text, CoerceOf coerce) {
        this.style = style;
        this.styleIndex = styleIndex;
        this.nodes = nodes;
        this.cnames = cnames;
        this.ctext = ctext;
        this.text = text;
        this.coerce = coerce;
    }

    // The computed value of a property on an element.
    //
    // AN INVALID SUBSTITUTION IS `unset`, WHICH IS THE WHOLE OF THE RULE. CSS
    // Variables says a declaration invalid at computed-value time takes the
    // property's inherited value if it inherits and its initial value otherwise
    // -- so this recurses on the PARENT rather than answering a diagnostic.
    // Three things reach it: a cycle, a `var()` naming nothing with no fallback,
    // and a substitution the property's grammar refuses.
    public Resolved Value(int el, int row, int depth) {
        if (depth > 32) {
            return Resolved.TheInitial();
        }
        int r = nome.Computed.CvSpecified(style, styleIndex, cnames, nodes,
                                         el, row);
        if (r < 0) {
            if (nome.Custom.CpIsCustom(row) == 1) {
                byte[] t0 = RegisteredInitial(row);
                if (t0 != null) {
                    return new Resolved(false, t0, true, el, -1);
                }
            }
            return Resolved.TheInitial();
        }
        int at = nome.Computed.SvAt(style, r, nome.Computed.VfEl());
        byte[] raw = text(nome.Computed.SvAt(style, r, nome.Computed.VfSheet()),
                          nome.Computed.SvAt(style, r, nome.Computed.VfDecl()));
        if (!HasVar(raw)) {
            // A REGISTERED SYNTAX IS CHECKED WHETHER OR NOT THERE WAS A
            // `var()`. The parse-time assumption CSS Variables makes is about a
            // PROPERTY's grammar; a registered custom property has no grammar at
            // parse time at all, so this is the only place its syntax can be
            // asked.
            if (!RegisteredOk(row, raw)) {
                return Unset(el, row, depth);
            }
            byte[] t1 = Coerced(row, at, raw);
            if (!SameBytes(t1, raw)) {
                return new Resolved(false, t1, true, at, r);
            }
            return new Resolved(false, raw, false, at, r);
        }
        // THE DEPTH TRAVELS, which is what ends a cycle: `--a: var(--b)` with
        // `--b: var(--a)` walks value -> substitute -> value, and a substitution
        // that started its own count at nought would go round for ever. Both
        // halves bound it and the first to trip ends it.
        byte[] outv = Substitute(at, raw, depth, null);
        bool ok = outv != null;
        if (ok && nome.Custom.CpIsCustom(row) != 1
                && CheckText(row, outv) == nome.Values.VrInvalid()) {
            ok = false;
        }
        if (ok && !RegisteredOk(row, outv)) {
            ok = false;
        }
        if (!ok) {
            return Unset(el, row, depth);
        }
        return new Resolved(false, Coerced(row, at, outv), true, at, r);
    }

    // What a declaration invalid at computed-value time becomes: the property's
    // inherited value if it inherits, its initial value otherwise -- and for a
    // REGISTERED custom property the initial value is the one `@property` gave
    // it.
    private Resolved Unset(int el, int row, int depth) {
        // THE CUSTOM TEST COMES FIRST, because a custom property's key is
        // NEGATIVE and `propname/inherits` indexes the property table with it --
        // which reads off the front of the table rather than answering. kin does
        // not bounds check an arena read, by design.
        if (nome.Custom.CpIsCustom(row) == 1
                || nome.Propname.Inherits(row) == 1) {
            int p = nome.Dom.NodeAt(nodes, el, nome.Dom.NfParent());
            if (p >= 0) {
                return Value(p, row, depth + 1);
            }
        }
        if (nome.Custom.CpIsCustom(row) == 1) {
            byte[] t = RegisteredInitial(row);
            if (t != null) {
                return new Resolved(false, t, true, el, -1);
            }
        }
        return Resolved.TheInitial();
    }

    // That, with a `var()` read through `o` rather than through this resolver's
    // own `Value` -- PASSED DOWN THE RECURSION rather than kept in a field, so
    // one resolver can serve two resolutions at once.
    public byte[] SubstituteFor(int el, byte[] src, int depth, OuterOf o) {
        return Substitute(el, src, depth, o);
    }

    // Every `var()` in a value replaced, or null when the result is invalid at
    // computed-value time. THE DEPTH IS BOUNDED, because `--a: var(--b)` with
    // `--b: var(--a)` is legal CSS to write and must answer invalid rather than
    // run forever.
    private byte[] Substitute(int el, byte[] src, int depth, OuterOf o) {
        if (depth > 16) {
            return null;
        }
        byte[] cur = src;
        while (true) {
            var toks = nome.Port.NewCells();
            nome.Csstokens.CssTokenize(toks, cur);
            int n = nome.Port.CellsLen(toks);
            int j = nome.Custom.VarAt(cur, toks, 0, n);
            if (j < 0) {
                return cur;
            }
            int shut = nome.Custom.VarFallbackEnd(toks, j, n);
            int from = nome.Port.CellsAt(toks, j + 1);
            int to = nome.Port.CellsAt(toks, shut + 1)
                     + nome.Port.CellsAt(toks, shut + 2);
            byte[] rep = null;
            int arg = nome.Custom.VarArg(toks, j, n);
            if (arg >= 0) {
                int at = nome.Port.CellsAt(toks, arg + 1);
                byte[] nb = Slice(cur, at,
                                  at + nome.Port.CellsAt(toks, arg + 2));
                int i = nome.Custom.CnFind(cnames, ctext, nb, 0, nb.Length);
                if (i >= 0 && o != null) {
                    rep = o(nome.Custom.CpKey(i), depth + 1);
                } else if (i >= 0) {
                    Resolved v = Value(el, nome.Custom.CpKey(i), depth + 1);
                    // THE GUARANTEED-INVALID VALUE, which is what an
                    // unregistered custom property's initial value is -- so a
                    // `var()` reading it takes its fallback.
                    rep = v.Initial ? null : v.Text;
                }
            }
            if (rep == null || Trim(rep).Length == 0) {
                // THE FALLBACK. CSS Variables uses it when the custom property
                // is missing or its value is the guaranteed-invalid one.
                int fb = nome.Custom.VarFallback(toks, j, n);
                if (fb < 0) {
                    return null;
                }
                byte[] inner = Trim(Slice(cur,
                                          nome.Port.CellsAt(toks, fb + 1),
                                          nome.Port.CellsAt(toks, shut + 1)));
                byte[] r2 = Substitute(el, inner, depth + 1, o);
                if (r2 == null) {
                    return null;
                }
                rep = r2;
            }
            var next = new byte[from + rep.Length + (cur.Length - to)];
            System.Array.Copy(cur, 0, next, 0, from);
            System.Array.Copy(rep, 0, next, from, rep.Length);
            System.Array.Copy(cur, to, next, from + rep.Length,
                              cur.Length - to);
            cur = next;
        }
    }

    // Whether a declaration's text contains a `var()` at all.
    //
    // THROUGH `custom/var-at`, which is the same test the substitution itself
    // uses. Looking for the three letters instead would be a second rule and a
    // wrong one: a function name is case-INSENSITIVE, so `VAR(--a)` is a `var()`
    // and `width: VAR(--a)` substitutes.
    public static bool HasVar(byte[] src) {
        var toks = nome.Port.NewCells();
        nome.Csstokens.CssTokenize(toks, src);
        return nome.Custom.VarAt(src, toks, 0,
                                 nome.Port.CellsLen(toks)) >= 0;
    }

    // A registered custom property's `initial-value`, or null when nothing
    // registered one -- which is the GUARANTEED-INVALID value, so a `var()`
    // reading it takes its fallback.
    internal byte[] RegisteredInitial(int row) {
        int i = nome.Custom.CpIndex(row);
        if (i < 0 || i >= nome.Custom.CnCount(cnames)) {
            return null;
        }
        int at = nome.Custom.CnAt(cnames, i, nome.Custom.NfInitAt());
        int span = nome.Custom.CnAt(cnames, i, nome.Custom.NfInitSpan());
        if (at < 0 || span <= 0) {
            return null;
        }
        var outb = new byte[span];
        for (int k = 0; k < span; k++) {
            outb[k] = (byte) nome.Port.CellsAt(ctext, at + k);
        }
        return outb;
    }

    // A value checked against a GRAMMAR ENTRY, which is `@property`'s question.
    private static int CheckNode(int node, byte[] src) {
        var toks = nome.Port.NewCells();
        nome.Csstokens.CssTokenize(toks, src);
        return nome.Values.CheckNode(nome.Port.NewCells(),
            nome.Port.NewCells(), nome.Port.NewCells(), nome.Port.NewCells(),
            nome.Port.NewCells(), nome.Port.NewCells(), nome.Port.NewCells(),
            nome.Port.NewCells(), src, toks, 0,
            nome.Port.CellsLen(toks), node);
    }

    // A substituted value re-validated against its property's grammar.
    //
    // CSS VARIABLES ASKS FOR THIS IN SO MANY WORDS: a declaration containing a
    // `var()` has its grammar ASSUMED valid at parse time, because what the
    // `var()` stands for is not known yet, and is syntax-checked at
    // computed-value time instead. ONLY a declaration that had a `var()` is
    // re-checked -- every other one was checked at parse time by the same
    // function, and asking twice could only disagree with itself.
    internal static int CheckText(int row, byte[] src) {
        var toks = nome.Port.NewCells();
        nome.Csstokens.CssTokenize(toks, src);
        return nome.Values.CheckValue(nome.Port.NewCells(),
            nome.Port.NewCells(), nome.Port.NewCells(), nome.Port.NewCells(),
            nome.Port.NewCells(), nome.Port.NewCells(), nome.Port.NewCells(),
            nome.Port.NewCells(), src, toks, 0,
            nome.Port.CellsLen(toks), row);
    }

    // A registered custom property's COMPUTED value.
    //
    // css-properties-values-api MAKES THE COMPUTED VALUE DEPEND ON THE SYNTAX: a
    // registered `<length>` computes to an ABSOLUTE length and a
    // `<custom-ident>` computes to itself. It needs a length context, which is
    // why it is a callback.
    private byte[] Coerced(int row, int at, byte[] src) {
        if (coerce == null || nome.Custom.CpIsCustom(row) != 1) {
            return src;
        }
        return coerce(row, at, src);
    }

    // A registered custom property's own syntax asked about a value.
    //
    // TRUE FOR EVERYTHING NOT REGISTERED, for the universal syntax, and for a
    // syntax nome cannot turn into one grammar entry -- which is a CANNOT SAY
    // and not a refusal.
    private bool RegisteredOk(int row, byte[] src) {
        if (nome.Custom.CpIsCustom(row) != 1) {
            return true;
        }
        int e = nome.Custom.CnSyntaxNode(cnames, ctext, row);
        if (e < 0) {
            return true;
        }
        return CheckNode(e, src) != nome.Values.VrInvalid();
    }

    // `src[from:to]`, in bytes.
    internal static byte[] Slice(byte[] src, int from, int to) {
        if (from < 0) {
            from = 0;
        }
        if (to > src.Length) {
            to = src.Length;
        }
        if (to < from) {
            to = from;
        }
        var outb = new byte[to - from];
        System.Array.Copy(src, from, outb, 0, to - from);
        return outb;
    }

    internal static bool SameBytes(byte[] a, byte[] b) {
        if (a.Length != b.Length) {
            return false;
        }
        for (int i = 0; i < a.Length; i++) {
            if (a[i] != b[i]) {
                return false;
            }
        }
        return true;
    }

    // ASCII whitespace trimmed from both ends -- CSS's own set, which is what
    // every value here is made of.
    internal static byte[] Trim(byte[] src) {
        int a = 0;
        int b = src.Length;
        while (a < b && Space(src[a])) {
            a++;
        }
        while (b > a && Space(src[b - 1])) {
            b--;
        }
        return Slice(src, a, b);
    }

    private static bool Space(byte c) {
        return c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == '\f'
               || c == 0x0b;
    }
}
