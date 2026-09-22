# The CSS property list

`properties.json` is [mdn/data](https://github.com/mdn/data)'s
`css/properties.json`, vendored verbatim, CC0. `kin/scripts/properties.py`
turns it into `kin/props.kin`.

## Why mdn/data and not w3c/webref

The media feature table comes from webref, which is generated from the specs
and is the better authority on a value grammar. It does not record **which
longhands a shorthand expands into** — that fact lives in spec prose rather
than in a definition table — and a cascade cannot expand `margin: 1px` without
it. mdn/data records it, as an array in the `initial` field.

**And that array can go stale while the same file's `syntax` field does not.**
`text-decoration` is
`<'text-decoration-line'> || <'text-decoration-style'> ||
<'text-decoration-color'> || <'text-decoration-thickness'>`, and the array
lists three — it never gained the fourth. A `||` syntax whose operands name
*properties* is a longhand list stated outright, so it is preferred over the
array — but only when it is a **superset** of it, so the rule can add a
longhand the array forgot and can never contradict one it has. One property is
affected today, and the assertion is what says so.

**A syntax can also be an alias for another property's.** `border-block` is
`<'border-top'>` and nothing else — its grammar *is* `border-top`'s — so the
shape is resolved against the syntax the alias points at, and the six logical
border shorthands get the `||` rule for free. The resolution is bounded at
four steps rather than trusted: a data file that says `a: <'b'>` and
`b: <'a'>` is a file, not an impossibility.

The two sources will be used for what each is good at: this one for the
property set and the expansion, webref for the grammars when the value
grammars land.

## Which properties

Every one mdn marks `standard` and does not prefix, **plus the transitive
closure of every longhand any of those names**. The closure is not optional:
`font` expands into `font-stretch`, which mdn marks obsolete because the spec
renamed it, and a shorthand whose longhand is missing is a shorthand that
cannot be expanded. That comes to 495 properties, 79 of them shorthands.

## What the gate proves, and what it does not

**`bb props` is not conformance evidence and does not claim to be.** The table
is generated and committed: `drift` proves the committed copy is what the data
says, and the identity gate proves four languages read it the same. What the
gate scores is the **reading** — every assertion in it is derived from the
vendored data rather than from a browser, and each states something about the
code that the data alone does not give:

* every name in the table is found by the binary search, and found as itself;
* found the same way in a different case, and with a CSS escape in it;
* a name that is not in the table is not found;
* every shorthand expands, in finitely many steps, to properties none of which
  is a shorthand;
* a longhand expands to itself.

Whether the *table* is right — whether `color` inherits, whether `margin` has
four longhands — is a question a browser answers, and the corpus that asks it
is the cascade's. That evidence arrives at P2.17.
