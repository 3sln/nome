#!/bin/sh
S=$(cd "$(dirname "$0")" && pwd)
mkdir -p "$S/fx"
q() { printf '<!doctype html><style>@page{size:400px 400px;margin:0}body{margin:0}</style>%s\n' "$2" >"$S/fx/$1.html"; }
split() {
  q "$1" "$5<div style=\"columns:$2;column-gap:20px;$4\"><div style=\"position:relative;height:$6px;background:yellow\"><div style=\"position:absolute;top:$3px;width:50px;height:30px;background:blue\"></div></div></div>"
}
split first 2 90 '' '' 200
split rtl 2 90 direction:rtl '' 200
split second 3 190 '' '' 300
split later 3 210 '' '' 300
split secondrtl 3 190 direction:rtl '' 300
split page 2 190 '' '<div style="height:300px"></div>' 400
split pgstart 2 290 '' '<div style="height:300px"></div>' 400
split padded 2 90 padding:10px '' 200
split ctrl 2 100 '' '' 200
wrap() {
  q "$1" "<div style=\"columns:2;column-gap:0\"><div style=\"height:100px;background:yellow\"></div><div style=\"position:relative;height:40px;background:lime\">$2<div style=\"position:absolute;width:50px;height:30px;background:blue;$3\"></div>$4</div></div>"
}
wrap top '<div>' top:60px '</div>'
wrap bottom '<div><div>' bottom:-50px '</div></div>'
wrap deep '<div style="padding-top:10px"><div><div>' top:60px '</div></div></div>'
wrap inner '<div style="padding-top:10px"><div style="position:relative">' top:60px '</div></div>'
wrap many '<div><div style="position:absolute;top:40px;height:20px;width:10px;background:red"></div>' top:60px '</div>'
