package com._3sln.nome;

/// What an expander may ask about the element it is expanding.
///
/// A NARROW WINDOW ON THE DOCUMENT BY DESIGN: an expander that could reach
/// anything could depend on anything, and SPEC §7 needs expansion to be a pure
/// function of what it was given.
///
/// WHAT IT MAY ASK FOR IS ALL OF SPEC §2.0.2 NOW: its own element, `expand` --
/// the forced expansion of another, with four outcomes and a cycle refused by
/// naming every element on the path -- `state`, `resource`, and `acquire` and
/// `release` over the provider. Nothing here is stubbed, which is this host
/// layer's rule (`host/java-deferred.txt`): a `Context` that offered a name and
/// always answered the same would be worse than one that does not offer it, so
/// each of them has a corpus case whose answer would change.
public final class Context {
    private final Document doc;
    private final int el;
    private final Engine.Run run;

    Context(Document doc, int el, Engine.Run run) {
        this.doc = doc;
        this.el = el;
        this.run = run;
    }

    /// The document being expanded. Exposed because the queries that name nodes
    /// are the document's, and an expander has no other way to find one.
    public Document document() {
        return doc;
    }

    /// The element being expanded.
    public int element() {
        return el;
    }

    /// Its tag name, which is what the registry matched.
    public String tagName() {
        return doc.tagName(el);
    }

    /// One of its attributes, or "" -- which is what an expander reads its
    /// parameters from.
    public String attr(String name) {
        return doc.attr(el, name);
    }

    /// Whether the element is STILL IN THE TREE, which is a question and not a
    /// courtesy: another expansion may have replaced the subtree this one is
    /// inside, and SPEC §2.0.2 says anything computed after that is discarded.
    /// An answer from a dead expander is dropped rather than applied.
    public boolean live() {
        return doc.isLive(el);
    }

    /// `ctx.expand(node)`: force a node's expansion, and answer what happened
    /// along with whether the caller survived it.
    ///
    /// OUTERMOST FIRST (SPEC §2.0.2, amended), which `xd-force` owns: forcing a
    /// deep element expands the chain above it rather than reaching under it, so
    /// an expansion never lands inside a parent that has not run. That is also
    /// why disconnection is nearly unreachable rather than common -- the rewrite
    /// that would orphan a requester has usually already happened.
    public Result expand(int node) {
        boolean wasLive = live();
        if (node < 0) {
            return new Result(com._3sln.nome.Outcome.NOT_CUSTOM, "", false, wasLive);
        }
        // A NODE INSIDE ANOTHER HOST'S SHADOW TREE, asked from outside it, is
        // that host reached into (BG2a, D1642): it cannot be laid out lazily.
        doc.noteReach(el, node);
        int at = Dom.nodeAt(doc.nodes, node, Dom.nfStart());
        int span = Dom.nodeAt(doc.nodes, node, Dom.nfSpan());
        if (Dom.nodeAt(doc.nodes, node, Dom.nfKind())
                != Dom.nkElement()
                || Registry.customName(doc.text, at, span) == 0) {
            return new Result(com._3sln.nome.Outcome.NOT_CUSTOM, "", false, wasLive);
        }
        if (run == null) {
            // Outside a run there is no path to push onto and nothing to force.
            // The element's own state is still a fair answer.
            return answered(com._3sln.nome.Outcome.ALREADY_EXPANDED, node, wasLive);
        }
        if (Registry.regFind(run.reg, doc.text, at, span) < 0) {
            return answered(com._3sln.nome.Outcome.NO_EXPANDER, node, wasLive);
        }
        if (Expand.pending(run.reg, run.was, doc.nodes, doc.text, node)
                == 0) {
            return answered(com._3sln.nome.Outcome.ALREADY_EXPANDED, node, wasLive);
        }
        // FORCED TO COMPLETION BEFORE THE REQUESTER RESUMES (SPEC §2.0.2), and
        // a loop because `xd-force` names ONE element -- the outermost still
        // waiting -- so the chain above the target runs an element at a time.
        while (Expand.pending(run.reg, run.was, doc.nodes, doc.text, node)
                   == 1) {
            int want = Expand.xdForce(run.state, run.reg, run.was,
                                           doc.nodes, doc.text, node);
            if (want == Expand.xdCycle()) {
                throw new IllegalStateException(cycleMessage(node));
            }
            if (want < 0) {
                break;
            }
            run.step(doc, want);
        }
        // ASKED AGAIN AFTER THE EXPANSION AND NOT BEFORE IT: the whole point of
        // the flag is that what just ran may have orphaned the caller.
        return answered(com._3sln.nome.Outcome.EXPANDED, node, live());
    }

