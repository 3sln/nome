#!/usr/bin/env python3
"""Build nome's pinned resource catalogue, `release/resources.tsv` (B15).

The CLI embeds the catalogue and fetches only what it names: hyphenation
dictionaries from hyph-utf8 (tex-hyphen) and LibreOffice's dictionaries at
pinned commits, ICU's Lao, Khmer and Burmese segmentation word lists
(release-76-1, vendored in test/segment/), and the optional font packs of `release/font-packs.json`
(D1354). Every row has an id, its tags, a format D1364's registration reads,
the exact byte size, the SHA-256, the SPDX licence nome took it under,
whether it may ever ship inside a nome package (`ship`) or is fetched only
into a user's cache (`fetch-only`: copyleft-only, GPL or LGPL, or CC BY-SA),
the upstream version and the HTTPS URL. The licence decisions are the
tables below, one row per upstream file, and the reasons are written to
`docs/research/resource-catalogue.md`.

  tools/resources_catalogue.py --nome PATH   fetch (cached in .cache/), check
                                             that nome registers each, write
  tools/resources_catalogue.py --check       the committed files are what the
                                             cached sources say (no network
                                             when the cache is warm)

Network: only api.github.com (the two pinned trees) and
raw.githubusercontent.com (the pinned files).
"""
from pathlib import Path
import argparse, hashlib, json, re, subprocess, sys, tempfile
sys.path.insert(0, str(__import__('pathlib').Path(__file__).resolve().parent))

ROOT = Path(__file__).resolve().parents[1]
OUT = ROOT / 'release/resources.tsv'
NOTE = ROOT / 'docs/research/resource-catalogue.md'
CACHE = ROOT / '.cache/resources-catalogue'
HYPH = ('hyphenation/tex-hyphen', '5684c0f51c0b81133db2efbe60a408b4155a3ff5', 'hyph-utf8/tex/generic/hyph-utf8/patterns/tex/')
LO = ('LibreOffice/dictionaries', '0f7ce308ab88755131a3811ce493b00932f2c89c')
RAW = 'https://raw.githubusercontent.com/'
ICU = ('unicode-org/icu', 'release-76-1', 'icu4c/source/data/brkitr/dictionaries/')
# ICU's segmentation word lists (B14/B15), as `nome.segreg` registers them:
# (tag, SPDX licence, note). Each file's header carries its terms, and ICU's
# LICENSE (release/licenses/ICU-LICENSE.txt) repeats them for the two
# third-party lists. Thai's is built in (kin/segthai.kin), so not catalogued.
ICU_WORDS = {
    'laodict': ('lo', 'Unicode-3.0 AND BSD-2-Clause', 'Lao word list (Brian Eugene Wilson, Robert Martin Campbell), BSD terms in its header and ICU\'s LICENSE'),
    'khmerdict': ('km', 'Unicode-3.0', 'IBM and others, under the Unicode License V3'),
    'burmesedict': ('my', 'Unicode-3.0 AND BSD-3-Clause', 'Burmese word list (LeRoy Benjamin Sharon), BSD terms in its header and ICU\'s LICENSE'),
}

