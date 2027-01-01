#!/usr/bin/env bash
# Build SniShaper.app (macOS desktop app with the full Wails WebView UI).
#
# Usage (from the repo root or macos/):
#   macos/scripts/bundle-app.sh [--gui <SniShaper-path>] [--cli <snishaper-path>] [--out <dir>]
#
# Steps:
#   1. build the Wails GUI binary (SniShaper) and headless CLI (snishaper)
#      through build.sh unless --gui / --cli reuse binaries built earlier
#   2. assemble SniShaper.app:
#        Contents/MacOS/SniShaper                  Wails desktop app (WebView UI)
#        Contents/Resources/bin/snishaper          headless CLI (proxy engine)
#        Contents/Info.plist
#   3. ad-hoc sign (codesign --sign -); arm64 macOS refuses unsigned binaries
#   4. zip as SniShaper-macos-<arch>.zip
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
OUT_DIR="$ROOT/build/bin/macos"
CLI_BIN=""
GUI_BIN=""

while [ $# -gt 0 ]; do
    case "$1" in
        --cli) CLI_BIN="$2"; shift 2 ;;
        --gui) GUI_BIN="$2"; shift 2 ;;
        --out) OUT_DIR="$2"; shift 2 ;;
        *) echo "unknown argument: $1" >&2; exit 2 ;;
    esac
done

ARCH="$(uname -m)"

goarch_normalize() {
    case "$1" in
        amd64|x86_64) printf '%s' "x64" ;;
        386)          printf '%s' "x86" ;;
        *)            printf '%s' "$1" ;;
    esac
}
GOARCH_NAME="$(goarch_normalize "$(go env GOARCH)")"

# ---- 1. binaries -----------------------------------------------------------
if [ -z "$GUI_BIN" ] || [ -z "$CLI_BIN" ]; then
    echo "[bundle] building macOS binaries ($ARCH)..."
    chmod +x "$ROOT/build.sh"
    "$ROOT/build.sh" --ci --platform darwin --arch "$GOARCH_NAME" --type cli --type gui
fi
if [ -z "$GUI_BIN" ]; then
    GUI_BIN="$ROOT/build/bin/gui/Darwin/$GOARCH_NAME/SniShaper"
fi
if [ -z "$CLI_BIN" ]; then
    CLI_BIN="$ROOT/build/bin/cli/Darwin/$GOARCH_NAME/snishaper"
fi
for bin in "$GUI_BIN" "$CLI_BIN"; do
    if [ ! -x "$bin" ]; then
        echo "[bundle] binary not found or not executable: $bin" >&2
        exit 1
    fi
done

# ---- 2. assemble .app ------------------------------------------------------
APP="$OUT_DIR/SniShaper.app"
rm -rf "$APP"
mkdir -p "$APP/Contents/MacOS" "$APP/Contents/Resources/bin"
cp "$GUI_BIN" "$APP/Contents/MacOS/SniShaper"
cp "$CLI_BIN" "$APP/Contents/Resources/bin/snishaper"
chmod +x "$APP/Contents/MacOS/SniShaper" "$APP/Contents/Resources/bin/snishaper"

cat > "$APP/Contents/Info.plist" <<'PLIST'
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
    <key>CFBundleName</key>
    <string>SniShaper</string>
    <key>CFBundleDisplayName</key>
    <string>SniShaper</string>
    <key>CFBundleIdentifier</key>
    <string>com.snishaper.desktop</string>
    <key>CFBundleVersion</key>
    <string>1</string>
    <key>CFBundleShortVersionString</key>
    <string>1.0</string>
    <key>CFBundlePackageType</key>
    <string>APPL</string>
    <key>CFBundleExecutable</key>
    <string>SniShaper</string>
    <key>LSMinimumSystemVersion</key>
    <string>13.0</string>
    <key>NSHighResolutionCapable</key>
    <true/>
</dict>
</plist>
PLIST

# ---- 3. ad-hoc sign --------------------------------------------------------
# arm64 macOS refuses completely unsigned binaries (AMFI); an ad-hoc signature
# lets it run locally. Distribution without notarization still needs Gatekeeper
# approval (see docs/macos-app.md).
codesign --force --deep --sign - "$APP"
codesign --verify --strict "$APP"

# ---- 4. zip ----------------------------------------------------------------
mkdir -p "$OUT_DIR"
ZIP="$OUT_DIR/SniShaper-macos-$ARCH.zip"
rm -f "$ZIP"
cd "$OUT_DIR"
ditto -c -k --keepParent SniShaper.app "$ZIP"

echo "[bundle] OK: $ZIP"
