#!/bin/bash
# Makes "build/Quiet Guest.dmg" for other people: for Macs with Apple silicon and with Intel,
# signed with a Developer ID and checked by Apple ("notarized"). For the check, save the login
# once under the name quiet-guest; it asks for an app password from account.apple.com:
#   xcrun notarytool store-credentials quiet-guest --apple-id <address> --team-id <team>
set -euo pipefail
cd "$(dirname "$0")"
profile=${NOTARY_PROFILE:-quiet-guest}
SIGN_IDENTITY=${SIGN_IDENTITY:-$(security find-identity -v -p codesigning | awk '/Developer ID Application/ {print $2; exit}')}
[ -n "$SIGN_IDENTITY" ] || { echo "There is no certificate of the type \"Developer ID Application\"." >&2; exit 1; }
export SIGN_IDENTITY UNIVERSAL=1 TIMESTAMP=1
./build.sh release

folder=$(mktemp -d)
trap 'rm -rf "$folder"' EXIT
ditto "build/release/Quiet Guest.app" "$folder/Quiet Guest.app"
ln -s /Applications "$folder/Applications"
image="build/Quiet Guest.dmg"
rm -f "$image"
if diskutil image create from --help > /dev/null 2>&1; then
	diskutil image create from --volumeName "Quiet Guest" --format UDZO "$folder" "$image" > /dev/null
else # older versions of macOS
	hdiutil create -quiet -volname "Quiet Guest" -srcfolder "$folder" -format UDZO "$image"
fi
codesign --sign "$SIGN_IDENTITY" --timestamp "$image"

if xcrun notarytool history --keychain-profile "$profile" > /dev/null 2>&1; then
	xcrun notarytool submit "$image" --keychain-profile "$profile" --wait
	xcrun stapler staple "$image"
	spctl --assess --type open --context context:primary-signature --verbose "$image"
else
	echo "Not checked by Apple, because there is no login named $profile (see the top of this file)."
	echo "Other people have to allow the app in the System Settings under Privacy & Security."
fi
echo "$PWD/$image"
