#!/bin/sh
# D1593 fixtures: Ahem 20px/1; base text lime (L), annotation red (R), a blue (B) block after the paragraph shows the line's height.
S=/private/tmp/claude-501/-Users-raystubbs-Projects--3sln-nome/aa0e798a-4fbb-4cd5-a29e-fc749290701e/scratchpad/d1593
H='<!doctype html><style>@font-face{font-family:Ahem;src:url(fonts/Ahem.ttf)}@page{size:400px 400px;margin:0}body{margin:0;font:20px/1 Ahem;color:transparent}i{display:inline-block;width:10px;height:10px;background:blue;vertical-align:top}rb,.b{background:lime}rt{background:red}hr{border:0;margin:0;height:10px;background:blue}</style>'
w(){ printf '%s%s\n' "$H" "$2" > $S/fx/$1.html; }
w r9 'X<ruby>X<rt>X</rt></ruby><i></i>'
w u2 'X<ruby><rt>X</rt></ruby><i></i>'
w u5 '<span style="display:inline-block"><ruby><rb>X<div style="height:10px;width:30px;background:blue"></div></rb></ruby></span>'
w u6 'X<ruby><rb>XX</rb><rt>X</rt><rb>X</rb></ruby><i></i>'
w l1 '<div>X<ruby><rb>X</rb><rt>X</rt></ruby></div><hr>'
w l2 '<div>X<ruby><rb>X</rb><rt>X</rt></ruby><br>X<ruby><rb>X</rb><rt>X</rt></ruby></div><hr>'
w l3 '<div style="line-height:2">X<ruby><rb>X</rb><rt>X</rt></ruby></div><hr>'
w l4 '<div style="line-height:1.5">X<ruby><rb>X</rb><rt>X</rt></ruby></div><hr>'
w l5 '<div>X<ruby style="ruby-position:under"><rb>X</rb><rt>X</rt></ruby></div><hr>'
w l6 '<div>X<ruby><rb>X</rb><rt style="font-size:20px">X</rt></ruby></div><hr>'
w l7 '<div style="line-height:30px">X<ruby><rb>X</rb><rt>X</rt></ruby></div><hr>'
w l8 '<div>X<ruby><rb>X</rb><rt>X</rt></ruby><i></i></div><hr>'
w l9 '<div><span class=b>X</span><ruby><rb>X</rb><rt>X</rt></ruby></div><hr>'
w l10 '<div style="line-height:1.4">X<ruby><rb>X</rb><rt>X</rt></ruby><br>X<ruby><rb>X</rb><rt>X</rt></ruby></div><hr>'
w l11 '<div style="writing-mode:vertical-rl;line-height:2;height:100px">X<ruby><rb>X</rb><rt>X</rt></ruby></div><hr>'
w u7 '<ruby>X<rt>X<div style="width:10px;height:5px;background:blue"></div></rt></ruby>'
w u8 '<ruby><rb>X<div style="position:absolute;width:10px;height:10px;background:blue"></div></rb></ruby>'
w u9 '<ruby><rb>X<div style="display:flex;width:10px;height:10px;background:blue"></div></rb></ruby>'
w u10 '<ruby><div style="width:10px;height:10px;background:blue"></div><rt>X</rt></ruby>'
w w1 '<div><span style="position:absolute"></span> <i style="vertical-align:baseline"></i></div>'
w w2 '<div><span style="position:fixed;display:inline-block"></span> <i style="vertical-align:baseline"></i></div>'
w w3 '<div><span style="float:left"></span> <i style="vertical-align:baseline"></i></div>'
for f in ${@:-r9 u2 u5 u6 l1 l2 l3 l4 l5 l6 l7 l8 l9 l10 l11}; do
  python3 $S/boxes.py $S/fx/$f.html base=$S/base ${CUR:+cur=$CUR}
done
