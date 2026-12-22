#!/bin/sh
S=$(cd "$(dirname "$0")" && pwd)
mkdir -p "$S/fx"
probe() {
  printf '<!doctype html><style>@page{size:400px 400px;margin:0}body{margin:0}</style><div style="columns:2;column-gap:0;%s">%s<div style="position:relative;background:lime;%s">%s<div style="position:absolute;width:50px;background:blue;%s">%s</div></div></div>\n' "$6" "$1" "$2" "$3" "$4" "$5" >"$S/fx/$7.html"
}
lead='<div style="height:100px;background:yellow"></div>'
tall='<div style="height:200px"></div>'
body='<div style="height:30px"></div>'
probe "$lead" height:40px '' top:60px "$body" '' auto
probe "$lead" height:40px '' top:60px "$body" margin-top:300px foot
probe "$lead" height:40px '' 'top:60px;min-height:10px' "$body" '' minimum
probe "$lead" height:40px '' 'top:60px;max-height:30px' "$tall" '' capped
probe "$lead" height:40px '' 'top:60px;padding:5px' '<div style="height:20px"></div>' '' padding
probe "$lead" height:40px '' 'top:60px;width:25%' '<div style="height:10px"></div><div style="height:20px"></div>' '' siblings
probe "$lead" height:40px '' 'top:150%' "$body" direction:rtl rtl
probe "$lead" height:40px '' 'top:60px;height:30px' '' '' control
probe '' '' "$tall" 'top:100%;height:40px' '' '' resumed
probe '' '' "$tall" 'top:100%;height:40px' '' margin-top:280px resumedFoot
probe '' '' "$tall" 'top:90%;height:30%' '' '' percent
probe '' '' "$tall" 'bottom:-40px;height:40px' '' '' bottom
probe '' 'padding:10px' "$tall" 'top:100%;height:20px' '' '' padded
probe '' '' "$tall" 'top:100%' '<div style="height:40px"></div>' '' combined
probe '' height:200px '' 'top:100%;height:40px' '' '' definite
probe '' '' "$tall" 'top:100%;height:40px' '' 'columns:3;width:360px' three
probe '' 'border:10px solid transparent' "$tall" 'top:100%;height:50px' '' '' bordered
probe "$lead" height:40px '' 'top:60px;max-height:30px;overflow:hidden' "$tall" '' clipped
probe "$lead" height:40px '' 'top:60px' '<div style="height:20px;margin-top:10px"></div>' '' margin
probe '' '' "$tall" 'top:90%;height:30%' '' 'columns:3;width:360px' threePercent
