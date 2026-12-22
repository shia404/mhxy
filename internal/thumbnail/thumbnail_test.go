package thumbnail

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"strings"
	"testing"
)

func TestDataURLScalesImage(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 800, 400))
	for y := 0; y < 400; y++ {
		for x := 0; x < 800; x++ {
			img.SetRGBA(x, y, color.RGBA{R: 20, G: 120, B: 220, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	url, err := DataURL(buf.Bytes(), 320, 200)
	if err != nil {
		t.Fatalf("DataURL() error = %v", err)
	}
	if !strings.HasPrefix(url, "data:image/jpeg;base64,") {
		t.Errorf("URL prefix = %q", url[:min(40, len(url))])
	}
	if len(url) < 200 {
		t.Errorf("thumbnail data URL too short: %d", len(url))
	}
	if _, err := DataURL(nil, 320, 200); err == nil {
		t.Fatal("DataURL(empty) error = nil, want error")
	}
}
