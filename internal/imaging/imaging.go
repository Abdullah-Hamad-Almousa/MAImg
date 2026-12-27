// Package imaging opens and crops local still images and GIF animations.
package imaging

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/gif"
	"image/jpeg"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"sync"
)

const maxFile = 64 << 20
const MaxShapes = 100

type Info struct {
	Width      int    `json:"width"`
	Height     int    `json:"height"`
	Format     string `json:"format"`
	FrameCount int    `json:"frameCount"`
	Delays     []int  `json:"delays"`
	LoopCount  int    `json:"loopCount"`
}

type Rect struct {
	X      int `json:"x"`
	Y      int `json:"y"`
	Width  int `json:"width"`
	Height int `json:"height"`
}

type Shape struct {
	Rect  Rect   `json:"rect"`
	Color string `json:"color"`
}

type ExportOptions struct {
	Crop      Rect    `json:"crop"`
	Shapes    []Shape `json:"shapes"`
	Overwrite bool    `json:"-"`
}

type Document struct {
	info            Info
	source          image.Image
	animation       *gif.GIF
	path            string
	identity        os.FileInfo
	previewCache    [8]previewEntry
	previewClock    int
	previewMu       sync.Mutex
	previewGIF      *compositor
	previewGIFFrame int
}

type previewEntry struct {
	frame int
	url   string
	used  int
}

func Open(path string) (*Document, error) {
	absolutePath, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	// Check the path before opening and recheck the descriptor below. The
	// nonblocking flag protects against a FIFO substituted between those steps.
	pathInfo, err := os.Stat(absolutePath)
	if err != nil {
		return nil, err
	}
	if !pathInfo.Mode().IsRegular() {
		return nil, errors.New("select a regular image file")
	}
	file, err := os.OpenFile(absolutePath, os.O_RDONLY|nonblockingOpen, 0)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	stat, err := file.Stat()
	if err != nil {
		return nil, err
	}
	if !stat.Mode().IsRegular() || stat.Size() > maxFile {
		return nil, errors.New("select a regular image file no larger than 64 MiB")
	}
	data, err := io.ReadAll(io.LimitReader(file, maxFile+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxFile {
		return nil, errors.New("image file exceeds 64 MiB")
	}
	config, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("read image dimensions: %w", err)
	}
	maxPixels := 40_000_000
	if format == "gif" {
		maxPixels = 8_000_000
	}
	if config.Width <= 0 || config.Height <= 0 || config.Width > maxPixels/config.Height {
		return nil, errors.New("image exceeds the canvas size limit")
	}
	doc := &Document{info: Info{Width: config.Width, Height: config.Height, Format: format, FrameCount: 1, Delays: []int{}, LoopCount: -1}, path: absolutePath, identity: stat}
	if format == "gif" {
		disposal, err := validateGIF(data, config.Width, config.Height)
		if err != nil {
			return nil, err
		}
		animation, err := gif.DecodeAll(bytes.NewReader(data))
		if err != nil {
			return nil, fmt.Errorf("decode GIF: %w", err)
		}
		animation.Disposal = disposal
		doc.animation = animation
		doc.info.FrameCount = len(animation.Image)
		doc.info.LoopCount = animation.LoopCount
		doc.info.Delays = make([]int, len(animation.Delay))
		for i, delay := range animation.Delay {
			doc.info.Delays[i] = delay * 10
		}
		return doc, nil
	}
	doc.source, _, err = image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("decode image: %w", err)
	}
	if format == "jpeg" {
		if orientation := jpegOrientation(data); orientation > 1 {
			doc.source = orientedImage{Image: doc.source, orientation: orientation}
			doc.info.Width, doc.info.Height = doc.source.Bounds().Dx(), doc.source.Bounds().Dy()
		}
	}
	return doc, nil
}

func (doc *Document) Info() Info {
	info := doc.info
	info.Delays = append([]int{}, info.Delays...)
	return info
}

func (doc *Document) bounds() image.Rectangle {
	return image.Rect(0, 0, doc.info.Width, doc.info.Height)
}

func (doc *Document) Preview(frame int) (string, error) {
	return doc.PreviewContext(context.Background(), frame)
}

