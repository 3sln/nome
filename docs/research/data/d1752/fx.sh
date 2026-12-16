#!/bin/bash
# D1752/D1753 probes (B25 leftovers (79): a float a fresh page holds breaks;
# its rest bands the next page's lines). Writes fx/*.html beside this script;
# compare with data/d1746's boxes.py (fixture label=driverdir ...) and cmp.py.
# The (79) fixtures p9, q1-q14 are data/d1746/fx.sh's and data/d1730/fx.sh's.
S=$(cd "$(dirname "$0")" && pwd)
mkdir -p $S/fx
P='<!doctype html><style>@font-face{font-family:Ahem;src:url(fonts/Ahem.ttf)}@page{size:400px 400px;margin:0}body{margin:0;font:20px/1 Ahem;color:transparent}span{display:inline-block}</style>'
L='<span style="width:300px;height:20px;vertical-align:top;background:blue"></span>'
# t1: five 300px lines beside an 80px float at 340px: its 20px rest bands page two's first line
printf '%s%s\n' "$P" "<div style=\"height:340px\"></div><div style=\"float:left;width:100px;height:80px;background:black\"></div><div style=\"orphans:1;widows:1\">$L$L$L$L$L</div>" > $S/fx/t1.html
# t2: a float whose only break leaves one line (orphans 2) moves whole
printf '%s%s\n' "$P" "<div style=\"height:340px\"></div><div style=\"float:left;width:40px;line-height:40px;background:black\">X<br>X</div><div style=\"height:20px;background:blue\"></div>" > $S/fx/t2.html
# t3: a formatting context's root ends after its float's rest and its end padding
printf '%s%s\n' "$P" "<div style=\"display:flow-root;padding-bottom:5px;background:blue\"><div style=\"margin-bottom:20px;height:330px\"></div><div style=\"float:left;width:10px;height:80px;background:black\"></div></div><div style=\"height:20px;background:lime\"></div>" > $S/fx/t3.html
# c1: the engine row "D1433 capped column: an item crossing the cap is measured to it"
printf '%s\n' '<!doctype html><style>@page{size:400px 200px;margin:0}body{margin:0}.b{background:blue}.r{background:red}.g{background:lime}</style><div style="display:flex;flex-direction:column"><div class=b style="height:100px"></div><div><div class=g style="float:right;width:50px;height:150px"></div><div class=r style="height:80px"></div><div class=r style="height:80px"></div></div><div class=g style="height:20px"></div></div>' > $S/fx/c1.html
