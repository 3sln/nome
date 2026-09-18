# `unicode-range`

```css
@font-face { unicode-range: U+0-7F, U+4??, U+30A0-30FF; }
```

Which characters a face claims to cover. `bb urange` exits non-zero on any
failure. 27 cases.

A row is written as `first-last` in hexadecimal so it reads as the thing an
author wrote, and `"bad": true` is a value that does not parse:

```json
{ "name": "one wildcard", "value": "U+4??", "want": ["400-4FF"],
  "covers": [1024, 1279], "misses": [1023, 1280] }
```

## Why this scans bytes when nothing else does

**The tokenizer cannot help**, and CSS Syntax says so: `<urange>` is defined as
a procedure over the *representations* of a run of tokens, because the
tokenizer has already cut them the wrong way. Here is what it actually
produces:

| written | tokenized as |
| --- | --- |
| `U+0-7F` | ident `U`, number `+0`, dimension `-7F` with unit `F` |
| `U+4??` | ident `U`, number `+4`, delim `?`, delim `?` |
| `U+30A0-30FF` | ident `U`, dimension `+30A0-30FF` with unit `A0-30FF` |

Reassembling those into a range would be a second hexadecimal parser written
in terms of a first one that got it wrong. So this scans the source bytes.

That is safe **here** in a way it would not be for a general value: a
`unicode-range` has no strings, no functions and no nested blocks, so a comma
in the source *is* a separator and nothing can quote one. Every other
descriptor in this engine is parsed through tokens, and the exception is
written down rather than left to be noticed.

## The rules, one row each

| case | what it says |
| --- | --- |
| `a single code point` | `U+26` is one character, not a range from 0 |
| `a lower case u` | the `u` folds |
| `lower case hex` / `mixed case hex` | and so do the digits |
| `a range` | `U+0-7F` |
| `a six digit range` | `U+10000-10FFFF`, above the BMP |
| `one wildcard` | `U+4??` is `400`–`4FF` |
| `a wildcard with no digits` | `U+?` is `0`–`F` |
| `a list` / `a list with no spaces` | comma separated, whitespace optional |
| `overlapping ranges are kept as written` | not merged, not sorted |
| `the last code point there is` | `U+10FFFF` |

And the refusals, which are where a `<urange>` parser earns its keep:

| case | what it says |
| --- | --- |
| `past the last code point` | `U+110000` |
| `six wildcards runs past the last code point` | `U+??????` ends at `FFFFFF` |
| `five wildcards does not` | and `U+?????` ends at `FFFFF`, which is fine |
| `seven digits` | one to six, counting wildcards |
| `a digit after a wildcard` | `U+?4` — the wildcards must be **trailing** |
| `a wildcard in a range` | `U+4??-5??` is not a thing |
| `a backwards range` | `U+7F-0` |
| `nothing after the plus`, `no plus`, `not a u`, `an empty second half`, `junk after the range` | the shape |

`six wildcards runs past the last code point` was written as valid first and
was wrong: CSS Syntax says an end value above the maximum code point is a
failure, and `U+??????` ends at `FFFFFF`. The code was right.

## One bad range drops the whole descriptor

`one bad range invalidates the list` is the rule, and it is the **opposite** of
`src`, where a bad component is skipped and the rest are tried. The two really
do differ: a missing source has another to fall back on, and a wrong coverage
claim has nothing — a face that says it covers Latin when it does not will be
chosen for Latin and render boxes.

Mutation testing: allowing a digit after a wildcard loses two rows, dropping
the maximum check loses three, allowing a backwards range loses one, and
skipping a bad range rather than failing loses six.

## What it does not cover

- **Anything using the answer.** `ur-covers` exists and nothing calls it:
  choosing a face by coverage is font matching, which needs the font set
  closure (P2.20) and a `font-family` to match against.
- **The other matching descriptors** — `font-weight`/`style`/`stretch`
  ranges, `font-display`, variable-font axes. Still P2.21c's.
