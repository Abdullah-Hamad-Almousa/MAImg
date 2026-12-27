#!/usr/bin/env bash
set -euo pipefail

binary=${1:-bin/MAImg}
output=${2:-bin}
packaging_dir=$(cd "$(dirname "$0")" && pwd)
root=$(cd "$packaging_dir/../.." && pwd)
version=$(<"$root/VERSION")
architecture=$(uname -m)
stage=$(mktemp -d)
trap 'rm -rf "$stage"' EXIT

install -d "$output"
install -m 0755 "$binary" "$stage/maiimg"
install -m 0644 "$packaging_dir/PKGBUILD" "$packaging_dir/website.modelai.MAImg.desktop" "$stage/"
install -m 0644 "$root/frontend/public/maiimg-logo.png" "$stage/website.modelai.MAImg.png"
install -m 0644 "$root/LICENSE" "$root/THIRD_PARTY_NOTICES.txt" "$stage/"

(cd "$stage" && MAIIMG_VERSION="$version" PKGEXT=.pkg.tar.zst makepkg --noconfirm)
install -m 0644 "$stage/maiimg-$version-1-$architecture.pkg.tar.zst" "$output/"
