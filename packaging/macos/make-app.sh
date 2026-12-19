#!/bin/bash
# Builds "EE Generation Helper.app" and a .dmg. Run on macOS (GitHub's runner) after building fet-cl and the helper.
# Usage: make-app.sh VERSION FET_VERSION path/to/fet-cl path/to/ee-gen-helper LABEL
set -euo pipefail
VER="$1"; FETV="$2"; FETCL="$3"; HELPER="$4"; LABEL="$5"
HERE="$(cd "$(dirname "$0")" && pwd)"; ROOT="$HERE/../.."
APP="$ROOT/build/EE Generation Helper.app"
rm -rf "$APP"; mkdir -p "$APP/Contents/MacOS" "$APP/Contents/Resources" "$ROOT/dist"
sed -e "s/__VERSION__/$VER/g" -e "s/__FET__/$FETV/g" "$HERE/Info.plist" > "$APP/Contents/Info.plist"
cp "$HELPER" "$APP/Contents/MacOS/ee-gen-helper"
cp "$FETCL" "$APP/Contents/MacOS/fet-cl"
cp "$ROOT/build/NOTICE.txt" "$ROOT/build/FET-COPYING.txt" "$APP/Contents/Resources/"
chmod 755 "$APP/Contents/MacOS/"*
# Copy the Qt libraries fet-cl needs into the app and point fet-cl at them.
macdeployqt "$APP" -executable="$APP/Contents/MacOS/fet-cl" -always-overwrite -no-strip
# Sign: Developer ID when the secrets are there (stage C4), otherwise ad hoc (needed to run at all on Apple chips).
IDENT="${MAC_SIGN_IDENTITY:--}"
codesign --force --deep --options runtime --timestamp=none -s "$IDENT" "$APP"
codesign --verify --deep --strict "$APP"
# Check fet-cl runs from inside the app.
"$APP/Contents/MacOS/fet-cl" --version || true
DMG="$ROOT/dist/EE-Generation-Helper-Mac.dmg"   # fixed name: the website links to releases/latest/download/<name>
STAGE="$ROOT/build/dmg"; rm -rf "$STAGE"; mkdir -p "$STAGE"
cp -R "$APP" "$STAGE/"; ln -s /Applications "$STAGE/Applications"
hdiutil create -volname "EE Generation Helper" -srcfolder "$STAGE" -ov -format UDZO "$DMG"
echo "Made $DMG"
