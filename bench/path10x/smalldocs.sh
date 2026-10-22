#!/bin/sh
# bench/path10x/smalldocs.sh [n] -- THE "MANY SMALL DOCUMENTS" WORKLOAD
# (`docs/research/path-to-10x.md` §0, SPEC §1.3): n (default 1000)
# deterministic one- or two-page invoices/letters (`smalldoc.py`), rendered
# four ways:
#
#   1. nome, ONE PROCESS, back to back (Rust: `smalldocs.rs`, thread CPU;
#      Go: `smalldocsgo.go`, wall-clock -- a dedicated single-threaded
#      process, so the two agree to within a percent, `chrome-baseline.md`).
#   2. nome, ONE OS PROCESS A DOCUMENT (`driver-go`/`driver-rust
#      --stage=render`, `/usr/bin/time -l`), the shape a request-per-process
#      deployment takes.
#   3. Headless Chrome, kept warm, over the DevTools protocol, FULL JOB per
#      document (navigate+load+print, `ps` whole-process-tree CPU delta --
#      the fix `kin/scripts/chromebench` now carries too, path-to-10x.md's
#      "Correction 1": the old window opened after the load event and
#      undercounted Chrome's parse/style/layout).
#
# Chrome and nome's per-process arm are INTERLEAVED, one document at a time
# (Chrome, then Go, then Rust), the same discipline `chromebench interleave`
# uses on the book, so a load spike lands on all three about equally rather
# than on whichever engine happens to be running.
#
# NOT A GATE: exits 0 regardless, not wired into `bb.edn`.
set -e
cd "$(dirname "$0")/../.."
repo=$(pwd)
N=${1:-1000}

command -v python3 > /dev/null || { echo "  SKIP python3 not on PATH"; exit 0; }

find_chrome() {
  if [ -n "$NOME_CHROME" ]; then echo "$NOME_CHROME"; return; fi
  for c in \
    "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome" \
    "/Applications/Chromium.app/Contents/MacOS/Chromium" \
    chrome-headless-shell chromium chromium-browser google-chrome; do
    if [ -x "$c" ] 2>/dev/null || command -v "$c" > /dev/null 2>&1; then echo "$c"; return; fi
  done
}
CHROME=$(find_chrome)

work=$(mktemp -d "${TMPDIR:-/tmp}/nome-smalldocs.XXXXXX")
cdppid=
trap '[ -z "$cdppid" ] || kill "$cdppid" 2>/dev/null || true; chmod -R u+w "$work" 2>/dev/null; rm -rf "$work"' EXIT
font="$repo/test/fonts/LiberationSansBold.ttf"

echo "  generating $N documents (smalldoc.py: invoices and letters, mixed)..."
docdir="$work/docs"; mkdir -p "$docdir/fonts"; cp "$font" "$docdir/fonts/"
i=0
while [ "$i" -lt "$N" ]; do
  python3 bench/path10x/smalldoc.py "$i" > "$docdir/doc$i.html"
  i=$((i + 1))
done
# Chrome's copy needs the matched page box, same one extra `@page` rule
# `chromebench` appends -- everything else about the bytes is identical.
cdir="$work/chromedocs"; mkdir -p "$cdir/fonts"; cp "$font" "$cdir/fonts/"
i=0
while [ "$i" -lt "$N" ]; do
  python3 - "$docdir/doc$i.html" "$cdir/doc$i.html" <<'PYEOF'
import sys
html = open(sys.argv[1], encoding="utf-8").read()
html = html.replace("</head>", '<style>@page { size: 637.5px 825px; margin: 0 }</style></head>', 1)
open(sys.argv[2], "w", encoding="utf-8").write(html)
PYEOF
  i=$((i + 1))
done

echo "  building nome's drivers once (go/rust; Rust with the driver's release flags)..."
kin/scripts/driver build "$work/nomebin" > /dev/null
rflags=$(kin/scripts/driver rustflags)
GO_BIN="$work/nomebin/driver-go"
RUST_BIN="$work/nomebin/driver-rust"

echo "  building the one-process harnesses (smalldocs.rs, smalldocsgo.go)..."
mkdir -p "$work/rs"
cp -r "$work/nomebin/build/rust/nome" "$work/nomebin/build/rust/"*.rs "$work/rs/" 2>/dev/null
rm -f "$work/rs/main.rs"
cp bench/path10x/smalldocs.rs "$work/rs/main.rs"
(cd "$work/rs" && rustc --edition 2021 $rflags -o "$work/smalldocs-rust" main.rs 2> "$work/rustc.log") \
  || { echo "  SKIP rust one-process harness did not build:"; tail -20 "$work/rustc.log"; RUST_BIN=; }

