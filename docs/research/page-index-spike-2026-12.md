# B36a · Random access to rendered pages

D1820, 22 December 2026. Design and throwaway Go measurements for B36b after 0.1.0. The [owner decision](../../ROADMAP.md) is to archive the display list and allow external resources. The format is a proposal.

**Use independently compressed, seekable pages. Delta-code glyph coordinates before writing signed varints. Keep whole faces once per store and subset on export.** On the 1,977-page financial report, compressing fixed-width words gave 52.52 MB of page data. The same information with glyph deltas took 24.32 MB. The largest storage win from sharing was on short documents. A thousand different invoice PDFs took 17.12 MB. The indexes, shared font and logo together took 1.06 MB. On the ledger the page data itself dominates.

## Where to capture

Capture the logical page in [emitloop](../../kin/emitloop.kin) after `ep-lower-page-parts` has resolved pictures, masks, sampling and filter islands, before widget splitting, PDF coordinate changes or sheet imposition. Retain the owner marks, ActualText, invisible glyphs and PDF-only state. Freeze an archive command profile covering these alongside the drawing commands of [raster tape v1/v2](../raster-backend.md) (D1727–29, D1781–82). A raster callback’s NRT1 packet repeats resources on each page. Its viewport is device-specific, pictures may be decoded pixels, and a rasteriser can skip semantic commands. In particular `rt-scan` skips mode-3 text, and outline command 64 loses the glyph identities needed for subsetting and extraction. Keep glyph form 0. Opcode 65 describes one filter operation with input surfaces. Exclude it from page tapes.

The archive captures resolved effects at a recorded island DPI (default PDF/SVG 300). Replaying vectors at a new DPI is exact in geometry. Already sampled effects rescale, so a PNG can differ from direct PNG lowering, which uses the requested raster DPI. Offer a separately versioned deferred-effects profile later if that parity matters. Test a blur at mismatched DPIs before promising parity. Keep optional raster callbacks at replay under the existing capability and error rules.

At the page loop, tee the finalized commands into a bounded spool if PDF is also requested. D1761/62's `dz-hold` and `dz-finish` can settle a prefix of **serialized commands** when the body ends at a proven split. Carry the last glyph coordinates across the split. D1768's margin suffix can change and effects can rewrite the body. On split failure encode the finalized page once. Never persist deflater state, the PDF operator stream or native arena addresses. Finalize `ef-links` and `ef-bookmarks` after placement, bucket by page once, then assemble the metadata and commands. Use a spool for the metadata-first layout measured here. A future tape-first variant could use the held prefix and append late metadata followed by a trailer giving the split. A changing metadata prefix would invalidate the held bytes. Only patch the header and directories in a seekable sink, or write them first from a completed spool. Avoid scanning every link, mark, colour and picture per page.

## Proposed NPI1 layout

All fixed integers little endian. Page numbers below are zero-based. A range source supplies `length` and exact `readAt(offset64, length)`. Open reads 64 bytes. Seek reads one 24-byte entry, its block, then only the referenced 56-byte directory entries and bodies. A page with no shared assets needs no directory scan.

| Region | Layout in bytes |
| --- | --- |
| Header, 64 | 0 magic NPI1, 4 major u16 and minor u16, 8 page count u32, 12 resource count u32, 16 total page payload bytes u64, 24 required feature bits u64, 32 optional bits u64, 40 archive command revision u32, 44 island DPI u32, 48 optional document extension offset and 56 length, both u64, zero if absent |
| Page table, 24 per page | u64 offset relative to page payload, then u32 compressed length, inflated byte length, decoded word count, codec/flags (including tape colour version) |
| Resource table, 56 per distinct body | SHA-256 bytes[32], kind u32, flags u32 (external or inline, codec), canonical length u32, stored length u32, u64 offset relative to inline area. External entries have zero stored length and offset |
| Payload | Page zlib streams in page order, inline bodies in directory order, optional length-delimited document extensions. Page payload starts at 64 + 24P + 56R |

