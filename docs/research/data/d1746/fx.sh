#!/bin/bash
# D1746/D1747 probes: B25 leftovers (80) min-height continuations, (79) floats broken across pages.
S=$(cd "$(dirname "$0")" && pwd)
mkdir -p $S/fx
P='<!doctype html><style>@font-face{font-family:Ahem;src:url(fonts/Ahem.ttf)}@page{size:400px 200px;margin:0}body{margin:0;font:20px/1 Ahem;color:transparent}</style>'
w(){ printf '%s%s\n' "$P" "$2" > $S/fx/$1.html; }
BL='<div style="height:20px;background:blue"></div>'
F='<div style="float:left;width:10px;height:10px;background:black"></div>'
G='<div style="height:30px;background:yellow"></div>'
# (80)
w m1 "<div style=\"background:red;min-height:100px\"><div style=\"height:190px;background:lime\"></div>$G</div>$BL"
w m2 "<div style=\"background:red;min-height:300px\"><div style=\"height:190px;background:lime\"></div>$G</div>$BL"
w m3 "<div style=\"background:red;display:flow-root;min-height:100px\"><div style=\"margin-bottom:30px;height:190px;background:lime\"></div>$F</div>$BL"
w m4 "<div style=\"background:red;display:flow-root;padding-bottom:5px;min-height:250px\"><div style=\"margin-bottom:30px;height:190px;background:lime\"></div>$F</div>$BL"
w m5 "<div style=\"background:red;padding-bottom:5px;min-height:100px\"><div style=\"margin-bottom:30px;height:190px;background:lime\"></div>$F</div>$BL"
w m6 "<div style=\"background:red;display:flow-root;padding-bottom:5px;min-height:195px\"><div style=\"margin-bottom:30px;height:190px;background:lime\"></div>$F</div>$BL"
w m7 "<div style=\"background:red;display:flow-root;padding-bottom:5px;min-height:100px;box-decoration-break:clone\"><div style=\"margin-bottom:30px;height:190px;background:lime\"></div>$F</div>$BL"
w m8 "<div style=\"height:100px\"></div><div style=\"background:red;display:flow-root;padding-bottom:5px;min-height:50px\"><div style=\"margin-bottom:30px;height:90px;background:lime\"></div>$F</div>$BL"
w m9 "<div style=\"background:red;display:flow-root;padding-bottom:5px;min-height:100px\"><div style=\"margin-bottom:30px;height:190px;background:lime\"></div><div style=\"float:left;width:10px;height:20px;background:black\"></div>$F</div>$BL"
w m10 "<div style=\"background:red;min-height:100px\"><div style=\"height:150px;background:lime\"></div><div style=\"height:100px;background:yellow;break-inside:avoid\"><div style=\"height:50px\"></div><div style=\"height:50px\"></div></div></div>$BL"
w m11 "<div style=\"background:red;min-height:300px\"><div style=\"height:150px;background:lime\"></div><div style=\"height:20px;background:yellow;break-before:page\"></div></div>$BL"
w m12 "<div style=\"background:red;min-height:100px\"><div style=\"height:150px;background:lime\"></div><div style=\"height:20px;background:yellow;break-before:page\"></div></div>$BL"
w m13 "<div style=\"background:red;display:flow-root;min-height:250px\"><div style=\"height:150px;background:lime\"></div><div style=\"height:20px;background:yellow;break-before:page\"></div>$F</div>$BL"
w m14 "<div style=\"background:red;display:flow-root;min-height:50px\"><div style=\"height:175px;background:lime\"></div><div style=\"float:left;width:10px;height:30px;background:black\"></div></div>$BL"
# (79)
w q1 "<div style=\"height:170px;background:lime\"></div><div style=\"float:left;width:10px;height:40px;background:black\"></div>$BL"
w q2 "<div style=\"height:170px;background:lime\"></div><div style=\"float:left;width:10px;height:40px;background:black\"><div style=\"height:20px;background:yellow\"></div><div style=\"height:20px;background:blue\"></div></div>"
w q3 "<div style=\"height:170px;background:lime\"></div><div style=\"float:left;width:10px;height:40px;background:black;break-inside:avoid\"></div>$BL"
w q4 "<div style=\"height:170px;background:lime\"></div><div style=\"float:left;width:10px;height:40px;background:black;overflow:hidden\"></div>$BL"
w q5 "<div style=\"height:170px;background:lime\"></div><div style=\"float:left;width:40px;background:black\"><div style=\"height:20px;background:yellow\"></div><div style=\"height:20px;background:blue\"></div></div>"
w q6 "<div style=\"height:170px;background:lime\"></div><div style=\"float:left;width:40px;background:black\">X<br>X</div>"
w q7 "<div style=\"height:170px;background:lime\"></div><div style=\"float:left;width:10px;height:400px;background:black\"></div>$BL"
w q8 "<div style=\"height:170px;background:lime\"></div><div style=\"float:left;width:10px;height:40px;background:black\"></div><div style=\"float:left;width:10px;height:10px;background:yellow\"></div>$BL"
w q9 "<div style=\"height:170px;background:lime\"></div><div style=\"float:left;width:10px;height:20px;background:black\"></div><div style=\"float:left;width:10px;height:20px;background:yellow\"></div>"
w q11 "<div style=\"background:red;display:flow-root;padding-bottom:5px\"><div style=\"margin-bottom:20px;height:150px;background:lime\"></div><div style=\"float:left;width:10px;height:220px;background:black\"></div></div>$BL"
w q14 "<div style=\"background:red;display:flow-root;padding-bottom:5px\"><div style=\"margin-bottom:20px;height:150px;background:lime\"></div><div style=\"float:left;width:10px;height:240px;background:black\"></div></div>$BL"
w q12 "<div style=\"height:170px;background:lime\"></div><div style=\"float:left;width:10px;height:250px;background:black\"><div style=\"height:100px;background:yellow\"></div></div>$BL"
w q13 "<div style=\"height:170px;background:lime\"></div><div style=\"float:left;width:10px;height:250px;background:black;overflow:hidden\"></div>$BL"
w q10 "<div style=\"height:170px;background:lime\"></div><div style=\"float:left;width:10px;height:40px;background:black\"></div><div style=\"height:40px;background:blue\"></div>"
# (82) an inline-block taller than a page
w i1 "<div><span style=\"display:inline-block;width:100px;background:yellow\"><div style=\"height:450px;background:lime\"></div></span></div>$BL"
w i2 "<div style=\"height:50px;background:blue\"></div><div><span style=\"display:inline-block;width:100px;background:yellow\"><div style=\"height:100px;background:lime\"></div><div style=\"height:100px;background:red\"></div><div style=\"height:100px;background:lime\"></div></span></div>"
w i3 "<div>XX <span style=\"display:inline-block;width:100px;height:450px;background:yellow\"></span> XX</div>$BL"
w i4 "<div><span style=\"display:inline-block;width:100px;background:yellow\">X<br>X<br>X<br>X<br>X<br>X<br>X<br>X<br>X<br>X<br>X<br>X<br>X<br>X</span></div>$BL"
w i5 "<div style=\"display:flex\"><span style=\"display:inline-block;width:100px;background:yellow\"><div style=\"height:450px;background:lime\"></div></span></div>$BL"
# i6: page margins, where the slice's band (not the page's edge) bounds the inline-block (m8 leaks into them)
printf '%s\n' '<!doctype html><style>@page{size:400px 240px;margin:20px 0}body{margin:0}</style><div><span style="display:inline-block;width:100px;background:yellow"><div style="height:450px;background:lime"></div></span></div><div style="height:20px;background:blue"></div>' > $S/fx/i6.html
