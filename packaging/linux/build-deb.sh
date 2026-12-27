#!/usr/bin/env bash
set -euo pipefail

binary=${1:-bin/MAImg}
output=${2:-bin}
packaging_dir=$(dirname "$0")
version=${MAIIMG_VERSION:-$(<"$packaging_dir/../../VERSION")}
architecture=$(dpkg --print-architecture)
stage=$(mktemp -d)
trap 'rm -rf "$stage"' EXIT
chmod 0755 "$stage"

icon_dir="$stage/usr/share/icons/hicolor/512x512/apps"
doc_dir="$stage/usr/share/doc/maiimg"
install -d "$output" "$stage/DEBIAN" "$stage/usr/bin" "$stage/usr/share/applications" "$icon_dir" "$doc_dir"
install -m 0755 "$binary" "$stage/usr/bin/maiimg"
install -m 0644 "$packaging_dir/website.modelai.MAImg.desktop" "$stage/usr/share/applications/"
install -m 0644 "$packaging_dir/../../frontend/public/maiimg-logo.png" "$icon_dir/website.modelai.MAImg.png"
install -m 0644 "$packaging_dir/../../LICENSE" "$doc_dir/copyright"
install -m 0644 "$packaging_dir/../../THIRD_PARTY_NOTICES.txt" "$doc_dir/"

cat > "$stage/DEBIAN/control" <<EOF
Package: maiimg
Version: $version
Architecture: $architecture
Maintainer: MAImg contributors
Section: graphics
Priority: optional
Depends: libgtk-4-1, libwebkitgtk-6.0-4, libx11-6, xdg-utils
Description: Offline image cropper for JPEG, PNG and animated GIF
 Crop GIF frames and cover details using on-screen and keyboard controls.
EOF

dpkg-deb --build --root-owner-group "$stage" "$output/maiimg_${version}_${architecture}.deb"
