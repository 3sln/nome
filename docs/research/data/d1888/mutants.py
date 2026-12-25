# D1888/D1889 mutants: (name, file, old, new, gen-grep)
M = [
 ("M1-style-by-row", "kin/computed.kin", "  (cells-drop style 0)\n  (cells-push style (sv-cl-magic))", "  (cells-drop style 0)\n  (cells-push style (sv-pk-magic))", None),
 ("M2-sparse-by-node", "kin/substitute.kin", "          (ut-sparse-classify rows))))", "          (ut-sparse-head rows))))", None),
 ("M3-index-own-starts", "kin/computed.kin", "    (if (== (sv-by-class style) 1)\n      (return (sv-index-shared style index n)))", "    (if (== (sv-by-class style) 2)\n      (return (sv-index-shared style index n)))", None),
 ("M4-element-search", "kin/computed.kin", "      (let [^I32 mid (quot (+ lo hi) 2)]\n        (if (<= (sv-cl-start style mid) r)", "      (let [^I32 mid (quot (+ lo hi) 2)]\n        (if (< (sv-cl-start style mid) r)", None),
 ("M5-classify-ignores-length", "kin/usedtext.kin", "(!= (cells-at out (+ o 3)) (cells-at rows (+ r2 3)))", "(!= (cells-at out (+ o 3)) (cells-at out (+ o 3)))", None),
 ("M7-walk-skips-check", "kin/computed.kin", """                (if (> (sv-cl-start style (+ e 1)) r)
                  (return e))""", """                (if (>= (sv-cl-start style (+ e 1)) 0)
                  (return e))""", None),
 ("M8-run-find-one-short", "kin/computed.kin", """      (while (< r s1)
        (do (if (== (cells-at style c) prop)""", """      (while (< r (- s1 1))
        (do (if (== (cells-at style c) prop)""", None),
 ("M6-mask-first-row", "kin/computed.kin", "                  (while (< j k)\n                    (do (set m (bit-or m", "                  (while (< j 1)\n                    (do (set m (bit-or m", None),
]
import sys
name=sys.argv[1]
for n,f,o,nw,_ in M:
    if n==name:
        s=open(f).read()
        assert s.count(o)==1, (n, s.count(o))
        open(f,'w').write(s.replace(o,nw))
        print("applied",n,f)
