#!/usr/bin/env bash
set -euo pipefail

binary=${1:-bin/MAImg}
output=${2:-bin}
packaging_dir=$(cd "$(dirname "$0")" && pwd)
root=$(cd "$packaging_dir/../.." && pwd)
version=$(<"$root/VERSION")
architecture=$(rpm --eval '%{_arch}')
stage=$(mktemp -d)
trap 'rm -rf "$stage"' EXIT

install -d "$output" "$stage/SOURCES" "$stage/BUILD"
install -m 0755 "$binary" "$stage/SOURCES/maiimg"
install -m 0644 "$packaging_dir/website.modelai.MAImg.desktop" "$stage/SOURCES/"
install -m 0644 "$root/frontend/public/maiimg-logo.png" "$stage/SOURCES/website.modelai.MAImg.png"
install -m 0644 "$root/LICENSE" "$root/THIRD_PARTY_NOTICES.txt" "$stage/SOURCES/"

rpmbuild -bb --define "_topdir $stage" --define "maiimg_version $version" "$packaging_dir/maiimg.spec"
install -m 0644 "$stage/RPMS/$architecture/maiimg-$version-1.$architecture.rpm" "$output/"
