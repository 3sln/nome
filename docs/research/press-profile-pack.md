# A press profile as an optional pack: the licences (D1485, step 0)

Owner direction (2026-12-03): a real CMYK press profile becomes an optional
pack (docs/research/pack-requests.md), requested only when a job converts to
CMYK (`color-conversion: cmyk` or a PDF/X claim) and the embedder supplied no
output intent (`Config.OutputIntent`). The preferred model: nome records
only the publisher's URL and the expected hash; the user's pack handler
downloads it, or refuses, and a refusal is today's named refusal.

This note is step 0, the licence gate, and nothing more. The owner narrowed
the work to it: nothing is implemented until the findings are read. Every
claim below was read from the primary source on 2026-12-03. Each profile was
downloaded into a scratch directory and its ICC `cprt` (copyright) and
`desc` tags dumped. Nothing was committed but this note.

## The question for each candidate

The model needs four answers. (a) May the end user's software fetch the
profile and embed it in the user's own PDF as an output intent? An output
intent IS embedded: the `/DestOutputProfile` stream carries the whole
profile. (b) May nome record the URL and hash? That is not distribution:
nome carries no byte of the profile, only where it lives and what it hashes
to, much as a package lockfile does. (c) May nome itself distribute it
(ship it, or mirror it as a fallback URL)? (d) What form is the download in?

## Findings