The probe used these strides, raw resource bodies and 32-bit-sized examples. It left version extensions and feature flags at defaults. In v1 use the low byte of the page flags for codec 2, the next byte for colour version 1 or 2, and reserve the high half for future features. The document extension offset is absolute. For external accounting remove the inline area, retaining the entire directory. Use checked wide arithmetic for counts, offsets and ends, including on Wasm. Cap individual blocks below host allocation and kin cell limits. Require exact decompression length, Adler-32, exact decoded count, valid opcode lengths, legal nesting, finite budgets for depth, commands, path segments, pixels, glyphs and transitive bytes. Validate all referenced IDs before drawing. Reject cycles and out-of-range components, unknown required flags, command revisions, drawing opcodes or major versions. Skip only explicitly optional length-delimited extensions. A newer minor must be readable under those rules. Bound caches and support cancellation.

**Page codec.** Feed `dz-zlib` independent bytes per page, read with `iz-zlib-limit`. For each signed 32-bit word write ZigZag then shortest unsigned base-128, at most five bytes. For opcodes 2 and 29 replace just the x and y of each glyph triple by differences from the previous glyph in this command list, starting at (0,0), with defined 32-bit modular arithmetic. Continue through runs, even across transforms. Reset at a page or separate picture, never at the margin split. Decode before applying transforms. Use `dl-glyph-count` including 29's negative multi-glyph count, leaving its counted ActualText untouched. Reject overflow and overlong varints. The prototype compared codecs 0 (LE32), 1 (varint), 2 (varint + deltas). Ship 2 alone unless there is a demonstrated need for another.

**Decoded page.** The sizing probe used nine opening words (box width and height, area left and top in 1/64 CSS px, tile base, marks, bleed, orientation, command word count), nine word-counted vectors and the commands. For B36b freeze the semantic fields and replace document-local offsets with page-local indices. Keep the page frame independent of the output device. Preserve trim, bleed, marks and orientation, and the page label where available. The nine vectors are as follows.

1. Face ID to resource slot.
2. Distinct (face, original glyph ID) pairs in first-use order. Group by face on read with `ep-group-keeps`. Walk pictures too. Include invisible text, vertical variants and every glyph of a cluster.
3. The used part of the document Unicode mapping keyed by face and glyph, keeping sequence order, plus command 29's explicit text on tape. A font cmap alone cannot recover shaped source text.
4. Alpha and mask keys as collected by `ep-scan-page`, including group alpha and mask kind. Keep blend, clip, pattern and group boundaries on tape.
5. Image or picture ID to resource slot. Follow both operands of 21, 41 masks, 31 pattern forms, direct 3 and tiles 6/32 with their base. Recurse with a visited set. Compact sparse IDs before allocating playback rows.
6. ICC slot, channels, intent, profile digest reference and the v2 colour records (profile index, channels, four Q24 samples, resolved RGB). Preserve device CMYK space words and sRGB fallback with alpha. Take the job profiles even without a raster backend, since `rt-profile-data` is conditional. Include an output intent separately if reproducing that job.
7. Link rectangles (left, top, right, bottom in LU from the page box’s top left), action, owning semantic ID and counted URI bytes or target page and top. Capture resolved geometry including SVG links. Normalize before PDF flip and bleed clipping, then clip for each backend.
8. Outline entries with stable ordinal, level, open state, destination page/top and title. Keep source order and parent identity for reconstruction, even when destination order differs.
9. Structure slice with stable owner IDs and logical child order. Prefix variable data with lengths. Keep negative artifact and pagination markers distinct.

Commands use the RQ8 lengths and coordinate units. Also freeze the semantics of owner 9, text state and any non-raster commands actually admitted from [displaylist](../../kin/displaylist.kin). Specify the conversion at the writer boundary and test old archives on new readers. A raw dump of current kin cells is only a probe.

## Store and integrity

Use a separate, opt-in store with `putIfAbsent(kind, digest, canonicalBytes)` and `get(kind, digest, expectedLength) → bytes`. The embedder supplies the namespace, credentials, quota and retention. A directory adapter can use kind and lowercase SHA-256 hex with atomic create. The archive supplies no store path or fetch URL. Support a mix of inline and external entries per document. Complete all puts before publishing an external archive. Concurrent identical puts are idempotent. Retain referenced blobs while any archive needs them and collect abandoned writes separately.

