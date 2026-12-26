#!/bin/sh
# run1.sh TAG ARM INPUT LABEL [env...]: one probe run, /usr/bin/time -l; output to m/LABEL.txt
S=/private/tmp/claude-501/s/268018980778/scratchpad/d1912
TAG=$1; ARM=$2; IN=$3; L=$4; shift 4
mkdir -p $S/m
env NOME_SETTING_EAGER_WINDOW_PAGES=1000000 "$@" /usr/bin/time -l $S/bin/${ARM}peak-$TAG $IN $S/m/$L.pdf > $S/m/$L.txt 2>&1
echo "rc=$?" >> $S/m/$L.txt
shasum -a 256 $S/m/$L.pdf | cut -c1-16 >> $S/m/$L.txt
rm -f $S/m/$L.pdf
