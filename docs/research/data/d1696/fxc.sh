#!/bin/bash
# D1697 probes: B25 leftovers (4) (c)'s rest -- page names on grid rows and table cells, :nth() groups.
S=/private/tmp/claude-501/-Users-raystubbs-Projects--3sln-nome/aa0e798a-4fbb-4cd5-a29e-fc749290701e/scratchpad/d1696
P='<!doctype html><style>@font-face{font-family:Ahem;src:url(fonts/Ahem.ttf)}@page{size:400px 200px;margin:0}@page wide{background:yellow}@page :nth(2 of wide){background:orange}body{margin:0;font:20px/1 Ahem;color:transparent}</style>'
w(){ printf '%s%s\n' "$P" "$2" > $S/fx/$1.html; }
B='<div style="height:20px;background:blue"></div>'
L='<div style="height:20px;background:lime"></div>'
# a name between two grid rows
w n1 "<div style=\"display:grid\">$B<div style=\"page:wide\">$L</div></div>"
w n2 "<div style=\"display:grid\"><div style=\"page:wide\">$B</div>$L</div>"
w n3 "<div style=\"display:grid;grid-template-columns:100px 100px\">$B$B<div style=\"page:wide\">$L</div>$L</div>"
# a name on a table cell's content
w n4 "<table style=\"border-spacing:0\"><tr><td style=\"padding:0\">$B</td></tr><tr><td style=\"padding:0\"><div style=\"page:wide;width:50px\">$L</div></td></tr></table>"
w n5 "<table style=\"border-spacing:0\"><tr><td style=\"padding:0\"><div style=\"page:wide;width:50px\">$B</div></td></tr><tr><td style=\"padding:0\">$L</td></tr></table>"
# :nth() groups opened by a grid item / table row
w n6 "<div style=\"page:wide\">$B</div><div style=\"break-before:page;page:wide\">$B</div>"
w n7 "<div style=\"display:grid\"><div style=\"page:wide\">$B</div></div><div style=\"break-before:page;page:wide\">$B</div>"
w n8 "<div style=\"display:grid\"><div style=\"page:wide\">$B<div style=\"break-before:page\">$B</div></div></div>"
w n9 "<table style=\"border-spacing:0\"><tr style=\"page:wide\"><td style=\"padding:0\">$B</td></tr><tr style=\"page:wide;break-before:page\"><td style=\"padding:0\">$B</td></tr></table>"
w n10 "$B<div style=\"display:grid\"><div style=\"page:wide\">$L</div></div>"
w n11 "<div style=\"display:flex\"><div style=\"page:wide;width:100px\">$B<div style=\"break-before:page\">$B</div></div></div>"
w n12 "<div style=\"page:wide\">$B<div style=\"break-before:page\">$B</div></div>"
w n13 "<div style=\"display:grid\"><div style=\"page:wide\"><div style=\"height:300px;background:blue\"></div></div></div>"
w n14 "<div style=\"display:grid\"><div><div style=\"page:wide\">$B<div style=\"break-before:page\">$B</div></div></div></div>"
w n15 "<div style=\"page:wide;display:grid\"><div>$B<div style=\"break-before:page\">$B</div></div></div>"
w n16 "<table style=\"border-spacing:0;page:wide\"><tr><td style=\"padding:0\">$B<div style=\"break-before:page\">$B</div></td></tr></table>"
w n17 "<div style=\"display:flex;flex-direction:column\"><div style=\"page:wide\">$B<div style=\"break-before:page\">$B</div></div></div>"
