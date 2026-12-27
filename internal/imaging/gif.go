package imaging

import (
	"context"
	"encoding/binary"
	"errors"
	"image"
	"image/color"
	"image/color/palette"
	"image/draw"
	"image/gif"
	"io"
)

const maxGIFFramePixels = 80_000_000

// validateGIF walks GIF descriptors before the decoder allocates any frame.
func validateGIF(data []byte, width, height int) ([]byte, error) {
	if len(data) < 13 {
		return nil, io.ErrUnexpectedEOF
	}
	remaining := data[13:]
	skip := func(size int) bool {
		if size > len(remaining) {
			return false
		}
		remaining = remaining[size:]
		return true
	}
	skipTable := func(flags byte) bool {
		return flags&0x80 == 0 || skip(3*(2<<uint(flags&7)))
	}
	skipBlocks := func() bool {
		for len(remaining) > 0 {
			size := int(remaining[0])
			if !skip(size + 1) {
				break
			}
			if size == 0 {
				return true
			}
		}
		return false
	}
	if !skipTable(data[10]) {
		return nil, io.ErrUnexpectedEOF
	}
	pixels := 0
	var disposal []byte
	var pending byte
	for len(remaining) > 0 {
		switch remaining[0] {
		case 0x3b:
			return disposal, nil
		case 0x21:
			if len(remaining) >= 2 {
				switch remaining[1] {
				case 0xf9:
					if len(remaining) >= 4 {
						pending = (remaining[3] >> 2) & 7
					}
				case 0x01:
					pending = 0
				}
			}
			if !skip(2) || !skipBlocks() {
				return nil, io.ErrUnexpectedEOF
			}
		case 0x2c:
			if len(remaining) < 10 {
				return nil, io.ErrUnexpectedEOF
			}
			descriptor := remaining[1:10]
			x := int(binary.LittleEndian.Uint16(descriptor[0:2]))
			y := int(binary.LittleEndian.Uint16(descriptor[2:4]))
			w := int(binary.LittleEndian.Uint16(descriptor[4:6]))
			h := int(binary.LittleEndian.Uint16(descriptor[6:8]))
			if w <= 0 || h <= 0 || w > width-x || h > height-y {
				return nil, errors.New("GIF frame exceeds its canvas")
			}
			disposal = append(disposal, pending)
			pending = 0
			pixels += w * h
			if len(disposal) > 500 || pixels > maxGIFFramePixels {
				return nil, errors.New("GIF exceeds the limit of 500 frames or 80 million decoded frame pixels")
			}
			if !skip(10) || !skipTable(descriptor[8]) || !skip(1) || !skipBlocks() {
				return nil, io.ErrUnexpectedEOF
			}
		default:
			return nil, errors.New("unexpected GIF block")
		}
	}
	// Go's decoder accepts EOF directly after a complete frame.
	return disposal, nil
}

type compositor struct {
	animation *gif.GIF
	region    image.Rectangle
	canvas    *image.NRGBA
	previous  *image.NRGBA
}

func newCompositor(animation *gif.GIF, region image.Rectangle) *compositor {
	c := &compositor{
		animation: animation,
		region:    region,
		canvas:    image.NewNRGBA(image.Rect(0, 0, region.Dx(), region.Dy())),
	}
	c.clear(region, animation.Image[0])
	return c
}

func gifBackground(animation *gif.GIF, frame *image.Paletted) color.Color {
	background := color.Color(color.Transparent)
	if table, ok := animation.Config.ColorModel.(color.Palette); ok && int(animation.BackgroundIndex) < len(table) {
		background = table[animation.BackgroundIndex]
		// A transparent frame uses a transparent restore background.
		for _, ink := range frame.Palette {
			if _, _, _, alpha := ink.RGBA(); alpha == 0 {
				background = color.Transparent
				break
			}
		}
	}
	return background
}

func (c *compositor) clear(rect image.Rectangle, frame *image.Paletted) {
	draw.Draw(c.canvas, rect.Intersect(c.region).Sub(c.region.Min), image.NewUniform(gifBackground(c.animation, frame)), image.Point{}, draw.Src)
}

func (c *compositor) next(index int) *image.NRGBA {
	if index > 0 {
		previous := c.animation.Image[index-1]
		switch c.animation.Disposal[index-1] {
		case gif.DisposalBackground:
			c.clear(previous.Rect, previous)
		case gif.DisposalPrevious:
			if c.previous != nil {
				draw.Draw(c.canvas, c.previous.Rect, c.previous, c.previous.Rect.Min, draw.Src)
				c.previous = nil
			}
		}
	}
	frame := c.animation.Image[index]
	visible := frame.Rect.Intersect(c.region)
	if !visible.Empty() {
		target := visible.Sub(c.region.Min)
		if c.animation.Disposal[index] == gif.DisposalPrevious {
			c.previous = image.NewNRGBA(target)
			draw.Draw(c.previous, target, c.canvas, target.Min, draw.Src)
		}
		draw.Draw(c.canvas, target, frame, visible.Min, draw.Over)
	}
	return c.canvas
}