| Profile (condition) | Publisher | Terms, quoted | (a) fetch + embed | (c) nome distributes | Download |
| --- | --- | --- | --- | --- | --- |
| **PSO Coated v3** (FOGRA51, ISO 12647-2:2013 PS1 premium coated) | ECI, made with Heidelberg software | In the profile's own `cprt` tag, and the same on its ICC registry page: "may be used, embedded and exchanged without restriction. It may not be distributed, sold or altered without written permission of ECI European Color Initiative." | **yes**: "embedded ... without restriction" | **no**: "may not be distributed" | a plain `.icc` from the ICC registry, 2,195,228 bytes; ECI's own download is a zip of the same bytes |
| **ISO Coated v2 (ECI)** / **ISO Coated v2 300% (ECI)** (FOGRA39) | ECI / Heidelberg | `cprt`: "PrintOpen 5.2.0 - (c) Copyright 2000-2006 Heidelberger Druckmaschinen AG. All Rights Reserved." Neither the profile nor the current zip (`ECI_Offset_2009.zip`: profiles, info PDFs, an overview PDF) carries a licence, and ECI's pages give only "can be freely downloaded". The Heidelberg licence of September 2003, which came with `ECI_Offset_2004.zip` (quoted by Debian, below), allows "free distribution and use", redistribution "bundled together with other software" if the licence goes along, and no fee or edit. | probably, but not stated for these files | unclear | only inside a 17,410,183-byte zip of 13 profiles |
| **Coated_Fogra39L_VIGC_300 / _260** (FOGRA39) | VIGC (Flanders), X-Rite copyright | ICC registry page: "may be used, embedded, exchanged, and shared without restriction. It may not be altered or sold without written permission of VIGC". The profile's `cprt` says only "Copyright X-Rite, Inc." | yes | yes (unaltered, not sold) | a plain `.icc`, **8,652,444 bytes** (7.95 MB deflated) |
| **eciCMYK v2** (FOGRA59, the ECI's CMYK *exchange* space) | ECI / Heidelberg | `cprt`: "(c) Copyright 2000-2017 Heidelberger Druckmaschinen AG. Alle Rechte vorbehalten." No terms anywhere found. | not stated | not stated | a zip (`eci_cmyk_v2.zip`) |
| **GRACoL2013_CRPC6** (CGATS21-2-CRPC6, ISO/PAS 15339-2 premium coated) | Idealliance, X-Rite copyright | In the profile's own `cprt` (v4 `mluc`): "may be used, embedded, exchanged, included in commercial software and shared without restriction. It may not be altered without written permission of IDEAlliance except for single site use." The registry page words it "... shared without restriction. It may not be altered, or sold ..." | **yes** | **yes**, the most permissive found: even "included in commercial software" | a plain `.icc`, 3,462,308 bytes |
| **SWOP2013C3_CRPC5** (CGATS21-2-CRPC5, publication coated) | Idealliance | The same `cprt` text as CRPC6 | yes | yes | a plain `.icc`, 3,339,916 bytes |
| **GRACoL2006_Coated1v2** (CGATS TR 006) | Idealliance | `cprt`: "may be used, embedded, exchanged, and shared without restriction. It may not be altered, or sold without written permission of IDEAlliance." | yes | yes (not sold) | a plain `.icc`, 2,747,956 bytes |
| **JapanColor2011Coated** (JCS2011) | JPMA, X-Rite copyright | Registry page: "may be used, embedded, exchanged, and shared without restriction. However, it may not be altered, or sold (whether standing alone or incorporated into commercial products) without written permission of X-Rite." The `cprt` says only "Copyright X-Rite, Inc." | yes | standalone yes; "incorporated into commercial products" is excluded from *selling*, so do not ship it | a plain `.icc`, 1,979,304 bytes |
| Adobe's CMYK set (Coated FOGRA39, U.S. Web Coated SWOP v2, ...) | Adobe | A click-through EULA. The end-user licence (Exhibit B) allows distribution "only (a) as embedded within digital image files and (b) on a standalone basis", "No other distribution ... including ... bundled with any application software"; bundling needs a separate signed Bundling Agreement, and "Any distributed Software will include the Adobe copyright notices". | yes, after a person accepts the EULA | no | an installer archive behind the EULA: not fetchable by a handler |

Ghostscript's `default_cmyk.icc` and colord's profiles were not taken
further. Ghostscript's carries Artifex's AGPL distribution and is not a
registered printing condition. colord ships no characterised press
profile of its own: its CMYK files are copies of the vendor profiles above,
under the same terms, or generated approximations.

All of the plain `.icc` files above are served from the ICC Profile Registry
(`https://registry.color.org/profile-registry/profiles/<name>.icc`), which
the ICC keeps "as a service to the color management community". The
registry's `PSOcoated_v3.icc` is **byte-identical** to the one inside ECI's
`pso-coated_v3.zip` (SHA-256 `c30ad2c0…8e86` both).

### Pins measured on 2026-12-03

| File | Bytes | SHA-256 | `desc` | ICC | B2A1 type |
| --- | --- | --- | --- | --- | --- |
| registry `PSOcoated_v3.icc` | 2195228 | `c30ad2c01e8f93135ec7682c535e0a81bc2d177c301e196376c5f5838b5c8e86` | PSO Coated v3 | 2.4 | `mft2` |
| ECI `lib/exe/pso-coated_v3.zip` | 1783124 | `5c8ed32d40949c2e8b84a03642ca7aadc4e3f153237cf439d3cdddffffd4ed95` | (zip) | | |
| registry `GRACoL2013_CRPC6.icc` | 3462308 | `4ebbfad6bc9cfc033fdafdd8ac5df8159208932cb16d9a6596d349ae7ab50443` | GRACoL2013_CRPC6.icc | 4.2 | `mBA ` |
| registry `SWOP2013C3_CRPC5.icc` | 3339916 | `01123776855855378ed540228875458dfe88fca233a14d5b537800353c04faaf` | SWOP2013C3_CRPC5.icc | 4.2 | `mBA ` |
| registry `Coated_Fogra39L_VIGC_300.icc` | 8652444 | `6df43849a84d2632e7900a125f657bd09364ed56775bc4740c1e39a5492d47e3` | Coated_Fogra39L_VIGC_300.icc | 2.1 | `mft2` |
| registry `JapanColor2011Coated.icc` | 1979304 | `73202ea802e57a63a0be05ed993fde8e4d51cc436120e6c47815ce785ff42916` | Japan Color 2011 Coated | 2.4 | `mft2` |
| registry `GRACoL2006_Coated1v2.icc` | 2747956 | `7f822b354f3f4081e3b1dadd381c9f16d583257d1574e583be7d0e3433a6b45b` | GRACoL2006_Coated1v2.icc | 2.0 | `mft2` |
| ECI `ISOcoated_v2_eci.icc` (in `eci_offset_2009.zip`) | 1829077 | `128dc02f7246cc3807af0323695379f64151a8f27a587736acc59f8b6ce894b8` | ISO Coated v2 (ECI) | 2.4 | `mft2` |
| ECI `ISOcoated_v2_300_eci.icc` (same zip) | 1829093 | `c6b4b62f0726243742eced8b9669476a6be89e581f50a7600ed8b6fcbb9cdab8` | ISO Coated v2 300% (ECI) | 2.4 | `mft2` |

All are CMYK output (`prtr`, PCS Lab), and every B2A table type is one that
`nome.cms` reads (`mft1`, `mft2`, `mBA `; SPEC "CMYK and PDF/X"). The
Idealliance v4 profiles also carry `gbd ` and a CxF (`ZXML`) tag, which
nome need not read. This note did not run `nome.cms` on them. Doing so
(each against `transicc`, as `bb cms` does for the fixtures) is the
implementation's first check. The PDF/X `/OutputConditionIdentifier` is
the ICC characterisation registry's reference name: `FOGRA51`, `FOGRA39`,
`CGATS21-2-CRPC6`, `CGATS21-2-CRPC5`, `JCS2011`, with `/RegistryName
(http://www.color.org)`.

## Answers

* **Fetch-by-URL for embedding is allowed** for PSO Coated v3 (FOGRA51),
  both Idealliance 2013 profiles, GRACoL2006, VIGC's FOGRA39 and Japan
  Color 2011. Each says "embedded" in its terms, so the step-0 stop
  condition does not apply. No term forbids a third party pointing at the
  publisher's URL, and recording a URL and hash distributes nothing.
* **nome must not ship or mirror PSO Coated v3** ("may not be distributed
  ... without written permission of ECI"). Its pack row is `fetch-only` in
  the catalogue's sense (resource-catalogue.md), with no nome-hosted
  fallback. Its fallback URL is the publisher's own zip.
* **ECI's ISO Coated v2 (FOGRA39) is the weak case.** Its file says "All
  Rights Reserved" and its current download carries no grant. The 2003
  Heidelberg licence probably covers it (a generic standard-condition
  profile made with Heidelberg software), but nothing in today's download
  says so. Only a 17 MB zip of 13 profiles delivers it. Not recommended
  without a written word from ECI.
* **Idealliance's GRACoL2013_CRPC6 and SWOP2013C3_CRPC5 are the only
  profiles nome could ship or mirror outright.** Their embedded terms say
  "included in commercial software and shared without restriction". The
  only limit is altering them. If the owner wants a nome-hosted fallback
  (a GitHub release asset), these are the ones it may carry. They should
  keep the profile's own `cprt` and be re-hashed on every pin.

## Recommendation

**Default condition: `FOGRA51`, PSO Coated v3**, fetched from the ICC
registry:

1. It is ISO 12647-2:2013's premium coated condition, the current one. ECI,
   bvdm and Fogra name it the successor of ISO Coated v2 (FOGRA39), the
   most common press condition in Europe to date. ECI's offset page lists
   it as "FOGRA51 – PSO Coated v3 – Premium coated paper (ISO 12647-2:2013
   PC 1)". FOGRA39 is still widely requested, but the profiles that carry
   it are a poorer pack. ECI's has no stated licence and comes only inside
   a 17 MB zip. VIGC's is 8.6 MB, which would land in every PDF (7.95 MB
   deflated), against 2.2 MB for PSO Coated v3 (1.76 MB).
