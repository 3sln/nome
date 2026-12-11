#!/bin/bash
# D1649 probe: B25 leftovers (17) rtl multicol static positions, fixed static position.
S=/private/tmp/claude-501/-Users-raystubbs-Projects--3sln-nome/aa0e798a-4fbb-4cd5-a29e-fc749290701e/scratchpad/d1648
P='<!doctype html><style>@page{size:400px 200px;margin:0}body{margin:0}</style>'
A='<div style="position:absolute;width:20px;height:20px;background:blue"></div>'
printf '%s\n' "$P<div dir=rtl style=\"columns:3;column-gap:10px;column-fill:auto;height:100px\"><div style=\"height:150px\"></div>$A<div style=\"height:20px;background:lime\"></div></div>" > $S/fx/t1.html
printf '%s\n' "$P<div dir=rtl style=\"columns:3;column-gap:17px;column-fill:auto;height:100px;width:333px\"><div style=\"height:150px\"></div>$A<div style=\"height:20px;background:lime\"></div></div>" > $S/fx/t2.html
printf '%s\n' "$P<div style=\"height:300px\"></div><div style=\"position:fixed;width:20px;height:20px;background:blue\"></div><div style=\"height:20px;background:lime\"></div>" > $S/fx/t3.html
printf '%s\n' "$P<div style=\"height:50px\"></div><div style=\"position:fixed;width:20px;height:20px;background:blue\"></div><div style=\"height:20px;background:lime\"></div>" > $S/fx/t4.html