Hash the **uncompressed canonical object bytes** with SHA-256 (`nome.digest/dg-sha256` as reference). Key by kind and digest. Do not hash host objects, source URLs, PDF subsets, offsets or zlib choices.

- Font and ICC objects are exact resolved bytes. Include the selected face/instance and synthesis data needed by the renderer, materialized deterministically or carried in the reference when sharing a base program.
- For raster images retain encoded JPEG/JPX where supported. Otherwise encode a versioned image descriptor, dimensions, channels, bit depth, orientation, inversion, sampling, counted sample stream, palette and mask planes. Define the bytes of each stream, including any predictor or compression. Use fixed field order and no arena offsets. Equality means byte identity, so differently encoded equivalent images may miss.
- For a picture encode its variant, viewport and bounds, local commands and dependencies. Assign local operands in first-use order and include dependency kinds and digests in that order. Hash leaves first. Different font or image bindings must never alias two identical-looking command sequences. Store the page's closure as direct slots to avoid searching by digest.

For both locations check kind, length and SHA-256 before parsing or caching. Return `index-resource-integrity` (kind `refused`) on mismatch, `index-resource-missing` on absence, `index-store-failed` on I/O or callback failure. Include the page, kind and digest, never secrets. No fallback face, refetch by URL or partial successful page. Cache only verified immutable bytes within the caller's trust domain. A digest binds content to a trusted directory. An attacker able to replace the directory can replace the hashes too. Authenticate the archive separately when that matters. Treat all payloads as untrusted even after verification.

Whole fonts can expose far more than a PDF subset. Require the publisher to authorize storage, reuse and distribution per face and namespace, including derived faces. Respect embedding and subsetting restrictions. Refuse a denied export, since moving the same bytes inline does not grant rights. Keep private stores isolated to avoid cross-tenant presence leaks. Pin codec, canonicalization, colour transforms, face bytes and traversal order. Assign IDs in logical order regardless of workers or callback completion. Compare all four emitters and readers on archived fixtures.

## Rendering one page

The reader gets an archive, page number, store and output options. It needs no HTML, style engine, shaping or layout. Reject a missing page before I/O on resources. Decode in a fresh execution context with independent limits. Recreate dense face, image, profile and Unicode tables. Verify the page references cover the tape and nested pictures. Recompute use from the commands if necessary to detect an invalid list.

**PDF.** Rebuild glyph widths as `pf-width + 1` at the original IDs for `pd-colour-ops`. Shift by area left, flip against box height minus top, wrap sheet marks and bleed once, regenerate groups and patterns. Use `pd-pics-uses` on the finished operators and D1756's per-stream dictionaries, including each form's own names. Deflate with `ep-page-stream`. Pass the page's keeps and Unicode pairs to `ep-font-records` and `pd-font-prepare`. [TrueType](../../kin/fontsubset.kin) keeps original IDs, including closure over composite components. CFF uses `cf-subset`. Preserve the writer's whole-program fallback only where allowed. [pdffont](../../kin/pdffont.kin) writes widths, ToUnicode and the Type 0 font. Factor [ef-file-early](../../kin/emitfile.kin) to take ready annotation and outline records instead of the DOM walks. Write a new one-page tree, catalog and xref. For a range take the union of glyphs per face once. Object numbers, subset names, metadata, file ID and byte order can differ from the whole file.

**Tags.** Capture structure before discarding semantic inputs. Start from page marks and annotation owners, include ancestors to Document, and preserve logical sibling order independently of paint order. Copy role, language, alternative and actual text, list, table span/scope and other referenced attributes by value. Represent continuations with stable document IDs. Retain only applicable content for a split element, avoiding repeated whole-paragraph ActualText. Rebase owner 9 operands and generate new MCIDs as [tagged](../../kin/tagged.kin) lowers the page. Rebuild MCRs with the new page and form stream references, OBJRs for surviving annotations, StructParents for pages and forms, StructParent for annotations, ParentTree, StructTreeRoot, MarkInfo and language. Revalidate reading order and references including table headers outside the slice. A slice alone does not establish PDF/UA or PDF/A compliance. Require the corresponding metadata and validation, or refuse that claim.

