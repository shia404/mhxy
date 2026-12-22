//go:build windows

package screenshot

import (
	"bytes"
	"image/png"
	"testing"
)

func TestLooksBlank(t *testing.T) {
	if !looksBlank(make([]byte, 100*4)) {
		t.Error("all-zero pixels should be blank")
	}
	pixels := make([]byte, 100*4)
	pixels[0] = 255
	if looksBlank(pixels) {
		t.Error("pixels with visible content should not be blank")
	}
}

func TestBGRAEncoding(t *testing.T) {
	width, height := 2, 1
	pixels := []byte{
		10, 20, 30, 0, // B=10,G=20,R=30
		40, 50, 60, 0, // B=40,G=50,R=60
	}
	result, err := encodeResult(pixels, width, height, "测试窗口")
	if err != nil {
		t.Fatalf("encodeResult() error = %v", err)
	}
	if result.Width != width || result.Height != height || result.WindowTitle != "测试窗口" {
		t.Errorf("result metadata = %+v", result)
	}
	img, err := png.Decode(bytes.NewReader(result.PNG))
	if err != nil {
		t.Fatalf("decode PNG: %v", err)
	}
	r, g, b, a := img.At(0, 0).RGBA()
	if r>>8 != 30 || g>>8 != 20 || b>>8 != 10 || a>>8 != 255 {
		t.Errorf("pixel(0,0) = %d,%d,%d,%d; want 30,20,10,255", r>>8, g>>8, b>>8, a>>8)
	}
	r, g, b, _ = img.At(1, 0).RGBA()
	if r>>8 != 60 || g>>8 != 50 || b>>8 != 40 {
		t.Errorf("pixel(1,0) = %d,%d,%d; want 60,50,40", r>>8, g>>8, b>>8)
	}
}
