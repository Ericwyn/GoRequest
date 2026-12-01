#!/bin/sh
# Build a native Linux .deb without root, installation, or the MyGo CLI.
set -eu

ROOT=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)
OUT="$ROOT/bin"
VERSION=${VERSION:-}
ARCH=${ARCH:-}
MAINTAINER=${DEB_MAINTAINER:-GoTo contributors <noreply@github.com>}

usage() {
  cat <<'HELP'
Usage: sh scripts/build-deb.sh [--version VERSION] [--arch amd64|arm64] [--output DIR]

Defaults: version from mygo.json, host Go architecture, output ./bin.
Environment: VERSION, ARCH, DEB_MAINTAINER, SOURCE_DATE_EPOCH, standard Go settings.
Version accepts SemVer (optionally prefixed with v); pre-releases sort before final.
Builds only; does not install the package or publish it. Run on Linux with Go,
python3 and dpkg-deb (Debian/Ubuntu: apt install dpkg-dev python3).
HELP
}
fail() { printf '%s\n' "error: $*" >&2; exit 1; }
while [ "$#" -gt 0 ]; do
  case "$1" in
    -h|--help) usage; exit 0 ;;
    --version|--arch|--output)
      [ "$#" -ge 2 ] && [ -n "$2" ] || fail "$1 needs a value"
      case "$1" in
        --version) VERSION=$2 ;;
        --arch) ARCH=$2 ;;
        --output) OUT=$2 ;;
      esac
      shift 2 ;;
    *) fail "unknown argument: $1 (see --help)" ;;
  esac
done
[ "$(uname -s)" = Linux ] || fail "build-deb.sh must run on Linux"
for tool in go python3 dpkg dpkg-deb install du gzip mktemp awk; do
  command -v "$tool" >/dev/null 2>&1 || fail "missing tool: $tool"
done
[ -n "$ARCH" ] || ARCH=$(go env GOHOSTARCH)
case "$ARCH" in amd64|arm64) ;; *) fail "unsupported architecture: $ARCH (use amd64 or arm64)" ;; esac

# Parse JSON rather than grepping a line; reject whitespace/control characters
# before values can enter linker flags, a control file, or an output filename.
VERSION=$(python3 - "$ROOT/mygo.json" "$VERSION" <<'PY'
import json, re, sys
version = sys.argv[2] or json.load(open(sys.argv[1], encoding='utf-8'))['version']
pattern = r'v?(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)(?:-([0-9A-Za-z-]+(?:\.[0-9A-Za-z-]+)*))?(?:\+([0-9A-Za-z-]+(?:\.[0-9A-Za-z-]+)*))?'
match = re.fullmatch(pattern, version) if isinstance(version, str) else None
if not match:
    sys.exit('error: version must be SemVer, for example 1.2.3 or v1.2.3-beta.1')
if match[4] and any(x.isdigit() and len(x) > 1 and x[0] == '0' for x in match[4].split('.')):
    sys.exit('error: numeric pre-release identifiers cannot have leading zeroes')
print(version.removeprefix('v'))
PY
)
DEB_VERSION=$(python3 - "$VERSION" <<'PYVERSION'
import sys
base, plus, build = sys.argv[1].partition('+')
print(base.replace('-', '~', 1) + plus + build)
PYVERSION
)
dpkg --validate-version "$DEB_VERSION" >/dev/null
case "$MAINTAINER" in *"
"*|*"$(printf '\r')"*) fail "DEB_MAINTAINER must be a single line" ;; esac
[ -f "$ROOT/assets/brand/goto-512.png" ] || fail "missing app icon"
[ -f "$ROOT/LICENSE" ] || fail "missing LICENSE"
[ -f "$ROOT/NOTICE" ] || fail "missing NOTICE"

mkdir -p -- "$OUT"
OUT=$(CDPATH= cd -- "$OUT" && pwd)
# Build in a private temporary directory. Failed builds never leave a plausible
# final .deb behind, nor remove a previously successful package.
TMP=$(mktemp -d "$OUT/.goto-deb.XXXXXX")
trap 'rm -rf -- "$TMP"' EXIT
trap 'exit 130' INT
trap 'exit 143' TERM
STAGE="$TMP/package"
install -d "$STAGE/DEBIAN" "$STAGE/usr/bin" "$STAGE/usr/share/applications" \
  "$STAGE/usr/share/icons/hicolor/512x512/apps" "$STAGE/usr/share/doc/goto-desktop"

