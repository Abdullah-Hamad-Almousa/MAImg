package imaging_test

import (
	"bytes"
	"context"
	"encoding/base64"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"modelai.website/maiimg/internal/imaging"
)

func writeFixture(t *testing.T, path string, encode func(io.Writer) error) {
	t.Helper()
	var data bytes.Buffer
	if err := encode(&data); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
}

func openImage(t *testing.T, path string) *imaging.Document {
	t.Helper()
	doc, err := imaging.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	return doc
}

func preview(t *testing.T, doc *imaging.Document, frame int) image.Image {
	t.Helper()
	url, err := doc.Preview(frame)
	if err != nil {
		t.Fatal(err)
	}
	data, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(url, "data:image/png;base64,"))
	if err != nil {
		t.Fatal(err)
	}
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	return img
}

func assertPixel(t *testing.T, img image.Image, x, y int, want color.NRGBA) {
	t.Helper()
	if got := color.NRGBAModel.Convert(img.At(x, y)).(color.NRGBA); got != want {
		t.Errorf("pixel (%d,%d) = %v, want %v", x, y, got, want)
	}
}

func TestPNGExportClipsOpaqueCoverAndPreservesUncoveredAlpha(t *testing.T) {
	dir := t.TempDir()
	src, dst := filepath.Join(dir, "source.png"), filepath.Join(dir, "crop.png")
	input := image.NewNRGBA(image.Rect(0, 0, 6, 5))
	green := color.NRGBA{G: 255, A: 128}
	input.SetNRGBA(3, 2, green)
	input.SetNRGBA(5, 2, green)
	writeFixture(t, src, func(w io.Writer) error { return png.Encode(w, input) })
	doc := openImage(t, src)
	assertPixel(t, preview(t, doc, 0), 3, 2, green)
	options := imaging.ExportOptions{
		Crop: imaging.Rect{X: 2, Y: 1, Width: 4, Height: 4},
		Shapes: []imaging.Shape{{
			Rect: imaging.Rect{X: 1, Width: 4, Height: 4}, Color: "#ff0000",
		}},
	}
	if err := doc.Export(context.Background(), dst, options); err != nil {
		t.Fatal(err)
	}
	result := preview(t, openImage(t, dst), 0)
	if result.Bounds() != image.Rect(0, 0, 4, 4) {
		t.Fatalf("crop bounds = %v", result.Bounds())
	}
	red := color.NRGBA{R: 255, A: 255}
	assertPixel(t, result, 1, 1, red)
	assertPixel(t, result, 0, 0, red)
	assertPixel(t, result, 2, 0, red)
	assertPixel(t, result, 0, 2, red)
	assertPixel(t, result, 3, 1, green)
	assertPixel(t, result, 0, 3, color.NRGBA{})
}

func TestJPEGExportKeepsFormatAndCrop(t *testing.T) {
	dir := t.TempDir()
	src, dst := filepath.Join(dir, "source.jpg"), filepath.Join(dir, "crop.jpg")
	input := image.NewRGBA(image.Rect(0, 0, 16, 12))
	for y := range 12 {
		for x := range 16 {
			input.SetRGBA(x, y, color.RGBA{R: 200, G: 50, B: 20, A: 255})
		}
	}
	writeFixture(t, src, func(w io.Writer) error {
		return jpeg.Encode(w, input, &jpeg.Options{Quality: 100})
	})
	doc := openImage(t, src)
	options := imaging.ExportOptions{Crop: imaging.Rect{X: 4, Y: 3, Width: 7, Height: 5}}
	if err := doc.Export(context.Background(), dst, options); err != nil {
		t.Fatal(err)
	}
	result := openImage(t, dst)
	if got := result.Info(); got.Format != "jpeg" || got.Width != 7 || got.Height != 5 {
		t.Fatalf("export metadata = %+v", got)
	}
	got := color.NRGBAModel.Convert(preview(t, result, 0).At(0, 0)).(color.NRGBA)
	if got.R < 190 || got.G < 40 || got.G > 60 || got.B > 30 || got.A != 255 {
		t.Errorf("unexpected JPEG color %v", got)
	}
}

