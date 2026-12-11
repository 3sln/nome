#!/bin/bash
# D1649 probe: B25 leftovers (14) a static position after a sibling ending at a page's foot.
S=/private/tmp/claude-501/-Users-raystubbs-Projects--3sln-nome/aa0e798a-4fbb-4cd5-a29e-fc749290701e/scratchpad/d1648
P='<!doctype html><style>@page{size:400px 200px;margin:0}body{margin:0}</style>'
A='<div style="position:absolute;width:20px;height:20px;background:blue"></div>'
printf '%s\n' "$P<div style=\"height:200px\"></div>$A<div style=\"height:20px;background:lime\"></div>" > $S/fx/s1.html
printf '%s\n' "$P<div style=\"position:relative\"><div style=\"height:200px\"></div>$A<div style=\"height:20px;background:lime\"></div></div>" > $S/fx/s2.html
printf '%s\n' "$P<div style=\"height:200px\"></div>$A" > $S/fx/s3.html
printf '%s\n' "$P<div style=\"columns:2;column-gap:0;column-fill:auto;height:150px\"><div style=\"height:150px\"></div>$A<div style=\"height:20px;background:lime\"></div></div>" > $S/fx/s4.html
printf '%s\n' "$P<div style=\"height:200px\"></div><div>$A</div><div style=\"height:20px;background:lime\"></div>" > $S/fx/s5.html