# hyph-utf8 `hyph-<stem>.tex`: (SPDX licence as upstream states it, use,
# extra tags, note). The tag is the file header's; extra tags are aliases a
# document is likely to write. `ship` = a permissive (or LPPL/MPL, file-level)
# option exists; `fetch-only` = copyleft-only.
HYPH_UTF8 = {
    'af': ('MIT', 'ship', [], ''),
    'as': ('MIT OR LGPL-3.0-or-later OR GPL-3.0-or-later', 'ship', [], 'taken under MIT'),
    'be': ('MIT', 'ship', [], ''),
    'bg': ('LicenseRef-hyph-utf8-bg', 'ship', [], 'permissive (use, modify, distribute and sell with the notice kept; "seems equivalent to 3-clause BSD" upstream)'),
    'bn': ('MIT OR LGPL-3.0-or-later OR GPL-3.0-or-later', 'ship', [], 'taken under MIT'),
    'ca': ('LPPL-1.0+', 'ship', [], ''),
    'cop': ('MIT', 'ship', [], ''),
    'cs': ('GPL-2.0-or-later', 'fetch-only', [], 'GPL only'),
    'cu': ('MIT', 'ship', [], ''),
    'cy': ('LPPL-1.0+ OR MIT', 'ship', [], 'taken under MIT'),
    'da': ('LPPL-1.3c+ OR MIT', 'ship', [], 'taken under MIT; also built in'),
    'de-1901': ('MIT', 'ship', [], 'traditional orthography'),
    'de-1996': ('MIT', 'ship', [], 'the built-in German'),
    'de-ch-1901': ('MIT', 'ship', [], 'Swiss traditional orthography'),
    'el-monoton': ('LPPL-1.3c OR MIT', 'ship', ['el'], 'taken under MIT; `el` is monotonic Greek'),
    'el-polyton': ('LPPL-1.3c OR MIT', 'ship', [], 'taken under MIT'),
    'en-gb': ('MIT', 'ship', [], ''),
    'en-us': ('FSFAP', 'ship', [], 'GNU all-permissive notice'),
    'eo': ('LPPL-1.0+', 'ship', [], ''),
    'es': ('MIT', 'ship', [], 'MIT/X11; also built in'),
    'et': ('MIT OR LPPL-1.3c', 'ship', [], 'taken under MIT'),
    'eu': ('LicenseRef-hyph-utf8-eu', 'ship', [], 'permissive data-file notice (Unicode-style; modified copies must say so)'),
    'fi': ('LicenseRef-hyph-utf8-fi', 'ship', [], '"Patterns may be freely distributed"'),
    'fi-x-school': ('MIT', 'ship', [], ''),
    'fr': ('MIT', 'ship', [], 'also built in'),
    'fur': ('MIT OR LPPL-1.3c', 'ship', [], 'taken under MIT'),
    'ga': ('GPL-2.0-or-later OR MIT', 'ship', [], 'taken under MIT'),
    'gl': ('Unlicense', 'ship', [], ''),
    'grc': ('LPPL-1.3c OR MIT', 'ship', [], 'taken under MIT'),
    'gu': ('MIT OR LGPL-3.0-or-later OR GPL-3.0-or-later', 'ship', [], 'taken under MIT'),
    'hi': ('MIT OR LGPL-3.0-or-later OR GPL-3.0-or-later', 'ship', [], 'taken under MIT'),
    'hr': ('LPPL-1.0+ OR LicenseRef-hyph-utf8-data', 'ship', [], ''),
    'hsb': ('LPPL-1.3c+', 'ship', [], ''),
    'hu': ('MPL-1.1 OR GPL-2.0-only OR LGPL-2.1-only', 'ship', [], 'taken under MPL-1.1, as the built-in Hungarian is'),
    'hy': ('LGPL-3.0-only', 'fetch-only', [], 'LGPL only'),
    'ia': ('LPPL-1.3c', 'ship', [], ''),
    'id': ('GPL-2.0-only', 'fetch-only', [], 'GPL only'),
    'is': ('LPPL-1.2+', 'ship', [], ''),
    'it': ('LPPL-1.3c+ OR MIT', 'ship', [], 'taken under MIT; also built in'),
    'ka': ('MIT', 'ship', [], ''),
    'kk': ('LicenseRef-PublicDomain', 'ship', [], 'public domain per upstream'),
    'kmr': ('LPPL-1.3c', 'ship', [], ''),
    'kn': ('MIT OR LGPL-3.0-or-later OR GPL-3.0-or-later', 'ship', [], 'taken under MIT'),
    'la': ('MIT OR LPPL-1.0+', 'ship', [], 'taken under MIT'),
    'la-x-classic': ('MIT', 'ship', [], ''),
    'la-x-liturgic': ('MIT', 'ship', [], ''),
    'lt': ('MIT', 'ship', [], ''),
    'lv': ('LGPL-2.1-only OR GPL-2.0-or-later', 'fetch-only', [], 'LGPL or GPL only'),
    'mk': ('GPL-1.0-or-later', 'fetch-only', [], 'GPL, no version stated: any version'),
    'ml': ('MIT OR LGPL-3.0-or-later OR GPL-3.0-or-later', 'ship', [], 'taken under MIT'),
    'mn-cyrl': ('LPPL-1.3c+ OR MIT', 'ship', ['mn'], 'taken under MIT; `mn` is Cyrillic Mongolian'),
    'mr': ('MIT OR LGPL-3.0-or-later OR GPL-3.0-or-later', 'ship', [], 'taken under MIT'),
    'mul-ethi': ('MIT', 'ship', ['am', 'ti'], 'Ethiopic script; `am` and `ti` written in it'),
    'nl': ('MIT', 'ship', [], 'also built in'),
    'no': ('FSFAP', 'ship', ['nb', 'nn'], 'GNU all-permissive notice; hyph-nb and hyph-nn only \\input it'),
    'oc': ('MIT OR LPPL-1.0+', 'ship', [], 'taken under MIT'),
    'or': ('MIT OR LGPL-3.0-or-later OR GPL-3.0-or-later', 'ship', [], 'taken under MIT'),
    'pa': ('MIT OR LGPL-3.0-or-later OR GPL-3.0-or-later', 'ship', [], 'taken under MIT'),
    'pi': ('MIT', 'ship', [], ''),
    'pl': ('MIT OR LicenseRef-Knuth-PD', 'ship', [], 'taken under MIT'),
    'pms': ('MIT OR LPPL-1.3c', 'ship', [], 'taken under MIT'),
    'pt': ('BSD-3-Clause', 'ship', [], 'also built in'),
    'rm': ('MIT OR LPPL-1.3c', 'ship', [], 'taken under MIT'),
    'ru': ('LPPL-1.2+', 'ship', [], ''),
    'sa': ('LicenseRef-hyph-utf8-sa', 'ship', [], '"You may freely use, copy, modify and/or distribute this file"'),
    'sh-cyrl': ('LPPL-1.0+', 'ship', [], ''),
    'sh-latn': ('LPPL-1.0+', 'ship', ['sh'], '`sh` is Latin Serbo-Croatian'),
    'sk': ('MIT', 'ship', [], ''),
    'sl': ('LPPL-1.0+ OR MIT', 'ship', [], 'taken under MIT'),
    'sq': ('MIT', 'ship', [], ''),
    'sr-cyrl': ('GPL-1.0-or-later', 'fetch-only', ['sr'], 'GPL, no version stated; `sr` is Cyrillic Serbian'),
    'sv': ('LPPL-1.2+', 'ship', [], 'also built in'),
    'ta': ('MIT OR LGPL-3.0-or-later OR GPL-3.0-or-later', 'ship', [], 'taken under MIT'),
    'te': ('MIT OR LGPL-3.0-or-later OR GPL-3.0-or-later', 'ship', [], 'taken under MIT'),
    'th': ('LPPL-1.3c+', 'ship', [], ''),
    'tk': ('MIT', 'ship', [], ''),
    'tr': ('LPPL-1.0+', 'ship', [], 'also built in'),
    'uk': ('MIT OR LPPL-1.3c', 'ship', [], 'taken under MIT'),
    'zh-latn-pinyin': ('MIT', 'ship', [], ''),
}
HYPH_UTF8_EXCLUDED = {
    'ar': 'no patterns (`\\patterns{}`: Arabic is not hyphenated)',
    'fa': 'no patterns (`\\patterns{}`)',
    'he': 'no patterns (`\\patterns{}`)',
    'vi': 'no patterns (`\\patterns{}`)',
    'grc-x-ibycus': 'no patterns of its own: an Ibycus-encoding wrapper',
    'nb': 'only `\\input hyph-no.tex` and two exceptions; `no` carries `nb`',
    'nn': 'only `\\input hyph-no.tex` and two exceptions; `no` carries `nn`',
    'ro': 'no licence stated (`[None]`); LibreOffice\'s Romanian is catalogued instead',
    'mn-cyrl-x-lmc': 'no licence stated (`NONE`)',
}