func (doc *Document) PreviewContext(ctx context.Context, frame int) (string, error) {
	if frame < 0 || frame >= doc.info.FrameCount {
		return "", errors.New("preview frame is out of bounds")
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	doc.previewMu.Lock()
	defer doc.previewMu.Unlock()
	for i := range doc.previewCache {
		entry := &doc.previewCache[i]
		if entry.url != "" && entry.frame == frame {
			doc.previewClock++
			entry.used = doc.previewClock
			return entry.url, nil
		}
	}

	source := doc.source
	if doc.animation != nil {
		if doc.previewGIF == nil || frame < doc.previewGIFFrame {
			doc.previewGIF = newCompositor(doc.animation, doc.bounds())
			doc.previewGIFFrame = -1
		}
		for doc.previewGIFFrame < frame {
			if err := ctx.Err(); err != nil {
				return "", err
			}
			doc.previewGIFFrame++
			doc.previewGIF.next(doc.previewGIFFrame)
		}
		source = doc.previewGIF.canvas
	}
	const maxEdge = 1000
	width, height := doc.info.Width, doc.info.Height
	if largest := max(width, height); largest > maxEdge {
		width = max(1, width*maxEdge/largest)
		height = max(1, height*maxEdge/largest)
	}
	preview := image.NewNRGBA(image.Rect(0, 0, width, height))
	for y := range height {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		for x := range width {
			preview.Set(x, y, source.At(x*doc.info.Width/width, y*doc.info.Height/height))
		}
	}
	var encoded bytes.Buffer
	if err := png.Encode(&encoded, preview); err != nil {
		return "", err
	}
	url := "data:image/png;base64," + base64.StdEncoding.EncodeToString(encoded.Bytes())
	oldest := 0
	for i := range doc.previewCache {
		if doc.previewCache[i].used < doc.previewCache[oldest].used {
			oldest = i
		}
	}
	doc.previewClock++
	doc.previewCache[oldest] = previewEntry{frame: frame, url: url, used: doc.previewClock}
	return url, nil
}

func boundedRect(rect Rect, bounds image.Rectangle) (image.Rectangle, error) {
	if rect.X < 0 || rect.Y < 0 || rect.Width <= 0 || rect.Height <= 0 ||
		rect.X >= bounds.Dx() || rect.Y >= bounds.Dy() ||
		rect.Width > bounds.Dx()-rect.X || rect.Height > bounds.Dy()-rect.Y {
		return image.Rectangle{}, errors.New("rectangle must have positive dimensions and fit inside the image")
	}
	return image.Rect(rect.X, rect.Y, rect.X+rect.Width, rect.Y+rect.Height), nil
}

type cover struct {
	rect image.Rectangle
	ink  color.NRGBA
}

func drawCovers(ctx context.Context, dst draw.Image, covers []cover) error {
	for _, shape := range covers {
		if err := ctx.Err(); err != nil {
			return err
		}
		draw.Draw(dst, shape.rect, image.NewUniform(shape.ink), image.Point{}, draw.Src)
	}
	return nil
}

func (doc *Document) Export(ctx context.Context, path string, options ExportOptions) error {
	return doc.ExportWithProgress(ctx, path, options, nil)
}

func (doc *Document) ExportWithProgress(ctx context.Context, path string, options ExportOptions, progress func(done, total int)) error {
	crop, err := boundedRect(options.Crop, doc.bounds())
	if err != nil {
		return fmt.Errorf("invalid crop: %w", err)
	}
	if len(options.Shapes) > MaxShapes {
		return fmt.Errorf("image cannot have more than %d shapes", MaxShapes)
	}
	covers := make([]cover, 0, len(options.Shapes))
	for _, shape := range options.Shapes {
		rect, err := boundedRect(shape.Rect, doc.bounds())
		if err != nil {
			return fmt.Errorf("invalid shape: %w", err)
		}
		ink, err := parseColor(shape.Color)
		if err != nil {
			return err
		}
		if visible := rect.Intersect(crop); !visible.Empty() {
			covers = append(covers, cover{rect: visible.Sub(crop.Min), ink: ink})
		}
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	destination, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	if destination == doc.path {
		return errors.New("export destination must differ from the source image")
	}
	existing, existingErr := os.Stat(destination)
	if existingErr == nil && os.SameFile(doc.identity, existing) {
		return errors.New("export destination must differ from the source image")
	}

	temp, err := os.CreateTemp(filepath.Dir(destination), ".maimg-*")
	if err != nil {
		return err
	}
	defer os.Remove(temp.Name())
	defer temp.Close()
	writer := contextWriter{ctx: ctx, Writer: temp}
	if doc.animation != nil {
		err = doc.encodeGIF(ctx, writer, crop, covers, progress)
	} else {
		result := image.NewNRGBA(image.Rect(0, 0, crop.Dx(), crop.Dy()))
		draw.Draw(result, result.Bounds(), doc.source, crop.Min, draw.Src)
		if err := drawCovers(ctx, result, covers); err != nil {
			return err
		}
		if doc.info.Format == "jpeg" {
			err = jpeg.Encode(writer, result, &jpeg.Options{Quality: 95})
		} else {
			err = png.Encode(writer, result)
		}
		if err == nil && progress != nil {
			progress(1, 1)
		}
	}
	if err != nil {
		return err
	}
	if err := temp.Close(); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if !options.Overwrite {
		return os.Link(temp.Name(), destination)
	}
	return os.Rename(temp.Name(), destination)
}

type contextWriter struct {
	ctx context.Context
	io.Writer
}

func (w contextWriter) Write(data []byte) (int, error) {
	if err := w.ctx.Err(); err != nil {
		return 0, err
	}
	return w.Writer.Write(data)
}

func parseColor(value string) (color.NRGBA, error) {
	if len(value) != 7 || value[0] != '#' {
		return color.NRGBA{}, errors.New("shape fill color must use opaque #RRGGBB")
	}
	components, err := hex.DecodeString(value[1:])
	if err != nil {
		return color.NRGBA{}, errors.New("shape color contains invalid hexadecimal digits")
	}
	return color.NRGBA{R: components[0], G: components[1], B: components[2], A: 255}, nil
}
