#!/bin/sh
# usage: shot.sh fixture.html driverdir... -> PNGs next to scratch out/
S=/private/tmp/claude-501/-Users-raystubbs-Projects--3sln-nome/aa0e798a-4fbb-4cd5-a29e-fc749290701e/scratchpad/d1585
fx=$1; shift
name=$(basename $fx .html)
mkdir -p $S/out
"/Applications/Google Chrome.app/Contents/MacOS/Google Chrome" --headless=new --disable-gpu --allow-file-access-from-files --no-pdf-header-footer --virtual-time-budget=3000 --print-to-pdf=$S/out/$name-chrome.pdf file://$fx >/dev/null 2>&1
pdftoppm -r 96 -png -f 1 -l 1 $S/out/$name-chrome.pdf $S/out/$name-chrome
for d in "$@"; do
  l=$(basename $d)
  python3 -c "
import subprocess,sys
r=subprocess.run(['$d/driver-go','--stage=render','--base=file://$(dirname $fx)/','--root=$(dirname $fx)','$fx'],capture_output=True)
c=r.stdout.split(); open('$S/out/$name-$l.pdf','wb').write(bytes(map(int,c[1:])))"
  pdftoppm -r 96 -png -f 1 -l 1 $S/out/$name-$l.pdf $S/out/$name-$l
done
ls $S/out | grep $name