func TestJPEGExportAppliesEXIFOrientation(t *testing.T) {
	dir := t.TempDir()
	src, dst := filepath.Join(dir, "rotated.jpg"), filepath.Join(dir, "upright.jpg")
	input := image.NewRGBA(image.Rect(0, 0, 32, 16))
	for y := range 16 {
		for x := range 32 {
			ink := color.RGBA{R: 240, A: 255}
			if x >= 16 {
				ink = color.RGBA{B: 240, A: 255}
			}
			input.SetRGBA(x, y, ink)
		}
	}
	writeFixture(t, src, func(w io.Writer) error {
		var encoded bytes.Buffer
		if err := jpeg.Encode(&encoded, input, &jpeg.Options{Quality: 100}); err != nil {
			return err
		}
		// APP1 embeds a little-endian TIFF directory with orientation 6.
		exif := []byte{
			0xff, 0xe1, 0, 34, 'E', 'x', 'i', 'f', 0, 0,
			'I', 'I', 42, 0, 8, 0, 0, 0, 1, 0,
			0x12, 0x01, 3, 0, 1, 0, 0, 0, 6, 0, 0, 0, 0, 0, 0, 0,
		}
		data := append(append([]byte{0xff, 0xd8}, exif...), encoded.Bytes()[2:]...)
		_, err := w.Write(data)
		return err
	})
	doc := openImage(t, src)
	if got := doc.Info(); got.Width != 16 || got.Height != 32 {
		t.Fatalf("oriented size = %dx%d", got.Width, got.Height)
	}
	options := imaging.ExportOptions{Crop: imaging.Rect{X: 2, Y: 20, Width: 9, Height: 8}}
	if err := doc.Export(context.Background(), dst, options); err != nil {
		t.Fatal(err)
	}
	result := preview(t, openImage(t, dst), 0)
	if result.Bounds().Size() != image.Pt(9, 8) {
		t.Fatalf("export bounds = %v", result.Bounds())
	}
	got := color.NRGBAModel.Convert(result.At(0, 0)).(color.NRGBA)
	if got.B < 225 || got.R > 15 || got.G > 15 {
		t.Errorf("crop missed the blue portion of the oriented JPEG: %v", got)
	}
}

func TestGIFCropDisposalAndTiming(t *testing.T) {
	dir := t.TempDir()
	red := color.NRGBA{R: 255, A: 255}
	blue := color.NRGBA{B: 255, A: 255}
	green := color.NRGBA{G: 255, A: 255}
	colors := color.Palette{color.Transparent, red, blue, green}
	frame := func(rect image.Rectangle, index uint8) *image.Paletted {
		img := image.NewPaletted(rect, colors)
		for i := range img.Pix {
			img.Pix[i] = index
		}
		return img
	}
	input := &gif.GIF{
		Image: []*image.Paletted{
			frame(image.Rect(1, 0, 4, 2), 1),
			frame(image.Rect(2, 0, 3, 1), 2),
			frame(image.Rect(3, 1, 4, 2), 3),
			frame(image.Rect(0, 0, 1, 1), 2),
		},
		Delay:     []int{0, 3, 7, 11},
		Disposal:  []byte{gif.DisposalNone, gif.DisposalPrevious, gif.DisposalBackground, gif.DisposalPrevious},
		Config:    image.Config{ColorModel: colors, Width: 5, Height: 3},
		LoopCount: 2,
	}
	src := filepath.Join(dir, "source.gif")
	writeFixture(t, src, func(w io.Writer) error { return gif.EncodeAll(w, input) })
	doc := openImage(t, src)
	if got := doc.Info(); got.LoopCount != 2 || !slices.Equal(got.Delays, []int{0, 30, 70, 110}) {
		t.Fatalf("source metadata = %+v", got)
	}
	// Previewing a later frame first must still allow seeking backward to an
	// uncached frame and rendering the correct disposal state.
	assertPixel(t, preview(t, doc, 3), 3, 1, color.NRGBA{})
	assertPixel(t, preview(t, doc, 1), 2, 0, blue)
	assertPixel(t, preview(t, doc, 2), 2, 0, red)
	for _, withShape := range []bool{false, true} {
		name := "plain"
		if withShape {
			name = "covered"
		}
		t.Run(name, func(t *testing.T) {
			options := imaging.ExportOptions{Crop: imaging.Rect{X: 2, Width: 3, Height: 2}}
			if withShape {
				options.Shapes = []imaging.Shape{{Rect: imaging.Rect{X: 4, Width: 1, Height: 1}, Color: "#ffff00"}}
			}
			dst := filepath.Join(dir, name+".gif")
			if err := doc.Export(context.Background(), dst, options); err != nil {
				t.Fatal(err)
			}
			result := openImage(t, dst)
			if got := result.Info(); got.Width != 3 || got.Height != 2 || got.FrameCount != 4 ||
				got.LoopCount != 2 || !slices.Equal(got.Delays, doc.Info().Delays) {
				t.Fatalf("export metadata = %+v", got)
			}
			for i := range input.Image {
				img := preview(t, result, i)
				origin := red
				if i == 1 {
					origin = blue
				}
				corner := red
				if i == 2 {
					corner = green
				} else if i == 3 {
					corner = color.NRGBA{}
				}
				assertPixel(t, img, 0, 0, origin)
				assertPixel(t, img, 1, 1, corner)
				assertPixel(t, img, 2, 1, color.NRGBA{})
				if withShape {
					assertPixel(t, img, 2, 0, color.NRGBA{R: 255, G: 255, A: 255})
				}
			}
		})
	}
}

