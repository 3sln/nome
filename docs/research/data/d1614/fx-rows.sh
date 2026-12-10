#!/bin/bash
# D1614/D1615 engine-row fixtures, exactly as engine.go's `orth` renders them (span inline-block, 20px Ahem, 400px page).
S=/private/tmp/claude-501/-Users-raystubbs-Projects--3sln-nome/aa0e798a-4fbb-4cd5-a29e-fc749290701e/scratchpad/d1614
H='<!doctype html><style>@font-face{font-family:Ahem;src:url(fonts/Ahem.ttf)}@page{size:400px 400px;margin:0}body{margin:0;font:20px/1 Ahem;color:transparent}span{display:inline-block}</style>'
BL='<span style="width:10px;height:10px;background:blue"></span>'
W='<span style="width:100px;height:10px;background:blue"></span>'
WV='<span style="width:10px;height:100px;background:blue"></span>'
AX='<b style="position:absolute">'"$BL"'</b>'
ow='<div style="width:60px;margin-left:100px;text-align:'
w(){ printf '%s%s\n' "$H" "$2" > $S/fx/$1.html; }
w r1 "${ow}right\">$W</div>"
w r2 "${ow}center\">$W</div>"
w r3 "<div dir=rtl style=\"width:60px;margin-left:100px;text-align:left\">$W</div>"
w r4 "<div dir=rtl style=\"width:60px;margin-left:100px;text-align:center\">$W</div>"
w r5 "${ow}end\">$W</div>"
w r6 "<div style=\"writing-mode:vertical-rl;height:60px;margin-top:100px;text-align:center\">$WV</div>"
w r7 "${ow}right;padding-left:10px;text-indent:20px\"><span style=\"width:80px;height:10px;background:blue\"></span></div>"
w r8 "${ow}right\">$W $BL</div>"
w r9 "${ow}right\">XXXXX$BL</div>"
w r10 "${ow}right;white-space:pre\">XXXXX $BL</div>"
w r11 "${ow}right\">XX$BL</div>"
w r12 "<div dir=rtl style=\"width:60px;margin-left:100px\">$W</div>"
# (57): an abspos box in a padded inline
w p1 "<div style=\"width:100px\">X<b style=\"padding:0 10px\">$AX</b></div>"
w p2 "<div style=\"width:100px;text-align:right\">X<b style=\"padding:0 10px\">$AX</b></div>"
w p3 "<div style=\"width:100px\">X<b style=\"padding:0 10px\">${AX}X</b></div>"
w p4 "<div style=\"width:100px\">X<b style=\"border-left:5px solid transparent;margin-left:7px\">$AX</b></div>"
w p5 "<div style=\"width:100px\">X<b style=\"padding:0 10px\">X$AX</b></div>"
w p6 "<div dir=rtl style=\"width:100px\">X<b style=\"padding:0 10px\">$AX</b></div>"
w p7 "<div style=\"width:100px\">X<b style=\"padding:0 10px\"><b style=\"padding-left:3px\">$AX</b></b></div>"
w p8 "<div style=\"width:100px\">X<b>$AX</b></div>"
w p9 "<div style=\"width:100px\">X<b style=\"background:yellow\">$AX</b></div>"
w p10 "<div style=\"width:100px\">X<b style=\"position:relative;padding:0 10px\">$AX</b></div>"
w p11 "<div style=\"width:60px\">XXX <b style=\"padding-left:5px\">X$AX</b></div>"
w p12 "<div style=\"height:380px\"></div><div style=\"width:60px\">XXX <b style=\"padding-left:5px\">X$AX</b></div>"
w p13 "<div style=\"width:100px;position:relative;left:7px\">X<b style=\"padding:0 10px\">$AX</b></div>"
w p14 "<div style=\"height:380px\"></div><div style=\"width:60px;orphans:1;widows:1;color:lime\">XXX <b style=\"padding-left:5px\">X$AX</b></div>"
w p15 "<div style=\"height:380px\"></div><div style=\"width:60px;color:lime\">XXX <b style=\"padding-left:5px\">X$AX</b></div>"
w p16 "<div style=\"height:380px\"></div><div style=\"width:60px;color:lime\">XXX XX$AX</div>"
# (58): a vertical line's static position
w v1 "<div style=\"writing-mode:vertical-rl;height:100px\">X$AX</div>"
w v2 "<div style=\"writing-mode:vertical-rl;height:100px;text-align:end\">X$AX</div>"
w v3 "<div style=\"writing-mode:vertical-lr;height:100px\">XX$AX</div>"
w v4 "<div style=\"writing-mode:vertical-rl;height:100px;text-align:center\">X$AX</div>"
w v5 "<div style=\"writing-mode:vertical-rl;height:100px\">${AX}X</div>"
w v6 "<div style=\"writing-mode:vertical-rl;height:100px;position:relative\">X$AX</div>"
w v7 "<div style=\"writing-mode:vertical-rl;height:100px;position:relative;text-align:end\">X$AX</div>"
w v8 "<style>html{writing-mode:vertical-rl}</style><div style=\"height:100px\">X$AX</div>"
w v9 "<style>html{writing-mode:vertical-rl}</style><div style=\"height:100px;text-align:end\">X$AX</div>"
w v10 "<style>html{writing-mode:vertical-lr}</style><div style=\"height:100px;text-align:center\">XX$AX</div>"
w v11 "<div style=\"writing-mode:vertical-rl;height:100px;position:relative\">X<b style=\"padding:0 10px\">$AX</b></div>"
w v12 "<div style=\"writing-mode:vertical-rl;height:100px\"><div style=\"width:30px;height:10px\"></div><div style=\"position:absolute;width:10px;height:10px;background:blue\"></div></div>"
w v13 "<div style=\"writing-mode:vertical-rl;height:100px;width:80px;margin:30px 0 0 50px;border:5px solid transparent;padding:3px\">XX<br>X$AX</div>"
w v14 "<div style=\"writing-mode:vertical-lr;height:100px;width:80px;margin:30px 0 0 50px;text-align:center\">XX<br>X$AX</div>"
w v15 "<div style=\"writing-mode:vertical-rl;height:100px\"><div style=\"margin-right:40px\">X$AX</div></div>"
for f in ${@:-r1 r2 r3 r4 r5 r6 r7 r8 r9 r10 r11 r12 p1 p2 p3 p4 p5 p6 p7 p8 p9 p10 p11 p12 p13 p14 p15 p16 v1 v2 v3 v4 v5 v6 v7 v8 v9 v10 v11 v12 v13 v14 v15}; do
  python3 $S/boxes.py $S/fx/$f.html base=$S/base ${CUR:+cur=$CUR}
done
