"""Compare break positions with a direct overlay of the original patterns."""
from pathlib import Path
import re
import sys


def tex_dictionary(path):
    source = re.sub(r"%[^\n]*", "", path.read_text(encoding="utf-8"))
    patterns = re.search(r"\\patterns\s*\{([^}]*)\}", source)[1].split()
    block = re.search(r"\\hyphenation\s*\{([^}]*)\}", source)
    exceptions = {}
    for entry in block[1].split() if block else ():
        syllables = entry.split("-")
        exceptions["".join(syllables)] = [
            len("".join(syllables[:i])) for i in range(1, len(syllables))
        ]
    return patterns, exceptions


def libreoffice_dictionary(path):
    """A libhyphen dictionary's patterns, with non-standard ones as written.

    Presentation-form ligature patterns are left out, as the engine's
    generator leaves them out (test/hyphen/README.md)."""
    lines = path.read_text(encoding="utf-8").splitlines()[1:]
    headers = ("%", "#", "LEFTHYPHENMIN", "RIGHTHYPHENMIN",
               "COMPOUNDLEFTHYPHENMIN", "COMPOUNDRIGHTHYPHENMIN", "NEXTLEVEL")
    return [p for line in lines if (p := line.strip()) and not p.startswith(headers)
            and not any(0xFB00 <= ord(c) <= 0xFB06 for c in p)]


def pattern_overlays(patterns):
    """Letters, {gap: score} and {gap: letters added before the hyphen}.

    README.nonstandard: `pat1tern/change,start,cut` replaces letters
    start..start+cut-1 (1-based, a leading dot not counted) with `change`,
    whose `=` is the break, where the pattern wins an odd point inside
    that region. Only changes that keep the text after the break and add
    letters before it are read as inserts."""
    for pattern in patterns:
        change = None
        if "/" in pattern:
            pattern, change = pattern.split("/", 1)
        letters, scores = [], {}
        for c in pattern:
            if c in "0123456789":
                scores[len(letters)] = int(c)
            else:
                letters.append(c)
        inserts = {}
        if change:
            text, start, cut = [f.strip() for f in change.split(",")][:3]
            before, after = text.split("=")
            first = int(start) - 1 + (1 if pattern.startswith(".") else 0)
            region = "".join(letters)[first:first + int(cut)]
            for gap, score in scores.items():
                if score % 2 and first <= gap <= first + int(cut):
                    head, tail = region[:gap - first], region[gap - first:]
                    if after == tail and before.startswith(head) and len(before) > len(head):
                        inserts[gap] = before[len(head):]
        yield "".join(letters), scores, inserts


def breaks(word, overlays, exceptions, left, right, turkic=False):
    if turkic:
        # SpecialCasing.txt's `tr` rows: dotless I, dotted capital I.
        word = word.replace("I", "\u0131").replace("\u0130", "i")
    word = word.lower()
    added = {}
    if word in exceptions:
        positions = exceptions[word]
    else:
        text = "." + word + "."
        weights = [0] * (len(text) + 1)
        for pattern, scores, inserts in overlays:
            match = text.find(pattern)
            while match >= 0:
                for i, score in scores.items():
                    at = match + i
                    if score > weights[at]:
                        weights[at] = score
                        added.pop(at, None)
                    if score == weights[at] and i in inserts:
                        added[at] = inserts[i]
                match = text.find(pattern, match + 1)
        positions = [i - 1 for i, score in enumerate(weights) if score % 2]
    return ",".join(str(i) + ("+" + added[i + 1] if i + 1 in added else "")
                    for i in positions if left <= i <= len(word) - right)


def main(root):
    english = root / "hyph_en_US.dic"
    headers = ("#", "%", "LEFTHYPHENMIN", "RIGHTHYPHENMIN",
               "COMPOUNDLEFTHYPHENMIN", "COMPOUNDRIGHTHYPHENMIN", "NEXTLEVEL")
    patterns = [p for line in english.read_text(encoding="utf-8").splitlines()[1:]
                if (p := line.strip()) and not p.startswith(headers)]
    overlays = list(pattern_overlays(patterns))
    try:
        import pyphen
    except ImportError:
        pyphen = None
    reference = pyphen.Pyphen(filename=english, left=2, right=3) if pyphen else None
    for line in (root / "words.txt").read_text(encoding="utf-8").splitlines():
        if (word := line.strip()) and not word.startswith("#"):
            if reference:
                expected = ",".join(str(i) for i in reference.positions(word)
                                    if 2 <= i <= len(word) - 3)
            else:
                expected = breaks(word, overlays, {}, 2, 3)
            print(0, 2, 3, word, expected)
    tex = root / "tex"
    for dictionary, line in enumerate((tex / "words.txt").read_text().splitlines(), 1):
        lang, *words = line.split()
        tag = "de-1996" if lang == "de" else lang
        if lang == "hu":
            patterns, exceptions = libreoffice_dictionary(
                root / "libreoffice" / "hyph_hu_HU.dic"), {}
        else:
            patterns, exceptions = tex_dictionary(tex / f"hyph-{tag}.tex")
        overlays = list(pattern_overlays(patterns))
        right = 3 if lang == "pt" else 2
        for word in words:
            print(dictionary, 2, right, word,
                  breaks(word, overlays, exceptions, 2, right, lang == "tr"))


if __name__ == "__main__":
    main(Path(sys.argv[1]))
