"""fontsof.py <pdf>...: per PDF, the PostScript-ish identity of each embedded
font program -- the sfnt `name` id 6 (or 4/1) if kept, else a digest of its
`head`/`hhea` metrics -- with the BaseFont it is under."""
import re, subprocess, sys, zlib, struct, hashlib, tempfile, os


def objects(pdf):
    with tempfile.TemporaryDirectory() as t:
        q = os.path.join(t, "q.pdf")
        subprocess.run(["qpdf", "--qdf", "--object-streams=disable", "--stream-data=uncompress", pdf, q],
                       capture_output=True)
        data = open(q, "rb").read()
    objs = {}
    for m in re.finditer(rb"\n(\d+) 0 obj\n(.*?)\nendobj", data, re.S):
        objs[int(m.group(1))] = m.group(2)
    return objs


def stream(body):
    m = re.search(rb"stream\r?\n(.*)\r?\nendstream", body, re.S)
    return m.group(1) if m else b""


def sfnt_name(f):
    try:
        n = struct.unpack(">H", f[4:6])[0]
        for t in range(n):
            tag, _, off, ln = struct.unpack(">4sIII", f[12 + 16 * t:28 + 16 * t])
            if tag == b"name":
                cnt, store = struct.unpack(">HH", f[off + 2:off + 6])
                best = {}
                for j in range(cnt):
                    pid, eid, lid, nid, l, o = struct.unpack(">6H", f[off + 6 + 12 * j:off + 18 + 12 * j])
                    raw = f[off + store + o:off + store + o + l]
                    s = raw.decode("utf-16-be", "replace") if pid in (0, 3) else raw.decode("latin-1")
                    best.setdefault(nid, s)
                return best.get(6) or best.get(4) or best.get(1)
            if tag == b"head":
                pass
    except Exception:
        return None
    return None


def fingerprint(f):
    try:
        n = struct.unpack(">H", f[4:6])[0]
        tabs = {}
        for t in range(n):
            tag, _, off, ln = struct.unpack(">4sIII", f[12 + 16 * t:28 + 16 * t])
            tabs[tag] = (off, ln)
        ho = tabs[b"head"][0]
        created, modified = struct.unpack(">qq", f[ho + 20:ho + 36])
        mac = struct.unpack(">H", f[ho + 44:ho + 46])[0]
        w = 0
        if b"OS/2" in tabs:
            w = struct.unpack(">H", f[tabs[b"OS/2"][0] + 4:tabs[b"OS/2"][0] + 6])[0]
        return (created, mac)
    except Exception:
        return None


KNOWN = {}
FONTDIR = os.path.join(os.path.dirname(os.path.abspath(__file__)), "..", "..", "..", "..", "host", "go", "resources", "fonts")
for fn in os.listdir(FONTDIR):
    KNOWN[fingerprint(open(os.path.join(FONTDIR, fn), "rb").read())] = fn[:-4]


def fonts(pdf):
    objs = objects(pdf)
    out = []
    for num, body in objs.items():
        if b"/FontFile2" in body or b"/FontFile3" in body:
            m = re.search(rb"/FontName /(\S+)", body)
            ff = re.search(rb"/FontFile[23] (\d+) 0 R", body)
            prog = stream(objs.get(int(ff.group(1)), b"")) if ff else b""
            fp = fingerprint(prog) if prog else None
            name = KNOWN.get(fp) or sfnt_name(prog) or ("other:%s" % (fp,))
            out.append((m.group(1).decode().split("+")[-1] if m else "?", name))
    return sorted(out)


if __name__ == "__main__":
    for p in sys.argv[1:]:
        print(p, fonts(p))
