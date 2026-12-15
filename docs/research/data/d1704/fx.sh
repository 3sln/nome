#!/bin/bash
# D1704 probes: B25 leftovers (74) a row item's margin-bottom where it breaks.
S=/private/tmp/claude-501/-Users-raystubbs-Projects--3sln-nome/aa0e798a-4fbb-4cd5-a29e-fc749290701e/scratchpad/d1704
P='<!doctype html><style>@font-face{font-family:Ahem;src:url(fonts/Ahem.ttf)}@page{size:400px 200px;margin:0}body{margin:0;font:20px/1 Ahem;color:transparent}</style>'
MC='<div style="columns:2;column-gap:0;column-fill:auto;height:150px">'
w(){ printf '%s%s\n' "$P" "$2" > $S/fx/$1.html; }
X5='X<br>X<br>X<br>X<br>X'
BL='<div style="height:20px;background:blue"></div>'
H='<div style="height:150px"></div>'
# D1696's
w a26 "<div style=\"display:flex\"><div style=\"width:100px;margin-top:150px;margin-bottom:30px;height:200px;background:lime\">$X5</div></div>$BL"
w a38 "<div style=\"display:grid\"><div style=\"margin-top:150px;margin-bottom:30px;height:200px;background:lime\">$X5</div></div>$BL"
w a39 "<div style=\"display:flex\"><div style=\"width:100px;margin-top:150px;margin-bottom:30px;height:200px;background:lime\"></div></div>$BL"
# no margin-top: the item starts after a block
w m1 "$H<div style=\"display:flex\"><div style=\"width:100px;margin-bottom:30px;height:200px;background:lime\">$X5</div></div>$BL"
w m2 "$H<div style=\"display:grid\"><div style=\"margin-bottom:30px;height:200px;background:lime\">$X5</div></div>$BL"
w m3 "$H<div style=\"display:flex\"><div style=\"width:100px;margin-bottom:30px;height:200px;background:lime\"></div></div>$BL"
w m4 "$H<div style=\"display:grid\"><div style=\"margin-bottom:30px;height:200px;background:lime\"></div></div>$BL"
# auto height item (content breaks)
w m5 "$H<div style=\"display:flex\"><div style=\"width:100px;margin-bottom:30px;background:lime\">$X5</div></div>$BL"
w m6 "$H<div style=\"display:grid\"><div style=\"margin-bottom:30px;background:lime\">$X5</div></div>$BL"
# two items: the other shorter
w m7 "$H<div style=\"display:flex;align-items:flex-start\"><div style=\"width:100px;margin-bottom:30px;height:200px;background:lime\">$X5</div><div style=\"width:100px;height:100px;background:red\"></div></div>$BL"
w m8 "$H<div style=\"display:grid;grid-template-columns:100px 100px;align-items:start\"><div style=\"margin-bottom:30px;height:200px;background:lime\">$X5</div><div style=\"height:100px;background:red\"></div></div>$BL"
# wrapping flex row
w m9 "$H<div style=\"display:flex;flex-wrap:wrap\"><div style=\"width:100px;margin-bottom:30px;height:200px;background:lime\">$X5</div></div>$BL"
# multicol
w m10 "$MC<div style=\"height:100px\"></div><div style=\"display:flex\"><div style=\"width:100px;margin-bottom:30px;height:200px;background:lime\">$X5</div></div>$BL</div>"
w m11 "$MC<div style=\"height:100px\"></div><div style=\"display:grid\"><div style=\"margin-bottom:30px;height:200px;background:lime\">$X5</div></div>$BL</div>"
# item that fits; margin past the room
w m12 "$H<div style=\"display:flex\"><div style=\"width:100px;margin-bottom:30px;height:40px;background:lime\"></div></div>$BL"
w m13 "$H<div style=\"display:grid\"><div style=\"margin-bottom:30px;height:40px;background:lime\"></div></div>$BL"
# item breaks, margin bigger than the rest
w m14 "$H<div style=\"display:flex\"><div style=\"width:100px;margin-bottom:80px;height:100px;background:lime\">$X5</div></div>$BL"
w m15 "$H<div style=\"display:grid\"><div style=\"margin-bottom:80px;height:100px;background:lime\">$X5</div></div>$BL"
# block controls
w m16 "$H<div style=\"margin-bottom:30px;height:200px;background:lime\">$X5</div>$BL"
w m17 "$H<div style=\"display:flex;flex-direction:column\"><div style=\"margin-bottom:30px;height:200px;background:lime\">$X5</div></div>$BL"
# padding-bottom in container
w m18 "$H<div style=\"display:flex;padding-bottom:30px;background:red\"><div style=\"width:100px;height:200px;background:lime\">$X5</div></div>$BL"
# grid with row gap and 2 rows
w m19 "$H<div style=\"display:grid;row-gap:10px\"><div style=\"margin-bottom:30px;height:200px;background:lime\">$X5</div><div style=\"height:20px;background:red\"></div></div>$BL"
# block/padding controls
w m20 "$H<div style=\"margin-bottom:30px;height:40px;background:lime\"></div>$BL"
w m21 "$H<div style=\"padding-bottom:30px;background:red\"><div style=\"height:200px;background:lime\">$X5</div></div>$BL"
w m22 "$MC<div style=\"height:100px\"></div><div style=\"display:flex\"><div style=\"width:100px;margin-bottom:30px;height:150px;background:lime\">$X5</div></div>$BL</div>"
w m23 "$MC<div style=\"height:100px\"></div><div style=\"display:grid\"><div style=\"margin-bottom:30px;height:150px;background:lime\">$X5</div></div>$BL</div>"
w m24 "$H<div style=\"display:grid;grid-template-columns:100px 100px\"><div style=\"margin-bottom:30px;height:200px;background:lime\">$X5</div><div style=\"height:200px;background:red\">$X5</div></div>$BL"
w m25 "$H<div style=\"display:flex\"><div style=\"width:100px;margin-bottom:30px;height:200px;background:lime\">$X5</div><div style=\"width:100px;height:200px;background:red\">$X5</div></div>$BL"
w m13b "$H<div style=\"display:grid;background:red\"><div style=\"margin-bottom:30px;height:40px;background:lime\"></div></div>$BL"
w m12b "$H<div style=\"display:flex;background:red\"><div style=\"width:100px;margin-bottom:30px;height:40px;background:lime\"></div></div>$BL"
w m20b "$H<div style=\"background:red\"><div style=\"margin-bottom:30px;height:40px;background:lime\"></div></div>$BL"
w m20c "$H<div style=\"background:red;display:flow-root\"><div style=\"margin-bottom:30px;height:40px;background:lime\"></div></div>$BL"
w m26 "<div style=\"height:50px\"></div><div style=\"display:flex;flex-wrap:wrap\"><div style=\"width:100%;height:100px\"></div><div style=\"width:100px;margin-bottom:30px;height:200px;background:lime\">$X5</div></div>$BL"
w m27 "<div style=\"height:50px\"></div><div style=\"display:flex;flex-wrap:wrap\"><div style=\"width:100%;height:100px\"></div><div style=\"width:100px;margin-bottom:30px;height:200px;background:lime\"></div></div>$BL"
# (4)(b): page groups a table row starts; the first page's side from a grid item
PG='<!doctype html><style>@font-face{font-family:Ahem;src:url(fonts/Ahem.ttf)}@page{size:400px 200px;margin:0}@page wide{background:yellow}@page wide:nth(2){background:orange}body{margin:0;font:20px/1 Ahem;color:transparent}</style>'
wg(){ printf '%s%s\n' "$PG" "$2" > $S/fx/$1.html; }
BW='<div style="height:20px;width:100px;background:blue"></div>'
TD='<td style="padding:0">'
wg t0 "$BW<div style=\"page:wide;break-before:page\">$BW<div style=\"break-before:page\">$BW</div></div>"
wg t1 "$BW<table style=\"border-spacing:0\"><tr style=\"page:wide;break-before:page\">$TD$BW<div style=\"break-before:page\">$BW</div></td></tr></table>"
wg t2 "$BW<table style=\"border-spacing:0\"><tr style=\"page:wide;break-before:page\">$TD$BW</td></tr><tr>$TD<div style=\"break-before:page\">$BW</div></td></tr></table>"
wg t3 "$BW<table style=\"border-spacing:0\"><tbody style=\"page:wide;break-before:page\"><tr>$TD$BW<div style=\"break-before:page\">$BW</div></td></tr></tbody></table>"
wg t4 "$BW<table style=\"border-spacing:0\"><tr>$TD$BW</td></tr><tr style=\"page:wide;break-before:page\">$TD$BW<div style=\"break-before:page\">$BW</div></td></tr></table>"
wg t5 "$BW<table style=\"border-spacing:0\"><tr style=\"page:wide;break-before:page\">$TD<div style=\"height:300px;width:100px;background:blue\"></div></td></tr></table>"
wg t6 "$BW<div style=\"page:wide;break-before:page\"><div style=\"height:300px;width:100px;background:blue\"></div></div>"
PS='<!doctype html><style>@font-face{font-family:Ahem;src:url(fonts/Ahem.ttf)}@page{size:400px 200px;margin:0}@page :left{background:yellow;margin-left:50px}@page :right{background:orange}body{margin:0;font:20px/1 Ahem;color:transparent}</style>'
ws(){ printf '%s%s\n' "$PS" "$2" > $S/fx/$1.html; }
ws s0 "<div style=\"break-before:left\">$BW<div style=\"break-before:page\">$BW</div></div>"
ws s1 "<div style=\"display:grid\"><div style=\"break-before:left\">$BW<div style=\"break-before:page\">$BW</div></div></div>"
ws s2 "<div style=\"display:flex\"><div style=\"break-before:left\">$BW<div style=\"break-before:page\">$BW</div></div></div>"
ws s3 "<table style=\"border-spacing:0\"><tr style=\"break-before:left\">$TD$BW<div style=\"break-before:page\">$BW</div></td></tr></table>"
ws s4 "<div style=\"display:grid;grid-template-columns:100px 100px\"><div>$BW</div><div style=\"break-before:left\">$BW</div></div><div style=\"break-before:page\">$BW</div>"
ws s5 "<div style=\"display:flex;flex-direction:column\"><div style=\"break-before:left\">$BW</div></div><div style=\"break-before:page\">$BW</div>"
ws s6 "<div style=\"display:grid\"><div style=\"break-before:right\">$BW<div style=\"break-before:page\">$BW</div></div></div>"