mkdir -p "$work/go"
./kin/scripts/emit > /dev/null
for m in $(ls gen/go); do mkdir -p "$work/go/$m"; cp "gen/go/$m/$m.go" "$work/go/$m/"; done
for h in host/go/*/; do m=$(basename "$h"); mkdir -p "$work/go/$m"; cp "$h"*.go "$work/go/$m/"; done
printf 'module nome\n\ngo 1.21\n' > "$work/go/go.mod"
cp bench/path10x/smalldocsgo.go "$work/go/main.go"
(cd "$work/go" && go build -o "$work/smalldocs-go" .) \
  || { echo "  SKIP go one-process harness did not build"; }

echo
echo "  === 1. nome, one process, $N documents back to back ==="
if [ -x "$work/smalldocs-rust" ]; then
  "$work/smalldocs-rust" "$docdir" "$repo/test" "$N" 2>&1 | sed 's/^/  /'
fi
if [ -x "$work/smalldocs-go" ]; then
  tlog="$work/time-go1p.log"
  /usr/bin/time -l "$work/smalldocs-go" "$docdir" "$repo/test" "$N" 2> "$tlog" || true
  grep -v '^\s*[0-9]' "$tlog" | sed 's/^/  /' | grep -v real | grep -v 'maximum resident' || true
  awk '{ for (i=1;i<=NF;i+=2) { if ($(i+1)=="real") r=$i; else if ($(i+1)=="user") u=$i; else if ($(i+1)=="sys") s=$i } } END { if (u!="") printf "  go-oneprocess   /usr/bin/time: real %ss  cpu(user+sys) %.3fs\n", r, u+s }' "$tlog"
fi

ints_to_pdf() {
  python3 - "$1" "$2" <<'PYEOF'
import sys
try:
    vals = open(sys.argv[1]).read().split()
    n = int(vals[0]); data = bytes(int(x) for x in vals[1:1 + n])
    open(sys.argv[2], "wb").write(data)
except Exception as e:
    sys.stderr.write(f"ints_to_pdf: {e}\n")
PYEOF
}
render_once() {
  bin=$1; book=$2; out=$3
  tlog=$(mktemp "$work/time.XXXXXX")
  /usr/bin/time -l "$bin" --base="https://example.org/d/" --root="$repo/test" --stage=render "$book" \
    > "$work/stream" 2>"$tlog" || true
  awk '{ for (i=1;i<=NF;i+=2) { if ($(i+1)=="real") real=$i; else if ($(i+1)=="user") user=$i; else if ($(i+1)=="sys") sys=$i } } END {printf "%s %s %s\n", real, user, sys}' "$tlog"
  ints_to_pdf "$work/stream" "$out" 2>/dev/null || true
  rm -f "$tlog"
}

echo
echo "  === 2 & 3. per-process nome and Chrome (CDP, full job), interleaved one document at a time ==="
if [ -z "$CHROME" ]; then
  echo "  SKIP no headless Chrome/Chromium found -- per-process/Chrome arms skipped"
else
  echo "  chrome: $("$CHROME" --disable-features=MacAppCodeSignClone --version 2>/dev/null || echo "$CHROME")"
  command -v node > /dev/null 2>&1 || { echo "  SKIP node not on PATH (needs it for the CDP arm)"; exit 0; }
  port=$((9400 + ($$ % 300)))
  udata=$(mktemp -d "$work/udata.XXXXXX")
  "$CHROME" --disable-features=MacAppCodeSignClone --headless --disable-gpu --no-sandbox --remote-debugging-port="$port" \
    --user-data-dir="$udata" about:blank > "$work/chrome.log" 2>&1 &
  cdppid=$!
  tries=0
  until curl -s -o /dev/null "http://127.0.0.1:$port/json/version"; do
    tries=$((tries + 1))
    [ "$tries" -gt 50 ] && { echo "  SKIP chrome did not open the devtools port"; kill "$cdppid" 2>/dev/null; exit 0; }
    sleep 0.1
  done

  gocpu="$work/go.tsv"; rustcpu="$work/rust.tsv"; chromecpu="$work/chrome.tsv"
  : > "$gocpu"; : > "$rustcpu"; : > "$chromecpu"
  echo "  load average at start: $(uptime | sed 's/.*load average[s]*: //')"
  i=0
  while [ "$i" -lt "$N" ]; do
    out=$(node bench/path10x/smalldocscdp.mjs "http://127.0.0.1:$port" "$cdppid" "$cdir" 1 "$i" \
          2>"$work/cdp-err-$i.log")
    cc=$(echo "$out" | python3 -c "import sys,json; print(json.load(sys.stdin)['full_cpu'])" 2>/dev/null || echo "")
    [ -n "$cc" ] && echo "$cc" >> "$chromecpu"
    if [ -x "$GO_BIN" ]; then
      line=$(render_once "$GO_BIN" "$docdir/doc$i.html" "$work/go-$i.pdf")
      set -- $line; echo "$(python3 -c "print(f'{$2+$3:.4f}')")" >> "$gocpu"
      rm -f "$work/go-$i.pdf"
    fi
    if [ -x "$RUST_BIN" ]; then
      line=$(render_once "$RUST_BIN" "$docdir/doc$i.html" "$work/rust-$i.pdf")
      set -- $line; echo "$(python3 -c "print(f'{$2+$3:.4f}')")" >> "$rustcpu"
      rm -f "$work/rust-$i.pdf"
    fi
    i=$((i + 1))
  done
  kill "$cdppid" 2>/dev/null || true
  echo "  load average at end: $(uptime | sed 's/.*load average[s]*: //')"

  summarize() {
    tag=$1; file=$2
    python3 -c "
import statistics
vals=[float(x) for x in open('$file') if x.strip()]
if not vals:
    print('  $tag  no data'); raise SystemExit
tot=sum(vals); med=statistics.median(vals)
if tot == 0:
    print('  $tag  CPU below per-process timer resolution'); raise SystemExit
print(f'  {\"$tag\":14s} n={len(vals):5d}  total_cpu={tot:8.3f}s  median/doc={med*1000:7.2f}ms  docs/cpu-s={len(vals)/tot:8.1f}')
"
  }
  echo
  echo "  === summary: $N small documents (invoices/letters), per-process + Chrome full job ==="
  summarize "chrome-cdp" "$chromecpu"
  summarize "nome-go" "$gocpu"
  summarize "nome-rust" "$rustcpu"
fi
