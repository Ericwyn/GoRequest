#!/bin/sh
# Rebuild every GoTo icon from assets/brand/goto-logo.svg.
#
# Kept for existing docs and habits; the work is done by the portable Go
# renderer, which needs neither macOS sips/iconutil nor a browser:
#
#   sh scripts/make-macos-icon.sh      # same as: go run ./scripts/brand-icons
#
# Committed outputs: assets/brand/goto-logo.png, assets/brand/goto-512.png,
# assets/brand/goto.icns, internal/brand/goto-logo.png and
# internal/brand/goto-macos.png.
set -eu

ROOT=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)
cd "$ROOT" && go run ./scripts/brand-icons
