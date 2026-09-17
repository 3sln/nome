# html5lib-tests — the tokenizer corpus

Fourteen `.test` files, vendored verbatim from
[html5lib/html5lib-tests](https://github.com/html5lib/html5lib-tests), MIT
licensed; see `LICENSE`. **7032 tests, all passing.**

## Why vendored

The alternative is a corpus we write ourselves, and a corpus written by the
people who wrote the implementation is a corpus that agrees with the
implementation. This one was written against the spec by people who had never
heard of nome, which is the only kind that can tell us something we do not
already believe.

It earned that in one sitting: the pass rate went 34% → 81% → 93% → 99.6% →
100%, and every step was a real defect it named. Doctypes kept raw instead of
parsed into fields. `<!-->` read as a comment containing `>`. `<a=>` read as a
tag called `a`. A `<` that begins no tag emitting its text run twice. Tags at
the end of the input emitted when the spec drops them. None of those would have
been in a corpus written here, because none of them were known.

## Running it

    bb conformance             # everything
    bb conformance doctype     # and the first few failures of one bucket

It exits non-zero on any failure. It was **not** a gate while it was not green,
which was deliberate: a suite covering the whole WHATWG spec cannot pass until
the implementation does, and the way to make it pass early is to vendor only
the tests that pass — a corpus chosen to agree with the implementation, which
measures nothing.

## Exclusions

`exclusions.txt` names the tests that predate a dated spec change, with the
change. Eleven at the moment, all of them
[whatwg/html#12118](https://github.com/whatwg/html/pull/12118) — `<?target
data?>` became a ProcessingInstruction node on 2026-06-25, and this suite has
not caught up while the WPT tree-construction corpus has. nome follows the
spec.

That file is the only way a test here is allowed not to count, and every entry
has to name a spec change by number and date. The count prints on every run, so
an exclusion is never invisible. An exclusion that said "this one is hard"
would make the suite agree with the implementation, which is the thing this
whole file argues against.

## What the runner is allowed to do

The token stream points *into* the input rather than carrying strings, so
anything that rewrites a character belongs to whoever builds them. The runner
does exactly four such things, and no more:

  - adjacent character runs are merged;
  - tag and attribute names are ASCII-lowercased;
  - a repeated attribute keeps the first, not the last;
  - CR and CRLF become LF, which the spec calls preprocessing the input stream
    and puts *before* the tokenizer — it is the one rewrite that moves offsets,
    so it is the host's job.

Everything else the spec asks for, the tokenizer does. A NUL outside the data
state becomes U+FFFD *in the stream*, as a reference token carrying the value,
because that is what a character with no bytes in the input already looks like.
