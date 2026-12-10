"""classify.py <inventory-pdfs dir> <repo> <out.json>: per changed input, the
fonts before and after (by program fingerprint), page counts, per-page text,
and a kind."""
import json, os, re, subprocess, sys
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import fontsof

root, repo, out = sys.argv[1], sys.argv[2], sys.argv[3]


def pages(p):
    o = subprocess.run(["pdfinfo", p], capture_output=True, text=True).stdout
    m = re.search(r"Pages:\s+(\d+)", o)
    return int(m.group(1)) if m else -1


def text(p):
    o = subprocess.run(["pdftotext", "-layout", p, "-"], capture_output=True, text=True).stdout
    return [re.sub(r"\s+", " ", pg).strip() for pg in o.split("\f")]


def words(p):
    o = subprocess.run(["pdftotext", p, "-"], capture_output=True, text=True).stdout
    return o.split()


def fam(name):
    return re.sub(r"-(Regular|Bold|Italic|BoldItalic)$", "", name)


rows = []
for dp, _, fs in os.walk(os.path.join(root, "before")):
    for f in fs:
        b = os.path.join(dp, f)
        rel = os.path.relpath(b, os.path.join(root, "before"))
        a = os.path.join(root, "after", rel)
        if not os.path.exists(a):
            continue
        fb, fa = fontsof.fonts(b), fontsof.fonts(a)
        nb, na = [n for _, n in fb], [n for _, n in fa]
        # synthetic: one program under several BaseFonts
        synth_b = sorted({n for n in nb if nb.count(n) > 1})
        synth_a = sorted({n for n in na if na.count(n) > 1})
        bundled = lambda n: any(n.startswith(k) for k in ("Tinos", "Arimo", "Cousine", "STIX", "NotoSansSymbols"))
        author_b = sorted({n for n in nb if not bundled(n)})
        author_a = sorted({n for n in na if not bundled(n)})
        pb, pa = pages(b), pages(a)
        wb, wa = words(b), words(a)
        kind = []
        if author_a != author_b or (author_b and nb.count(author_b[0]) != na.count(author_b[0])):
            kind.append("author-face-use")
        if set(na) - set(nb) & {"Tinos-Bold", "Tinos-Italic", "Tinos-BoldItalic"} or (synth_b and not synth_a):
            kind.append("real-bold-italic")
        if "Tinos-Regular" in set(na) - set(nb):
            kind.append("tinos-regular-new")
        if not kind:
            kind.append("other")
        rows.append({"input": rel[:-4], "before": nb, "after": na, "synthetic_before": synth_b,
                     "synthetic_after": synth_a, "pages": [pb, pa], "words_same": wb == wa,
                     "kind": kind})
rows.sort(key=lambda r: r["input"])
json.dump(rows, open(out, "w"), indent=1)
from collections import Counter
print(len(rows), "inputs")
print(Counter("+".join(r["kind"]) for r in rows))
print("page count changed:", [r["input"] for r in rows if r["pages"][0] != r["pages"][1]])
print("text changed:", [r["input"] for r in rows if not r["words_same"]])
