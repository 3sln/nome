#!/bin/bash
# D1648/D1649 fixtures: B25 leftovers (68), a column-fill:auto multicol's last page; (67)'s minimum cells.
S=/private/tmp/claude-501/-Users-raystubbs-Projects--3sln-nome/aa0e798a-4fbb-4cd5-a29e-fc749290701e/scratchpad/d1648
T='<table><colgroup><col style="width:25%"><col></colgroup><tr><td class=mark></td><td></td></tr></table>'
NS='<!doctype html><style>body{margin:0}@page{size:320px 70px;margin:0}@page:first{size:200px 70px}.cols{column-width:85px;column-gap:10px;column-fill:auto;padding:0 5%}table{width:100%;table-layout:fixed;border-spacing:0}td{height:50px;padding:0}.mark{background:red}</style>'
printf '%s\n' "$NS<section class=cols>$T$T$T</section>" > $S/fx/nt.html
D='<div style="height:50px;width:21px;background:red"></div>'
printf '%s\n' "$NS<section class=cols>$D$D$D</section>" > $S/fx/nt2.html
P='<!doctype html><style>body{margin:0}@page{size:300px 100px;margin:0}</style>'
B='<div style="height:60px;background:blue"></div>'
L='<div style="height:60px;background:lime"></div>'
MA='<div style="columns:3;column-gap:0;column-fill:auto">'
MB='<div style="columns:3;column-gap:0">'
# n1: auto, 360px of blocks over 300px a page: page 2 holds 60px -> first column (Chrome)
printf '%s\n' "$P$MA$B$B$B$B$B$L</div>" > $S/fx/n1.html
# n2: the same balanced (control): page 2 balanced
printf '%s\n' "$P$MB$B$B$B$B$B$L</div>" > $S/fx/n2.html
# n3: auto, the rest after a block on page 2 (attop 0)
printf '%s\n' "$P<div style=\"height:20px\"></div>$MA$B$B$B$B$B$L$L</div>" > $S/fx/n3.html
# n4: auto with a height of its own past the page
printf '%s\n' "$P$MA<div style=\"height:350px\"></div>$L</div>" > $S/fx/n4.html
# n5: auto, content after the multicol on page 2
printf '%s\n' "$P$MA$B$B$B$B$B$L</div><div style=\"height:10px;background:red\"></div>" > $S/fx/n5.html
# n6: auto, unpaginated-short (one page): continuous rule, balanced (control)
printf '%s\n' "$P$MA$B$L</div>" > $S/fx/n6.html
H='<!doctype html><style>@font-face{font-family:Ahem;src:url(fonts/Ahem.ttf)}@page{size:400px 400px;margin:0}body{margin:0;font:20px/1 Ahem;color:transparent}span{display:inline-block}</style>'
printf '%s%s\n' "$H" '<table style="border-spacing:0"><tr><td style="padding:5px;height:5px;background:red"><div style="height:30px"></div></td></tr><tr><td style="padding:0;background:blue">X</td></tr></table>' > $S/fx/a15.html
printf '%s%s\n' "$H" '<table style="border-spacing:0"><tr><td style="padding:0;height:5px;background:red">X<br>X</td><td rowspan=2 style="padding:0;background:lime">X</td></tr><tr><td style="padding:0;background:blue">X</td></tr></table>' > $S/fx/a16.html
printf '%s%s\n' "$H" '<table style="border-spacing:0"><tr><td style="padding:0;height:5px;background:red">X</td></tr><tr><td style="padding:0;background:blue">X</td></tr></table>' > $S/fx/a13.html
printf '%s%s\n' "$H" '<table style="border-spacing:0"><tr><td style="padding:0;height:5px;background:red;color:black">X</td></tr><tr><td style="padding:0;background:blue">X</td></tr></table>' > $S/fx/a14.html
