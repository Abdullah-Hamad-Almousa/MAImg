package imaging

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
)

func jpegOrientation(data []byte) uint16 {
	for i := 2; i+2 < len(data) && data[i] == 0xff; {
		marker := data[i+1]
		i += 2
		for marker == 0xff && i < len(data) {
			marker = data[i]
			i++
		}
		if marker == 0xda || marker == 0xd9 || i+2 > len(data) {
			break
		}
		size := int(binary.BigEndian.Uint16(data[i:]))
		if size < 2 || size > len(data)-i {
			break
		}
		segment := data[i+2 : i+size]
		if marker == 0xe1 && bytes.HasPrefix(segment, []byte("Exif\x00\x00")) {
			if value := tiffOrientation(segment[6:]); value != 0 {
				return value
			}
		}
		i += size
	}
	return 1
}

func tiffOrientation(data []byte) uint16 {
	if len(data) < 8 {
		return 0
	}
	var order binary.ByteOrder
	switch string(data[:2]) {
	case "II":
		order = binary.LittleEndian
	case "MM":
		order = binary.BigEndian
	default:
		return 0
	}
	if order.Uint16(data[2:]) != 42 {
		return 0
	}
	offset := order.Uint32(data[4:])
	if offset > uint32(len(data)-2) {
		return 0
	}
	entries := data[offset:]
	count := int(order.Uint16(entries))
	entries = entries[2:]
	if count > len(entries)/12 {
		return 0
	}
	for i := range count {
		entry := entries[i*12:]
		if order.Uint16(entry) == 0x112 && order.Uint16(entry[2:]) == 3 && order.Uint32(entry[4:]) == 1 {
			value := order.Uint16(entry[8:])
			if value >= 1 && value <= 8 {
				return value
			}
		}
	}
	return 0
}

type orientedImage struct {
	image.Image
	orientation uint16
}

func (src orientedImage) Bounds() image.Rectangle {
	rect := src.Image.Bounds()
	if src.orientation >= 5 {
		return image.Rect(0, 0, rect.Dy(), rect.Dx())
	}
	return image.Rect(0, 0, rect.Dx(), rect.Dy())
}

func (src orientedImage) At(x, y int) color.Color {
	rect := src.Image.Bounds()
	w, h := rect.Dx(), rect.Dy()
	switch src.orientation {
	case 2:
		x = w - 1 - x
	case 3:
		x, y = w-1-x, h-1-y
	case 4:
		y = h - 1 - y
	case 5:
		x, y = y, x
	case 6:
		x, y = y, h-1-x
	case 7:
		x, y = w-1-y, h-1-x
	case 8:
		x, y = w-1-y, x
	}
	return src.Image.At(rect.Min.X+x, rect.Min.Y+y)
}