# LibreOffice `<dir>/hyph_<name>.dic`: (tags, SPDX licence, use, where the
# licence is stated). Every encoding line nome decodes (B15: UTF-8, ISO8859-1
# and kin/charsets.kin's 8-bit sets).
LIBREOFFICE = {
    'af_ZA/hyph_af_ZA.dic': (['af-ZA'], 'LGPL-2.1-or-later', 'fetch-only', 'the .dic header'),
    'as_IN/hyph_as_IN.dic': (['as-IN'], 'LGPL-3.0-or-later', 'fetch-only', 'the .dic header'),
    'be_BY/hyph_be_BY.dic': (['be-BY'], 'CC-BY-SA-4.0 OR LGPL-3.0-only', 'fetch-only', 'the .dic header ("CC BY-SA 4.0 or LGPLv3")'),
    'bg_BG/hyph_bg_BG.dic': (['bg-BG'], 'GPL-2.0-only', 'fetch-only', 'the directory\'s COPYING (GPL 2)'),
    'ca/dictionaries/hyph_ca.dic': (['ca-ES'], 'LGPL-3.0-or-later OR GPL-3.0-or-later', 'fetch-only', 'README_hyph_ca.txt'),
    'cs_CZ/hyph_cs_CZ.dic': (['cs-CZ'], 'GPL-1.0-or-later', 'fetch-only', 'README_en.txt ("GPL license", no version: any); ISO8859-2'),
    'da_DK/hyph_da_DK.dic': (['da-DK'], 'LGPL-2.0-or-later', 'fetch-only', 'HYPH_da_DK_README.txt ("GNU LGPL", no version: any)'),
    'de/hyph_de_AT.dic': (['de-AT'], 'LGPL-2.0-or-later', 'fetch-only', 'the .dic header (OpenOffice.org adaption, LGPL 2 or later)'),
    'de/hyph_de_CH.dic': (['de-CH'], 'LGPL-2.0-or-later', 'fetch-only', 'the .dic header'),
    'de/hyph_de_DE.dic': (['de-DE'], 'LGPL-2.0-or-later', 'fetch-only', 'the .dic header'),
    'el_GR/hyph_el_GR.dic': (['el-GR'], 'LGPL-2.0-or-later', 'fetch-only', 'README_hyph_el_GR.txt ("LGPL", no version: any); ISO8859-7'),
    'es/hyph_es.dic': (['es-ES'], 'GPL-3.0-or-later OR LGPL-3.0-or-later OR MPL-1.1+', 'ship', 'README_hyph_es.txt (triple licence; taken under MPL-1.1+)'),
    'et_EE/hyph_et_EE.dic': (['et-EE'], 'LGPL-2.0-or-later', 'fetch-only', 'README_hyph_et_EE.txt (the adaptation under "GNU LGPL", no version: any); ISO8859-15'),
    'fr_FR/hyph_fr.dic': (['fr-FR'], 'LGPL-2.1-or-later', 'fetch-only', 'README_hyph_fr.txt'),
    'gl/hyph_gl.dic': (['gl-ES'], 'GPL-3.0-only', 'fetch-only', 'README_hyph-gl.txt (GPL version 3)'),
    'hr_HR/hyph_hr_HR.dic': (['hr-HR'], 'LGPL-2.0-or-later', 'fetch-only', 'README_hyph_hr_HR.txt (the adaptation under "GNU LGPL", no version: any); ISO8859-2'),
    'hu_HU/hyph_hu_HU.dic': (['hu-HU'], 'MPL-1.1 OR GPL-2.0-only OR LGPL-2.1-only', 'ship', 'the .dic header; the built-in Hungarian\'s source'),
    'is/hyph_is.dic': (['is-IS'], 'CC-BY-SA-3.0', 'fetch-only', 'license.txt'),
    'it_IT/hyph_it_IT.dic': (['it-IT'], 'LGPL-2.0-or-later', 'fetch-only', 'README_hyph_it_IT.txt ("LGPL", no version: any)'),
    'kn_IN/hyph_kn_IN.dic': (['kn-IN'], 'LGPL-3.0-or-later', 'fetch-only', 'the .dic header'),
    'lt_LT/hyph_lt.dic': (['lt-LT'], 'LPPL-1.0+', 'ship', 'README_hyph ("LaTeX Project Public Licence", no version: any); ISO8859-13'),
    'lv_LV/hyph_lv_LV.dic': (['lv-LV'], 'LGPL-2.1-only OR GPL-2.0-or-later', 'fetch-only', 'README_hyph_lv_LV.txt (LGPL 2.1; its header GPL 2 or later); ISO8859-13'),
    'mn_MN/hyph_mn_MN.dic': (['mn-MN'], 'LPPL-1.3c+', 'ship', 'the .dic header'),
    'mr_IN/hyph_mr_IN.dic': (['mr-IN'], 'GPL-2.0-only', 'fetch-only', 'the directory\'s COPYING (GPL 2)'),
    'no/hyph_nb_NO.dic': (['nb-NO'], 'GPL-2.0-only', 'fetch-only', 'README_hyph_NO.txt and COPYING'),
    'no/hyph_nn_NO.dic': (['nn-NO'], 'GPL-2.0-only', 'fetch-only', 'README_hyph_NO.txt and COPYING'),
    'or_IN/hyph_or_IN.dic': (['or-IN'], 'LGPL-3.0-or-later', 'fetch-only', 'the .dic header'),
    'pa_IN/hyph_pa_IN.dic': (['pa-IN'], 'LGPL-3.0-or-later', 'fetch-only', 'the .dic header'),
    'pt_BR/hyph_pt_BR.dic': (['pt-BR'], 'LGPL-3.0-only', 'fetch-only', 'README_hyph_pt_BR.txt (LGPLv3; its MPL option names no version)'),
    'pt_PT/hyph_pt_PT.dic': (['pt-PT'], 'GPL-2.0-only', 'fetch-only', 'README_hyph_pt_PT.txt ("GNU GPL")'),
    'ro/hyph_ro_RO.dic': (['ro', 'ro-RO'], 'GPL-2.0-or-later', 'fetch-only', 'the .dic header'),
    'sk_SK/hyph_sk_SK.dic': (['sk-SK'], 'GPL-2.0-only', 'fetch-only', 'the directory\'s LICENSE.txt (GPL 2; README_en.txt names none for hyphenation); ISO8859-2'),
    'sl_SI/hyph_sl_SI.dic': (['sl-SI'], 'LGPL-2.0-or-later OR GPL-1.0-or-later', 'fetch-only', 'README_hyph_sl_SI.txt ("GNU/LGPL and GNU/GPL", no versions: any); ISO8859-2'),
    'sq_AL/hyph_sq_AL.dic': (['sq-AL'], 'MPL-2.0', 'ship', 'the .dic header'),
    'sr/hyph_sr.dic': (['sr-Cyrl-RS', 'sr-RS'], 'LGPL-2.1-or-later', 'fetch-only', 'README.txt (hyphenation "GNU LGPL version 2.1 or later"); ISO8859-5'),
    'sr/hyph_sr-Latn.dic': (['sr-Latn'], 'LGPL-2.1-or-later', 'fetch-only', 'README.txt (hyphenation "GNU LGPL version 2.1 or later"); ISO8859-2'),
    'sv_SE/hyph_sv.dic': (['sv-SE'], 'LGPL-3.0-or-later', 'fetch-only', 'README_hyph_sv.txt ("MPL/LGPLv3+"; its MPL names no version)'),
    'te_IN/hyph_te_IN.dic': (['te-IN'], 'LGPL-3.0-or-later', 'fetch-only', 'the .dic header'),
    'th_TH/hyph_th_TH.dic': (['th-TH'], 'LPPL-1.3c+', 'ship', 'README_hyph_th_TH.txt'),
    'uk_UA/hyph_uk_UA.dic': (['uk-UA'], 'GPL-2.0-or-later', 'fetch-only', 'README_hyph_uk_UA.txt'),
    'zu_ZA/hyph_zu_ZA.dic': (['zu'], 'LGPL-2.1-only', 'fetch-only', 'the .dic header; the one language hyph-utf8 lacks'),
}
LIBREOFFICE_EXCLUDED = {
    'pl_PL/hyph_pl_PL.dic': 'its README gives only plhyph.tex\'s terms (LPPL, and public domain on Knuth\'s condition that it "should not be changed in any way") and none for the converted file; hyph-utf8 pl (MIT) is catalogued',
    'en/hyph_en_GB.dic': 'its README carries the original ukhyphen.tex terms ("not modified", an OUP word list "may not be redistributed"); hyph-utf8 en-gb (MIT) is catalogued',
    'en/hyph_en_US.dic': 'the built-in English\'s source (vendored), nothing to fetch',
    'eo/hyph_eo.dic': 'the directory\'s licence is GPL-3 for the spelling data and no hyphenation licence is stated; hyph-utf8 eo is catalogued',
    'id/hyph_id_ID.dic': 'no hyphenation licence stated (README-dict covers the word list); hyph-utf8 id is catalogued',
    'nl_NL/hyph_nl_NL.dic': 'no hyphenation licence stated; hyph-utf8 nl is built in',
    'ru_RU/hyph_ru_RU.dic': 'no hyphenation licence stated; hyph-utf8 ru is catalogued',
    'sa_IN/hyph_sa_IN.dic': 'no licence stated; hyph-utf8 sa is catalogued',
}


