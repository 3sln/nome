"""chrome.py <repo> <outdir> <input>...: print each input with headless Chrome
and list its fonts (pdffonts names) beside nome's before/after families."""
import json, os, subprocess, sys
repo, out = sys.argv[1], sys.argv[2]
os.makedirs(out, exist_ok=True)
CHROME = "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome"
cls = {r["input"]: r for r in json.load(open(os.path.join(os.path.dirname(os.path.abspath(__file__)), "classify.json")))}
res = []
for rel in sys.argv[3:]:
    src = rel if rel.startswith("/") else os.path.join(repo, rel)
    pdf = os.path.join(out, os.path.basename(rel) + ".pdf")
    subprocess.run([CHROME, "--headless=new", "--disable-gpu", "--no-pdf-header-footer", "--allow-file-access-from-files",
                    "--disable-features=MacAppCodeSignClone", "--print-to-pdf=" + pdf, "file://" + src],
                   capture_output=True, timeout=120)
    f = subprocess.run(["pdffonts", pdf], capture_output=True, text=True).stdout.splitlines()[2:]
    names = sorted({l.split()[0].split("+")[-1] for l in f})
    c = cls.get(rel, {})
    row = {"input": rel, "chrome": names, "nome_before": sorted(set(c.get("before", []))),
           "nome_after": sorted(set(c.get("after", []))), "synthetic_before": c.get("synthetic_before")}
    res.append(row)
    print(json.dumps(row))
json.dump(res, open(os.path.join(out, "chrome.json"), "w"), indent=1)
