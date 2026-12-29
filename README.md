# MAImg

[![Release](https://img.shields.io/github/v/release/Abdullah-Hamad-Almousa/MAImg)](https://github.com/Abdullah-Hamad-Almousa/MAImg/releases/latest)
[![Build status](https://github.com/Abdullah-Hamad-Almousa/MAImg/actions/workflows/build.yml/badge.svg?branch=master)](https://github.com/Abdullah-Hamad-Almousa/MAImg/actions/workflows/build.yml)
[![Downloads](https://img.shields.io/github/downloads/Abdullah-Hamad-Almousa/MAImg/total)](https://github.com/Abdullah-Hamad-Almousa/MAImg/releases)

MAImg is a free offline desktop editor for pixel-exact cropping and permanent redaction of animated GIFs, PNGs, and JPEGs. It processes images locally and removes cropped or covered pixels from the exported copy.

**Platforms** Windows, macOS, Linux, and FreeBSD.

- Set crop edges or position solid rectangular covers using exact pixel values.
- Apply the same crop and redaction across every animation frame.
- Play the GIF or step through individual frames to check that a cover stays over moving details.
- Export a separate copy in the source format. GIF exports preserve frame delays and loop settings.

[MAImg on ModelAI](https://www.modelai.website/apps/maimg/) · [Latest release](https://github.com/Abdullah-Hamad-Almousa/MAImg/releases/latest)

MAImg is all rights reserved. See [LICENSE](LICENSE) for terms.

Open **About** in the toolbar for app information and the [ModelAI website](https://www.modelai.website/).

Choose **Check for updates** in **About** to compare your installed version with the latest stable GitHub release. When an update is available, you can open the release notes or download a package in your browser. On Linux, choose the format you use to install MAImg. The editor works offline, and checks run when requested.

Choose **Recommend a feature** in **About** to open the feature request form in your browser.

Set **Left**, **Right**, **Top**, and **Bottom** under **Crop edges (px)**. Each value measures from the original image edge. For example, **Right** at `5` trims five columns from each frame. Enter `0` to reset that edge. Press Enter or Tab to apply a typed value.

Add a square or rectangle and choose its **Fill color** to cover pixels in every frame. Enter its exact width, height, X, or Y in pixels, or move it with the directional controls. X and Y measure from the image's top-left corner. With the preview focused, arrow keys move the cover, Shift moves it by 10 pixels, and Delete removes it. The dashed selection guide appears only in the editor. Use playback or step through frames to check coverage on moving details.

Select a cover inside the crop and choose **Crop to shape** to keep the area inside it. MAImg removes that cover, sets the four crop edges, and lets you undo the operation in one step.

**Export copy** creates a new file in the source format. GIF exports are encoded from edited pixels and carry over the frame delays and looping settings. Cropped and covered details are removed from the exported copy. The original file still contains those details. Choose a new filename for each export. You can cancel an export in progress.

GIF export supports up to 80 million pixels across all cropped frames. If an export exceeds the limit, reduce the output width or height.

## Build on Linux

Install Node.js and npm, Go (the module specifies toolchain `go1.27.5`), a C toolchain, `pkg-config`, and development packages for GTK4 and WebKitGTK 6. Build natively:

```sh
npm ci --prefix frontend
npm run build --prefix frontend
mkdir -p bin
go build -buildvcs=false -tags production -trimpath -o bin/MAImg .
```

Run `bin/MAImg` in a graphical desktop session. The first build may need to download dependencies and can take longer.

On Debian-based systems, create a package with `bash packaging/linux/build-deb.sh bin/MAImg bin`.

The shared GTK host can be built natively on FreeBSD with `go build` after building the frontend and installing the GTK4 and WebKitGTK 6 ports and their pkg-config metadata. On Linux, select that host with `-tags gtkhost,production` in the build command above; it also requires GTK4 and WebKitGTK 6 development packages and pkg-config.

## Checks

```sh
go test ./internal/imaging
npm run check --prefix frontend
```

## Builds on GitHub

A push runs the GitHub Actions build and uploads packages for testing under **Actions**. Published builds are listed under [GitHub Releases](https://github.com/Abdullah-Hamad-Almousa/MAImg/releases).

| Platform | Release packages |
| --- | --- |
| Windows | NSIS setup `.exe` and portable `.zip` for x64 and ARM64 |
| macOS | Universal `.dmg` for Intel and Apple Silicon, plus separate app ZIPs |
| Linux | AppImage, Debian `.deb`, Fedora `.rpm`, Flatpak, and `.tar.gz` for x64 and ARM64 |
| Arch Linux | `.pkg.tar.zst` for Arch Linux x86-64 and Arch Linux ARM (AArch64), plus the existing x86-64 tarball |
| FreeBSD | `.pkg` and `.tar.gz` for FreeBSD 15.1 amd64 |

The Debian build uses Ubuntu 24.04 as its baseline. The Fedora RPM uses Fedora 44. Flatpak bundles require the GNOME 50 runtime. When using the Flatpak, save exports in Pictures or Downloads. macOS disk images built without Apple Developer ID credentials carry an ad hoc app signature and have no notarization ticket.

To publish a GitHub release, update [VERSION](VERSION), commit the changes, and push a matching version tag. For version 0.1.1:

```sh
git tag v0.1.1
git push origin v0.1.1
```

After every platform build succeeds, the workflow publishes a GitHub release containing the packages and SHA-256 checksums. The tag must match `VERSION`. Website downloads are managed separately.

## License

MAImg is all rights reserved. See [LICENSE](LICENSE) and [third-party notices](THIRD_PARTY_NOTICES.txt).
