// What an expander may ask about the element it is expanding.
//
// A NARROW WINDOW ON THE DOCUMENT BY DESIGN: an expander that could reach
// anything could depend on anything, and SPEC §7 needs expansion to be a pure
// function of what it was given.
//
// WHAT IT MAY ASK FOR IS ALL OF SPEC §2.0.2: its own element, `Expand` -- the
// forced expansion of another, with four outcomes and a cycle refused by naming
// every element on the path -- `State`, `Resource`, and `Acquire` and `Release`
// over the provider. Nothing here is stubbed, which is this host layer's rule
// (`host/csharp-deferred.txt`): a `Context` that offered a name and always
// answered the same would be worse than one that does not offer it.

namespace Nome;

public sealed class Context {
    private readonly Nome.Document doc;
    private readonly int el;
    private readonly Nome.Engine.Run run;

    internal Context(Nome.Document doc, int el, Nome.Engine.Run run) {
        this.doc = doc;
        this.el = el;
        this.run = run;
    }

    // The document being expanded. Exposed because the queries that name nodes
    // are the document's, and an expander has no other way to find one.
    public Nome.Document Document() {
        return doc;
    }

    // The element being expanded.
    public int Element() {
        return el;
    }

    // Its tag name, which is what the registry matched.
    public string TagName() {
        return doc.TagName(el);
    }

    // One of its attributes, or "" -- which is what an expander reads its
    // parameters from.
    public string Attr(string name) {
        return doc.Attr(el, name);
    }

    // Whether the element is STILL IN THE TREE, which is a question and not a
    // courtesy: another expansion may have replaced the subtree this one is
    // inside, and SPEC §2.0.2 says anything computed after that is discarded.
    public bool Live() {
        return doc.IsLive(el);
    }

    // `ctx.expand(node)`: force a node's expansion, and answer what happened along
    // with whether the caller survived it.
    //
    // OUTERMOST FIRST (SPEC §2.0.2, amended), which `xd-force` owns: forcing a deep
    // element expands the chain above it rather than reaching under it, so an
    // expansion never lands inside a parent that has not run. That is also why
    // disconnection is nearly unreachable rather than common.
    public Nome.Result Expand(int node) {
        bool wasLive = Live();
        if (node < 0) {
            return new Nome.Result(Nome.Outcome.NOT_CUSTOM, "", false, wasLive);
        }
        // A NODE INSIDE ANOTHER HOST'S SHADOW TREE, asked from outside it, is
        // that host reached into (BG2a, D1642): it cannot be laid out lazily.
        doc.NoteReach(el, node);
        int at = Nome.Dom.NodeAt(doc.Nodes, node, Nome.Dom.NfStart());
        int span = Nome.Dom.NodeAt(doc.Nodes, node, Nome.Dom.NfSpan());
        if (Nome.Dom.NodeAt(doc.Nodes, node, Nome.Dom.NfKind())
                != Nome.Dom.NkElement()
                || Nome.Registry.CustomName(doc.Text, at, span) == 0) {
            return new Nome.Result(Nome.Outcome.NOT_CUSTOM, "", false, wasLive);
        }
        if (run == null) {
            // Outside a run there is no path to push onto and nothing to force.
            // The element's own state is still a fair answer.
            return Answered(Nome.Outcome.ALREADY_EXPANDED, node, wasLive);
        }
        if (Nome.Registry.RegFind(run.Reg, doc.Text, at, span) < 0) {
            return Answered(Nome.Outcome.NO_EXPANDER, node, wasLive);
        }
        if (Nome.Expand.Pending(run.Reg, run.Was, doc.Nodes, doc.Text, node)
                == 0) {
            return Answered(Nome.Outcome.ALREADY_EXPANDED, node, wasLive);
        }
        // FORCED TO COMPLETION BEFORE THE REQUESTER RESUMES (SPEC §2.0.2), and a
        // loop because `xd-force` names ONE element -- the outermost still waiting
        // -- so the chain above the target runs an element at a time.
        while (Nome.Expand.Pending(run.Reg, run.Was, doc.Nodes, doc.Text, node)
                   == 1) {
            int want = Nome.Expand.XdForce(run.State, run.Reg, run.Was,
                                           doc.Nodes, doc.Text, node);
            if (want == Nome.Expand.XdCycle()) {
                throw new System.InvalidOperationException(CycleMessage(node));
            }
            if (want < 0) {
                break;
            }
            run.Step(doc, want);
        }
        // ASKED AGAIN AFTER THE EXPANSION AND NOT BEFORE IT: the whole point of the
        // flag is that what just ran may have orphaned the caller.
        return Answered(Nome.Outcome.EXPANDED, node, Live());
    }

