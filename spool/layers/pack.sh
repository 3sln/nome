#!/bin/sh
# Build ONE spool layer from already-verified downloads. Runs inside the pinned
# debian:bookworm-slim image (the runner's own base) with --network none:
#
#     pack.sh LAYER FILE...      FILEs are under /dl (read-only)
#
# Writes /out/layer.tar.gz: a gzip OCI layer whose entries all live under
# opt/, which the runner unpacks at /workspace/opt. ustar (the runner refuses
# GNU @LongLink and pax headers), sorted, mtime 0,
# root-owned, `gzip -n` -- so the same inputs give the same digest and the
# runner's cache hits across rebuilds. Every absolute symlink a package ships
# is rewritten relative to its own root (the runner only accepts links that
# stay inside /workspace).
set -eu
layer=$1; shift
S=/stage/opt
mkdir -p "$S"

relink() { # relink ROOT -- absolute symlinks under ROOT become ROOT-relative
  find "$1" -type l | while read -r l; do
    t=$(readlink "$l")
    case "$t" in /*) ln -sfn "$(realpath -m --relative-to="$(dirname "$l")" "$1$t")" "$l" ;; esac
  done
}

debs() { # debs ROOT FILE... -- extract .debs into ROOT, drop docs
  root=$1; shift
  mkdir -p "$root"
  for d in "$@"; do dpkg-deb -x "/dl/$d" "$root"; done
  rm -rf "$root/usr/share/doc" "$root/usr/share/man" "$root/usr/share/info" \
         "$root/usr/share/lintian" "$root/usr/share/bug" "$root/usr/share/locale"
  relink "$root"
}

case "$layer" in
go)
  tar -xzf "/dl/$1" -C "$S"
  rm -rf "$S/go/test" "$S/go/doc" "$S/go/misc" "$S/go/pkg/tool/linux_amd64/race"* ;;
python)
  tar -xzf "/dl/$1" -C "$S" ;;
rust)
  mkdir -p /tmp/r "$S/rust"
  for f in "$@"; do tar -xzf "/dl/$f" -C /tmp/r; done
  # What each component's install.sh does: every directory a component's
  # `components` file names is merged into the prefix.
  for c in /tmp/r/*/; do
    for comp in $(cat "$c/components"); do cp -a "$c/$comp/." "$S/rust/"; done
  done
  rm -f "$S/rust/manifest-"*
  rm -rf "$S/rust/share/doc" "$S/rust/share/man" "$S/rust/etc" ;;
jdk)
  mkdir -p "$S/jdk" "$S/mustang" "$S/jtools/bin" /tmp/v
  for f in "$@"; do
    case "$f" in
      *jdk*.tar.gz) tar -xzf "/dl/$f" -C "$S/jdk" --strip-components=1 ;;
      *verapdf*.zip) v=$f ;;
      *Mustang*.jar) cp "/dl/$f" "$S/mustang/Mustang-CLI.jar" ;;
    esac
  done
  rm -rf "$S/jdk/lib/src.zip" "$S/jdk/jmods" "$S/jdk/man" "$S/jdk/demo"
  # veraPDF ships only as an IzPack installer; run it headless with the JDK
  # just unpacked (the installed tree is jars plus a POSIX sh launcher).
  (cd /tmp/v && "$S/jdk/bin/jar" xf "/dl/$v")
  cat > /tmp/v/auto.xml <<EOF
<?xml version="1.0" encoding="UTF-8" standalone="no"?>
<AutomatedInstallation langpack="eng">
  <com.izforge.izpack.panels.htmlhello.HTMLHelloPanel id="welcome"/>
  <com.izforge.izpack.panels.target.TargetPanel id="install_dir"><installpath>$S/verapdf</installpath></com.izforge.izpack.panels.target.TargetPanel>
  <com.izforge.izpack.panels.packs.PacksPanel id="sdk_pack_select">
    <pack index="0" name="veraPDF GUI" selected="false"/>
    <pack index="1" name="veraPDF Mac and *nix Scripts" selected="true"/>
    <pack index="2" name="veraPDF Validation model" selected="false"/>
    <pack index="3" name="veraPDF Documentation" selected="false"/>
    <pack index="4" name="veraPDF Sample Plugins" selected="false"/>
  </com.izforge.izpack.panels.packs.PacksPanel>
  <com.izforge.izpack.panels.install.InstallPanel id="install"/>
  <com.izforge.izpack.panels.finish.FinishPanel id="finish"/>
