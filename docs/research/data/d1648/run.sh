#!/bin/bash
# usage: run.sh out.txt label=dir... -- fixture names
S=/private/tmp/claude-501/-Users-raystubbs-Projects--3sln-nome/aa0e798a-4fbb-4cd5-a29e-fc749290701e/scratchpad/d1648
out=$1; shift
drivers=()
while [ "$1" != "--" ]; do drivers+=("$1"); shift; done
shift
cd $S
: > $out
for f in "$@"; do python3 boxes.py fx/$f.html "${drivers[@]}" >> $out 2>&1; done
cat $out
