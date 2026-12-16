#!/bin/sh
# classes.sh OUT: every tracked input's page classes (cls1.sh), $EXTRA passed through.
S=/private/tmp/claude-501/-Users-raystubbs-Projects--3sln-nome/aa0e798a-4fbb-4cd5-a29e-fc749290701e/scratchpad/d1768
xargs -P 6 -n 1 "$S/cls1.sh" < "$S/inputs.txt" > "$1" 2>&1
echo CLASSES-DONE >> "$1"
