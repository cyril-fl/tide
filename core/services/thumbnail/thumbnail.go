// Package thumbnail shrinks an image for a note's tile in the mosaic.
package thumbnail

import (
	"bytes"
	"context"
	"encoding/binary"
	"image"
	"image/color"
	_ "image/gif" // the formats of domain.FileTypes
	"image/jpeg"
	"image/png"

	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp"
)

// maxPixels caps what is decoded, 4 bytes a pixel: a 48 MP phone photo fits, a crafted PNG of a few KB that claims
// 100k × 100k does not.
const maxPixels = 50_000_000

// tooLarge tells an image too large to decode: a 16-bit PNG takes 8 bytes a pixel, so it counts twice.
func tooLarge(config image.Config) bool {
	pixels := config.Width * config.Height
	if config.ColorModel == color.RGBA64Model || config.ColorModel == color.NRGBA64Model {
		pixels *= 2
	}
	return pixels > maxPixels
}

// slots bounds the decodings at once: a mosaic asks for every tile together, each photo takes tens of MB decoded.
var slots = make(chan struct{}, 2)

// Make shrinks data to width, as a JPEG, or a PNG when it has transparency, turned as its EXIF says. ok is false when
// the image is no wider, cannot be decoded or is too large to, or ctx ends while it waits its turn: the caller serves
// the original.
func Make(ctx context.Context, data []byte, width int) (thumbnail []byte, ok bool, err error) {
	config, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || tooLarge(config) {
		return nil, false, nil
	}
	turn := orientation(data)
	shown := config.Width
	if turn >= 5 { // turned a quarter: shown as wide as it is high
		shown = config.Height
	}
	if shown <= width {
		return nil, false, nil
	}

	// A tile scrolled away cancels its ask: nobody waits for its photo any more.
	select {
	case slots <- struct{}{}:
	case <-ctx.Done():
		return nil, false, nil
	}
	defer func() { <-slots }()
	src, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, false, nil
	}
	bounds := src.Bounds()
	dst := image.NewRGBA(image.Rect(0, 0, max(1, bounds.Dx()*width/shown), max(1, bounds.Dy()*width/shown)))
	draw.BiLinear.Scale(dst, dst.Bounds(), src, bounds, draw.Src, nil)
	turned := orient(dst, turn)

	var out bytes.Buffer
	if turned.Opaque() {
		err = jpeg.Encode(&out, turned, &jpeg.Options{Quality: 80})
	} else {
		err = png.Encode(&out, turned)
	}
	return out.Bytes(), err == nil, err
}

// orient turns img as an EXIF Orientation (2 to 8) says, mirrors included.
func orient(img *image.RGBA, turn int) *image.RGBA {
	if turn < 2 || turn > 8 {
		return img
	}
	w, h := img.Bounds().Dx(), img.Bounds().Dy()
	// Where the pixel at x, y goes.
	to := map[int]func(x, y int) (int, int){
		2: func(x, y int) (int, int) { return w - 1 - x, y },
		3: func(x, y int) (int, int) { return w - 1 - x, h - 1 - y },
		4: func(x, y int) (int, int) { return x, h - 1 - y },
		5: func(x, y int) (int, int) { return y, x },
		6: func(x, y int) (int, int) { return h - 1 - y, x },
		7: func(x, y int) (int, int) { return h - 1 - y, w - 1 - x },
		8: func(x, y int) (int, int) { return y, w - 1 - x },
	}[turn]
	out := image.NewRGBA(image.Rect(0, 0, w, h))
	if turn >= 5 {
		out = image.NewRGBA(image.Rect(0, 0, h, w))
	}
	for y := range h {
		for x := range w {
			dx, dy := to(x, y)
			out.SetRGBA(dx, dy, img.RGBAAt(x, y))
		}
	}
	return out
}

// orientation reads the EXIF Orientation of a JPEG, 1 when it has none: a phone saves a photo as its sensor took it,
// and the tag says how to turn it. Browsers apply it to the original, the thumbnail must too.
func orientation(data []byte) int {
	if len(data) < 4 || data[0] != 0xFF || data[1] != 0xD8 {
		return 1
	}
	for i := 2; i+4 <= len(data) && data[i] == 0xFF; {
		marker, size := data[i+1], int(binary.BigEndian.Uint16(data[i+2:]))
		end := i + 2 + size
		// The image data starts at SOS: the EXIF comes before it.
		if marker == 0xDA || size < 2 || end > len(data) {
			return 1
		}
		if segment := data[i+4 : end]; marker == 0xE1 && bytes.HasPrefix(segment, []byte("Exif\x00\x00")) {
			return tiffOrientation(segment[6:])
		}
		i = end
	}
	return 1
}

// tiffOrientation reads the Orientation tag (0x0112) of the first IFD of an EXIF block.
func tiffOrientation(tiff []byte) int {
	if len(tiff) < 8 {
		return 1
	}
	var order binary.ByteOrder = binary.BigEndian
	if string(tiff[:2]) == "II" {
		order = binary.LittleEndian
	}
	ifd := int(order.Uint32(tiff[4:]))
	if ifd < 0 || ifd+2 > len(tiff) {
		return 1
	}
	for entry := ifd + 2; entry+12 <= len(tiff) && entry < ifd+2+12*int(order.Uint16(tiff[ifd:])); entry += 12 {
		if order.Uint16(tiff[entry:]) == 0x0112 {
			if turn := int(order.Uint16(tiff[entry+8:])); turn >= 1 && turn <= 8 {
				return turn
			}
			return 1
		}
	}
	return 1
}
