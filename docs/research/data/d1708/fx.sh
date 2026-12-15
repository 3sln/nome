#!/bin/bash
# D1708 probes: B25 leftovers (75) a flex row's own padding-bottom, (76) a flow-root's child margin, (4)(b) the first page's side from a grid item.
S=$(cd "$(dirname "$0")" && pwd)
mkdir -p $S/fx
P='<!doctype html><style>@font-face{font-family:Ahem;src:url(fonts/Ahem.ttf)}@page{size:400px 200px;margin:0}body{margin:0;font:20px/1 Ahem;color:transparent}</style>'
w(){ printf '%s%s\n' "$P" "$2" > $S/fx/$1.html; }
X5='X<br>X<br>X<br>X<br>X'
BL='<div style="height:20px;background:blue"></div>'
H='<div style="height:150px"></div>'
MC='<div style="columns:2;column-gap:0;column-fill:auto;height:150px">'
# (75) a row container's own end padding/border
w p1 "$H<div style=\"display:flex;padding-bottom:30px;background:red\"><div style=\"width:100px;height:200px;background:lime\">$X5</div></div>$BL"
w p2 "$H<div style=\"display:flex;border-bottom:30px solid red\"><div style=\"width:100px;height:200px;background:lime\">$X5</div></div>$BL"
w p3 "$H<div style=\"display:grid;padding-bottom:30px;background:red\"><div style=\"height:200px;background:lime\">$X5</div></div>$BL"
w p4 "$H<div style=\"display:flex;flex-wrap:wrap;padding-bottom:30px;background:red\"><div style=\"width:100px;height:200px;background:lime\">$X5</div></div>$BL"
w p5 "$H<div style=\"display:flex;padding-bottom:30px;background:red\"><div style=\"width:100px;background:lime\">$X5</div></div>$BL"
w p6 "$H<div style=\"display:flex;padding-bottom:30px;background:red\"><div style=\"width:100px;height:200px;background:lime\"></div></div>$BL"
w p7 "$H<div style=\"display:flex;padding-bottom:30px;margin-bottom:20px;background:red\"><div style=\"width:100px;height:200px;background:lime\">$X5</div></div>$BL"
w p8 "$H<div style=\"display:flex;padding-bottom:30px;background:red\"><div style=\"width:100px;height:40px;background:lime\"></div></div>$BL"
w p9 "$H<div style=\"display:flex;padding-bottom:30px;background:red\"><div style=\"width:100px;height:450px;background:lime\"></div></div>$BL"
w p10 "$MC<div style=\"height:100px\"></div><div style=\"display:flex;padding-bottom:30px;background:red\"><div style=\"width:100px;height:100px;background:lime\">$X5</div></div>$BL</div>"
w p11 "$H<div style=\"display:grid;grid-template-columns:100px 100px;padding-bottom:30px;background:red\"><div style=\"height:200px;background:lime\">$X5</div><div style=\"height:100px;background:blue\"></div></div>$BL"
w p12 "$H<div style=\"padding-bottom:30px;background:red\"><div style=\"display:flex\"><div style=\"width:100px;height:200px;background:lime\">$X5</div></div></div>$BL"
w p13 "$H<div style=\"display:flex;padding-top:10px;padding-bottom:30px;background:red\"><div style=\"width:100px;height:200px;background:lime\">$X5</div></div>$BL"
w p14 "$H<div style=\"display:flex;flex-direction:column;padding-bottom:30px;background:red\"><div style=\"height:200px;background:lime\">$X5</div></div>$BL"
# block controls
w p20 "$H<div style=\"padding-bottom:30px;background:red\"><div style=\"height:200px;background:lime\">$X5</div></div>$BL"
w p21 "$H<div style=\"border-bottom:30px solid red\"><div style=\"height:200px;background:lime\">$X5</div></div>$BL"
# (76) a BFC root whose last child's margin passes the room
w f1 "$H<div style=\"background:red;display:flow-root\"><div style=\"margin-bottom:30px;height:40px;background:lime\"></div></div>$BL"
w f2 "$H<div style=\"background:red;overflow:hidden\"><div style=\"margin-bottom:30px;height:40px;background:lime\"></div></div>$BL"
w f3 "$H<div style=\"background:red;display:flow-root\"><div style=\"margin-bottom:30px;height:20px;background:lime\"></div><div style=\"margin-bottom:30px;height:20px;background:lime\"></div></div>$BL"
w f4 "$H<div style=\"background:red;display:flow-root;padding-bottom:5px\"><div style=\"margin-bottom:30px;height:40px;background:lime\"></div></div>$BL"
w f5 "$H<div style=\"background:red;display:flow-root\"><div style=\"margin-bottom:30px;height:40px;background:lime\"></div><div style=\"height:20px;background:blue\"></div></div>$BL"
w f6 "$H<div style=\"background:red;display:flow-root\"><div><div style=\"margin-bottom:30px;height:40px;background:lime\"></div></div></div>$BL"
w f7 "$H<div style=\"background:red;display:inline-block;width:400px;vertical-align:top\"><div style=\"margin-bottom:30px;height:40px;background:lime\"></div></div>$BL"
w f8 "$H<div style=\"background:red;display:flow-root\"><div style=\"margin-bottom:30px;height:40px;background:lime\">X<br>X</div></div>$BL"
w f9 "$MC<div style=\"height:100px\"></div><div style=\"background:red;display:flow-root\"><div style=\"margin-bottom:30px;height:40px;background:lime\"></div></div>$BL</div>"
w f10 "$H<div style=\"background:red;display:flow-root;height:40px\"><div style=\"margin-bottom:30px;height:40px;background:lime\"></div></div>$BL"
w f11 "$H<div style=\"background:red;display:flow-root\"><div style=\"margin-bottom:60px;height:40px;background:lime\"></div></div>$BL"
w f12 "$H<div style=\"background:red;display:flow-root;break-inside:avoid\"><div style=\"margin-bottom:30px;height:40px;background:lime\"></div></div>$BL"
w f13 "$H<div style=\"background:red\"><div style=\"background:red;display:flow-root\"><div style=\"margin-bottom:30px;height:40px;background:lime\"></div></div></div>$BL"
# controls
w f20 "$H<div style=\"background:red\"><div style=\"margin-bottom:30px;height:40px;background:lime\"></div></div>$BL"
w f21 "$H<div style=\"margin-bottom:30px;height:40px;background:lime\"></div>$BL"
# (75) on 400px pages (the engine rows' form: a 380px item fits a page, with its 30px edge not)
P4='<!doctype html><style>@font-face{font-family:Ahem;src:url(fonts/Ahem.ttf)}@page{size:400px 400px;margin:0}body{margin:0;font:20px/1 Ahem;color:transparent}</style>'
w4(){ printf '%s%s\n' "$P4" "$2" > $S/fx/$1.html; }
H4='<div style="height:350px"></div>'
w4 p15 "$H4<div style=\"display:flex;padding-bottom:30px\"><div style=\"width:100px;height:380px;background:lime\">$X5</div></div>$BL"
w4 p16 "$H4<div style=\"display:flex;padding-bottom:30px;margin-bottom:20px\"><div style=\"width:100px;height:380px;background:lime\">$X5</div></div>$BL"
w4 p17 "$H4<div style=\"display:flex;flex-wrap:wrap;padding-bottom:30px\"><div style=\"width:100px;height:380px;background:lime\">$X5</div></div>$BL"
w4 p18 "$H4<div style=\"display:flex;border-bottom:30px solid red\"><div style=\"width:100px;height:380px;background:lime\">$X5</div></div>$BL"
w4 p19 "$H4<div style=\"display:grid;padding-bottom:30px\"><div style=\"height:380px;background:lime\">$X5</div></div>$BL"
w4 p22 "<div style=\"display:flex;padding-bottom:30px\"><div style=\"width:100px;height:390px;background:lime\">$X5</div></div>$BL"
# (4)(b)
PS='<!doctype html><style>@font-face{font-family:Ahem;src:url(fonts/Ahem.ttf)}@page{size:400px 200px;margin:0}@page :left{background:yellow;margin-left:50px}@page :right{background:orange}body{margin:0;font:20px/1 Ahem;color:transparent}</style>'
ws(){ printf '%s%s\n' "$PS" "$2" > $S/fx/$1.html; }
BW='<div style="height:20px;width:100px;background:blue"></div>'
TD='<td style="padding:0">'
ws s0 "<div style=\"break-before:left\">$BW<div style=\"break-before:page\">$BW</div></div>"
ws s1 "<div style=\"display:grid\"><div style=\"break-before:left\">$BW<div style=\"break-before:page\">$BW</div></div></div>"
ws s2 "<div style=\"display:flex\"><div style=\"break-before:left\">$BW<div style=\"break-before:page\">$BW</div></div></div>"
ws s3 "<table style=\"border-spacing:0\"><tr style=\"break-before:left\">$TD$BW<div style=\"break-before:page\">$BW</div></td></tr></table>"
ws s4 "<div style=\"display:grid;grid-template-columns:100px 100px\"><div>$BW</div><div style=\"break-before:left\">$BW</div></div><div style=\"break-before:page\">$BW</div>"
ws s5 "<div style=\"display:flex;flex-direction:column\"><div style=\"break-before:left\">$BW</div></div><div style=\"break-before:page\">$BW</div>"
ws s6 "<div style=\"display:grid\"><div style=\"break-before:right\">$BW<div style=\"break-before:page\">$BW</div></div></div>"
ws s7 "<div style=\"display:grid\"><div style=\"break-before:verso\">$BW</div></div><div style=\"break-before:page\">$BW</div>"
ws s8 "<div style=\"display:grid\"><div style=\"break-before:left\"><div style=\"width:100%;height:20px;background:blue\"></div></div></div>"
ws s9 "<div><div style=\"display:grid\"><div style=\"break-before:left\">$BW</div></div></div><div style=\"break-before:page\">$BW</div>"
# D1708 extra: (76) at a page's top; a monolithic child; (19) orthogonal static positions (o1-o5)
w f14 "<div style=\"background:red;display:flow-root;padding-bottom:5px\"><div style=\"margin-bottom:30px;height:190px;background:lime\"></div></div>$BL"
w f16 "<div style=\"background:red;display:flow-root\"><div style=\"margin-bottom:30px;height:190px;background:lime\"></div></div>$BL"
A='<span style="position:absolute;width:10px;height:10px;background:lime"></span>'
w o1 "<div style=\"writing-mode:vertical-rl;height:100px\">X$A</div>"
w o2 "<div style=\"writing-mode:vertical-rl;direction:rtl;height:100px\">X$A</div>"
w o3 "<div style=\"position:relative;margin-left:50px;margin-top:30px\"><div style=\"writing-mode:vertical-rl;height:100px\">X$A</div></div>"
w o5 "<div style=\"position:relative;margin-left:50px;margin-top:30px\"><div style=\"writing-mode:vertical-rl;direction:rtl;height:100px\">X$A</div></div>"
printf '%s%s\n' "<!doctype html><style>@font-face{font-family:Ahem;src:url(fonts/Ahem.ttf)}@page{size:400px 200px;margin:0}html{writing-mode:vertical-rl}body{margin:0;font:20px/1 Ahem;color:transparent}</style>" "<div style=\"writing-mode:horizontal-tb;width:100px\">X$A</div>" > $S/fx/o4.html