2. Its terms grant exactly the use the pack needs ("used, embedded and
   exchanged without restriction").
3. It is a plain `.icc` at a stable registry URL, byte-identical to ECI's
   own. The default path needs no archive reader.

The job names another condition with the existing `output-condition`
setting (today it only labels the embedder's intent, default `Custom`).
With no intent supplied, a registered name selects its pack: `FOGRA51`
(the default when the setting is left at `Custom`), `CGATS21-2-CRPC6`
(GRACoL 2013, the North American default to offer), `CGATS21-2-CRPC5`
(SWOP 2013) and `JCS2011`. FOGRA39 could be added as `FOGRA39` →
VIGC's 300% profile, at the cost of its size. An unknown name with no
intent stays today's refusal.

**Fallback URL and the zip.** For FOGRA51, the fallback is ECI's
`https://eci.org/lib/exe/pso-coated_v3.zip` (1,783,124 bytes; the same
bytes as `www.eci.org/lib/exe/...`, which redirects there). Its first entry
is `PSOcoated_v3.icc`. The local header is at offset 0, the method is
deflate (8), and the general-purpose flag has bit 3 set: CRC and sizes are
zero in the local header and arrive in a data descriptor after the data.
The pack loader has no zip reader today (resources are single files,
`pq-verify` checks size then SHA-256 of what was fetched). The smallest
reader that serves this zip is about forty lines of kin:

- verify the ZIP's own pinned size and SHA-256 first, as for any
  download;
- read the local header at a pinned offset (signature `PK\3\4`, method
  0 stored or 8 deflate, name length, extra length);
- inflate from the data start with `nome.inflate` (raw DEFLATE, RFC 1951,
  already in kin for PDF and WOFF), which ends on its own final block, so
  no size from the header is needed, capped at the entry's pinned size;
- then `pq-verify` the entry against the profile's pinned size and hash.

No central-directory walk is needed, because the manifest pins the entry's
offset and both hashes. The ICC registry's plain file is the primary URL,
so this reader runs only when the registry fails. If the owner prefers
not to add it, FOGRA51's pack can carry the registry URL alone. A
GRACoL/SWOP pack can instead fall back to a nome-hosted copy, which its
terms allow.

**Things the owner decides:**

1. FOGRA51 as the default (this note's recommendation), or GRACoL 2013 for
   North America?
2. The zip fallback (the stored/deflate entry reader above), or the
   registry URL alone for the ECI profile?
3. Whether to mirror the Idealliance profiles (allowed) as their fallback.
4. Whether to ask ECI in writing about ISO Coated v2 (FOGRA39), or offer
   FOGRA39 through VIGC's 8.6 MB profile, or not at all.

## Sources

- ECI downloads: https://www.eci.org/doku.php?id=en:downloads (no licence
  text; `lib/exe/pso-coated_v3.zip`, `eci_offset_2009.zip`,
  `eci_cmyk_v2.zip`, all downloaded and opened).
- ECI offset standards: https://www.eci.org/doku.php?id=en:colorstandards:offset
  ("can be freely downloaded"; FOGRA51 = PSO Coated v3; "ISO Coated v2 300%
  (ECI)" a good choice when the condition is unknown).
- ICC Profile Registry entries (terms quoted above):
  https://registry.color.org/profile-registry/PSOcoated_v3,
  .../GRACoL2013_CRPC6, .../SWOP2013C3_CRPC5, .../GRACoL2006_Coated1v2,
  .../Coated_Fogra39L_VIGC_300, .../JapanColor2011Coated; files at
  `https://registry.color.org/profile-registry/profiles/<name>.icc`.
- ICC characterisation data registry (reference names):
  https://registry.color.org/cmyk-registry/
- The profiles' own `cprt` tags (dumped from the downloaded files).
- Heidelberg licence of September 2003 for ECI's generic profiles, as
  carried in Debian's `icc-profiles` (non-free) copyright file, which
  cites `ECI_Offset_2004.zip`:
  https://metadata.ftp-master.debian.org/changelogs/non-free/i/icc-profiles/oldoldoldstable_copyright
- Adobe ICC profile EULAs:
  https://www.adobe.com/support/downloads/iccprofiles/icc_eula_win_end.html,
  https://www.adobe.com/support/downloads/iccprofiles/icc_eula_mac_dist.html
