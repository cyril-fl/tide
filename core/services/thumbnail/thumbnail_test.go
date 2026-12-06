package thumbnail

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"testing"
)

// halves draws an image red on its left half, blue on its right.
func halves(w, h int, alpha uint8) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			c := color.RGBA{R: alpha, A: alpha}
			if x >= w/2 {
				c = color.RGBA{B: alpha, A: alpha}
			}
			img.SetRGBA(x, y, c)
		}
	}
	return img
}

// withOrientation puts after the SOI of a JPEG the EXIF block a phone writes, big-endian, Orientation alone.
func withOrientation(jpg []byte, turn byte) []byte {
	exif := []byte{0xFF, 0xE1, 0, 34, 'E', 'x', 'i', 'f', 0, 0,
		'M', 'M', 0, 42, 0, 0, 0, 8, // TIFF header, IFD at 8
		0, 1, // one entry
		0x01, 0x12, 0, 3, 0, 0, 0, 1, 0, turn, 0, 0, // Orientation, SHORT, 1, turn
		0, 0, 0, 0} // no next IFD
	return append(append([]byte{0xFF, 0xD8}, exif...), jpg[2:]...)
}

func TestMake(t *testing.T) {
	var photo bytes.Buffer
	if err := jpeg.Encode(&photo, halves(1000, 600, 255), nil); err != nil {
		t.Fatal(err)
	}

	got, ok, err := Make(context.Background(), photo.Bytes(), 256)
	if err != nil || !ok {
		t.Fatalf("Make = %v, %v", ok, err)
	}
	img, format, err := image.Decode(bytes.NewReader(got))
	if err != nil || format != "jpeg" || img.Bounds().Dx() != 256 || img.Bounds().Dy() != 153 {
		t.Errorf("thumbnail = %s %v, %v, want a 256×153 jpeg", format, img.Bounds(), err)
	}

	// Turned a quarter clockwise: shown 600 wide, the left half (red) on top.
	got, ok, err = Make(context.Background(), withOrientation(photo.Bytes(), 6), 256)
	if err != nil || !ok {
		t.Fatalf("Make turned = %v, %v", ok, err)
	}
	img, _, _ = image.Decode(bytes.NewReader(got))
	if img.Bounds().Dx() != 256 || img.Bounds().Dy() != 426 {
		t.Errorf("turned = %v, want 256×426", img.Bounds())
	}
	if r, _, b, _ := img.At(128, 10).RGBA(); r < b {
		t.Errorf("turned top = r%d b%d, want red", r>>8, b>>8)
	}
	if r, _, b, _ := img.At(128, 416).RGBA(); b < r {
		t.Errorf("turned bottom = r%d b%d, want blue", r>>8, b>>8)
	}
}

func TestMakeKeepsTransparency(t *testing.T) {
	var logo bytes.Buffer
	if err := png.Encode(&logo, halves(600, 300, 128)); err != nil {
		t.Fatal(err)
	}
	got, ok, err := Make(context.Background(), logo.Bytes(), 256)
	if _, format, _ := image.Decode(bytes.NewReader(got)); err != nil || !ok || format != "png" {
		t.Errorf("Make = %s, %v, %v, want a png", format, ok, err)
	}
}

// The original is served: an image no wider, or that cannot be read.
func TestMakeKeepsOriginal(t *testing.T) {
	var small bytes.Buffer
	if err := png.Encode(&small, halves(200, 900, 255)); err != nil {
		t.Fatal(err)
	}
	for name, data := range map[string][]byte{"narrow": small.Bytes(), "not an image": []byte("%PDF-1.7")} {
		if got, ok, err := Make(context.Background(), data, 256); ok || err != nil || got != nil {
			t.Errorf("%s: Make = %d bytes, %v, %v, want the original kept", name, len(got), ok, err)
		}
	}
}

func TestOrientation(t *testing.T) {
	var photo bytes.Buffer
	if err := jpeg.Encode(&photo, halves(8, 8, 255), nil); err != nil {
		t.Fatal(err)
	}
	for name, c := range map[string]struct {
		data []byte
		want int
	}{
		"none":      {photo.Bytes(), 1},
		"turned":    {withOrientation(photo.Bytes(), 8), 8},
		"invalid":   {withOrientation(photo.Bytes(), 9), 1},
		"truncated": {withOrientation(photo.Bytes(), 6)[:20], 1},
		"png":       {[]byte("\x89PNG\r\n\x1a\n"), 1},
	} {
		if got := orientation(c.data); got != c.want {
			t.Errorf("%s: orientation = %d, want %d", name, got, c.want)
		}
	}
}

func TestTooLarge(t *testing.T) {
	for name, c := range map[string]struct {
		config image.Config
		want   bool
	}{
		"48 MP photo":     {image.Config{ColorModel: color.YCbCrModel, Width: 8000, Height: 6000}, false},
		"30 MP 8-bit":     {image.Config{ColorModel: color.NRGBAModel, Width: 6000, Height: 5000}, false},
		"30 MP 16-bit":    {image.Config{ColorModel: color.NRGBA64Model, Width: 6000, Height: 5000}, true},
		"100k × 100k PNG": {image.Config{ColorModel: color.NRGBAModel, Width: 100_000, Height: 100_000}, true},
	} {
		if got := tooLarge(c.config); got != c.want {
			t.Errorf("%s: tooLarge = %v, want %v", name, got, c.want)
		}
	}
}

// An ask cancelled while every slot is taken gives up without decoding.
func TestMakeCancelledWhileWaiting(t *testing.T) {
	var photo bytes.Buffer
	if err := jpeg.Encode(&photo, halves(1000, 600, 255), nil); err != nil {
		t.Fatal(err)
	}
	for range cap(slots) {
		slots <- struct{}{}
	}
	defer func() {
		for range cap(slots) {
			<-slots
		}
	}()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if got, ok, err := Make(ctx, photo.Bytes(), 256); ok || err != nil || got != nil {
		t.Errorf("Make = %d bytes, %v, %v, want nothing", len(got), ok, err)
	}
}
