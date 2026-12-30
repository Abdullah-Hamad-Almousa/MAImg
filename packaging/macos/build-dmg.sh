#!/usr/bin/env bash
set -euo pipefail

if [[ $# -ne 3 ]]; then
  echo "Usage: bash packaging/macos/build-dmg.sh INTEL_APP_ZIP ARM64_APP_ZIP OUTPUT_DIRECTORY" >&2
  exit 2
fi

intel_archive=$1
arm64_archive=$2
output_directory=$3
sign_identity=${MAIIMG_MACOS_SIGN_IDENTITY:-}
notary_profile=${MAIIMG_MACOS_NOTARY_PROFILE:-}
if [[ ( -n "$sign_identity" && -z "$notary_profile" ) || ( -z "$sign_identity" && -n "$notary_profile" ) ]]; then
  echo "Configure both MAIIMG_MACOS_SIGN_IDENTITY and MAIIMG_MACOS_NOTARY_PROFILE for distribution signing." >&2
  exit 2
fi

temp_directory=$(mktemp -d)
trap 'rm -rf "$temp_directory"' EXIT
mkdir -p "$output_directory" "$temp_directory/staging"
ditto -x -k "$intel_archive" "$temp_directory/intel"
ditto -x -k "$arm64_archive" "$temp_directory/arm64"

intel_binary="$temp_directory/intel/MAImg.app/Contents/MacOS/MAImg"
arm64_binary="$temp_directory/arm64/MAImg.app/Contents/MacOS/MAImg"
bundle="$temp_directory/staging/MAImg.app"
lipo "$intel_binary" -verify_arch x86_64
lipo "$arm64_binary" -verify_arch arm64
ditto "$temp_directory/arm64/MAImg.app" "$bundle"
lipo -create "$intel_binary" "$arm64_binary" -output "$bundle/Contents/MacOS/MAImg"
chmod +x "$bundle/Contents/MacOS/MAImg"
lipo "$bundle/Contents/MacOS/MAImg" -verify_arch x86_64 arm64
plutil -lint "$bundle/Contents/Info.plist"

if [[ -n "$sign_identity" ]]; then
  codesign --force --options runtime --timestamp --sign "$sign_identity" "$bundle"
else
  codesign --force --sign - "$bundle"
  echo "Created an ad hoc app signature. Developer ID credentials are needed to notarize the disk image." >&2
fi
codesign --verify --strict "$bundle"

ln -s /Applications "$temp_directory/staging/Applications"
image="$temp_directory/MAImg-macos-universal.dmg"
hdiutil create -volname "MAImg" -srcfolder "$temp_directory/staging" -format UDZO "$image"
if [[ -n "$sign_identity" ]]; then
  codesign --sign "$sign_identity" --timestamp --identifier website.modelai.MAImg.dmg "$image"
  xcrun notarytool submit "$image" --keychain-profile "$notary_profile" --wait
  xcrun stapler staple "$image"
  xcrun stapler validate "$image"
fi
# hdiutil verify needs exclusive access to the image file.
detach_created_image() {
  local info="$temp_directory/attached-images.plist"
  local image_count index attached_path device

  hdiutil info -plist > "$info" || return 1
  image_count=$(plutil -extract images raw -expect array "$info") || return 1
  for ((index = 0; index < image_count; index++)); do
    attached_path=$(plutil -extract "images.$index.image-path" raw -expect string "$info") || return 1
    if [[ "$attached_path" -ef "$image" ]]; then
      device=$(plutil -extract "images.$index.system-entities.0.dev-entry" raw -expect string "$info") || return 1
      if [[ ! "$device" =~ ^/dev/disk[0-9]+$ ]]; then
        echo "Unexpected disk device for $image: $device" >&2
        return 1
      fi
      echo "Detaching $device to verify $image." >&2
      hdiutil detach "$device"
      return $?
    fi
  done
}

for attempt in 1 2 3 4; do
  if verification=$(LC_ALL=C hdiutil verify "$image" 2>&1); then
    printf '%s\n' "$verification"
    break
  fi
  printf '%s\n' "$verification" >&2
  if [[ $attempt == 4 || "$verification" != *"Resource temporarily unavailable"* ]]; then
    exit 1
  fi
  if ! detach_created_image; then
    echo "Could not check or detach the disk image. Retrying verification." >&2
  fi
  sleep "$((attempt * 2))"
done
mv "$image" "$output_directory/MAImg-macos-universal.dmg"
