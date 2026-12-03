#!/bin/sh
# Build a minimal, unsigned, development-only GoTo.app on macOS.
#
# This wires the generated icon as a real bundle resource (CFBundleIconFile +
# Contents/Resources/goto.icns) next to the built executable. It is NOT a
# signed/notarized release or an installer/DMG: it is the smallest reproducible
# .app that lets Finder / the Dock pick up the app icon for local runs.
#
# Requirements: Go, macOS stock tools, and a .icns from make-macos-icon.sh.
#   sh scripts/make-macos-icon.sh
#   sh scripts/make-macos-app.sh [output-dir]     # default: ./bin
#
# The built app is an untracked build artifact (bin/ is gitignored). Nothing
# here touches signing identities, keychains, or the user's real app windows.
set -eu

ROOT=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)
OUT=${1:-"$ROOT/bin"}
APP="$OUT/GoTo.app"
ICNS="$ROOT/assets/brand/goto.icns"

# mygo.json is the only version source. Read it with macOS's stock plutil so
# this development bundle cannot drift from the release metadata.
VERSION=$(plutil -extract version raw -o - "$ROOT/mygo.json")
case "$VERSION" in
  v*) VERSION=${VERSION#v} ;;
esac
if ! printf '%s\n' "$VERSION" | grep -Eq '^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)(-[0-9A-Za-z-]+(\.[0-9A-Za-z-]+)*)?([+][0-9A-Za-z-]+(\.[0-9A-Za-z-]+)*)?$'; then
  echo "invalid version in mygo.json: $VERSION" >&2
  exit 1
fi

if [ ! -f "$ICNS" ]; then
  echo "missing $ICNS; run: sh scripts/make-macos-icon.sh" >&2
  exit 1
fi

mkdir -p "$APP/Contents/MacOS" "$APP/Contents/Resources"

cat > "$APP/Contents/Info.plist" <<PLIST
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>CFBundleName</key>               <string>GoTo</string>
  <key>CFBundleDisplayName</key>        <string>GoTo</string>
  <key>CFBundleIdentifier</key>         <string>io.github.ericwyn.goto</string>
  <key>CFBundleExecutable</key>         <string>goto-desktop</string>
  <key>CFBundlePackageType</key>        <string>APPL</string>
  <key>CFBundleIconFile</key>           <string>goto.icns</string>
  <key>CFBundleShortVersionString</key> <string>${VERSION}</string>
  <key>CFBundleVersion</key>            <string>1</string>
  <key>LSMinimumSystemVersion</key>     <string>11.0</string>
  <key>NSHighResolutionCapable</key>   <true/>
</dict>
</plist>
PLIST

cp "$ICNS" "$APP/Contents/Resources/goto.icns"
cp "$ROOT/LICENSE" "$ROOT/NOTICE" "$APP/Contents/Resources/"

# Validate the plist with the stock tool; fail loudly on malformed packaging.
plutil -lint "$APP/Contents/Info.plist" >/dev/null

# The build is last: this branch may carry unrelated in-progress compile
# errors from other tasks (e.g. parallel work on diagnostics / Mock), and an
# incomplete bundle should not be left looking finished. Fix the reported
# errors in their owning tasks, then re-run; this script never patches them.
if ! (cd "$ROOT" && go build -o "$APP/Contents/MacOS/goto-desktop" ./cmd/goto-desktop); then
  echo "go build failed; no runnable executable was produced (bundle metadata/icon are still in place)" >&2
  echo "resolve compile errors in their owning tasks, then re-run this script" >&2
  exit 1
fi

echo "built $APP"
echo "icon:  $APP/Contents/Resources/goto.icns (CFBundleIconFile)"
echo "run:   open \"$APP\" --args -project \"$ROOT/examples/sample-project\""