func (doc *Document) encodeGIF(ctx context.Context, writer io.Writer, crop image.Rectangle, covers []cover, progress func(int, int)) error {
	source := doc.animation
	if crop.Dx()*crop.Dy() > maxGIFFramePixels/len(source.Image) {
		return errors.New("GIF export exceeds 80 million composited pixels; crop to a smaller area")
	}

	result := &gif.GIF{
		Image:     make([]*image.Paletted, len(source.Image)),
		Delay:     source.Delay,
		LoopCount: source.LoopCount,
		Config:    image.Config{Width: crop.Dx(), Height: crop.Dy()},
	}
	c := newCompositor(source, crop)
	var mask *image.NRGBA
	if len(covers) > 0 {
		mask = image.NewNRGBA(c.canvas.Bounds())
		if err := drawCovers(ctx, mask, covers); err != nil {
			return err
		}
	}
	coverColors := make(map[color.Color]bool, len(covers))
	fallback := color.Palette{color.NRGBA{}}
	for _, cover := range covers {
		if !coverColors[cover.ink] {
			coverColors[cover.ink] = true
			fallback = append(fallback, cover.ink)
		}
	}
	fallback = append(fallback, palette.Plan9[:256-len(fallback)]...)

	transparent := false
	for i := range source.Image {
		if err := ctx.Err(); err != nil {
			return err
		}
		frame, hasTransparency, err := indexFrame(ctx, c.next(i), mask, fallback)
		if err != nil {
			return err
		}
		result.Image[i] = frame
		transparent = transparent || hasTransparency
		if progress != nil {
			progress(i+1, len(source.Image))
		}
	}
	if transparent {
		// Mark every frame with the same transparent index so independent
		// full-canvas frames clear to transparency, even after opaque frames.
		result.Disposal = make([]byte, len(result.Image))
		for i, frame := range result.Image {
			if err := reserveTransparency(ctx, frame, coverColors); err != nil {
				return err
			}
			result.Disposal[i] = gif.DisposalBackground
		}
	}

	return gif.EncodeAll(writer, result)
}

// indexFrame reads only the final pixels, without exposing the source color
// tables. It preserves exact colors unless the rendered frame exceeds 256.
func indexFrame(ctx context.Context, source, mask *image.NRGBA, fallback color.Palette) (*image.Paletted, bool, error) {
	result := image.NewPaletted(source.Bounds(), make(color.Palette, 0, 256))
	indices := make(map[color.NRGBA]uint8)
	transparent := false
	quantized := false
	for y := range source.Rect.Dy() {
		if err := ctx.Err(); err != nil {
			return nil, false, err
		}
		for x := range source.Rect.Dx() {
			ink := source.NRGBAAt(x, y)
			if mask != nil {
				if fill := mask.NRGBAAt(x, y); fill.A == 255 {
					ink = fill
				}
			}
			if ink.A == 0 {
				ink = color.NRGBA{}
				transparent = true
			}
			index, ok := indices[ink]
			if !ok {
				if len(result.Palette) == 256 && !quantized {
					quantized = true
					var remap [256]uint8
					for oldIndex, old := range result.Palette {
						mapped := fallbackIndex(fallback, old.(color.NRGBA))
						remap[oldIndex] = mapped
						indices[old.(color.NRGBA)] = mapped
					}
					for j, encoded := range result.Pix[:y*result.Stride+x] {
						result.Pix[j] = remap[encoded]
					}
					result.Palette = fallback
				}
				if quantized {
					index = fallbackIndex(fallback, ink)
				} else {
					index = uint8(len(result.Palette))
					result.Palette = append(result.Palette, ink)
				}
				indices[ink] = index
			}
			result.Pix[y*result.Stride+x] = index
		}
	}
	return result, transparent, nil
}

func fallbackIndex(palette color.Palette, ink color.NRGBA) uint8 {
	if ink.A == 0 {
		return 0
	}
	// Exclude the transparent entry when finding the nearest opaque color.
	return uint8(palette[1:].Index(ink) + 1)
}

func reserveTransparency(ctx context.Context, frame *image.Paletted, coverColors map[color.Color]bool) error {
	for index, ink := range frame.Palette {
		if _, _, _, alpha := ink.RGBA(); alpha == 0 {
			if index != 0 {
				frame.Palette[0], frame.Palette[index] = frame.Palette[index], frame.Palette[0]
				return remapFrameIndices(ctx, frame, uint8(index), 0)
			}
			return nil
		}
	}

	if len(frame.Palette) < 256 {
		index := uint8(len(frame.Palette))
		frame.Palette = append(frame.Palette, frame.Palette[0])
		frame.Palette[0] = color.NRGBA{}
		return remapFrameIndices(ctx, frame, index, 0)
	}

	// Make room for transparency by remapping a rarely used non-cover color.
	var counts [256]int
	for row := range frame.Rect.Dy() {
		if err := ctx.Err(); err != nil {
			return err
		}
		start := row * frame.Stride
		for _, index := range frame.Pix[start : start+frame.Rect.Dx()] {
			counts[index]++
		}
	}
	index := 1
	leastUsed := len(frame.Pix) + 1
	for i := 1; i < len(frame.Palette); i++ {
		if counts[i] < leastUsed && !coverColors[frame.Palette[i]] {
			index, leastUsed = i, counts[i]
		}
	}
	ink := frame.Palette[index]
	frame.Palette[index] = frame.Palette[0]
	frame.Palette[0] = color.NRGBA{}
	replacement := uint8(frame.Palette[1:].Index(ink) + 1)
	return remapFrameIndices(ctx, frame, uint8(index), replacement)
}

// The former first color moves to index. The old index becomes either
// transparent or the nearest remaining opaque color.
func remapFrameIndices(ctx context.Context, frame *image.Paletted, index, replacement uint8) error {
	for row := range frame.Rect.Dy() {
		if err := ctx.Err(); err != nil {
			return err
		}
		start := row * frame.Stride
		pixels := frame.Pix[start : start+frame.Rect.Dx()]
		for x, old := range pixels {
			switch old {
			case 0:
				pixels[x] = index
			case index:
				pixels[x] = replacement
			}
		}
	}
	return nil
}
