# Which value a page gets

css-gcpm-3, vendored at `css-gcpm-3.html`. `kin/running.kin`, `bb running` —
seven shapes over six pages and four keywords, **196 of 196**, seven
mutations with **one equivalent**.

A margin box asks for a value with `string(name, which)` or `element(name,
which)`, and the second argument exists because **the value may change
several times on one page** while the box can only show one.

## The four keywords are one algorithm

§1.2.2 does not define them again — *element() takes an optional keyword to
describe which value should be used in the case of multiple assignments on a
page*, and the list is §1.1.2's. So a named string and a running element
share the selection and differ only in what the value **is**: text for one,
an element for the other. Nothing here looks at the value at all; it is an
opaque handle, and `rn-none` means *nothing* — the empty string for a named
string, no element for a running one.

**Two values have names in the specification and they are the whole of it.**
The *entry* value is what the string held as the page began, which is the
previous page's *exit* value; the exit value is what it held as the page
ended. Every keyword is one of those two or the first assignment on the page:

| keyword | §1.1.2 |
|---|---|
| `first` | *the value of the first assignment on the page … If there is no assignment on the page, the entry value is used* |
| `start` | *if the element is the first element on the page, the value of the first assignment … Otherwise the entry value* |
| `last` | *the exit value of the named string is used* |
| `first-except` | *identical to first, except that the empty string is used on the page where the value is assigned* |

`last` is the **exit value** and not the last assignment on the page: the
same answer whenever the page has one, and a different answer when it has
not — a page with no assignment still has an exit value, inherited from the
page before.

And `first-except` is not `first` with a condition on the **value**; it is a
condition on the **page**. On a page where the value is assigned there is
nothing, and on a page where it is not the entry value comes through — which
is what makes a running head blank on the page a chapter opens and present on
every page after it.

## What a caller hands over is the assignments

Three cells a row — the page, whether the element making the assignment is
the **first element on that page**, and the value as a handle. It is the
shape `nome.counters` takes, for the same reason: the parse belongs to the
value machinery, the pagination to the projection, and what is left over is
the rule.

The table holds **every** assignment and not only the ones before the page
being asked about, because §1.2.2 says `element()` *can return past, current,
or future values of the assignment* — so a table that stopped at the page
would be a table that could not answer a later one.

## The gate is the sentences, twice

There is no corpus and no renderer, and that is the section's doing: no
browser implements any of this, which is what Phase 6's heading says. So each
keyword is asserted against a **second reading of its own sentence**, written
in the harness and computed from the same table by code that shares nothing
with nome. Two readings of one sentence agreeing is worth more than one
reading restated, and it is the only oracle a Working Draft nobody has
implemented can have.

**§1.1.2's own figures are three of the cases.** The section walks through a
document and says in prose what each page shows: *the start value is empty,
as the string had not yet been set at the start of the page*; *since the page
starts with an h2, the start value is the value of that head*; *since there's
not an h2 at the top of this page, the start value is the exit value of the
previous page*. Those three are built by name.

**And the four are required to differ.** A keyword that agreed with another
on every page would be one nothing could tell apart, and a gate that only
checked each against its own definition would not notice — so every pair is
asserted to differ somewhere.

## An assignment whose value is nothing is still an assignment

That is the one place `first-except` and `first` part company over a value
rather than over a page: a page that sets the string to the empty text **has
set it**, so `first-except` shows nothing there and `first` shows the empty
text. The difference shows on the page *after*. A mutation that read presence
off the value instead of off the row is red on exactly that case.

## The one that is equivalent

`first`'s fallback can be written as the **entry** value or as the **exit**
value and no input tells them apart — which is not a gap in the shapes but
the definition folding in on itself. The fallback is reached only on a page
with **no assignment**, and on such a page the last assignment on or before
it *is* the last assignment on or before the page before: the two values are
the same number precisely where the fallback is taken. They differ only on a
page that assigns, which is the page the fallback is not reached on.

So the specification's own wording — *the entry value is used* — is the one
the code says, and the mutation that says the other thing is not wrong, only
indistinguishable.

## And `running: <ident>` is not implemented

§1.2.1 carries a second mechanism with a full property definition — *Bert Bos
has proposed an alternative syntax, which allows both moving and copying
elements* — and a proposal in a Working Draft is not a rule.
`position: running()` is what the section normatively defines and what its
examples use.

## And what a named string copies

`kin/stringset.kin`, `bb stringset` — 14 documents parsed, **67 of 67**, five
mutations. §1.1.1.1's `content(text)` is *the string value of the element,
determined as if `white-space: normal` had been set*, which is two
specifications composed: a walk over the element's descendants, and then
css-text-3 §4.1 over what it gathered (`nome.wspace`, D668).

The walk is a **subtree** walk without a stack — a node knows its parent, so
descending is a child pointer and coming back up is a parent pointer — and
**the kind test is what makes it right**. Every node carries `nf-start` and
`nf-span`, and for an *element* those hold its **name**: a walk that gathered
every node's span puts an `i` in the middle of *Miranda v. Arizona*, which is
what the mutation prints. The field names invite the mistake, because
`nf-data` exists and is a doctype's public identifier.

**`display: none` does not change the answer**, which the section says in a
parenthesis: the assignment happens *at the point when the content box of the
element is first created (or would have been created if the element's display
value is none)*. A property indifferent to whether the box exists is one that
reads the DOM — which is also what lets this run before layout.

**The documents are parsed and not built**, which is worth the forty modules
it costs: entities decoded, CRLF normalised, implied elements inserted, and
two text nodes separated by a comment — shapes that arrive from markup and
that a hand-built arena would only have if somebody had thought of them.

## What is not here

* **The parse.** `running(<custom-ident>)` on `position` and
  `element(<custom-ident>, <keyword>?)` on `content` are values, and values
  are `nome.cssvalues`' business. The keyword NUMBERS are here so that the
  parser and this module name them once between them.
* **Building the table**, which needs pagination: which page an element
  landed on is the projection's answer, and it is the same caller every
  Phase 5 leaf waits for.
* **Placing the element**, which is `element()`'s other half: §1.2.2 says it
  *can only be used in page margin boxes* and *cannot be combined with other
  possible values for the content property*, both of which are the value
  machinery's to enforce.

(D667.)
