#!/bin/sh
S=$(cd "$(dirname "$0")" && pwd)
mkdir -p "$S/fx"
probe() {
  printf '<!doctype html><style>@page{size:400px 400px;margin:0}body{margin:0}</style><div style="columns:2;column-gap:0;%s"><div style="height:100px;background:yellow"></div><div style="position:relative;height:40px;background:lime;%s">%s<div style="position:absolute;width:50px;background:blue;%s">%s</div></div></div>%s\n' "$4" "$3" "$5" "$2" "$6" "$7" >"$S/fx/$1.html"
}
probe control 'top:60px;height:30px'
probe top 'top:150%;height:30px'
probe bottom 'bottom:-125%;height:30px'
probe height 'top:60px;height:75%'
probe both 'top:150%;height:75%' '' 'direction:rtl'
probe pad 'top:100%;height:50%' 'padding:10px;border:4px solid transparent'
probe nested 'top:150%;height:75%' '' '' '<div style="padding:5px">' '' '</div>'
probe autoCB 'top:150%;height:30px' height:auto '' '<div style="height:40px"></div>'
probe loss 'top:150%;height:30px' '' 'margin-top:300px'
probe heightLoss 'top:60px;height:75%' '' 'margin-top:300px'
probe auto 'top:60px' '' '' '' '<div style="height:30px"></div>'
probe resumed 'top:75%;height:50%' height:200px
probe calc 'top:calc(100% + 20px);height:calc(50% + 10px)'
probe sizing 'top:150%;height:75%;border:5px solid transparent;box-sizing:border-box'
probe limit 'top:60px;height:200%;max-height:30px'
probe autoHeight 'top:60px;height:75%' height:auto '' '<div style="height:40px"></div>'
probe maxPct 'top:60px;height:200%;max-height:50%' 'padding:10px'
probe minPct 'top:60px;height:10%;min-height:50%' 'padding:10px'
probe minAuto 'top:60px;min-height:30px'
probe maxNested 'top:60px;height:50%;max-height:25%' height:120px '' '<div>' '' '</div>'
