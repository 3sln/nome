# `@supports`

Three files from [web-platform-tests](https://github.com/web-platform-tests/wpt),
`css/css-conditional/js/`, vendored verbatim. Each asserts what
`CSS.supports()` answers, in one of two forms:

```js
assert_equals(CSS.supports("(color: red)"), true)
assert_equals(CSS.supports("color", "red"), true)
```

`CSS.supports()` and `@supports` ask the same question of the same grammar, so
scoring one scores both. `extract.py` writes them out as `supports.json`; the
two-argument form becomes the one-argument form with a colon in it, which is
what CSSOM says it is.

## What the exclusions cost

Nine rows, all of `CSS-supports-L5.html`: `font-format()` and `font-tech()`
ask the font layer, and there is not one yet (P2.21). **Seven of the nine
already pass**, and that is exactly why they are excluded — they pass because
nome reads an unknown function as a `<general-enclosed>` and answers false,
which is the right answer arrived at by a rule that is not the one being
tested.

## A commented-out assertion is not an assertion

The same rule `test/values/extract.py` follows: WPT disables an assertion by
commenting it out, and scoring those would be scoring what the corpus does not
claim.
