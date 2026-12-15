#!/bin/bash
# D1719/D1720 probes: B25 leftovers (19) orthogonal static positions, (77) a flow-root's avoid / edge-alone, (13) mcabs.
S=$(cd "$(dirname "$0")" && pwd)
mkdir -p $S/fx
P='<!doctype html><style>@font-face{font-family:Ahem;src:url(fonts/Ahem.ttf)}@page{size:400px 200px;margin:0}body{margin:0;font:20px/1 Ahem;color:transparent}</style>'
w(){ printf '%s%s\n' "$P" "$2" > $S/fx/$1.html; }
BL='<div style="height:20px;background:blue"></div>'
H='<div style="height:150px"></div>'
A='<span style="position:absolute;width:10px;height:10px;background:lime"></span>'
VP='<!doctype html><style>@font-face{font-family:Ahem;src:url(fonts/Ahem.ttf)}@page{size:400px 200px;margin:0}html{writing-mode:vertical-rl}body{margin:0;font:20px/1 Ahem;color:transparent}</style>'
VL='<!doctype html><style>@font-face{font-family:Ahem;src:url(fonts/Ahem.ttf)}@page{size:400px 200px;margin:0}html{writing-mode:vertical-lr}body{margin:0;font:20px/1 Ahem;color:transparent}</style>'
# (19)
w o1 "<div style=\"writing-mode:vertical-rl;height:100px\">X$A</div>"
w o2 "<div style=\"writing-mode:vertical-rl;direction:rtl;height:100px\">X$A</div>"
w o3 "<div style=\"position:relative;margin-left:50px;margin-top:30px\"><div style=\"writing-mode:vertical-rl;height:100px\">X$A</div></div>"
w o5 "<div style=\"position:relative;margin-left:50px;margin-top:30px\"><div style=\"writing-mode:vertical-rl;direction:rtl;height:100px\">X$A</div></div>"
printf '%s%s\n' "$VP" "<div style=\"writing-mode:horizontal-tb;width:100px\">X$A</div>" > $S/fx/o4.html
w o6 "<div style=\"writing-mode:vertical-lr;direction:rtl;height:100px\">X$A</div>"
w o7 "<div style=\"margin-left:30px;margin-top:20px;writing-mode:vertical-rl;direction:rtl;height:100px\">XX$A</div>"
w o8 "<div style=\"writing-mode:vertical-rl;direction:rtl;height:100px\">X<br>XX$A</div>"
w o9 "<div style=\"position:relative;margin-left:50px;margin-top:30px;border:5px solid black\"><div style=\"writing-mode:vertical-rl;height:100px\">X$A</div></div>"
w o10 "<div style=\"position:relative;margin-left:50px;margin-top:30px\"><div style=\"writing-mode:vertical-lr;height:100px\">X$A</div></div>"
w o11 "<div style=\"position:relative;padding:10px 0 0 20px\"><div style=\"margin-left:40px;writing-mode:vertical-rl;height:100px\">XX$A</div></div>"
printf '%s%s\n' "$VL" "<div style=\"writing-mode:horizontal-tb;width:100px\">X$A</div>" > $S/fx/o12.html
printf '%s%s\n' "$VP" "<div style=\"writing-mode:horizontal-tb;width:100px;margin-right:30px\">XX<br>X$A</div>" > $S/fx/o13.html
# (77)
w f12 "$H<div style=\"background:red;display:flow-root;break-inside:avoid\"><div style=\"margin-bottom:30px;height:40px;background:lime\"></div></div>$BL"
w f14 "<div style=\"background:red;display:flow-root;padding-bottom:5px\"><div style=\"margin-bottom:30px;height:190px;background:lime\"></div></div>$BL"
w f15 "$H<div style=\"background:red;display:flow-root;break-inside:avoid;padding-bottom:5px\"><div style=\"margin-bottom:30px;height:40px;background:lime\"></div></div>$BL"
w f17 "$H<div style=\"background:red;display:flow-root;break-inside:avoid\"><div style=\"margin-bottom:30px;height:60px;background:lime\"></div></div>$BL"
w f18 "<div style=\"background:red;display:flow-root;border-bottom:5px solid black\"><div style=\"margin-bottom:30px;height:190px;background:lime\"></div></div>$BL"
w f19 "<div style=\"background:red;display:flow-root;padding-bottom:5px\"><div style=\"margin-bottom:30px;height:198px;background:lime\"></div></div>$BL"
w f22 "$H<div style=\"background:red;overflow:hidden;break-inside:avoid\"><div style=\"margin-bottom:30px;height:40px;background:lime\"></div></div>$BL"
w f23 "$H<div style=\"break-inside:avoid\"><div style=\"background:red;display:flow-root\"><div style=\"margin-bottom:30px;height:40px;background:lime\"></div></div></div>$BL"
w f24 "<div style=\"height:20px\"></div><div style=\"background:red;display:flow-root;padding-bottom:5px\"><div style=\"margin-bottom:30px;height:170px;background:lime\"></div></div>$BL"
w f25 "<div style=\"background:red;padding-bottom:5px\"><div style=\"margin-bottom:30px;height:190px;background:lime\"></div></div>$BL"
w f26 "<div style=\"padding-top:10px\"><div style=\"background:red;display:flow-root;padding-bottom:5px\"><div style=\"margin-bottom:30px;height:180px;background:lime\"></div></div></div>$BL"
w f27 "<div style=\"background:red;display:flow-root;padding-bottom:5px\"><div style=\"margin-bottom:30px;height:190px;background:lime\"></div><div style=\"float:left;width:10px;height:10px;background:black\"></div></div>$BL"
w f28 "$H<div style=\"background:red;display:flow-root;break-inside:avoid\"><div style=\"margin-bottom:30px;height:40px;background:lime\"></div><div style=\"float:left;width:10px;height:45px;background:black\"></div></div>$BL"
w f29 "$H<div style=\"break-inside:avoid\"><div style=\"height:20px;background:lime\"></div><div style=\"display:flow-root;background:red\"><div style=\"margin-bottom:30px;height:20px;background:lime\"></div></div></div>$BL"
w f30 "<div style=\"padding-top:10px\"><div style=\"background:red;padding-bottom:5px\"><div style=\"height:190px;background:lime\"></div></div></div>$BL"
w f31 "<div style=\"border-top:10px solid black\"><div style=\"background:red;padding-bottom:5px\"><div style=\"height:190px;background:lime\"></div></div></div>$BL"
w f32 "<div style=\"padding-top:20px\"><div style=\"background:red;padding-bottom:5px\"><div style=\"margin-bottom:30px;height:170px;background:lime\"></div></div></div>$BL"
printf '%s%s\n' '<!doctype html><style>@page{size:400px 200px;margin:0}html{border-bottom:5px solid blue}body{margin:0}</style>' '<div style="margin-bottom:30px;height:190px;background:lime"></div>' > $S/fx/f33.html
w f34 "<div style=\"display:grid\"><div style=\"background:red;padding-bottom:5px\"><div style=\"margin-bottom:30px;height:190px;background:lime\"></div></div></div>$BL"
w f35 "<div style=\"display:flex;flex-direction:column\"><div style=\"background:red;padding-bottom:5px\"><div style=\"margin-bottom:30px;height:190px;background:lime\"></div></div></div>$BL"
w f36 "<table style=\"border-spacing:0;width:100%\"><tr><td style=\"padding:0\"><div style=\"background:red;padding-bottom:5px\"><div style=\"margin-bottom:30px;height:190px;background:lime\"></div></div></td></tr></table>$BL"
# (13)
Q='<!doctype html><style>@page{size:400px 200px;margin:0}body{margin:0}</style>'
q(){ printf '%s%s\n' "$Q" "$2" > $S/fx/$1.html; }
q mcabs '<div style="columns:2;column-gap:0;height:150px"><div style="height:100px;background:blue"></div><div style="position:relative;height:40px;background:yellow"><div style="position:absolute;top:60px;width:50px;height:30px;background:lime"></div></div></div>'
q mcabs2 '<div style="columns:2;column-gap:0;height:150px"><div style="height:100px;background:blue"></div><div style="position:relative;height:40px;background:yellow"><div style="position:absolute;top:10px;width:50px;height:10px;background:lime"></div></div></div>'
q mcabs3 '<div style="columns:2;column-gap:0;height:150px"><div style="height:100px;background:blue"></div><div style="position:relative;height:40px;background:yellow"><div style="position:absolute;top:200px;width:50px;height:30px;background:lime"></div></div></div>'
q mcabs4 '<div style="columns:2;column-gap:0;height:150px;position:relative"><div style="height:100px;background:blue"></div><div style="height:40px;background:yellow"></div><div style="position:absolute;top:120px;width:50px;height:30px;background:lime"></div></div>'
q c1547 '<style>.x{border-top:10px solid black;border-bottom:10px solid red}</style><div class=x><div style="height:70px"></div><div><div style="height:60px;background:blue"></div><div style="height:65px;background:green"></div></div></div>'
q mcabs5'<div style="columns:2;column-gap:0"><div style="height:100px;background:blue"></div><div style="position:relative;height:40px;background:yellow"><div style="position:absolute;top:60px;width:50px;height:30px;background:lime"></div></div></div>'
