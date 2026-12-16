#!/bin/sh
# bench.sh OUT ROUNDS: base-plain vs new-plain Go drivers, interleaved (base, new, base, new...),
# CPU user+sys a run (/usr/bin/time -p): the 24-chapter bench book, the 200-page financial report
# (margin boxes on every page), and 100 small documents (summed a round). Bytes compared each run.
S=/private/tmp/claude-501/-Users-raystubbs-Projects--3sln-nome/aa0e798a-4fbb-4cd5-a29e-fc749290701e/scratchpad/d1768
R=/Users/raystubbs/Projects/@3sln/nome/.claude/worktrees/agent-a13e8d70c7f6e2e1a
out=$1; rounds=$2
cpu() { # cpu DRIVER INPUT -> seconds; output sha into $S/bench/sha-DRIVER
  /usr/bin/time -p "$S/$1" --base=https://example.org/d/ --root="$R/test" --stage=render "$2" 2> "$S/bench/t.txt" > "$S/bench/o-$1"
  awk '/^user/{u=$2} /^sys/{s=$2} END{printf "%.3f", u+s}' "$S/bench/t.txt"
}
: > "$out"
for r in $(seq 1 "$rounds"); do
  for doc in book24 finf200; do
    for d in base-plain new-plain; do
      c=$(cpu $d "$S/bench/$doc.html")
      echo "$doc $d $c" >> "$out"
    done
    cmp -s "$S/bench/o-base-plain" "$S/bench/o-new-plain" || echo "$doc BYTES-DIFFER" >> "$out"
  done
  ta=0; tb=0
  for i in $(seq 0 99); do
    a=$(cpu base-plain "$S/bench/small-$i.html"); b=$(cpu new-plain "$S/bench/small-$i.html")
    ta=$(echo "$ta + $a" | bc); tb=$(echo "$tb + $b" | bc)
  done
  echo "small100 base-plain $ta" >> "$out"; echo "small100 new-plain $tb" >> "$out"
done
echo BENCH-DONE >> "$out"
