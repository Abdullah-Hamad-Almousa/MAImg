#!/usr/bin/env bash
set -euo pipefail

binary=${1:-bin/MAImg-gtk}
output=${2:-bin}
packaging_dir=$(cd "$(dirname "$0")" && pwd)
export MAIIMG_LICENSE_ROOT
MAIIMG_LICENSE_ROOT=$(cd "$packaging_dir/../.." && pwd)
architecture=$(uname -m)
case "$architecture" in
  x86_64) digest=c20cd71e3a4e3b80c3483cef793cda3f4e990aca14014d23c544ca3ce1270b4d ;;
  aarch64) digest=620095110d693282b8ebeb244a95b5e911cf8f65f76c88b4b47d16ae6346fcff ;;
  *) printf 'Unsupported AppImage architecture: %s\n' "$architecture" >&2; exit 1 ;;
esac

stage=$(mktemp -d)
trap 'rm -rf "$stage"' EXIT
install -d "$output" "$stage/output"
install -m 0755 "$binary" "$stage/maiimg"
install -m 0644 "$MAIIMG_LICENSE_ROOT/frontend/public/maiimg-logo.png" "$stage/website.modelai.MAImg.png"

# Use a verified linuxdeploy binary with the Wails GTK/WebKit deployment steps.
deploy="$stage/linuxdeploy-$architecture.AppImage"
curl --fail --silent --show-error --location --output "$deploy.bin" \
  "https://github.com/linuxdeploy/linuxdeploy/releases/download/1-alpha-20251107-1/linuxdeploy-$architecture.AppImage"
printf '%s  %s\n' "$digest" "$deploy.bin" | sha256sum --check
chmod 0755 "$deploy.bin"

# Include the MAImg license, notices, and copyright texts for bundled Ubuntu libraries.
cat > "$deploy" <<'WRAPPER'
#!/usr/bin/env bash
set -euo pipefail
appdir=
for ((index=1; index<=$#; index++)); do
  if [[ ${!index} == --appdir ]]; then
    next=$((index + 1))
    appdir=${!next}
  fi
done
if [[ " $* " == *" --output appimage "* ]]; then
  doc_dir="$appdir/usr/share/doc/maiimg"
  install -d "$doc_dir/bundled-ubuntu"
  install -m 0644 "$MAIIMG_LICENSE_ROOT/LICENSE" "$MAIIMG_LICENSE_ROOT/THIRD_PARTY_NOTICES.txt" "$doc_dir/"
  find /usr/share/doc -mindepth 2 -maxdepth 2 \( -type f -o -type l \) -name copyright -print0 |
    while IFS= read -r -d '' file; do
      if [[ -f "$file" ]]; then
        package=$(basename "$(dirname "$file")")
        install -m 0644 "$file" "$doc_dir/bundled-ubuntu/$package.txt"
      fi
    done
fi
exec "$0.bin" "$@"
WRAPPER
chmod 0755 "$deploy"

export APPIMAGE_EXTRACT_AND_RUN=1
wails3 generate appimage -binary "$stage/maiimg" -icon "$stage/website.modelai.MAImg.png" \
  -desktopfile "$packaging_dir/website.modelai.MAImg.desktop" -outputdir "$stage/output" -builddir "$stage"
install -m 0755 "$stage/output/maiimg-$architecture.AppImage" "$output/MAImg-linux-$architecture.AppImage"