</AutomatedInstallation>
EOF
  "$S/jdk/bin/java" -Djava.awt.headless=true -jar /tmp/v/*/verapdf-izpack-installer-*.jar /tmp/v/auto.xml > /dev/null
  rm -rf "$S/verapdf/Uninstaller"
  printf '#!/bin/sh\nexport JAVA_HOME=/workspace/opt/jdk\nexec /workspace/opt/verapdf/verapdf "$@"\n' > "$S/jtools/bin/verapdf"
  printf '#!/bin/sh\nexec /workspace/opt/jdk/bin/java -jar /workspace/opt/mustang/Mustang-CLI.jar "$@"\n' > "$S/jtools/bin/mustang"
  chmod +x "$S/jtools/bin/"* ;;
dotnet)
  mkdir -p "$S/dotnet"
  tar -xzf "/dl/$1" -C "$S/dotnet"
  # The project templates are never used by a gate. ASP.NET Core stays: a
  # restore resolves its targeting pack even for a console or xunit project
  # (NU1101 Microsoft.AspNetCore.App.Ref without it, and the network is off).
  rm -rf "$S/dotnet/templates" ;;
nuget)
  mkdir -p "$S/nuget"
  for f in "$@"; do cp "/dl/$f" "$S/nuget/${f#*-}"; done ;;
bb)
  mkdir -p "$S/bb"
  tar -xzf "/dl/$1" -C "$S/bb" ;;
sys)
  # bookworm packages the runner's base lacks: gcc (rustc's linker driver),
  # libc6-dev, ICU (for .NET), and compiled locales.
  R=$S/sys/root
  debs "$R" "$@"
  # localedef needs the locale SOURCES at their standard path; this container
  # is thrown away, so install the two data packages into it for real.
  for d in "$@"; do case "$d" in *locales_*|*libc-l10n_*) dpkg-deb -x "/dl/$d" / ;; esac; done
  mkdir -p "$S/sys/locale"
  localedef -i en_US -f UTF-8 "$S/sys/locale/en_US.utf8"
  localedef -i tr_TR -f ISO-8859-9 "$S/sys/locale/tr_TR.iso88599"
  rm -rf "$R/usr/share/i18n" "$R/usr/sbin" "$R/etc/locale.alias"
  # The C library's linker scripts name the static halves by absolute /usr
  # path; those halves live in this root, the shared ones in the base.
  for f in "$R"/usr/lib/x86_64-linux-gnu/*.so; do
    [ -f "$f" ] && [ ! -L "$f" ] && grep -q 'GROUP' "$f" 2>/dev/null &&
      sed -i 's# /usr/lib/x86_64-linux-gnu/# /workspace/opt/sys/root/usr/lib/x86_64-linux-gnu/#g' "$f"
  done
  mkdir -p "$S/sys/bin"
  W=/workspace/opt/sys/root
  for t in cc gcc; do
    printf '#!/bin/sh\nexec %s/usr/bin/x86_64-linux-gnu-gcc-12 -B%s/usr/lib/x86_64-linux-gnu/ -L%s/usr/lib/x86_64-linux-gnu -isystem %s/usr/include/x86_64-linux-gnu -isystem %s/usr/include "$@"\n' \
      "$W" "$W" "$W" "$W" "$W" > "$S/sys/bin/$t"
  done
  # glibc's `locale -a` reads only the system archive, never LOCPATH; the
  # gates' locale-bytes asks it what is installed.
  cat > "$S/sys/bin/locale" <<'EOF'
#!/bin/sh
if [ "${1:-}" = "-a" ]; then printf 'C\nC.utf8\nPOSIX\n'; ls "${LOCPATH:-/workspace/opt/sys/locale}"; exit 0; fi
exec /usr/bin/locale "$@"
EOF
  chmod +x "$S/sys/bin/"* ;;
pdftools)
  # Ubuntu 24.04's Poppler and qpdf with their WHOLE closure, glibc included,
  # run through that closure's own loader so nothing mixes with the base.
  R=$S/pdftools/root
  debs "$R" "$@"
  ld=$(cd "$R" && for p in usr/lib/x86_64-linux-gnu/ld-linux-x86-64.so.2 lib/x86_64-linux-gnu/ld-linux-x86-64.so.2; do [ -e "$p" ] && { echo "$p"; break; }; done)
  [ -n "$ld" ] || { echo "pack: no loader in the noble closure" >&2; exit 1; }
  W=/workspace/opt/pdftools/root
  sed -i -e "s#<dir>/usr/share/fonts</dir>#<dir>$W/usr/share/fonts</dir>#" \
         -e "s#<cachedir>/var/cache/fontconfig</cachedir>#<cachedir>/tmp/nome-fontconfig</cachedir>#" "$R/etc/fonts/fonts.conf"
  mkdir -p "$S/pdftools/bin"
  for b in "$R"/usr/bin/*; do
    n=$(basename "$b")
    printf '#!/bin/sh\nexport FONTCONFIG_FILE=%s/etc/fonts/fonts.conf GCONV_PATH=%s/usr/lib/x86_64-linux-gnu/gconv\nexec %s/%s --library-path %s/usr/lib/x86_64-linux-gnu:%s/lib/x86_64-linux-gnu --argv0 %s %s/usr/bin/%s "$@"\n' \
      "$W" "$W" "$W" "$ld" "$W" "$W" "$n" "$W" "$n" > "$S/pdftools/bin/$n"
  done
  chmod +x "$S/pdftools/bin/"* ;;
*) echo "pack: unknown layer $layer" >&2; exit 2 ;;
esac

find /stage -name '__pycache__' -prune -exec rm -rf {} +
tar --format=ustar --sort=name --mtime=@0 --owner=0 --group=0 --numeric-owner -C /stage -cf /tmp/layer.tar opt
gzip -n -6 < /tmp/layer.tar > /out/layer.tar.gz
echo "  ok   $layer $(du -sm /stage | cut -f1) MiB unpacked, $(($(stat -c %s /out/layer.tar.gz) / 1048576)) MiB gzip"
