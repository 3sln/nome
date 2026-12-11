#!/bin/bash
# D1649 probe: B25 leftovers (14) a clone containing block's repeated top edge.
S=/private/tmp/claude-501/-Users-raystubbs-Projects--3sln-nome/aa0e798a-4fbb-4cd5-a29e-fc749290701e/scratchpad/d1648
P='<!doctype html><style>@page{size:400px 200px;margin:0}body{margin:0}</style>'
A='<div style="position:absolute;width:20px;height:20px;background:blue"></div>'
C='<div style="position:relative;box-decoration-break:clone;-webkit-box-decoration-break:clone;border-top:10px solid red;padding-top:5px">'
printf '%s\n' "$P$C<div style=\"height:250px\"></div>$A</div>" > $S/fx/k1.html
printf '%s\n' "$P$C<div style=\"height:250px\"></div><div style=\"position:absolute;top:100px;width:20px;height:20px;background:blue\"></div></div>" > $S/fx/k2.html
printf '%s\n' "$P$C<div style=\"height:250px\"></div><div style=\"position:absolute;top:250px;width:20px;height:20px;background:blue\"></div></div>" > $S/fx/k3.html
printf '%s\n' "$P$C<div style=\"height:450px\"></div>$A</div>" > $S/fx/k4.html
