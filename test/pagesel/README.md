# Page selectors

css-page-3 §4.2 to §4.4, vendored at `../pagebox/css-page-3.html`.
`bb pagesel`.

This is **cascade work rather than layout work**: `nome.pagebox` sizes the
boxes a page has, and this says which `@page` rules made them. 43 preludes,
23 compiled and 20 refused, 27 selectors.

## A compound selector with no combinators

```
<page-selector-list> = <page-selector>#
<page-selector>      = [ <ident-token>? <pseudo-page>* ]!
<pseudo-page>        = ':' [ left | right | first | blank ]
```

The `!` is load-bearing. `@page { }` has **no** selector at all and applies to
every page; `@page , x { }` has an **empty** one in the list and is invalid.
Those are different things, and a reader that treated "no selector" as "a
selector that matches everything" would also have to decide how specific it
is — which is exactly the question that does not arise.

And "no whitespace is allowed between the productions", so `@page :first
:left` is not `@page :first:left` — it is a syntax error, the same rule
compound selectors have and the same mistake.

## Two sentences apart, opposite rules

> A page type selector is a **case-sensitive** CSS identifier.

> A page pseudo-class is **ASCII case-insensitive**.

So `@page Chapter` does not match a page named `chapter`, and `@page :FIRST`
does match the first page. A reader that folded both would be wrong about
half the corpus.

**An escape is part of the name and not of the spelling.** `\43 hapter` is
`Chapter` on either side of the comparison, so both sides are decoded through
`nome.csstokens`' own decoder rather than compared as bytes.

## `auto` is a name that never matches

> A page type name of `auto` (ASCII case-insensitive) does not make the rule
> invalid, but must never match.

Not an error and not a wildcard: a rule that is parsed, cascaded, and never
used. `aut` is an ordinary name and matches a page called `aut`.

## Specificity is three counts and they are not the selector's three

`f` counts page type names and can only be 0 or 1; `g` counts `:first` **and
`:blank`**; `h` counts `:left` and `:right`. `:blank` grouping with `:first`
rather than with the other spread pseudo-class is the whole point of §4.2.3's
example — a blank right page is matched by both `@page :blank` and
`@page :right`, and the blank rule wins.

"Repeated occurrences of the same pseudo-classes are allowed and **do**
increase specificity", so `:first:first` beats `:first`. That is stated rather
than implied, because a reader who deduplicated would be writing a different
specification. The counts are clamped at 255, which §4.4 explicitly permits
("values higher than the limit must be clamped to that limit, and not
overflow") — and a clamp that is written down is a clamp that cannot wrap at
two billion and make a very specific selector lose.

## The corpus's weakest and strongest cases

The specification spells out seven specificities in §4.4 and those are here
verbatim. The rest are its sentences turned into cases, which is the weaker
kind of oracle and this file says so: there is no second implementation of
page selectors to compare against.

The case that earns its place is **`@page *`**. A prelude of `3` or `(x)` is
refused whatever a reader does with its first token — a number carries an
integer flag in the token *after* it, and a paren has its contents behind it,
so either way something that is not a comma follows. A delim does not: it is
one token and then the end. So a reader that took "anything but a colon" for
a page type name would accept `@page *` and **nothing else in the corpus
would notice**.

## Two mutations that cannot be caught

Twenty-five mutations, two surviving, both equivalent:

* **The `ident` test after a colon.** It is redundant, because `pm-name-is`
  compares the token's raw span and no non-ident token can spell `left`,
  `right`, `first` or `blank`. It stays because it states the grammar rather
  than relying on that argument holding for a token kind CSS has not added
  yet.
* **The "a named selector needs a named page" test.** Comparing a name
  against an empty range already answers no. It stays for the same reason,
  and because it is the cheap test.

(D379.)