# Upstream files nome's registration refuses, as `--nome` found them; it
# checks each is still refused. B15's widening (the wide trie, punctuation
# and symbols as letters, NEXTLEVEL, NOHYPHEN, a .dic's double digits, TeX
# macros, the 8-bit sets) left these two.
NOME_REFUSES = {
    'libreoffice/ca': "a non-standard change that removes a letter (`l·9l/=,2,1`: `l·l` to `l-l`), which nome cannot print",
    'libreoffice/gl': "TeX accent escapes (`\\'a1x`), which libhyphen reads as the bytes they are and nome refuses",
}


def get(url, dst):
    if dst.exists(): return dst.read_bytes()
    assert url.startswith(('https://raw.githubusercontent.com/', 'https://api.github.com/')), url
    dst.parent.mkdir(parents=True, exist_ok=True)
    tmp = dst.with_suffix(dst.suffix + '.part')
    subprocess.run(['curl', '--disable', '-sSf', '--proto', '=https', '--max-redirs', '0', '-o', tmp, url], check=True)
    tmp.rename(dst)
    return dst.read_bytes()


def tree(repo, sha):
    return json.loads(get(f'https://api.github.com/repos/{repo}/git/trees/{sha}?recursive=1', CACHE / f'{repo.replace("/", "_")}-{sha}.json'))['tree']


