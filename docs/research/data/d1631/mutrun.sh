#!/bin/bash
# bake each mutant, push a remote `engine` snapshot, restore; the watchers run on in the background.
W=/Users/raystubbs/Projects/@3sln/nome/.claude/worktrees/agent-abf3483b838942042
S=/private/tmp/claude-501/-Users-raystubbs-Projects--3sln-nome/aa0e798a-4fbb-4cd5-a29e-fc749290701e/scratchpad/d1631
cd $W
mkdir -p $S/mut
echo "d1631 mutants $$" > .mutation-lock
cur=""
restore() {
  if [ -n "$cur" ]; then python3 $S/mutate.py restore $cur; kin/scripts/emit > /dev/null 2>&1; cur=""; fi
  rm -f $W/.mutation-lock
}
trap restore EXIT
for m in "$@"; do
  python3 $S/mutate.py apply $m || exit 1
  cur=$m
  kin/scripts/emit > $S/mut/$m.emit 2>&1 || { echo "emit failed $m"; tail -5 $S/mut/$m.emit; restore; exit 1; }
  nohup kin/scripts/remote-gates engine > $S/mut/$m.txt 2>&1 &
  echo "$m watcher $!" >> $S/mut/pids.txt
  n=0
  until grep -q "pushed ci-tmp" $S/mut/$m.txt 2>/dev/null; do
    sleep 3; n=$((n+1))
    if [ $n -gt 200 ]; then echo "no push for $m"; break; fi
    if ! kill -0 $! 2>/dev/null; then echo "watcher died $m"; break; fi
  done
  python3 $S/mutate.py restore $m; cur=""
  kin/scripts/emit > /dev/null 2>&1
  echo "launched $m"
done
rm -f $W/.mutation-lock
git -C $W status --short | grep -v "^ M gen/\|^ M kin/\|^ M SPEC\|^ M ROADMAP\|^?? docs" || true
