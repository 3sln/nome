S=/private/tmp/claude-501/-Users-raystubbs-Projects--3sln-nome/aa0e798a-4fbb-4cd5-a29e-fc749290701e/scratchpad/d1768
R=/Users/raystubbs/Projects/@3sln/nome/.claude/worktrees/agent-a13e8d70c7f6e2e1a
# one INPUT DRIVER...: rc and sha16 of each driver's --stage=render output, same/DIFF, first panic line.
one() {
  f=$1; shift
  line="$f"; first=""; same=same; msg=""
  for d in "$@"; do
    tmp=$(mktemp $S/sw.XXXXXX)
    "$R/kin/scripts/cap" 300 "$S/$d" --base=https://example.org/d/ --root="$R/test" --stage=render $EXTRA "$R/$f" > "$tmp.o" 2> "$tmp"
    rc=$?
    h=$(shasum < "$tmp.o" | cut -c1-16)
    [ -z "$first" ] && first=$h
    [ "$h" != "$first" ] && same=DIFF
    m=$(grep -a -m1 'D176[89]\|panic' "$tmp" | cut -c1-160)
    [ -n "$m" ] && msg="$msg [$d: $m]"
    line="$line $d=$rc:$h"
    rm -f "$tmp" "$tmp.o"
  done
  echo "$line $same$msg"
}