def canonical(tag):
    parts = tag.split('-'); out = [parts[0].lower()]; private = False
    for p in parts[1:]:
        if len(p) == 1: private = True
        out.append(p.lower() if private else p.upper() if len(p) == 2 and p.isalpha() else p.title() if len(p) == 4 and p.isalpha() else p.lower())
    return '-'.join(out)


def header(text, key):
    m = re.search(rf'^%\s+{key}:\s*(.*)$', text, re.M)
    return re.sub(r'\s+', ' ', m.group(1)).strip().strip('"') if m else ''


def rows():
    included, decisions = [], []
    names = {e['path'][len(HYPH[2]):] for e in tree(HYPH[0], HYPH[1]) if e['path'].startswith(HYPH[2]) and e['type'] == 'blob'}
    stems = sorted(n[5:-4] for n in names if n.startswith('hyph-') and n.endswith('.tex'))
    assert set(stems) == set(HYPH_UTF8) | set(HYPH_UTF8_EXCLUDED), sorted(set(stems) ^ (set(HYPH_UTF8) | set(HYPH_UTF8_EXCLUDED)))
    for stem in stems:
        url = f'{RAW}{HYPH[0]}/{HYPH[1]}/{HYPH[2]}hyph-{stem}.tex'
        if stem in HYPH_UTF8_EXCLUDED:
            decisions.append((f'hyph-utf8 hyph-{stem}.tex', 'excluded', '', HYPH_UTF8_EXCLUDED[stem])); continue
        data = get(url, CACHE / 'hyph-utf8' / f'hyph-{stem}.tex'); text = data.decode('utf-8')
        licence, use, extra, note = HYPH_UTF8[stem]
        tag = canonical(header(text, 'tag') or stem)
        assert tag.lower() == stem, (stem, tag)
        version = header(text, 'version') or 'unstated'
        included.append(dict(kind='hyphenation', id=f'hyph-utf8/{stem}', tags=[tag] + extra, format='tex', data=data,
                             licence=licence, use=use, version=version, url=url, src=f'hyph-utf8 hyph-{stem}.tex'))
        decisions.append((f'hyph-utf8 hyph-{stem}.tex', use, licence, note))
    lo = sorted(e['path'] for e in tree(LO[0], LO[1]) if e['type'] == 'blob' and '/hyph_' in e['path'] and e['path'].endswith('.dic'))
    assert set(lo) == set(LIBREOFFICE) | set(LIBREOFFICE_EXCLUDED), sorted(set(lo) ^ (set(LIBREOFFICE) | set(LIBREOFFICE_EXCLUDED)))
    for path in lo:
        if path in LIBREOFFICE_EXCLUDED:
            decisions.append((f'LibreOffice {path}', 'excluded', '', LIBREOFFICE_EXCLUDED[path])); continue
        url = f'{RAW}{LO[0]}/{LO[1]}/{path}'
        data = get(url, CACHE / 'libreoffice' / path.replace('/', '__'))
        encoding = data.split(b'\n', 1)[0].strip().decode('ascii')
        assert re.fullmatch(r'UTF-8|ISO8859-\d+', encoding), (path, encoding)
        tags, licence, use, where = LIBREOFFICE[path]
        name = path.rsplit('/', 1)[1][5:-4]
        included.append(dict(kind='hyphenation', id=f'libreoffice/{name}', tags=tags, format='dic', data=data,
                             licence=licence, use=use, version=f'LibreOffice dictionaries {LO[1][:7]}', url=url, src=f'LibreOffice {path}'))
        decisions.append((f'LibreOffice {path}', use, licence, f'stated in {where}'))
    for stem, (tag, licence, note) in ICU_WORDS.items():
        data = (ROOT / 'test/segment' / f'{stem}.txt').read_bytes()
        url = f'{RAW}{ICU[0]}/{ICU[1]}/{ICU[2]}{stem}.txt'
        included.append(dict(kind='segmentation', id=f'icu/{stem}', tags=[tag], format='icu', data=data,
                             licence=licence, use='ship', version='ICU 76.1', url=url, src=f'ICU {stem}.txt'))
        decisions.append((f'ICU {stem}.txt', 'ship', licence, note))
    packs = json.loads((ROOT / 'release/font-packs.json').read_text())
    for name, p in packs['packs'].items():
        src = p['source']
        included.append(dict(kind='font', id=f'font/{name}', tags=[name], format=p['file'].rsplit('.', 1)[1].lower(), data=None,
                             bytes=src['bytes'], sha256=src['sha256'], licence='OFL-1.1', use='ship',
                             version=src['url'].split('/')[5][:7], url=src['url'], src=''))
        decisions.append((f'font pack {name} ({p["family"]})', 'ship', 'OFL-1.1', f'release/font-packs.json, licence {p["license"]}'))
    for r in [r for r in included if r['id'] in NOME_REFUSES]:
        decisions[[d[0] for d in decisions].index(r['src'])] = (r['src'], 'excluded', r['licence'], 'nome refuses it: ' + NOME_REFUSES[r['id']])
    keep = [r for r in included if r['id'] not in NOME_REFUSES]
    # Order is the lookup's tie-break: hyph-utf8 before LibreOffice, and
    # within each a dictionary that may ship before a fetch-only one.
    key = {'hyphenation': 0, 'font': 1, 'segmentation': 2}
    keep.sort(key=lambda r: (key[r['kind']], r['id'].startswith('libreoffice/'), r['use'] != 'ship'))
    for r in keep:
        if r['data'] is not None:
            r['bytes'] = len(r['data']); r['sha256'] = hashlib.sha256(r['data']).hexdigest()
    # B15's resource packs (release/packs.json), FIRST: a pack's dictionary
    # wins a tie for the tag it registers it for (`hyphenation-de` is de-1996
    # for `de`, the bundled German), and each is pinned by the digest of the
    # file tools/resource_packs.py writes from these rows.
    import resource_packs
    by_id = {r['id']: dict(r, tags=r['tags']) for r in keep}
    packs = []
    for name in resource_packs.definitions()['packs']:
        data = resource_packs.write(name, rows=by_id)
        packs.append(dict(resource_packs.row(name, data, by_id), data=None))
        decisions.append((f'resource pack {name}', 'ship', packs[-1]['licence'], 'release/packs.json: ship members only'))
    return packs + keep, decisions, [r for r in included if r['id'] in NOME_REFUSES]


