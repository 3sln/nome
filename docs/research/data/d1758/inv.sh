#!/bin/sh
# inv.sh DRIVER INPUT LOG: one lazy render with the inventory harness; output's sha, stderr to LOG.
S=/private/tmp/claude-501/-Users-raystubbs-Projects--3sln-nome/aa0e798a-4fbb-4cd5-a29e-fc749290701e/scratchpad/d1758
d=$1; in=$2; log=$3
NOME_RENDER_LAZY=1 /usr/bin/time -l "$d" --stage=render "$in" > "$S/o-inv.txt" 2> "$log"
echo "rc=$? sha=$(shasum "$S/o-inv.txt" | cut -c1-12)"
rm -f "$S/o-inv.txt"
