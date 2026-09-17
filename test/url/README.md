# URL corpus

`urltestdata.json`, vendored verbatim from WPT's
[`url/resources/`](https://github.com/web-platform-tests/wpt/tree/master/url/resources),
BSD-3-Clause (see `test/wpt-html/LICENSE`).

893 rows. Each is an `input` and a `base`, and then either the components the
URL Standard's parser must produce — `protocol`, `username`, `password`,
`host`, `hostname`, `port`, `pathname`, `search`, `hash`, and the serialized
`href` — or `"failure": true`, meaning a conforming parser must refuse it. 269
of the 893 are failures, which is the part of the corpus a parser written from
the happy path scores worst on.

## Why this is in nome at all

SPEC §5.3 rule 3: *relative URLs resolve against a base — the config's base URL,
overridden by `<base href>`. Resolution follows the URL standard, so a relative
reference inside an `org://` document stays inside that scheme.*

A document engine resolves URLs constantly — `src`, `href`, `url()`,
`@import`, `@font-face src` — and every one of them goes through a base. Four
hand-written resolvers would disagree about `..` past the root, about a
Windows drive letter after `file:`, and about whether `http://a@b@c/` has a
username; this corpus is what says so out loud.

## Running it

    bb urls              # everything
    bb urls file -v      # only rows whose input contains that, with failures

## Where it stands

**880 of 880**, plus 13 rows that need IDNA and are named on every run. The
880 is every row in the file: 893 minus those 13. Nothing is excluded.

## What nome does not do

**IDNA.** A non-ASCII domain needs Unicode normalisation and punycode, which is
a table and an algorithm nome does not have yet. Those rows are reported under
their own heading rather than being counted as passes or quietly excluded — the
harness prints the number on every run.