def tsv(included):
    out = ['# nome resource catalogue v1 -- generated by tools/resources_catalogue.py from pinned upstream commits; do not edit.',
           f'# hyph-utf8 {HYPH[0]}@{HYPH[1]}, LibreOffice {LO[0]}@{LO[1]}, ICU {ICU[0]}@{ICU[1]}, font packs release/font-packs.json.',
           '# kind\tid\ttags\tformat\tbytes\tsha256\tlicence\tuse\tversion\turl']
    for r in included:
        clean = lambda s: re.sub(r'[\t\n]', ' ', str(s))
        out.append('\t'.join(clean(x) for x in [r['kind'], r['id'], ','.join(r['tags']), r['format'], r['bytes'], r['sha256'],
                                                 r['licence'], r['use'], r['version'], r['url']]))
    return '\n'.join(out) + '\n'


def note(included, decisions):
    n = {u: sum(1 for d in decisions if d[1] == u) for u in ['ship', 'fetch-only', 'excluded']}
    s = ['# The resource catalogue: licence decisions (B15)', '',
         'GENERATED by `tools/resources_catalogue.py`, with `release/resources.tsv`; edit the script\'s tables, not this file.', '',
         f'Sources: hyph-utf8 at [{HYPH[1][:7]}](https://github.com/{HYPH[0]}/tree/{HYPH[1]}), LibreOffice dictionaries at '
         f'[{LO[1][:7]}](https://github.com/{LO[0]}/tree/{LO[1]}), ICU\'s segmentation word lists at '
         f'[{ICU[1]}](https://github.com/{ICU[0]}/tree/{ICU[1]}/{ICU[2]}), the font packs of `release/font-packs.json` (D1354).', '',
         'Rules. A file is catalogued only when nome registers it (D1364 and B15\'s widening: `tex` from hyph-utf8, `dic` from',
         'LibreOffice in any encoding nome decodes) and its licence is stated in the pinned tree. The licence column is the upstream statement as an SPDX',
         'expression (`LicenseRef-` where SPDX has no identifier). `ship` means some option is permissive or file-level (MIT,',
         'BSD, FSFAP, Unlicense, LPPL, MPL), so a future nome package could carry the file; `fetch-only` means every option is',
         'copyleft (GPL, LGPL, CC BY-SA): nome never ships it, the CLI only fetches it into the user\'s cache from upstream.',
         'nome uses a dictionary to choose break points and never embeds it in a PDF.', '',
         f'Counts: {n["ship"]} ship, {n["fetch-only"]} fetch-only, {n["excluded"]} excluded upstream files.', '',
         '| Source | Decision | Licence | Why |', '| --- | --- | --- | --- |']
    for src, use, lic, why in decisions:
        s.append(f'| {src} | {use} | {lic or "—"} | {why.replace("|", "/") or "—"} |')
    return '\n'.join(s) + '\n'