    private Nome.Result Answered(Nome.Outcome o, int node, bool alive) {
        string[] st = doc.RecordedState(node);
        return new Nome.Result(o, st[0], st[1] == "1", alive);
    }

    // Names every element on the path, which is the whole of what SPEC §2.0.2 asks
    // a cycle to report: the path IS the stack, and `xd-force` left it in place
    // precisely so this can read it.
    //
    // kin DETECTS AND THE HOST WORDS IT, which is where `limit-breach`'s wording
    // lives too -- a sentence is not something four languages should have to agree
    // about character for character.
    private string CycleMessage(int want) {
        var sb = new System.Text.StringBuilder("expansion-cycle: expanding <");
        sb.Append(doc.TagName(want)).Append("> would re-enter an expansion")
          .Append(" already running. The path is: ");
        int n = Nome.Expand.XdDepth(run.State);
        for (int i = 0; i < n; i++) {
            if (i > 0) {
                sb.Append(" -> ");
            }
            sb.Append('<').Append(doc.TagName(Nome.Expand.XdAt(run.State, i)))
              .Append('>');
        }
        sb.Append(" -> <").Append(doc.TagName(want)).Append(">. A cycle is")
          .Append(" refused rather than broken, because breaking one")
          .Append(" arbitrarily would make the output depend on which element")
          .Append(" the traversal reached first.");
        return sb.ToString();
    }

    // `ctx.state(node)`: a node's recorded state, EXPANDING IT IF NEEDED -- which
    // is what makes it different from reading the annotation. A component asking a
    // sibling what it decided wants the decision, not whichever of the two the
    // walk happened to reach first.
    //
    // ABSENT IS NOT EMPTY, so the answer is `{state, "1"}` or `{"", "0"}`.
    public string[] State(int node) {
        Nome.Result r = Expand(node);
        return new string[] { r.State, r.HasState ? "1" : "0" };
    }

    // `ctx.resource(url)`: resolve a URL (SPEC §5.3) and answer its bytes, or an
    // empty array when it does not resolve or the fetch fails.
    //
    // AN EXPANDER PERFORMS NO I/O OF ITS OWN and this is why -- SPEC §2.0.2's
    // fourth point says anything it needs comes through the CONTEXT, "so that
    // caching and determinism hold".
    public byte[] Resource(string reference) {
        Nome.Resources res = doc.ExpandResources();
        if (res == null) {
            return new byte[0];
        }
        Nome.Resources.Outcome outc = res.Get(reference);
        if (outc.Kind != Nome.Resources.FOUND) {
            return new byte[0];
        }
        return outc.Bytes;
    }

    // `ctx.acquire(key, options)`: something from the provider -- SPEC §2.0.2. Null
    // when no provider is registered, which is a component asking for something
    // this embedder does not supply and is not an error.
    //
    // SPEC §2.0.3 makes this continuation-passing in the binding an expander is
    // written against, because JavaScript cannot block on a promise. In C# the host
    // blocks on its own task and the core never knows, so this reads as an ordinary
    // call -- which is what §2.0.3 says the Rust, Go, Java and C# bindings do.
    public object Acquire(string key, object options) {
        return doc.Acquire(key, options);
    }

    // Gives one back early. SPEC §2.0.2: a second release is a NO-OP rather than an
    // error.
    public void Release(object thing) {
        doc.Release(thing);
    }
}
