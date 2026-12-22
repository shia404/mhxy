package thumbnail

import (
	"bytes"
	"encoding/base64"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	_ "image/png"
)

// DataURL decodes a PNG screenshot, scales it proportionally to fit within
// maxWidth x maxHeight (using bilinear sampling) and returns a JPEG data URL.
// The original image is never saved to disk.
func DataURL(pngBytes []byte, maxWidth, maxHeight int) (string, error) {
	if len(pngBytes) == 0 {
		return "", errors.New("empty image")
	}
	if maxWidth <= 0 {
		maxWidth = 320
	}
	if maxHeight <= 0 {
		maxHeight = 200
	}
	src, _, err := image.Decode(bytes.NewReader(pngBytes))
	if err != nil {
		return "", err
	}
	bounds := src.Bounds()
	srcW, srcH := bounds.Dx(), bounds.Dy()
	if srcW <= 0 || srcH <= 0 {
		return "", errors.New("invalid image bounds")
	}
	dstW, dstH := srcW, srcH
	scale := 1.0
	if float64(dstW)/float64(maxWidth) > scale {
		scale = float64(maxWidth) / float64(dstW)
	}
	if float64(dstH)/float64(maxHeight) > scale {
		scale = float64(maxHeight) / float64(dstH)
	}
	if scale < 1 {
		dstW = int(float64(srcW) * scale)
		dstH = int(float64(srcH) * scale)
		if dstW < 1 {
			dstW = 1
		}
		if dstH < 1 {
			dstH = 1
		}
	}
	dst := image.NewRGBA(image.Rect(0, 0, dstW, dstH))
	// Precompute source samples into 8-bit RGBA for faster bilinear sampling.
	readPixel := func(x, y int) (float64, float64, float64, float64) {
		if x < bounds.Min.X {
			x = bounds.Min.X
		}
		if y < bounds.Min.Y {
			y = bounds.Min.Y
		}
		if x >= bounds.Max.X {
			x = bounds.Max.X - 1
		}
		if y >= bounds.Max.Y {
			y = bounds.Max.Y - 1
		}
		r, g, b, a := src.At(x, y).RGBA()
		return float64(r >> 8), float64(g >> 8), float64(b >> 8), float64(a >> 8)
	}
	for y := 0; y < dstH; y++ {
		sy := (float64(y)+0.5)*float64(srcH)/float64(dstH) - 0.5
		y0 := int(sy)
		if sy < 0 {
			y0 = 0
		}
		y1 := y0 + 1
		wy := sy - float64(y0)
		if wy < 0 {
			wy = 0
		}
		if y1 >= srcH {
			y1 = srcH - 1
		}
		for x := 0; x < dstW; x++ {
			sx := (float64(x)+0.5)*float64(srcW)/float64(dstW) - 0.5
			x0 := int(sx)
			if sx < 0 {
				x0 = 0
			}
			x1 := x0 + 1
			wx := sx - float64(x0)
			if wx < 0 {
				wx = 0
			}
			if x1 >= srcW {
				x1 = srcW - 1
			}
			r00, g00, b00, a00 := readPixel(x0+bounds.Min.X, y0+bounds.Min.Y)
			r10, g10, b10, a10 := readPixel(x1+bounds.Min.X, y0+bounds.Min.Y)
			r01, g01, b01, a01 := readPixel(x0+bounds.Min.X, y1+bounds.Min.Y)
			r11, g11, b11, a11 := readPixel(x1+bounds.Min.X, y1+bounds.Min.Y)
			mix := func(v00, v10, v01, v11 float64) uint8 {
				top := v00*(1-wx) + v10*wx
				bottom := v01*(1-wx) + v11*wx
				value := top*(1-wy) + bottom*wy
				if value < 0 {
					value = 0
				}
				if value > 255 {
					value = 255
				}
				return uint8(value + 0.5)
			}
			dst.SetRGBA(x, y, color.RGBA{
				R: mix(r00, r10, r01, r11),
				G: mix(g00, g10, g01, g11),
				B: mix(b00, b10, b01, b11),
				A: mix(a00, a10, a01, a11),
			})
		}
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, dst, &jpeg.Options{Quality: 82}); err != nil {
		return "", err
	}
	return "data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(buf.Bytes()), nil
}
