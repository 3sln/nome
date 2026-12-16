#!/bin/bash
# D1771/D1772 probes (B31 grids `g*`, B32 wrapping columns `c*`, the grid
# definite-height class `gdef*`/`g2def` logged as B35): writes fx-*.html
# beside this script (fx-g2blk, fx-g2, fx-fits and fx-marginpast are
# data/d1754's). chrome.txt: each through local headless Chrome, main and the
# D1771-D1776 tree, per page colour boxes from data/d1746/boxes.py
# (`python3 -I ../d1746/boxes.py fx-NAME.html main=DRVDIR new=DRVDIR`).
S=$(cd "$(dirname "$0")" && pwd)
P='<!doctype html><style>@page{size:400px 200px;margin:0}body{margin:0}.b{background:blue}.g{background:lime}.r{background:red}.y{background:yellow}.k{background:black}.o{background:orange}</style>'
H='height:300px;overflow:hidden'
w() { printf '%s%s\n' "$P" "$2" > $S/fx-$1.html; }
# B31 grids
w g3 "<div style=\"display:grid\"><div class=b style=\"$H\"></div><div class=g style=\"$H\"></div><div class=r style=\"$H\"></div></div>"
w g2gap "<div style=\"display:grid;row-gap:20px\"><div class=b style=\"$H\"></div><div class=g style=\"$H\"></div></div>"
w g2col "<div style=\"display:grid;grid-template-columns:1fr 1fr\"><div class=b style=\"$H\"></div><div class=y style=\"height:50px\"></div><div class=g style=\"$H\"></div><div class=r style=\"$H\"></div></div>"
w g2tail "<div style=\"display:grid\"><div class=b style=\"$H\"></div><div class=g style=\"$H\"></div></div><div class=r style=\"height:50px\"></div>"
w g2pad "<div class=y style=\"display:grid;padding:10px 0;border-bottom:10px solid black\"><div class=b style=\"$H\"></div><div class=g style=\"$H\"></div></div>"
w g2short "<div style=\"display:grid\"><div class=b style=\"$H\"></div><div class=g style=\"height:150px;overflow:hidden\"></div></div>"
w g2tall "<div style=\"display:grid\"><div class=b style=\"$H\"></div><div class=g style=\"height:500px;overflow:hidden\"></div></div>"
w g2span "<div style=\"display:grid;grid-template-columns:1fr 1fr\"><div class=b style=\"$H;grid-column:span 2\"></div><div class=g style=\"$H;grid-row:span 2\"></div><div class=r style=\"height:100px;overflow:hidden\"></div><div class=o style=\"height:100px;overflow:hidden\"></div></div>"
w g2below "<div class=k style=\"height:50px\"></div><div style=\"display:grid\"><div class=b style=\"$H\"></div><div class=g style=\"$H\"></div></div>"
w g2nest "<div style=\"display:grid\"><div class=b style=\"$H\"></div><div style=\"display:grid\"><div class=g style=\"$H\"></div></div></div>"
w g2def "<div class=y style=\"display:grid;height:700px;grid-template-rows:300px 300px\"><div class=b style=\"$H\"></div><div class=g style=\"$H\"></div></div>"
# B32 wrapping columns
C='display:flex;flex-direction:column;flex-wrap:wrap'
w c1 "<div class=y style=\"$C;height:500px\"><div class=b style=\"height:150px;width:50px\"></div></div>"
w c2 "<div class=y style=\"$C;height:500px\"><div class=b style=\"height:100px;width:50px\"></div><div class=g style=\"height:80px;width:50px\"></div></div><div class=r style=\"height:20px\"></div>"
w c3 "<div class=y style=\"$C;height:500px;border:10px solid black\"><div class=b style=\"height:100px;width:50px\"></div></div>"
w c4 "<div class=y style=\"$C;height:350px;padding-bottom:20px\"><div class=b style=\"height:100px;width:50px\"></div></div>"
w c5 "<div class=y style=\"$C;height:500px\"><div class=b style=\"height:120px;width:50px\"></div><div class=g style=\"height:120px;width:50px\"></div></div>"
w c6 "<div class=k style=\"height:50px\"></div><div class=y style=\"$C;height:500px\"><div class=b style=\"height:100px;width:50px\"></div></div>"
w c7 "<div class=y style=\"$C;height:500px\"><div class=b style=\"height:150px;width:50px\"></div><div class=g style=\"height:150px;width:50px\"></div><div class=r style=\"height:150px;width:50px\"></div></div>"
w c8 "<div class=y style=\"$C;height:500px;justify-content:flex-end\"><div class=b style=\"height:100px;width:50px\"></div></div>"
w c9 "<div style=\"display:flex;flex-direction:column\"><div class=y style=\"$C;height:500px\"><div class=b style=\"height:100px;width:50px\"></div></div></div>"
w c10 "<div class=y style=\"$C;height:500px\"><div class=b style=\"flex:1;width:50px;min-height:50px\"></div></div>"
w gdef1 "<div class=y style=\"display:grid;height:500px\"><div class=b style=\"height:100px\"></div></div>"
w gdef2 "<div class=y style=\"display:grid;height:700px;grid-template-rows:300px\"><div class=b style=\"$H\"></div></div>"
w gdef3 "<div class=y style=\"display:grid;height:700px;grid-template-rows:300px 300px\"><div class=b style=\"height:300px\"></div><div class=g style=\"height:300px\"></div></div>"
w bdef "<div class=y style=\"height:700px\"><div class=b style=\"$H\"></div><div class=g style=\"$H\"></div></div>"
w gdef4 "<div class=y style=\"display:grid;height:700px;grid-template-rows:300px 250px\"><div class=b style=\"height:300px\"></div><div class=g style=\"height:250px\"></div></div>"
w gdef5 "<div class=y style=\"display:grid;height:700px;grid-template-rows:300px 300px\"><div class=b style=\"$H\"></div><div class=g style=\"height:250px;overflow:hidden\"></div></div>"
w gdef6 "<div class=y style=\"display:grid;height:700px;grid-template-rows:300px 300px\"><div class=b style=\"$H\"></div></div>"
