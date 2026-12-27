package imaging_test

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/gif"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"testing"

	"modelai.website/maiimg/internal/imaging"
)

func readBytes(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func writeRedactionGIF(t *testing.T, path string, variant byte, masks []image.Rectangle) {
	t.Helper()
	colors := color.Palette{
		color.Transparent,
		color.NRGBA{B: 220, A: 255},
		color.NRGBA{R: 220, A: 255},
		color.NRGBA{G: 220, A: 255},
		color.NRGBA{R: variant, G: 63, B: 45, A: 255},
		color.NRGBA{R: 117, G: variant, B: 39, A: 255}, // Unused palette entry.
	}
	base := image.NewPaletted(image.Rect(0, 0, 11, 3), colors)
	for y := range 3 {
		for x := range 11 {
			index := uint8(1)
			if x >= 6 {
				index = 4
			}
			for _, mask := range masks {
				if image.Pt(x, y).In(mask) {
					index = 4
				}
			}
			base.SetColorIndex(x, y, index)
		}
	}
	base.SetColorIndex(1, 1, 0)
	flash := image.NewPaletted(image.Rect(1, 1, 10, 4), colors)
	flash.SetColorIndex(1, 1, 2)
	flash.SetColorIndex(1, 3, 2)
	flash.SetColorIndex(9, 3, 4)
	clear := image.NewPaletted(image.Rect(0, 2, 1, 3), colors)
	clear.SetColorIndex(0, 2, 3)
	trimmed := image.NewPaletted(image.Rect(8, 3, 9, 4), colors)
	trimmed.SetColorIndex(8, 3, 4)
	input := &gif.GIF{
		Image: []*image.Paletted{base, flash, clear, trimmed},
		Delay: []int{2, 5, 9, 13},
		Disposal: []byte{
			gif.DisposalNone, gif.DisposalPrevious, gif.DisposalBackground, gif.DisposalNone,
		},
		Config: image.Config{ColorModel: colors, Width: 11, Height: 4},
	}
	writeFixture(t, path, func(w io.Writer) error {
		var data bytes.Buffer
		if err := gif.EncodeAll(&data, input); err != nil {
			return err
		}
		// Insert a source comment and application extension before the trailer.
		data.Truncate(data.Len() - 1)
		data.Write([]byte{0x21, 0xfe, 1, variant, 0})
		data.Write([]byte{0x21, 0xff, 11})
		data.WriteString("MAIMGTEST00")
		data.Write([]byte{1, variant, 0, 0x3b, variant})
		_, err := data.WriteTo(w)
		return err
	})
}

func TestGIFExportDiscardsHiddenPixelsAndSourceBlocks(t *testing.T) {
	firstMask := image.Rect(2, 0, 5, 3)
	secondMask := image.Rect(4, 2, 8, 4)
	for _, test := range []struct {
		name   string
		masks  []image.Rectangle
		shapes []imaging.Shape
	}{
		{name: "trim five pixels from right"},
		{
			name:  "trim and apply overlapping opaque covers",
			masks: []image.Rectangle{firstMask, secondMask},
			shapes: []imaging.Shape{
				{Rect: imaging.Rect{X: 2, Width: 3, Height: 3}, Color: "#a355e4"},
				{Rect: imaging.Rect{X: 4, Y: 2, Width: 4, Height: 2}, Color: "#df9a24"},
			},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			dir := t.TempDir()
			srcA, srcB := filepath.Join(dir, "sourceA.gif"), filepath.Join(dir, "sourceB.gif")
			dstA, dstB := filepath.Join(dir, "exportA.gif"), filepath.Join(dir, "exportB.gif")
			writeRedactionGIF(t, srcA, 31, test.masks)
			writeRedactionGIF(t, srcB, 73, test.masks)
			originalA, originalB := readBytes(t, srcA), readBytes(t, srcB)
			if bytes.Equal(originalA, originalB) {
				t.Fatal("source fixtures should contain different hidden content")
			}
			options := imaging.ExportOptions{
				Crop:   imaging.Rect{Width: 6, Height: 4},
				Shapes: test.shapes,
			}
			if err := openImage(t, srcA).Export(context.Background(), dstA, options); err != nil {
				t.Fatal(err)
			}
			if err := openImage(t, srcB).Export(context.Background(), dstB, options); err != nil {
				t.Fatal(err)
			}
			exported := readBytes(t, dstA)
			if !bytes.Equal(exported, readBytes(t, dstB)) {
				t.Error("hidden pixel colors or source blocks affected the exported bytes")
			}
			if !bytes.Equal(originalA, readBytes(t, srcA)) || !bytes.Equal(originalB, readBytes(t, srcB)) {
				t.Error("export modified a source file")
			}
			decoded, err := gif.DecodeAll(bytes.NewReader(exported))
			if err != nil {
				t.Fatal(err)
			}
			if decoded.Config.Width != 6 || decoded.Config.Height != 4 || decoded.LoopCount != 0 ||
				!slices.Equal(decoded.Delay, []int{2, 5, 9, 13}) || len(decoded.Image) != 4 {
				t.Fatalf("unexpected output size, loop, or frame delays: %+v", decoded)
			}
			for i, frame := range decoded.Image {
				if frame.Bounds() != image.Rect(0, 0, 6, 4) {
					t.Fatalf("frame %d bounds = %v", i, frame.Bounds())
				}
				t.Run("frame "+strconv.Itoa(i), func(t *testing.T) {
					for y := range 4 {
						for x := range 6 {
							p := image.Pt(x, y)
							var want color.NRGBA
							switch {
							case len(test.masks) > 0 && p.In(secondMask):
								want = color.NRGBA{R: 0xdf, G: 0x9a, B: 0x24, A: 255}
							case len(test.masks) > 0 && p.In(firstMask):
								want = color.NRGBA{R: 0xa3, G: 0x55, B: 0xe4, A: 255}
							case i == 1 && x == 1 && (y == 1 || y == 3):
								want = color.NRGBA{R: 220, A: 255}
							case i == 2 && p == image.Pt(0, 2):
								want = color.NRGBA{G: 220, A: 255}
							case y < 3 && p != image.Pt(1, 1) && (i < 3 || p != image.Pt(0, 2)):
								want = color.NRGBA{B: 220, A: 255}
							}
							assertPixel(t, frame, x, y, want)
						}
					}
				})
			}
		})
	}
}