A two-page tagged probe (English title, main, h1, internal link, forced break, h2, external link) had 15 active structure rows. Following content and annotation owners to the root gave 9 and 7 rows, four and two MCIDs, one annotation each. The annotation row on page one was **1**, on page two **0**. Relabel after selection. The two compressed blocks with slices were 791 bytes. This tested capture, not a tagged PDF reader.

**Navigation.** Keep URI actions and same-page GoTo with the target remapped to page zero. By default omit dangling links and the global outline, reporting omissions. Offer a caller mapping to a viewer URI or remote PDF destination for off-page targets. Never invent an external destination. The archive retains targets and outline records. An optional document navigation directory can list destinations and the ordered outline tree for a viewer without opening all pages. A range export can prune empty branches, keep ancestors, remap destinations and recompute outline counts. Preserve cross-page semantic IDs on reassembly. Exclude interactive fields, imposed sheets, attachments, encryption and conformance claims from the initial export contract. Reject unsupported requests explicitly.

**PNG.** Wrap the tape in 13/14 with translations (16 × left, 16 × top). Each dimension is ceil(box LU × dpi / 6144). Run `ef-raster-job` with its own pixel budget, `rr-render` and `pn-encode`. Rebuild NRT1 packets only when routing to an installed backend. PNG has no live links or structure.

**SVG.** Apply the same page-box transform. Feed `so-unimap`, the page's links, tables and commands to `so-page` with its original LU width/height, text or outline choice and island DPI. Preserve the existing treatment of raster islands. Outline mode loses selectable text. SVG does not carry a PDF structure tree.

## Measurements

Local Apple M1 Pro, Go 1.21.3, source 7b738f60e. A scratch copy of the generated Go packages, host and driver captured finalized commands and geometry in `ep-pages-file`, then took links and bookmarks after `ef-bookmarks`. Ordinary PDF emission continued for the size baseline. Per page the probe ran a fresh glyph/alpha scan and recursively collected image and picture rows. It serialized the nine vectors above with the writer's numeric IDs, link and bookmark rows plus their bytes. All three encodings round-tripped to the captured words. Sizes are bytes, excluding filesystem and store service overhead.

- Run `bench/stress/financial.py --pages 2000` (single, A4, seed 1607) through lazy Render as in D1761. Run `kin/scripts/benchbook.py 24` and `96` and every tracked `test/**/*.html` through staged render with the inventory medium (40,800 × 52,800 LU), base `https://example.org/d/` and the inventory resolver roots (`test/acceptance` for that subtree, `test` elsewhere).
- For the sharing test use `test/acceptance/invoice-svg-logo.html` with h1 replaced by Invoice 2026-0000 through Invoice 2026-0999. Render each separately with the acceptance root. Keep all 1,000 pages and directories. Only the resources are shared.
- Sizing includes geometry, page uses, Unicode, links and outlines (the books have 1,155 and 5,422 annotations, and 144 and 576 outline entries). Default untagged jobs have an empty structure vector. Resource sizes use raw whole face bytes and localized 13-word image rows plus streams, palettes and masks or uncompressed nested commands. Vector rows carry bounds instead of palette/mask offsets. The prototype hashes these bytes with Go SHA-256. It retains document IDs inside pictures, so sizes do not include the production dependency rewrite. The sole ICC input was rerun with all seven v2 colour words per entry included alongside profile references. ICC replay remains untested. Optional extensions add to the measured sizes.

### Page payload only

| Input | Pages | Raw LE32 | LE32 + zlib | Varint + zlib | Delta + varint + zlib |
| --- | ---: | ---: | ---: | ---: | ---: |
| Ledger | 1,977 | 158,810,376 | 52,519,220 | 45,689,489 | 24,315,248 |
| Book 24 | 192 | 6,624,844 | 3,196,494 | 2,669,582 | 779,943 |
| Book 96 | 768 | 26,545,156 | 12,816,969 | 10,702,500 | 3,140,227 |
| Tracked HTML | 4,052 | 90,207,496 | 35,385,294 | 29,638,469 | 14,009,397 |
| Numbered invoices | 1,000 | 1,274,352 | 635,360 | 559,496 | 456,025 |

### Storage with glyph deltas

