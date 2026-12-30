#!/bin/bash
# Builds "build/release/Quiet Guest.app". Usage: ./build.sh [debug]
# For other people, see package.sh.
set -euo pipefail
cd "$(dirname "$0")"
config=${1:-release}
options=(-c "$config")
[ -z "${UNIVERSAL:-}" ] || options+=(--arch arm64 --arch x86_64)
swift build "${options[@]}" --product QuietGuest
app="build/$config/Quiet Guest.app"
rm -rf "$app"
mkdir -p "$app/Contents/MacOS" "$app/Contents/Resources"
cp "$(swift build "${options[@]}" --show-bin-path)/QuietGuest" "$app/Contents/MacOS/"
cp Info.plist "$app/Contents/"
if [ ! -f build/AppIcon.icns ] || [ icon.swift -nt build/AppIcon.icns ]; then
	swift icon.swift build/AppIcon.iconset
	iconutil -c icns build/AppIcon.iconset -o build/AppIcon.icns
fi
cp build/AppIcon.icns "$app/Contents/Resources/"
cp ../install/install.sh "$app/Contents/Resources/" # to install a server on this Mac

# macOS remembers the permission for the microphone by the signature. With "-", which needs
# no certificate, it asks again after every build.
identity=${SIGN_IDENTITY:-$(security find-identity -v -p codesigning | awk '/Apple Development/ {print $2; exit}')}
codesign --force --options runtime ${TIMESTAMP:+--timestamp} --entitlements QuietGuest.entitlements --sign "${identity:--}" "$app"
echo "$PWD/$app"
