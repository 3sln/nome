#!/bin/sh
# In a scratch directory with d1777's fx.sh, cmp.py and boxes.py.
set -eu
bash fx.sh
mkdir -p tmp
for layout in flex grid table; do
  cat >"fx/$layout.html" <<EOF
<!doctype html><style>
@page{size:440px 440px;margin:20px}
body{margin:0;font:20px/1 monospace;orphans:1;widows:1}
span{display:inline-block;width:300px;height:20px;background:lime;vertical-align:top}
.f{float:left;display:$layout;width:100px;background:blue;border-spacing:0}
.f div{width:100px;height:80px}
</style><div style="height:340px"></div><div class=f><div></div></div><div><span></span><span></span><span></span><span></span><span></span></div>
EOF
done
python3 cmp.py main=main,cur=cur b7 b11 b12 b13 cl1 cl2 cl3 s11 flex grid table