For P pages and R unique resources the page cost is compressed blocks plus 24P. Fixed document overhead is 64 + 56R. External index = page cost + overhead. Inline = index + one copy of each distinct body in **that document**. For sets, B/page is weighted by pages and overhead is mean B/document. External index excludes the store.

| Input | B/page | Overhead | External index | Resource bodies | Inline | PDF |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| Ledger | 12,323.1 | 176 | 24,362,872 | 876,128 | 25,239,000 | 36,674,393 |
| Book 24 | 4,086.2 | 288 | 784,839 | 1,392,172 | 2,177,011 | 1,665,895 |
| Book 96 | 4,112.8 | 288 | 3,158,947 | 1,392,172 | 4,551,119 | 6,641,231 |
| Tracked HTML | 3,481.4 | 235.4 | 14,466,173 | 814,304,449 | 828,770,622 | 63,590,756 |
| Numbered invoices | 480.0 | 176 | 656,025 | 407,456,000 | 408,112,025 | 17,115,663 |

The ledger uses two faces and the books four each. Whole fonts make a single inline book 24 larger than its PDF. For N documents with identical resource bytes S and per-document indexes I, the storage ratio is sum(PDF) / (sum(I) + S). Higher is better. The store starts empty. Invoices shared exactly two hashes, 406,112 bytes of font and 1,344 of SVG picture. **1,063,481 bytes including the store, a PDF-to-archive ratio of 16.09×**, with 1,000× resource reuse. A warm store adds 656 bytes per invoice on average. Break-even at these means is 25 invoices.

Across all 1,527 tracked documents, 4,675 directory entries collapsed to 2,765 distinct bodies (57.82× by resource bytes). The shared store cost 14,083,388 bytes including 22 faces (11,195,212), 54 raster images (1,157,984), 2,685 pictures (1,655,868) and four profiles (74,324). Indexes plus that store took **28,549,561 bytes vs 63,590,756 for PDFs (2.23×)**. The external index alone averaged 9,474 bytes per document. Inline duplication is expensive here, especially for one-page tests that use only a few glyphs.

For 1,000 jobs with the measured ledger sizes and identical faces, the model gives 24,363,748,128 bytes including the store vs 36,674,393,000 for PDFs (1.51×). Book 24 gives 786,231,172 vs 1,665,895,000 (2.12×), book 96 gives 3,160,339,172 vs 6,641,231,000 (2.10×). These three are projections holding page sizes constant. The ledger has no logo. Most of its gain comes from the tape encoding itself. No PDF or page-level deduplication was assumed.

### Request cost

Starting with an inline archive in memory, the prototype indexed a page, inflated it with nome, reconstructed words, checked each referenced body with Go SHA-256 and rebuilt tables. No verified-resource cache. Decoding alone also copied the reconstructed tape to LE32. The PDF path used the real operator writer, subsets and file body with DOM-dependent link and bookmark generation removed. No tagged output, annotations, sheet wrapping or profile work was timed. PNG includes CPU rasterization and encoding. File load, remote I/O, layout and process startup are outside the interval. A cold external request also pays each missing body's transfer, store latency and any additional validation. The digest implementation and resource cache policy can matter for small pages.

One warm-up, six measured rounds per input. Rotate the three decode variants, PDF and two PNG DPIs through the first slot. Visit floor(P/2), floor(P/4), floor(3P/4) twice in that order. Serial jobs on a loaded machine, process CPU user + system via getrusage. Each cell is **minimum / median ms**. The invoice here is the original unnumbered fixture.

| Input | Decode LE32 | Decode varint | Decode delta | PDF | PNG 96 | PNG 300 |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| Ledger | 3.46 / 3.76 | 2.74 / 2.97 | 1.91 / 2.14 | 11.68 / 12.80 | 684 / 702 | 2,544 / 2,563 |
| Book 24 | 2.63 / 2.94 | 2.29 / 2.49 | 1.28 / 1.44 | 9.29 / 9.72 | 434 / 493 | 1,558 / 1,669 |
| Book 96 | 2.65 / 2.67 | 2.17 / 2.19 | 1.45 / 1.49 | 7.86 / 8.29 | 439 / 444 | 1,572 / 1,587 |
| Invoice | 0.33 / 0.34 | 0.30 / 0.31 | 0.41 / 0.42 | 1.96 / 1.98 | 84 / 89 | 789 / 810 |

