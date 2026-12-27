# MAImg

[![Release](https://img.shields.io/github/v/release/Abdullah-Hamad-Almousa/MAImg)](https://github.com/Abdullah-Hamad-Almousa/MAImg/releases/latest)
[![Build status](https://github.com/Abdullah-Hamad-Almousa/MAImg/actions/workflows/build.yml/badge.svg?branch=master)](https://github.com/Abdullah-Hamad-Almousa/MAImg/actions/workflows/build.yml)
[![Downloads](https://img.shields.io/github/downloads/Abdullah-Hamad-Almousa/MAImg/total)](https://github.com/Abdullah-Hamad-Almousa/MAImg/releases)

MAImg is an offline desktop editor for cropping animated GIFs and covering details. It also opens JPEG and PNG files. Images are processed locally.

Open **About** in the toolbar for app information and the [ModelAI website](https://www.modelai.website/).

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

A push runs the GitHub Actions build on Ubuntu, Windows, macOS, Arch Linux, and FreeBSD. Successful jobs upload a Debian package, a Windows executable, macOS app bundles, and Arch Linux and FreeBSD binary archives. Download them from the workflow run under **Actions**.

To publish a GitHub release, update [VERSION](VERSION), commit the changes, and push a matching version tag. For version 0.1.0:

```sh
git tag v0.1.0
git push origin v0.1.0
```

After every platform build succeeds, the workflow publishes a GitHub release containing the packages and SHA-256 checksums. The tag must match `VERSION`. Website downloads are managed separately.

## License

MAImg is all rights reserved. See [LICENSE](LICENSE) and [third-party notices](THIRD_PARTY_NOTICES.txt).