    private Result answered(com._3sln.nome.Outcome o, int node, boolean alive) {
        String[] st = doc.recordedState(node);
        return new Result(o, st[0], st[1].equals("1"), alive);
    }

    /// Names every element on the path, which is the whole of what SPEC §2.0.2
    /// asks a cycle to report: the path IS the stack, and `xd-force` left it in
    /// place rather than unwinding it precisely so this can read it.
    ///
    /// kin DETECTS AND THE HOST WORDS IT, which is where `limit-breach`'s
    /// wording lives too -- a sentence is not something four languages should
    /// have to agree about character for character.
    private String cycleMessage(int want) {
        StringBuilder sb = new StringBuilder("expansion-cycle: expanding <");
        sb.append(doc.tagName(want)).append("> would re-enter an expansion")
          .append(" already running. The path is: ");
        int n = Expand.xdDepth(run.state);
        for (int i = 0; i < n; i++) {
            if (i > 0) {
                sb.append(" -> ");
            }
            sb.append('<').append(doc.tagName(Expand.xdAt(run.state, i)))
              .append('>');
        }
        sb.append(" -> <").append(doc.tagName(want)).append(">. A cycle is")
          .append(" refused rather than broken, because breaking one")
          .append(" arbitrarily would make the output depend on which element")
          .append(" the traversal reached first.");
        return sb.toString();
    }

    /// `ctx.state(node)`: a node's recorded state, EXPANDING IT IF NEEDED --
    /// which is what makes it different from reading the annotation. A component
    /// asking a sibling what it decided wants the decision, not whichever of the
    /// two the walk happened to reach first.
    ///
    /// ABSENT IS NOT EMPTY, so the answer is `{state, "1"}` or `{"", "0"}`.
    public String[] state(int node) {
        Result r = expand(node);
        return new String[] { r.state, r.hasState ? "1" : "0" };
    }

    /// `ctx.resource(url)`: resolve a URL (SPEC §5.3) and answer its bytes, or
    /// an empty array when it does not resolve or the fetch fails.
    ///
    /// AN EXPANDER PERFORMS NO I/O OF ITS OWN and this is why -- SPEC §2.0.2's
    /// fourth point says anything it needs comes through the CONTEXT, "so that
    /// caching and determinism hold". An expander that opened a file itself
    /// would be outside both.
    ///
    /// THE REFERENCE IS RESOLVED AGAINST THE DOCUMENT'S BASE, SPEC §5.3 rule 3,
    /// so an expander writes the same relative reference the markup around it
    /// would.
    public byte[] resource(String ref) {
        Resources res = doc.expandResources();
        if (res == null) {
            return new byte[0];
        }
        Resources.Outcome out = res.get(ref);
        if (out.kind != Resources.FOUND) {
            return new byte[0];
        }
        return out.bytes;
    }

    /// `ctx.acquire(key, options)`: something from the provider -- SPEC §2.0.2.
    /// Null when no provider is registered, which is a component asking for
    /// something this embedder does not supply and is not an error.
    ///
    /// SPEC §2.0.3 makes this continuation-passing in the binding an expander is
    /// written against, because JavaScript cannot block on a promise. In Java the
    /// host blocks on its own future and the core never knows, so this reads as
    /// an ordinary call -- which is what §2.0.3 says the Rust, Go, Java and C#
    /// bindings do.
    public Object acquire(String key, Object options) {
        return doc.acquire(key, options);
    }

    /// Gives one back early. SPEC §2.0.2: a second release is a NO-OP rather
    /// than an error, so an expander that releases and is then swept at the end
    /// of the run does not see its provider called twice.
    public void release(Object thing) {
        doc.release(thing);
    }
}
