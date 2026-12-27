#!/usr/bin/env bash
set -euo pipefail

binary=${1:-bin/MAImg-gtk}
output=${2:-bin}
packaging_dir=$(cd "$(dirname "$0")" && pwd)
root=$(cd "$packaging_dir/../.." && pwd)
app_id=website.modelai.MAImg
runtime=org.gnome.Platform
runtime_branch=50
architecture=$(flatpak --default-arch)
stage=$(mktemp -d)
trap 'rm -rf "$stage"' EXIT

flathub=https://dl.flathub.org/repo/flathub.flatpakrepo
if ! flatpak info --arch="$architecture" "$runtime//$runtime_branch" > /dev/null 2>&1; then
  flatpak remote-add --user --if-not-exists flathub "$flathub"
  flatpak install --user --noninteractive --assumeyes --no-related --arch="$architecture" \
    flathub "$runtime//$runtime_branch"
fi

# The executable is built beforehand, so no developer SDK is needed.
flatpak build-init --arch="$architecture" "$stage/build" "$app_id" "$runtime" "$runtime" "$runtime_branch"
files="$stage/build/files"
install -Dm0755 "$binary" "$files/bin/maiimg"
install -Dm0644 "$packaging_dir/$app_id.desktop" "$files/share/applications/$app_id.desktop"
install -Dm0644 "$packaging_dir/$app_id.metainfo.xml" "$files/share/metainfo/$app_id.metainfo.xml"
install -Dm0644 "$root/frontend/public/maiimg-logo.png" "$files/share/icons/hicolor/512x512/apps/$app_id.png"
install -Dm0644 "$root/LICENSE" "$files/share/licenses/maiimg/LICENSE"
install -Dm0644 "$root/THIRD_PARTY_NOTICES.txt" "$files/share/licenses/maiimg/THIRD_PARTY_NOTICES.txt"

# The network is used for manual update checks. Atomic exports need access to
# the parent directory, which a single-file Save portal grant cannot provide.
flatpak build-finish --command=maiimg --socket=wayland --socket=fallback-x11 --share=ipc \
  --device=dri --share=network --filesystem=xdg-pictures --filesystem=xdg-download "$stage/build"
flatpak build-export --arch="$architecture" "$stage/repo" "$stage/build" stable
install -d "$output"
flatpak build-bundle --arch="$architecture" --runtime-repo="$flathub" \
  "$stage/repo" "$output/MAImg-linux-$architecture.flatpak" "$app_id" stable
