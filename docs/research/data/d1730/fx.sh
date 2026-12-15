#!/bin/bash
# D1730/D1731 probes: B25 leftovers (78) a pending float's end edge, (13) mcabs balancing.
S=$(cd "$(dirname "$0")" && pwd)
mkdir -p $S/fx
P='<!doctype html><style>@font-face{font-family:Ahem;src:url(fonts/Ahem.ttf)}@page{size:400px 200px;margin:0}body{margin:0;font:20px/1 Ahem;color:transparent}</style>'
w(){ printf '%s%s\n' "$P" "$2" > $S/fx/$1.html; }
BL='<div style="height:20px;background:blue"></div>'
H='<div style="height:150px"></div>'
F='<div style="float:left;width:10px;height:10px;background:black"></div>'
# (78)
w f27 "<div style=\"background:red;display:flow-root;padding-bottom:5px\"><div style=\"margin-bottom:30px;height:190px;background:lime\"></div>$F</div>$BL"
w p1 "<div style=\"background:red;display:flow-root;padding-bottom:5px;border-bottom:5px solid black\"><div style=\"margin-bottom:30px;height:190px;background:lime\"></div><div style=\"float:left;width:10px;height:10px;background:yellow\"></div></div>$BL"
w p2 "<div style=\"background:red;padding-bottom:5px\"><div style=\"margin-bottom:30px;height:190px;background:lime\"></div>$F</div>$BL"
w p3 "<div style=\"background:red;display:flow-root;padding-bottom:5px\"><div style=\"height:190px;background:lime\"></div>$F</div>$BL"
w p4 "<div style=\"background:red;display:flow-root;padding-bottom:5px\"><div style=\"margin-bottom:5px;height:180px;background:lime\"></div>$F</div>$BL"
w p5 "<div style=\"background:red;display:flow-root;padding-bottom:30px\"><div style=\"height:180px;background:lime\"></div>$F</div>$BL"
w p6 "<div style=\"padding-top:10px\"><div style=\"background:red;display:flow-root;padding-bottom:5px\"><div style=\"margin-bottom:30px;height:180px;background:lime\"></div>$F</div></div>$BL"
w p7 "$H<div style=\"background:red;display:flow-root;padding-bottom:5px\"><div style=\"margin-bottom:30px;height:40px;background:lime\"></div>$F</div>$BL"
w p8 "<div style=\"background:red;display:flow-root;padding-bottom:5px\"><div style=\"margin-bottom:30px;height:190px;background:lime\"></div>$F<div style=\"float:left;width:10px;height:20px;background:yellow\"></div></div>$BL"
w p9 "<div style=\"background:red;display:flow-root;padding-bottom:5px\"><div style=\"margin-bottom:20px;height:150px;background:lime\"></div><div style=\"float:left;width:10px;height:40px;background:black\"></div></div>$BL"
w p10 "<div style=\"background:red;display:flow-root;padding-bottom:5px;box-decoration-break:clone\"><div style=\"margin-bottom:30px;height:190px;background:lime\"></div>$F</div>$BL"
# (78) in columns, a paragraph's float, a deeper nest, a minimum
w p11 "<div style=\"columns:2;column-gap:0;column-fill:auto;height:200px\"><div style=\"background:red;display:flow-root;padding-bottom:5px\"><div style=\"margin-bottom:30px;height:190px;background:lime\"></div>$F</div>$BL</div>"
w p12 "<div style=\"background:red;display:flow-root;padding-bottom:5px\"><div style=\"margin-bottom:30px;height:190px;background:lime\"></div><div>X<span style=\"float:left;width:10px;height:10px;background:black\"></span></div></div>$BL"
w p13 "<div style=\"background:yellow;padding-bottom:5px\"><div style=\"background:red;display:flow-root;padding-bottom:5px\"><div style=\"margin-bottom:30px;height:180px;background:lime\"></div>$F</div></div>$BL"
w p14 "<div style=\"background:red;display:flow-root;padding-bottom:5px;min-height:100px\"><div style=\"margin-bottom:30px;height:190px;background:lime\"></div>$F</div>$BL"
# (13)
Q='<!doctype html><style>@page{size:400px 200px;margin:0}body{margin:0}</style>'
q(){ printf '%s%s\n' "$Q" "$2" > $S/fx/$1.html; }
RB='<div style="height:100px;background:blue"></div>'
q mcabs "<div style=\"columns:2;column-gap:0;height:150px\">$RB<div style=\"position:relative;height:40px;background:yellow\"><div style=\"position:absolute;top:60px;width:50px;height:30px;background:lime\"></div></div></div>"
q mcabs2 "<div style=\"columns:2;column-gap:0;height:150px\">$RB<div style=\"position:relative;height:40px;background:yellow\"><div style=\"position:absolute;top:10px;width:50px;height:10px;background:lime\"></div></div></div>"
q mcabs3 "<div style=\"columns:2;column-gap:0;height:150px\">$RB<div style=\"position:relative;height:40px;background:yellow\"><div style=\"position:absolute;top:200px;width:50px;height:30px;background:lime\"></div></div></div>"
q mcabs4 "<div style=\"columns:2;column-gap:0;height:150px;position:relative\">$RB<div style=\"height:40px;background:yellow\"></div><div style=\"position:absolute;top:120px;width:50px;height:30px;background:lime\"></div></div>"
q mcabs5 "<div style=\"columns:2;column-gap:0\">$RB<div style=\"position:relative;height:40px;background:yellow\"><div style=\"position:absolute;top:60px;width:50px;height:30px;background:lime\"></div></div></div>"
q mc6 "<div style=\"columns:2;column-gap:0\">$RB<div style=\"position:relative;height:40px;background:yellow\"><div style=\"position:absolute;bottom:-50px;width:50px;height:30px;background:lime\"></div></div></div>"
q mc7 "<div style=\"columns:2;column-gap:0\">$RB<div style=\"position:relative;height:40px;background:yellow\"><div style=\"position:absolute;top:60px;bottom:-80px;width:50px;background:lime\"></div></div></div>"
q mc8 "<div style=\"columns:2;column-gap:0\"><div style=\"position:relative;height:40px;background:yellow\"><div style=\"position:absolute;top:30px;width:50px;height:100px;background:lime\"></div></div>$RB</div>"
q mc9 "<div style=\"columns:2;column-gap:0\">$RB<div style=\"position:relative;height:40px;background:yellow\"><div style=\"position:absolute;top:60px;width:50px;background:lime\"><div style=\"height:30px\"></div></div></div></div>"
q mc10 "<div style=\"columns:3;column-gap:0\">$RB<div style=\"position:relative;height:40px;background:yellow\"><div style=\"position:absolute;top:60px;width:50px;height:30px;background:lime\"></div></div><div style=\"height:20px;background:red\"></div></div>"
q mc11 "<div style=\"columns:2;column-gap:0\">$RB<div style=\"position:relative;height:40px;background:yellow\"><div style=\"position:absolute;top:60px;width:50px;height:30px;background:lime;margin-top:10px\"></div></div></div>"
q mc12 "<div style=\"columns:2;column-gap:0\">$RB<div style=\"position:relative;height:40px;background:yellow;padding-top:10px\"><div style=\"position:absolute;top:60px;width:40px;height:20px;background:lime;border:5px solid black\"></div></div></div>"
q mc13 "<div style=\"columns:2;column-gap:0\"><div style=\"position:relative\">$RB<div style=\"height:40px;background:yellow\"></div><div style=\"position:absolute;top:150px;width:50px;height:30px;background:lime\"></div></div></div>"
q mc14 "<div style=\"columns:2;column-gap:0\">$RB<div style=\"position:relative;height:40px;background:yellow\"><div style=\"position:absolute;top:60px;width:50px;height:30%;background:lime\"></div></div></div>"
q mc16 "<div style=\"columns:2;column-gap:0\">$RB<div style=\"position:relative;height:40px;background:yellow\"><div style=\"position:absolute;top:200px;width:50px;height:30px;background:lime\"></div></div></div>"
q mc17 "<div style=\"columns:2;column-gap:0\">$RB<div><div style=\"position:relative;height:40px;background:yellow\"><div style=\"position:absolute;top:60px;width:50px;height:30px;background:lime\"></div></div></div></div>"
q mc18 "<div style=\"columns:2;column-gap:0\"><div style=\"position:relative;height:40px;background:yellow\"><div style=\"position:absolute;top:60px;width:50px;height:30px;background:lime\"></div></div>$RB</div>"
q mc19 "<div style=\"columns:3;column-gap:0\">$RB<div style=\"position:relative;height:40px;background:yellow\"><div style=\"position:absolute;top:60px;width:50px;height:30px;background:lime\"></div></div>$RB</div>"
q mc20 "<div style=\"height:120px\"></div><div style=\"columns:2;column-gap:0\">$RB<div style=\"position:relative;height:40px;background:yellow\"><div style=\"position:absolute;top:60px;width:50px;height:30px;background:lime\"></div></div>$RB$RB</div>"
q mc15 "<div style=\"columns:2;column-gap:0\">$RB<div style=\"position:relative;height:40px;background:yellow\"><div style=\"position:fixed;top:60px;width:50px;height:30px;background:lime\"></div></div></div>"
q mc21 "<div style=\"columns:2;column-gap:0\"><div style=\"height:100px;background:yellow\"></div><div style=\"position:relative;height:100px;background:blue\"><div style=\"position:absolute;top:150px;width:50px;height:30px;background:lime\"></div></div></div>"