func TestGIFExportPalettePreservesExactCoverColors(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "colors.gif")
	colors := make(color.Palette, 256)
	for i := range colors {
		colors[i] = color.NRGBA{R: uint8(i), G: 50, B: 100, A: 255}
	}
	base := image.NewPaletted(image.Rect(0, 0, 256, 1), colors)
	for i := range base.Pix {
		base.Pix[i] = uint8(i)
	}
	extra := image.NewPaletted(image.Rect(256, 0, 257, 1), color.Palette{color.NRGBA{B: 230, A: 255}})
	input := &gif.GIF{
		Image:     []*image.Paletted{base, extra},
		Delay:     []int{5, 5},
		Config:    image.Config{ColorModel: colors, Width: 258, Height: 1},
		LoopCount: -1,
	}
	writeFixture(t, src, func(w io.Writer) error { return gif.EncodeAll(w, input) })
	doc := openImage(t, src)
	t.Run("opaque animation uses all 256 entries", func(t *testing.T) {
		dst := filepath.Join(dir, "palette.gif")
		options := imaging.ExportOptions{Crop: imaging.Rect{Width: 256, Height: 1}}
		if err := doc.Export(context.Background(), dst, options); err != nil {
			t.Fatal(err)
		}
		decoded, err := gif.DecodeAll(bytes.NewReader(readBytes(t, dst)))
		if err != nil {
			t.Fatal(err)
		}
		if decoded.LoopCount != -1 {
			t.Errorf("loop count = %d, want -1", decoded.LoopCount)
		}
		for _, frame := range decoded.Image {
			for x, want := range colors {
				assertPixel(t, frame, x, 0, want.(color.NRGBA))
			}
		}
	})
	t.Run("quantized animation retains the selected fill", func(t *testing.T) {
		dst := filepath.Join(dir, "cover.gif")
		options := imaging.ExportOptions{
			Crop:   imaging.Rect{Width: 258, Height: 1},
			Shapes: []imaging.Shape{{Rect: imaging.Rect{X: 257, Width: 1, Height: 1}, Color: "#1387a5"}},
		}
		if err := doc.Export(context.Background(), dst, options); err != nil {
			t.Fatal(err)
		}
		decoded, err := gif.DecodeAll(bytes.NewReader(readBytes(t, dst)))
		if err != nil {
			t.Fatal(err)
		}
		for _, frame := range decoded.Image {
			assertPixel(t, frame, 257, 0, color.NRGBA{R: 0x13, G: 0x87, B: 0xa5, A: 255})
		}
	})
	t.Run("transparent animation reserves a slot without replacing the fill", func(t *testing.T) {
		src := filepath.Join(dir, "mixed.gif")
		dst := filepath.Join(dir, "mixed-export.gif")
		input := &gif.GIF{
			Image:     []*image.Paletted{base, image.NewPaletted(image.Rect(0, 0, 1, 1), color.Palette{color.Transparent})},
			Delay:     []int{3, 7},
			Disposal:  []byte{gif.DisposalBackground, gif.DisposalNone},
			Config:    image.Config{Width: 256, Height: 1},
			LoopCount: 0,
		}
		writeFixture(t, src, func(w io.Writer) error { return gif.EncodeAll(w, input) })
		options := imaging.ExportOptions{
			Crop:   imaging.Rect{Width: 256, Height: 1},
			Shapes: []imaging.Shape{{Rect: imaging.Rect{X: 255, Width: 1, Height: 1}, Color: "#ff3264"}},
		}
		if err := openImage(t, src).Export(context.Background(), dst, options); err != nil {
			t.Fatal(err)
		}
		decoded, err := gif.DecodeAll(bytes.NewReader(readBytes(t, dst)))
		if err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(decoded.Disposal, []byte{gif.DisposalBackground, gif.DisposalBackground}) {
			t.Errorf("expected a clear after each full-canvas frame, got disposal %v", decoded.Disposal)
		}
		assertPixel(t, decoded.Image[0], 0, 0, colors[0].(color.NRGBA))
		assertPixel(t, decoded.Image[1], 0, 0, color.NRGBA{})
		for _, frame := range decoded.Image {
			assertPixel(t, frame, 255, 0, color.NRGBA{R: 255, G: 50, B: 100, A: 255})
		}
	})
}
