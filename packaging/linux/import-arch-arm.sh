#!/usr/bin/env bash
set -euo pipefail

stage=$(mktemp -d)
trap 'rm -rf "$stage"' EXIT
install -d -m 0700 "$stage/gnupg"

# Verify the official Arch Linux ARM build-system key before importing its root filesystem.
key=68B3537F39A313B3E574D06777193F152BDBE6A6
mirror=https://ca.us.mirror.archlinuxarm.org/os
archive=ArchLinuxARM-aarch64-latest.tar.gz
curl --fail --silent --show-error --location --retry 3 \
  "https://keyserver.ubuntu.com/pks/lookup?op=get&search=0x$key" -o "$stage/signing-key.asc"
gpg --batch --homedir "$stage/gnupg" --import "$stage/signing-key.asc"
curl --fail --silent --show-error --location --retry 3 "$mirror/$archive" -o "$stage/$archive"
curl --fail --silent --show-error --location --retry 3 "$mirror/$archive.sig" -o "$stage/$archive.sig"
gpg --batch --homedir "$stage/gnupg" --status-fd 1 --verify "$stage/$archive.sig" "$stage/$archive" |
  awk -v key="$key" '$2 == "VALIDSIG" && $3 == key { valid = 1 } END { exit !valid }'

docker import --platform linux/arm64 "$stage/$archive" maiimg/archlinuxarm:local
