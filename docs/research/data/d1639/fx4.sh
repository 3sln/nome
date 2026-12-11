#!/bin/bash
# D1639/D1640 fixtures: B25 leftovers (4) (a) c1-c16 (breaks inside flex, grid and table items in
# multicol), table spanners sp1-sp4. The (65), (66) and (8) fixtures f10, f16, f19, m1-m12 are
# data/d1631/fx.sh; fx-rows.sh is the engine rows' fixtures.
S=/private/tmp/claude-501/-Users-raystubbs-Projects--3sln-nome/aa0e798a-4fbb-4cd5-a29e-fc749290701e/scratchpad/d1639
P='<!doctype html><style>@page{size:400px 200px;margin:0}body{margin:0;font:20px/1 monospace}</style>'
MC='<div style="columns:2;column-gap:0;column-fill:auto;height:150px">'
w(){ printf '%s%s\n' "$P" "$2" > $S/fx/$1.html; }
B='<div style="height:20px;background:blue"></div>'
w c1 "$MC<div style=\"display:flex;flex-direction:column\">$B<div style=\"break-before:column;height:20px;background:lime\"></div></div></div>"
w c2 "$MC<div style=\"display:flex\"><div style=\"width:100px\">$B<div style=\"break-before:column;height:20px;background:lime\"></div></div></div></div>"
w c3 "$MC<div style=\"display:grid\"><div>$B<div style=\"break-before:column;height:20px;background:lime\"></div></div></div></div>"
w c4 "$MC<div style=\"display:grid\">$B<div style=\"break-before:column;height:20px;background:lime\"></div></div></div>"
w c5 "$MC<div style=\"display:flex;flex-direction:column\"><div>$B<div style=\"break-before:column;height:20px;background:lime\"></div></div></div></div>"
w c6 "$MC<div style=\"display:grid\"><div>$B<div style=\"break-before:page;height:20px;background:lime\"></div></div></div></div>"
w c7 "$MC<div style=\"display:flex;flex-direction:column\">$B<div style=\"break-before:page;height:20px;background:lime\"></div></div></div>"
w c8 "$MC<table style=\"border-spacing:0\"><tr><td style=\"padding:0\">$B<div style=\"break-before:column;height:20px;width:50px;background:lime\"></div></td></tr></table></div>"
w c9 "$MC<table style=\"border-spacing:0\"><tr><td style=\"padding:0\">$B</td></tr><tr style=\"break-before:column\"><td style=\"padding:0\"><div style=\"height:20px;width:50px;background:lime\"></div></td></tr></table></div>"
w c10 "$MC<div style=\"display:flex\"><div style=\"width:100px\">$B<div style=\"break-before:page;height:20px;background:lime\"></div></div></div></div>"
w c11 "$MC<div style=\"display:flex;flex-wrap:wrap\"><div style=\"width:100%\">$B</div><div style=\"width:100%;break-before:column\"><div style=\"height:20px;background:lime\"></div></div></div></div>"
I5='<div style="height:50px;background:blue"></div><div style="height:50px;background:lime"></div><div style="height:50px;background:red"></div><div style="height:50px;background:yellow"></div><div style="height:50px;background:orange"></div>'
w c12 "<div style=\"columns:2;column-gap:0\"><div style=\"display:flex;flex-direction:column\">$I5</div></div>"
w c13 "$MC<div style=\"display:flex;flex-direction:column\">$I5</div></div>"
w c14 "<div style=\"columns:2;column-gap:0\"><div style=\"display:flex;flex-direction:column\">$B<div style=\"break-before:column;height:20px;background:lime\"></div></div></div>"
w c15 "$MC<div style=\"display:flex;flex-direction:column;height:300px\">$I5</div></div>"
w c16 "<div style=\"columns:2;column-gap:0;height:100px\"><div style=\"display:flex;flex-direction:column\">$I5</div></div>"
# (68): a column-fill:auto multicol's last page balanced (nt: the engine row B10 nested tracks; nt2: sized blocks, at main)
T='<table><colgroup><col style="width:25%"><col></colgroup><tr><td class=mark></td><td></td></tr></table>'
NS='<!doctype html><style>body{margin:0}@page{size:320px 70px;margin:0}@page:first{size:200px 70px}.cols{column-width:85px;column-gap:10px;column-fill:auto;padding:0 5%}table{width:100%;table-layout:fixed;border-spacing:0}td{height:50px;padding:0}.mark{background:red}</style>'
printf '%s\n' "$NS<section class=cols>$T$T$T</section>" > $S/fx/nt.html
D='<div style="height:50px;width:21px;background:red"></div>'
printf '%s\n' "$NS<section class=cols>$D$D$D</section>" > $S/fx/nt2.html