func TestInvalidInputsAndSourceProtection(t *testing.T) {
	dir := t.TempDir()
	src, dst := filepath.Join(dir, "source.png"), filepath.Join(dir, "existing.png")
	writeFixture(t, src, func(w io.Writer) error {
		return png.Encode(w, image.NewNRGBA(image.Rect(0, 0, 2, 2)))
	})
	sentinel := []byte("existing file")
	if err := os.WriteFile(dst, sentinel, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := imaging.Open(dst); err == nil {
		t.Fatal("open accepted an invalid image")
	}
	doc := openImage(t, src)
	original, err := os.ReadFile(src)
	if err != nil {
		t.Fatal(err)
	}
	options := imaging.ExportOptions{Crop: imaging.Rect{Width: 2, Height: 2}}
	if err := doc.Export(context.Background(), dst, options); err == nil {
		t.Error("export replaced an existing destination without consent")
	}
	options.Overwrite = true
	if err := doc.Export(context.Background(), src, options); err == nil {
		t.Error("export accepted the source as destination")
	}
	if got, err := os.ReadFile(src); err != nil || !bytes.Equal(got, original) {
		t.Errorf("source was modified or deleted: %v", err)
	}
	for _, crop := range []imaging.Rect{
		{X: -1, Width: 1, Height: 1},
		{X: 1, Width: int(^uint(0) >> 1), Height: 2},
		{Width: 0, Height: 1},
	} {
		options.Crop = crop
		if err := doc.Export(context.Background(), dst, options); err == nil {
			t.Errorf("export accepted invalid crop %+v", crop)
		}
	}
	options.Crop = imaging.Rect{Width: 2, Height: 2}
	for _, fill := range []string{"#11223380", "#112233ff", "invalid"} {
		options.Shapes = []imaging.Shape{{Rect: options.Crop, Color: fill}}
		if err := doc.Export(context.Background(), filepath.Join(dir, "invalid-fill.png"), options); err == nil {
			t.Errorf("export accepted invalid or non-RGB fill %q", fill)
		}
	}
	options.Shapes = nil
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := doc.Export(ctx, dst, options); err == nil {
		t.Error("canceled export succeeded")
	}
	if got, err := os.ReadFile(dst); err != nil || !bytes.Equal(got, sentinel) {
		t.Errorf("destination was modified or deleted: %v", err)
	}
}