def validate(nome, included):
    # Each catalogued dictionary must register in nome (render a one-word
    # page with it), and each one NOME_REFUSES names must still be refused.
    failures = []
    with tempfile.TemporaryDirectory(prefix='nome-catalogue-') as tmp:
        page = Path(tmp) / 'p.html'; page.write_text('<p>x</p>')
        for r in included:
            if r['kind'] == 'segmentation':
                f = Path(tmp) / 'w.txt'; f.write_bytes(r['data'])
                p = subprocess.run([nome, str(page), '-o', str(Path(tmp) / 'p.pdf'), '--offline', '--catalogue', str(OUT),
                                    '--segmentation', f'{r["tags"][0]}={f}'], capture_output=True, text=True)
                if p.returncode != 0: failures.append(f"{r['id']}: " + p.stderr.strip())
                continue
            if r['kind'] != 'hyphenation': continue
            f = Path(tmp) / f'd.{r["format"]}'; f.write_bytes(r['data'])
            for tag in r['tags']:
                p = subprocess.run([nome, str(page), '-o', str(Path(tmp) / 'p.pdf'), '--offline', '--catalogue', str(OUT),
                                    '--hyphenation', f'{tag}={f}:{r["format"]}'], capture_output=True, text=True)
                refused = p.returncode != 0
                if refused != (r['id'] in NOME_REFUSES):
                    failures.append(f"{r['id']} ({tag}): " + (p.stderr.strip() or 'registers, but NOME_REFUSES lists it'))
    if failures: sys.exit('FAIL\n' + '\n'.join(failures))


def main():
    a = argparse.ArgumentParser(description=__doc__.split('\n')[0])
    a.add_argument('--nome', help='a nome CLI binary to register every dictionary with')
    a.add_argument('--check', action='store_true')
    o = a.parse_args()
    included, decisions, refused = rows()
    if o.nome: validate(o.nome, included + refused)
    want = {OUT: tsv(included), NOTE: note(included, decisions)}
    if o.check:
        bad = [p for p, s in want.items() if not p.exists() or p.read_text() != s]
        if bad: sys.exit('FAIL stale: ' + ', '.join(str(p.relative_to(ROOT)) for p in bad))
        print(f'  ok   the catalogue is what the pinned sources say ({len(included)} rows)')
        return
    for p, s in want.items(): p.write_text(s)
    print(f'wrote {OUT.relative_to(ROOT)} ({len(included)} rows) and {NOTE.relative_to(ROOT)}')


if __name__ == '__main__':
    main()
