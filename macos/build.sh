#!/bin/bash
# Builds "build/Quiet Guest.app". Usage: ./build.sh [debug]
set -euo pipefail
cd "$(dirname "$0")"
config=${1:-release}
swift build -c "$config" --product QuietGuest
app="build/$config/Quiet Guest.app"
rm -rf "$app"
mkdir -p "$app/Contents/MacOS" "$app/Contents/Resources"
cp "$(swift build -c "$config" --show-bin-path)/QuietGuest" "$app/Contents/MacOS/"
cp Info.plist "$app/Contents/"
if [ ! -f build/AppIcon.icns ] || [ icon.swift -nt build/AppIcon.icns ]; then
	swift icon.swift build/AppIcon.iconset
	iconutil -c icns build/AppIcon.iconset -o build/AppIcon.icns
fi
cp build/AppIcon.icns "$app/Contents/Resources/"

# macOS remembers the permission for the microphone by the signature. With "-", which needs
# no certificate, it asks again after every build.
identity=${SIGN_IDENTITY:-$(security find-identity -v -p codesigning | awk '/Apple Development/ {print $2; exit}')}
codesign --force --options runtime --entitlements QuietGuest.entitlements --sign "${identity:--}" "$app"
echo "$PWD/$app"
