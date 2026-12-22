S=$(cd "$(dirname "$0")" && pwd)
mkdir -p $S/fx
Q='<!doctype html><style>@page{size:400px 200px;margin:0}body{margin:0}</style>'
q(){ printf '%s%s\n' "$Q" "$2" > $S/fx/$1.html; }
RB='<div style="height:100px;background:blue"></div>'
q mcabs "<div style=\"columns:2;column-gap:0;height:150px\">$RB<div style=\"position:relative;height:40px;background:yellow\"><div style=\"position:absolute;top:60px;width:50px;height:30px;background:lime\"></div></div></div>"
q mcabs3 "<div style=\"columns:2;column-gap:0;height:150px\">$RB<div style=\"position:relative;height:40px;background:yellow\"><div style=\"position:absolute;top:200px;width:50px;height:30px;background:lime\"></div></div></div>"
q mc8 "<div style=\"columns:2;column-gap:0\"><div style=\"position:relative;height:40px;background:yellow\"><div style=\"position:absolute;top:30px;width:50px;height:100px;background:lime\"></div></div>$RB</div>"
q mc13 "<div style=\"columns:2;column-gap:0\"><div style=\"position:relative\">$RB<div style=\"height:40px;background:yellow\"></div><div style=\"position:absolute;top:150px;width:50px;height:30px;background:lime\"></div></div></div>"
q mc16 "<div style=\"columns:2;column-gap:0\">$RB<div style=\"position:relative;height:40px;background:yellow\"><div style=\"position:absolute;top:200px;width:50px;height:30px;background:lime\"></div></div></div>"
q mc18 "<div style=\"columns:2;column-gap:0\"><div style=\"position:relative;height:40px;background:yellow\"><div style=\"position:absolute;top:60px;width:50px;height:30px;background:lime\"></div></div>$RB</div>"
q mc19 "<div style=\"columns:3;column-gap:0\">$RB<div style=\"position:relative;height:40px;background:yellow\"><div style=\"position:absolute;top:60px;width:50px;height:30px;background:lime\"></div></div>$RB</div>"
q mc20 "<div style=\"height:120px\"></div><div style=\"columns:2;column-gap:0\">$RB<div style=\"position:relative;height:40px;background:yellow\"><div style=\"position:absolute;top:60px;width:50px;height:30px;background:lime\"></div></div>$RB$RB</div>"
q mc21 "<div style=\"columns:2;column-gap:0\"><div style=\"height:100px;background:yellow\"></div><div style=\"position:relative;height:100px;background:blue\"><div style=\"position:absolute;top:150px;width:50px;height:30px;background:lime\"></div></div></div>"
for mode in rl lr; do
  side=right; [ "$mode" = lr ] && side=left
  for off in 30 430 370; do
    q v$mode$off "<style>html{writing-mode:vertical-$mode}</style><div style=\"position:absolute;top:20px;$side:${off}px;width:80px;height:100px;background:yellow\"><div style=\"position:absolute;top:12px;$side:15px;width:20px;height:30px;background:blue\"></div></div>"
  done
done
for dir in ltr rtl; do
  q gap$dir "<div style=\"columns:2;column-gap:20px;direction:$dir;padding:10px\"><div style=\"position:relative;height:40px;background:yellow\"><div style=\"position:absolute;top:90px;width:50px;height:30px;background:lime\"></div></div>$RB</div>"
done
q cut '<div style="columns:2;column-gap:0"><div style="position:relative;height:40px"><div style="position:absolute;width:50px;height:30px;background:blue;top:70px"></div></div><div style="height:100px"></div></div>'
q mixed '<style>@page{size:300px 200px;margin:0}@page:first{size:400px 200px}html{writing-mode:vertical-rl}</style><div style="position:absolute;top:20px;right:430px;width:80px;height:100px;background:yellow"><div style="position:absolute;top:12px;right:15px;width:20px;height:30px;background:blue"></div></div>'
