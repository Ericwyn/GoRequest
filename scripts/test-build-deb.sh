#!/bin/sh
# Real package smoke test; no installation, root, display or external service.
set -eu
ROOT=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)
TMP=$(mktemp -d "${TMPDIR:-/tmp}/goto-deb-test.XXXXXX")
trap 'rm -rf -- "$TMP"' EXIT
trap 'exit 130' INT
trap 'exit 143' TERM
fail() { echo "FAIL: $*" >&2; exit 1; }
ARCH=$(go env GOHOSTARCH)
case "$ARCH" in amd64|arm64) ;; *) fail "unsupported host architecture: $ARCH" ;; esac
SCRIPT="$ROOT/scripts/build-deb.sh"
sh -n "$SCRIPT"
sh "$SCRIPT" --help >/dev/null
# Run outside the checkout, with a spaced output path and a pre-release tag.
(cd "$TMP" && sh "$SCRIPT" --version v1.2.3-beta.1+test --arch "$ARCH" --output "$TMP/output directory")
DEB="$TMP/output directory/goto-desktop_1.2.3~beta.1+test_${ARCH}.deb"
[ -s "$DEB" ] || fail "package missing"
[ "$(dpkg-deb -f "$DEB" Package)" = goto-desktop ] || fail "wrong package name"
[ "$(dpkg-deb -f "$DEB" Version)" = '1.2.3~beta.1+test' ] || fail "wrong Debian version"
[ "$(dpkg-deb -f "$DEB" Architecture)" = "$ARCH" ] || fail "wrong architecture"
dpkg --compare-versions '1.2.3~beta.1+test' lt 1.2.3 || fail "pre-release sorts after final"
dpkg-deb -c "$DEB" > "$TMP/contents"
# Every archive member, not just its files, must be owned by root:root.
awk '$2 != "root/root" { bad=1 } END { exit bad }' "$TMP/contents" || fail "incorrect ownership"
dpkg-deb -x "$DEB" "$TMP/extracted"
BIN="$TMP/extracted/usr/bin/goto-desktop"
[ -x "$BIN" ] || fail "binary not executable"
"$BIN" -h > "$TMP/help" 2>&1
grep -q -- '-project' "$TMP/help" || fail "binary does not start"
go version -m "$BIN" > "$TMP/build-info"
# -trimpath omits the linker command from go version -m. Check the injected
# version in the compiled binary instead of expecting omitted build metadata.
python3 - "$BIN" <<'PYVERSION'
import sys
if b'1.2.3-beta.1+test' not in open(sys.argv[1], 'rb').read():
    sys.exit('FAIL: app version not injected')
PYVERSION
[ -s "$TMP/extracted/usr/share/icons/hicolor/512x512/apps/goto.png" ] || fail "icon missing"
cmp "$ROOT/LICENSE" "$TMP/extracted/usr/share/doc/goto-desktop/LICENSE" || fail "license differs"
cmp "$ROOT/NOTICE" "$TMP/extracted/usr/share/doc/goto-desktop/NOTICE" || fail "notice differs"
DESKTOP="$TMP/extracted/usr/share/applications/goto.desktop"
grep -qx 'Exec=goto-desktop' "$DESKTOP" || fail "launcher does not target binary"
grep -qx 'Icon=goto' "$DESKTOP" || fail "launcher does not reference the packaged icon"
grep -qx 'StartupWMClass=goto-desktop' "$DESKTOP" || fail "launcher does not match the GTK window class"
if command -v desktop-file-validate >/dev/null 2>&1; then desktop-file-validate "$DESKTOP"; fi
for args in '--arch riscv64' '--version invalid' '--version v1.2.3-01' '--output' '--unknown'; do
  # Intentional splitting: these fixed test cases contain separate arguments.
  if sh "$SCRIPT" $args > "$TMP/error" 2>&1; then fail "invalid arguments accepted: $args"; fi
done
if DEB_MAINTAINER="bad
injected" sh "$SCRIPT" --output "$TMP/bad" > "$TMP/error" 2>&1; then fail "multiline control field accepted"; fi
# A failed compiler must not overwrite an existing package or leak staging.
cp "$DEB" "$TMP/original.deb"
mkdir "$TMP/fake-bin"
printf '#!/bin/sh\nexit 42\n' > "$TMP/fake-bin/go"
chmod 755 "$TMP/fake-bin/go"
if PATH="$TMP/fake-bin:$PATH" sh "$SCRIPT" --version v1.2.3-beta.1+test --arch "$ARCH" --output "$TMP/output directory" > "$TMP/error" 2>&1; then fail "compiler failure ignored"; fi
cmp "$DEB" "$TMP/original.deb" || fail "failed build replaced successful package"
if find "$TMP/output directory" -name '.goto-deb.*' -print | grep -q .; then fail "temporary staging leaked"; fi
printf '\nPASS: .deb metadata, payload, launcher/icon/WM class, version, ownership and argument checks\n'
