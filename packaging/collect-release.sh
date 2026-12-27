#!/usr/bin/env bash
set -euo pipefail

artifacts=$(realpath "$1")
release=$(realpath -m "$2")
packaging_dir=$(cd "$(dirname "$0")" && pwd)
version=$(<"$packaging_dir/../VERSION")
mkdir "$release"

for arch in amd64 arm64; do
    case "$arch" in
        amd64) linux_arch=x86_64 ;;
        arm64) linux_arch=aarch64 ;;
    esac
    linux="$artifacts/MAImg-linux-$arch"
    test -s "$linux/MAImg"
    cp "$linux/maiimg_${version}_${arch}.deb" \
       "$linux/MAImg-linux-$linux_arch.AppImage" \
       "$linux/MAImg-linux-$linux_arch.flatpak" "$release/"
    chmod +x "$linux/MAImg"
    tar -C "$linux" -czf "$release/MAImg-linux-$arch.tar.gz" MAImg LICENSE THIRD_PARTY_NOTICES.txt

    windows="$artifacts/MAImg-windows-$arch"
    test -s "$windows/MAImg.exe"
    cp "$windows/MAImg-windows-$arch-setup.exe" "$release/"
    (cd "$windows" && zip -q "$release/MAImg-windows-$arch.zip" MAImg.exe LICENSE THIRD_PARTY_NOTICES.txt)

    cp "$artifacts/MAImg-macos-$arch/MAImg.app.zip" "$release/MAImg-macos-$arch.zip"
    cp "$artifacts/MAImg-rpm-$linux_arch/maiimg-$version-1.$linux_arch.rpm" "$release/"
    cp "$artifacts/MAImg-arch-$linux_arch/maiimg-$version-1-$linux_arch.pkg.tar.zst" "$release/"
done

cp "$artifacts/MAImg-macos-universal/MAImg-macos-universal.dmg" \
   "$artifacts/MAImg-arch-x86_64/MAImg-arch-amd64.tar.gz" \
   "$artifacts/MAImg-freebsd-amd64/MAImg-freebsd-amd64.tar.gz" \
   "$artifacts/MAImg-freebsd-amd64/maiimg-$version-freebsd-amd64.pkg" "$release/"

(
    cd "$release"
    export LC_ALL=C
    for asset in *; do
        test -s "$asset"
    done
    sha256sum * > SHA256SUMS.txt
)