SOURCE_REVISION=""
# Only claim an exact public revision for a clean checkout. Local dirty builds
# link to the project, never to an unrelated commit advertised as their source.
if [ -z "$(git -C "$ROOT" status --porcelain 2>/dev/null)" ]; then
  SOURCE_REVISION=$(git -C "$ROOT" rev-parse --verify HEAD 2>/dev/null || true)
fi
printf 'Building GoTo %s for linux/%s ...\n' "$VERSION" "$ARCH"
(cd "$ROOT" && GOOS=linux GOARCH="$ARCH" CGO_ENABLED=0 go build -trimpath \
  -ldflags "-s -w -X github.com/Ericwyn/goto/internal/desktop.buildVersion=$VERSION -X github.com/Ericwyn/goto/internal/desktop.buildSourceRevision=$SOURCE_REVISION" \
  -o "$STAGE/usr/bin/goto-desktop" ./cmd/goto-desktop)
chmod 755 "$STAGE/usr/bin/goto-desktop"
install -m 644 "$ROOT/assets/brand/goto-512.png" "$STAGE/usr/share/icons/hicolor/512x512/apps/goto.png"
install -m 644 "$ROOT/LICENSE" "$STAGE/usr/share/doc/goto-desktop/LICENSE"
install -m 644 "$ROOT/NOTICE" "$STAGE/usr/share/doc/goto-desktop/NOTICE"
cat "$ROOT/NOTICE" "$ROOT/LICENSE" > "$STAGE/usr/share/doc/goto-desktop/copyright"
cat > "$STAGE/usr/share/applications/goto.desktop" <<'DESKTOP'
[Desktop Entry]
Type=Application
Name=GoTo
GenericName=API Client
Comment=Native HTTP API client
Comment[zh_CN]=原生 HTTP 接口调试工具
Exec=goto-desktop
TryExec=goto-desktop
Icon=goto
StartupWMClass=goto-desktop
Terminal=false
Categories=Development;
Keywords=HTTP;API;REST;GraphQL;WebSocket;
DESKTOP
if command -v desktop-file-validate >/dev/null 2>&1; then
  desktop-file-validate "$STAGE/usr/share/applications/goto.desktop"
fi
cat > "$TMP/changelog" <<CHANGELOG
goto-desktop ($DEB_VERSION) unstable; urgency=medium

  * Local build from the GoTo source checkout.

 -- $MAINTAINER  Thu, 01 Jan 1970 00:00:00 +0000
CHANGELOG
gzip -n -9 -c "$TMP/changelog" > "$STAGE/usr/share/doc/goto-desktop/changelog.Debian.gz"
SIZE=$(du -sk "$STAGE/usr" | awk '{print $1}')
# MyGo loads these libraries dynamically, so ldd/dpkg-shlibdeps alone cannot
# discover them. GTK's package pulls its GLib/GDK/ATK/Pixbuf dependencies in.
cat > "$STAGE/DEBIAN/control" <<CONTROL
Package: goto-desktop
Version: $DEB_VERSION
Section: devel
Priority: optional
Architecture: $ARCH
Maintainer: $MAINTAINER
Installed-Size: $SIZE
Depends: libc6, libgtk-3-0 (>= 3.22) | libgtk-3-0t64, libpango-1.0-0, libpangocairo-1.0-0, libcairo2, libepoxy0, libsecret-1-0, ca-certificates
Recommends: fonts-noto-cjk
Homepage: https://github.com/Ericwyn/goto
Description: Native HTTP API client
 Debug HTTP APIs, manage environments and credentials, and edit requests
 in a native desktop interface built with Go and MyGo.
CONTROL
chmod 644 "$STAGE/DEBIAN/control" "$STAGE/usr/share/applications/goto.desktop" \
  "$STAGE/usr/share/doc/goto-desktop/changelog.Debian.gz"
PACKAGE="goto-desktop_${DEB_VERSION}_${ARCH}.deb"
dpkg-deb --root-owner-group -Zxz --build "$STAGE" "$TMP/$PACKAGE"
mv -- "$TMP/$PACKAGE" "$OUT/$PACKAGE"
printf '\nBuilt: %s\nInstall: sudo apt install "%s"\n' "$OUT/$PACKAGE" "$OUT/$PACKAGE"