Median elapsed ms (PDF, PNG 96, PNG 300) were ledger (14.3, 707, 2,617), book 24 (11.0, 702, 3,476), book 96 (8.4, 456, 1,649), invoice (2.0, 112, 882). The book difference illustrates scheduling noise. Deltas saved both space and read CPU on the long text cases. On the tiny invoice they saved space at a slight decode cost. At 300 dpi pixels dominate. Cache rendered thumbnails separately if interactive preview needs them.

**Checks.** On the two books, seeking the last page touched one page entry each. A control summing preceding compressed lengths returned the same inflated bytes but read 192 then 768 entries. A 2× bound on entry reads at 4× pages separates 1× and 4×. Also require a bounded number of actual range reads with no intervening page bytes. A changed byte in a referenced invoice font stopped replay at the digest check. Corrupting the compressed page failed inflate. In scratch reader variants, bypassing SHA-256 let the corrupted font through. Selecting the next page or moving the PDF flip by one CSS pixel broke the book raster comparison. The invoice PNG matched a stock driver at both DPIs, and a separate `so-page` probe matched its 41,992-byte SVG exactly. The single-page PDFs for ledger page 989, book 24 page 97 (one-based) and the invoice passed qpdf and matched the corresponding whole-document pages in Poppler 96 dpi PPM bytes and `pdftotext -layout` output. Output equivalence was checked on these selected pages. The [inventory](data/d1820/inventory-summary.json) checks the unchanged engine.

## B36b delivery order

S is one focused change, M a module and its tests or one binding family, L a cross-stage integration to split before implementation. The initial scope is logical one-up pages. Keep pure logic in kin. Hosts own storage, range I/O, callbacks, buffer lifetimes and the public API.

| Order | Size | Deliverable and exit test |
| --- | --- | --- |
| 1 | S | Freeze archive command and extension rules, explicit unsupported-job errors and independent byte fixtures. Include v1 paint, v2 ICC/CMYK, 29, masks and nested patterns. |
| 2 | M | Kin codec, checked table reader and bounded seek. Corrupt counts, offsets, varints and deflate, test old fixtures, sparse reads and the work guard. |
| 3 | L | Capture from the page window, side records and resource closure. Spool bounded blocks and tee PDF. Compare restored commands, verify actual glyph and image uses and unchanged simultaneous PDF bytes. |
| 4 | M | Inline and external stores, canonicalization, verified cache and named errors. Cross-document tests with reordered IDs, shared logo, changed face, missing, short and swapped bodies. |
| 5 | M | PNG and SVG playback, callbacks and filter-resolution policy. Compare against direct pages at both DPIs with separate mismatch-DPI effect cases. |
| 6 | L | One-page and range PDF. Subsets, profiles, groups and D1756 resource use. Check with qpdf, text extraction, rasters and stream-name resolution. Include CFF, vertical text, composites and picture-only glyphs. |
| 7 | L | Link policy, navigation extension and semantic slices. Check backlinks, skipped destinations, annotation ownership, split tables and ParentTree walks. Validate any claimed profiles independently. |
| 8 | M | Go reference and Rust API for write, open, count, page and close, store and range callbacks. Add CLI create/inspect/extract and directory store. Test file and memory sources. |
| 9 | M | Java and C# equivalents with exact-offset streams, managed errors and lifetime tests. Exchange files in all directions among the four engines. |
| 10 | M | C ABI handles, callbacks and owned output buffers, C++ RAII and Dart isolate-local adapter. Test cancellation, freed handles, exceptions and engine reuse. |
| 11 | M | Wasm/JS typed arrays with checked offsets and synchronous callbacks or async prefetch, pod request/answer for reads and puts as in D1782. Test worker isolation and callback failure. |
| 12 | S | Publish version fixtures, host guides and conformance matrix. Include store-denial, digest, truncation and previous-reader tests, corpus storage and CPU reports. |

Define the port contracts with the first working reader so each playback stage can be exercised through Go. Require the final matrix across Go, Rust, Java, C#, C, C++, Wasm/JS, Dart, pod and CLI before declaring B36b complete.
