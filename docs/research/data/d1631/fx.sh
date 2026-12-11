#!/bin/bash
# D1631/D1632 fixtures
S=/private/tmp/claude-501/-Users-raystubbs-Projects--3sln-nome/aa0e798a-4fbb-4cd5-a29e-fc749290701e/scratchpad/d1631
H='<!doctype html><style>@font-face{font-family:Ahem;src:url(fonts/Ahem.ttf)}@page{size:400px 400px;margin:0}body{margin:0;font:20px/1 Ahem;color:transparent}p{margin:0}</style>'
w(){ printf '%s%s\n' "$H" "$2" > $S/fx/$1.html; }
# (63) an empty sized box before an avoided break
w e1 '<div style="height:360px;background:blue"></div><p style="height:30px;break-after:avoid;background:yellow"></p><div style="height:40px;background:lime"></div>'
w e2 '<div style="height:360px;background:blue"></div><p style="height:30px;background:yellow"></p><div style="height:40px;background:lime;break-before:avoid"></div>'
w e3 '<div style="height:360px;background:blue"></div><p style="height:30px;break-after:avoid;background:yellow"></p><div style="background:lime">X</div>'
w e4 '<div style="height:360px;background:blue"></div><div style="height:30px;break-after:avoid;background:yellow"><div style="height:10px;background:red"></div></div><div style="height:40px;background:lime"></div>'
w e5 '<div style="height:360px;background:blue"></div><p style="height:30px;break-after:avoid;background:yellow">X</p><div style="height:40px;background:lime"></div>'
w e6 '<div style="height:360px;background:blue"></div><p style="height:30px;break-after:avoid;background:yellow">X<br>X</p><div style="height:40px;background:lime"></div>'
w e7 '<div style="height:330px;background:blue"></div><p style="height:60px;break-after:avoid;background:yellow"></p><div style="height:40px;background:lime"></div>'
w e8 '<div style="height:360px;background:blue"></div><p style="min-height:30px;break-after:avoid;background:yellow"></p><div style="height:40px;background:lime"></div>'
w e9 '<div style="height:360px;background:blue"></div><p style="height:30px;padding-top:5px;break-after:avoid;background:yellow"></p><div style="height:40px;background:lime"></div>'
w e10 '<div style="height:360px;background:blue"></div><p style="height:30px;break-after:avoid;background:yellow"><span style="position:absolute;width:10px;height:10px;background:red"></span></p><div style="height:40px;background:lime"></div>'
w e11 '<div style="height:200px;background:blue"></div><p style="height:500px;break-after:avoid;background:yellow"></p><div style="height:40px;background:lime"></div>'
# (64) a sized table in a flex row crossing the page
w f1 '<div style="height:300px;background:blue"></div><div style="display:flex"><div style="height:150px;width:50px;background:green"></div><div style="display:table;height:145px;background:yellow;border-bottom:5px solid black"><div>X</div></div></div>'
w f2 '<div style="height:300px;background:blue"></div><div style="display:flex"><div style="height:150px;width:50px;background:green"></div><div style="display:table;background:yellow;border-bottom:5px solid black"><div>X</div></div></div>'
w f3 '<div style="height:300px;background:blue"></div><div style="display:table;height:145px;background:yellow;border-bottom:5px solid black"><div>X</div></div>'
w f4 '<div style="height:300px;background:blue"></div><div style="display:flex"><div style="height:150px;width:50px;background:green"></div><div style="display:table;background:yellow;border-bottom:5px solid black"><div style="display:table-row"><div style="display:table-cell;background:lime">X</div></div><div style="display:table-row"><div style="display:table-cell;background:orange">X</div></div></div></div>'
w f5 '<div style="height:300px;background:blue"></div><div style="display:grid;grid-template-columns:50px auto"><div style="height:150px;background:green"></div><div style="display:table;background:yellow;border-bottom:5px solid black"><div>X</div></div></div>'
w f6 '<div style="height:300px;background:blue"></div><div style="display:flex"><div style="height:150px;width:50px;background:green"></div><div style="display:table;height:145px;background:yellow;border-bottom:5px solid black;break-inside:avoid"><div>X</div></div></div>'
w f7 '<div style="height:300px;background:blue"></div><div style="display:flex"><div style="height:150px;width:50px;background:green"></div><div style="height:145px;width:50px;background:yellow"></div></div>'
w f8 '<div style="height:300px;background:blue"></div><table style="height:145px;background:yellow;border-spacing:0"><tr><td style="padding:0">X</td></tr></table>'
# (60) inline axis
T='<div style="display:table;background:yellow;border-bottom:5px solid black"><div>X</div></div>'
w s6 "<div style=\"display:flex;flex-direction:column;width:200px\"><div style=\"height:150px;width:50px;background:green\"></div>$T</div>"
w s7 "<div style=\"display:grid;grid-template-columns:50px 300px\"><div style=\"height:150px;background:green\"></div>$T</div>"
w s7b "<div style=\"display:grid;grid-template-columns:50px auto\"><div style=\"height:150px;background:green\"></div>$T</div>"
w s11 "<div style=\"display:inline-flex\"><div style=\"height:150px;width:50px;background:green\"></div>$T</div>"
w s13 "<div style=\"display:flex;flex-direction:column;width:200px;align-items:flex-start\"><div style=\"height:150px;width:50px;background:green\"></div>$T</div>"
w s14 "<div style=\"display:flex;flex-direction:column;width:200px\"><div style=\"height:150px;width:50px;background:green\"></div><div style=\"display:table;background:yellow;max-width:120px\"><div>X</div></div></div>"
w s15 "<div style=\"display:flex;flex-direction:column;width:200px\"><div style=\"height:150px;width:50px;background:green\"></div><div style=\"display:table;background:yellow;width:80px\"><div>X</div></div></div>"
w s16 "<div style=\"display:flex;flex-direction:column;width:50px\"><div style=\"height:150px;width:50px;background:green\"></div><div style=\"display:table;background:yellow\"><div>XXXXX</div></div></div>"
w s17 "<div style=\"display:flex;flex-direction:column;width:200px\"><div style=\"height:150px;width:50px;background:green\"></div><div style=\"display:table;background:yellow;margin:0 10px\"><div style=\"display:table-cell;background:lime\">X</div><div style=\"display:table-cell;background:blue\">X</div></div></div>"
w s18 "<div style=\"display:inline-flex;height:100px\"><div style=\"width:50px;background:green\"></div>$T</div>"
w s19 "<div style=\"display:inline-grid;grid-template-columns:50px 100px\"><div style=\"height:150px;background:green\"></div>$T</div>"
# (8) mhv
P='<!doctype html><style>@page{size:400px 200px;margin:0}body{margin:0}</style>'
v(){ printf '%s%s\n' "$P" "$2" > $S/fx/$1.html; }
v m1 '<div style="height:150px;background:blue"></div><div style="max-height:120px;background:yellow"><div style="height:100px"></div><div style="height:100px;background:red"></div></div><div style="height:10px;background:lime"></div>'
v m2 '<div style="height:150px;background:blue"></div><div style="max-height:300px;background:yellow"><div style="height:100px"></div><div style="height:100px;background:red"></div></div><div style="height:10px;background:lime"></div>'
v m3 '<div style="height:150px;background:blue"></div><div style="max-height:320px;background:yellow"><div style="height:500px;background:red"></div></div><div style="height:10px;background:lime"></div>'
v m4 '<div style="height:150px;background:blue"></div><div style="max-height:120px;min-height:20px;background:yellow"><div style="height:100px"></div><div style="height:100px;background:red"></div></div><div style="height:10px;background:lime"></div>'
v m5 '<div style="height:150px;background:blue"></div><div style="max-height:120px;padding-top:10px;background:yellow"><div style="height:100px"></div><div style="height:100px;background:red"></div></div><div style="height:10px;background:lime"></div>'
v m6 '<div style="height:150px;background:blue"></div><div style="max-height:120px;box-sizing:border-box;border-top:10px solid black;background:yellow"><div style="height:100px"></div><div style="height:100px;background:red"></div></div><div style="height:10px;background:lime"></div>'
v m7 '<div style="height:150px;background:blue"></div><div style="max-height:30px;background:yellow"><div style="height:100px;background:red"></div></div><div style="height:10px;background:lime"></div>'
v m8 '<div style="height:150px;background:blue"></div><div><div style="max-height:120px;background:yellow"><div style="height:100px"></div><div style="height:100px;background:red"></div></div></div><div style="height:10px;background:lime"></div>'
v m9 '<div style="height:150px;background:blue"></div><div style="max-height:120px;background:yellow;border-bottom:5px solid black"><div style="height:100px"></div><div style="height:100px;background:red"></div></div><div style="height:10px;background:lime"></div>'
A='<div style="height:40px;break-inside:avoid;background:lime"></div>'
w e12 "<div style=\"height:360px;background:blue\"></div><p style=\"height:30px;break-after:avoid;background:yellow\"></p>$A"
w e13 "<div style=\"height:360px;background:blue\"></div><div style=\"height:30px;break-after:avoid;background:yellow\"><div style=\"height:10px;background:red\"></div></div>$A"
w e14 "<div style=\"height:360px;background:blue\"></div><p style=\"height:30px;break-after:avoid;background:yellow\"><span style=\"position:absolute;width:10px;height:10px;background:red\"></span></p>$A"
w e15 "<div style=\"height:360px;background:blue\"></div><div style=\"height:30px;break-after:avoid;background:yellow\"><div style=\"position:absolute;width:10px;height:10px;background:red\"></div></div>$A"
w e16 "<div style=\"height:360px;background:blue\"></div><div style=\"height:30px;break-after:avoid;background:yellow\"><div style=\"float:left;width:10px;height:10px;background:red\"></div></div>$A"
w e17 "<div style=\"height:360px;background:blue\"></div><p style=\"height:30px;background:yellow\"></p><div style=\"height:40px;break-inside:avoid;break-before:avoid;background:lime\"></div>"
w e18 "<div style=\"height:360px;background:blue\"></div><p style=\"height:30px;break-after:avoid;background:yellow\"></p><table style=\"border-spacing:0\"><tr><td style=\"padding:0;height:40px;background:lime\">X</td></tr></table>"
w e19 "<div style=\"height:360px;background:blue\"></div><div style=\"height:30px;break-after:avoid;background:yellow\"><p style=\"height:0\"></p></div>$A"
w e20 "<div style=\"height:350px;background:blue\"></div><div style=\"height:30px;padding-bottom:10px;break-after:avoid;background:yellow\"></div>$A"
w e21 "<div style=\"height:360px;background:blue\"></div><div style=\"height:30px;break-after:avoid;background:yellow\"><div style=\"height:10px;background:red\"></div><div style=\"height:10px;background:orange\"></div></div>$A"
w e22 "<div style=\"height:360px;background:blue\"></div><div style=\"break-after:avoid;background:yellow\"><div style=\"height:10px;background:red\"></div><div style=\"height:10px;background:orange\"></div></div>$A"
w e23 "<div style=\"height:360px;background:blue\"></div><div style=\"break-after:avoid;background:yellow\"><div><div style=\"height:10px;background:red\"></div><div style=\"height:10px;background:orange\"></div></div></div>$A"
w e24 "<div style=\"height:360px;background:blue\"></div><div style=\"break-after:avoid;background:yellow\"><div style=\"height:20px;background:red\"></div></div>$A"
w e25 "<div style=\"height:360px;background:blue\"></div><div style=\"height:30px;break-after:avoid;background:yellow\"><p style=\"background:red\">X<br>X</p></div>$A"
w e26 "<div style=\"height:300px;background:blue\"></div><div style=\"height:90px;break-after:avoid;background:yellow\"><p style=\"background:red\">X<br>X</p><p style=\"background:orange\">X<br>X</p></div>$A"
w e27 "<div style=\"height:300px;background:blue\"></div><div style=\"height:90px;break-after:avoid;background:yellow\"><p style=\"background:red\">X<br>X<br>X<br>X</p></div>$A"
w e28 "<div style=\"height:300px;background:blue\"></div><div style=\"break-after:avoid;background:yellow\"><p style=\"background:red\">X<br>X</p><p style=\"background:orange\">X<br>X</p></div>$A"
w e29 "<div style=\"height:340px;background:blue\"></div><div style=\"height:50px;break-after:avoid;background:yellow\"><div style=\"height:20px;background:red\"></div><div style=\"height:20px;background:orange\"></div></div>$A"
w e30 "<div style=\"height:360px;background:blue\"></div><div style=\"break-after:avoid;background:yellow\"><div style=\"height:20px;background:red\"></div><div style=\"height:20px;background:orange\"></div></div>$A"
w e31 "<div style=\"height:300px;background:blue\"></div><p style=\"height:90px;break-after:avoid;background:yellow\">X<br>X<br>X<br>X</p>$A"
w e32 "<div style=\"height:300px;background:blue\"></div><div style=\"break-after:avoid;background:yellow\"><p style=\"background:red\">X<br>X<br>X<br>X</p></div>$A"
w e33 "<div style=\"height:360px;background:blue\"></div><div style=\"min-height:20px;break-after:avoid;background:yellow\"><div style=\"height:20px;background:red\"></div><div style=\"height:20px;background:orange\"></div></div>$A"
w e34 "<div style=\"height:360px;background:blue\"></div><div style=\"break-after:avoid;background:yellow;display:flow-root\"><div style=\"height:20px;background:red\"></div><div style=\"height:20px;background:orange;break-before:avoid\"></div></div>$A"
w e35 "<div style=\"height:360px;background:blue\"></div><div style=\"break-after:avoid;background:yellow\"><div style=\"height:20px;background:red\"></div><div style=\"position:absolute;height:20px;width:10px;background:orange\"></div></div>$A"
w e36 "<div style=\"height:300px;background:blue\"></div><p style=\"break-after:avoid;background:yellow\">X<br>X<br>X<br>X</p>$A"
TB='border-spacing:0;background:yellow;border-bottom:5px solid black'
w f9 "<div style=\"height:300px;background:blue\"></div><table style=\"height:900px;$TB\"><tr><td style=\"padding:0;background:lime\">X</td></tr></table>"
w f10 "<div style=\"height:300px;background:blue\"></div><table style=\"height:300px;$TB\"><tr><td style=\"padding:0;background:lime\">X</td></tr><tr><td style=\"padding:0;background:orange\">X</td></tr></table>"
w f11 "<div style=\"height:300px;background:blue\"></div><table style=\"height:145px;$TB\"><caption style=\"background:red\">C</caption><tr><td style=\"padding:0;background:lime\">X</td></tr></table>"
w f12 "<div style=\"height:300px;background:blue\"></div><table style=\"height:145px;$TB\"><tr><td style=\"padding:0;background:lime\">X<br>X<br>X<br>X<br>X<br>X<br>X</td></tr></table>"
w f13 "<div style=\"height:300px;background:blue\"></div><table style=\"height:145px;$TB\"><tr style=\"break-inside:avoid\"><td style=\"padding:0;background:lime\">X</td></tr></table>"
w f14 "<div style=\"height:300px;background:blue\"></div><table style=\"height:145px;border-spacing:0 10px;background:yellow\"><tr><td style=\"padding:0;background:lime\">X</td></tr></table>"
w f15 "<div style=\"height:300px;background:blue\"></div><div style=\"display:grid;grid-template-columns:50px 50px\"><div style=\"height:150px;background:green\"></div><div style=\"display:table;background:yellow;border-bottom:5px solid black\"><div>X</div></div></div>"
w f16 "<div style=\"height:300px;background:blue\"></div><table style=\"height:145px;$TB\"><thead><tr><td style=\"padding:0;background:red\">H</td></tr></thead><tr><td style=\"padding:0;background:lime\">X</td></tr></table>"
w f17 "<div style=\"height:300px;background:blue\"></div><table style=\"height:145px;$TB\"><tr><td style=\"padding:0;background:lime;vertical-align:bottom\">X</td></tr></table>"
w f18 "<div style=\"height:300px;background:blue\"></div><table style=\"height:145px;$TB;border-collapse:collapse\"><tr><td style=\"padding:0;background:lime;border:2px solid red\">X</td></tr></table>"
w f19 "<div style=\"columns:2;column-fill:auto;height:390px\"><div style=\"height:300px;background:blue\"></div><table style=\"height:145px;$TB\"><tr><td style=\"padding:0;background:lime\">X</td></tr></table></div>"
v m10 '<div style="height:150px;background:blue"></div><div style="max-height:320px;background:yellow"><div style="height:200px;background:red"></div><div style="height:200px;background:orange"></div><div style="height:100px;background:red"></div></div><div style="height:10px;background:lime"></div>'
v m11 '<div style="height:150px;background:blue"></div><div style="max-height:320px;background:yellow"><div style="height:250px;background:red"></div><div style="height:250px;background:orange"></div></div><div style="height:10px;background:lime"></div>'
v m12 '<div style="height:150px;background:blue"></div><div style="height:30px;background:yellow"><div style="height:100px;background:red"></div></div><div style="height:10px;background:lime"></div>'
# (22) a box stopping before its avoid first child at a page top
AV5='<div style="height:500px;break-inside:avoid;background:red"></div>'
w g1 "<div style=\"padding-top:10px;background:yellow\">$AV5</div>"
w g2 "<div style=\"border-top:10px solid blue;background:yellow\">$AV5</div>"
w g3 "<div style=\"padding-top:10px;background:yellow\"><div style=\"padding-top:10px;background:lime\">$AV5</div></div>"
w g4 "<div style=\"height:100px;background:blue\"></div><div style=\"padding-top:10px;background:yellow\">$AV5</div>"
w g5 "<div style=\"margin-top:10px;background:yellow\">$AV5</div>"
w g6 "<div style=\"break-before:page\"></div><div style=\"padding-top:10px;background:yellow\">$AV5</div>"
w g7 "<div style=\"display:flow-root;padding-top:10px;background:yellow\"><div style=\"margin-top:10px;background:lime\">$AV5</div></div>"
w g8 "<div style=\"columns:1;column-fill:auto;height:300px\"><div style=\"padding-top:10px;background:yellow\"><div style=\"height:400px;break-inside:avoid;background:red\"></div></div></div>"
w e37 "<div style=\"height:360px;background:blue\"></div><div style=\"padding-bottom:30px;break-after:avoid;background:yellow\"></div>$A"
w e38 "<div style=\"height:360px;background:blue\"></div><div style=\"border-bottom:30px solid yellow;break-after:avoid\"></div>$A"
w e39 "<div style=\"height:360px;background:blue\"></div><div style=\"min-height:30px;break-after:avoid;background:yellow\"></div>$A"
w e40 "<div style=\"height:360px;background:blue\"></div><div style=\"height:30px;break-after:avoid;background:yellow\"><div style=\"height:10px;background:red\"></div><div style=\"height:25px;background:orange\"></div></div>$A"
w e41 "<div style=\"height:360px;background:blue\"></div><div style=\"break-after:avoid\"><div style=\"height:30px;background:yellow\"><div style=\"height:10px;background:red\"></div><div style=\"height:25px;background:orange\"></div></div></div>$A"
