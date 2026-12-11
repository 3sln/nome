#!/bin/bash
# D1626 (62) fixtures: an abspos box in a paragraph orphans/widows push whole (D1614's p12, p15, p16 and more).
S=/private/tmp/claude-501/-Users-raystubbs-Projects--3sln-nome/aa0e798a-4fbb-4cd5-a29e-fc749290701e/scratchpad/d1626
H='<!doctype html><style>@font-face{font-family:Ahem;src:url(fonts/Ahem.ttf)}@page{size:400px 400px;margin:0}body{margin:0;font:20px/1 Ahem;color:transparent}span{display:inline-block}</style>'
BL='<span style="width:10px;height:10px;background:blue"></span>'
AX='<b style="position:absolute">'"$BL"'</b>'
w(){ printf '%s%s\n' "$H" "$2" > $S/fx/$1.html; }
w p12 "<div style=\"height:380px\"></div><div style=\"width:60px\">XXX <b style=\"padding-left:5px\">X$AX</b></div>"
w p15 "<div style=\"height:380px\"></div><div style=\"width:60px;color:lime\">XXX <b style=\"padding-left:5px\">X$AX</b></div>"
w p16 "<div style=\"height:380px\"></div><div style=\"width:60px;color:lime\">XXX XX$AX</div>"
# the box on the paragraph's first line
w a1 "<div style=\"height:380px\"></div><div style=\"width:60px;color:lime\">XX$AX XXX</div>"
# widows: three lines, two fit, widows 2 pushes the second line
w a2 "<div style=\"height:360px\"></div><div style=\"width:60px;color:lime;widows:2;orphans:1\">XX XX$AX XX</div>"
# a relative containing block around the paragraph
w a3 "<div style=\"height:380px\"></div><div style=\"width:60px;color:lime;position:relative\">XXX XX$AX</div>"
# padded paragraph (its border-box edge on the next page)
w a4 "<div style=\"height:370px\"></div><div style=\"width:60px;color:lime;padding-top:5px\">XXX XX$AX</div>"
# the box at the start of a line, and an orphans:3 three-line paragraph
w a5 "<div style=\"height:350px\"></div><div style=\"width:60px;color:lime;orphans:3\">XX XX $AX XX</div>"
# control: orphans 1 lets the first line stay
w a6 "<div style=\"height:380px\"></div><div style=\"width:60px;color:lime;orphans:1\">XXX XX$AX</div>"
# controls: a one-line paragraph that does not fit, and one starting on page two
w a7 "<div style=\"height:390px\"></div><div style=\"width:60px;color:lime\">XX$AX</div>"
w a8 "<div style=\"height:400px\"></div><div style=\"width:60px;color:lime\">XX$AX</div>"
w a9 "<div style=\"height:390px\"></div><div style=\"width:60px;color:lime\"><div>XX$AX</div></div>"
# block-level abspos children of a block starting on page two
w a10 "<div style=\"height:400px\"></div><div style=\"width:60px\"><div style=\"height:20px\"></div><div style=\"position:absolute;width:10px;height:10px;background:blue\"></div></div>"
w a11 "<div style=\"height:400px\"></div><div style=\"width:60px\"><div style=\"position:absolute;width:10px;height:10px;background:blue\"></div></div>"
w a12 "<div style=\"height:400px\"></div><div style=\"width:60px;color:lime\">XX</div><div style=\"position:absolute;width:10px;height:10px;background:blue\"></div>"
# an in-flow containing block starting on page one around the pushed paragraph
w a13 "<div style=\"position:relative\"><div style=\"height:380px\"></div><div style=\"width:60px;color:lime\">XXX XX$AX</div></div>"
w a14 "<div style=\"position:relative\"><div style=\"height:400px\"></div><div style=\"width:60px\"><div style=\"height:20px\"></div><div style=\"position:absolute;width:10px;height:10px;background:blue\"></div></div></div>"
# a cloned padded paragraph pushed whole
w a15 "<div style=\"height:370px\"></div><div style=\"width:60px;color:lime;padding-top:5px;box-decoration-break:clone\">XXX XX$AX</div>"
# a first abspos child (no previous sibling) of a block pushed to page two
w a16 "<div style=\"height:390px\"></div><div style=\"width:60px;color:lime\"><div style=\"position:absolute;width:10px;height:10px;background:blue\"></div>XX</div>"
w a17 "<div style=\"height:400px\"></div><div style=\"width:60px;padding-top:7px\"><div style=\"position:absolute;width:10px;height:10px;background:blue\"></div></div>"
