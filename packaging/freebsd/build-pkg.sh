#!/bin/sh
set -eu

binary=${1:-bin/MAImg}
output=${2:-bin}
packaging_dir=$(cd "$(dirname "$0")" && pwd)
root=$(cd "$packaging_dir/../.." && pwd)
version=$(cat "$root/VERSION")
architecture=$(uname -p)
stage=$(mktemp -d)
trap 'rm -rf "$stage"' EXIT

prefix=/usr/local
install -d "$output" "$stage/packages" \
  "$stage/root$prefix/bin" "$stage/root$prefix/share/applications" \
  "$stage/root$prefix/share/icons/hicolor/512x512/apps" "$stage/root$prefix/share/licenses/maiimg"
install -m 0755 "$binary" "$stage/root$prefix/bin/maiimg"
install -m 0644 "$root/packaging/linux/website.modelai.MAImg.desktop" "$stage/root$prefix/share/applications/"
install -m 0644 "$root/frontend/public/maiimg-logo.png" "$stage/root$prefix/share/icons/hicolor/512x512/apps/website.modelai.MAImg.png"
install -m 0644 "$root/LICENSE" "$root/THIRD_PARTY_NOTICES.txt" "$stage/root$prefix/share/licenses/maiimg/"

cat > "$stage/+MANIFEST" <<MANIFEST
name: maiimg
version: "$version"
origin: graphics/maiimg
comment: "Offline cropper for images and animated GIFs"
desc: "Crop images and animated GIFs and cover details using exact pixel controls."
maintainer: "MAImg contributors"
www: "https://www.modelai.website/"
prefix: $prefix
licenselogic: single
licenses: ["All Rights Reserved"]
deps: {
MANIFEST
for dependency in gtk4 webkit2-gtk_60; do
  pkg query '  "%n": { origin: "%o", version: "%v" }' "$dependency" >> "$stage/+MANIFEST"
done
printf '}\n' >> "$stage/+MANIFEST"

cat > "$stage/plist" <<'PLIST'
bin/maiimg
share/applications/website.modelai.MAImg.desktop
share/icons/hicolor/512x512/apps/website.modelai.MAImg.png
share/licenses/maiimg/LICENSE
share/licenses/maiimg/THIRD_PARTY_NOTICES.txt
PLIST
pkg create -m "$stage" -r "$stage/root" -p "$stage/plist" -o "$stage/packages"
install -m 0644 "$stage/packages/maiimg-$version.pkg" "$output/maiimg-$version-freebsd-$architecture.pkg"
