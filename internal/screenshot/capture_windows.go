//go:build windows

package screenshot

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/png"
	"os"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	user32 = windows.NewLazySystemDLL("user32.dll")
	dwmapi = windows.NewLazySystemDLL("dwmapi.dll")
	gdi32  = windows.NewLazySystemDLL("gdi32.dll")

	procGetForegroundWindow      = user32.NewProc("GetForegroundWindow")
	procIsWindowVisible          = user32.NewProc("IsWindowVisible")
	procIsIconic                 = user32.NewProc("IsIconic")
	procGetWindowTextLengthW     = user32.NewProc("GetWindowTextLengthW")
	procGetWindowTextW           = user32.NewProc("GetWindowTextW")
	procGetWindowRect            = user32.NewProc("GetWindowRect")
	procGetWindowThreadProcessID = user32.NewProc("GetWindowThreadProcessId")
	procGetDC                    = user32.NewProc("GetDC")
	procReleaseDC                = user32.NewProc("ReleaseDC")
	procPrintWindow              = user32.NewProc("PrintWindow")

	procDwmGetWindowAttribute = dwmapi.NewProc("DwmGetWindowAttribute")

	procCreateCompatibleDC     = gdi32.NewProc("CreateCompatibleDC")
	procDeleteDC               = gdi32.NewProc("DeleteDC")
	procCreateCompatibleBitmap = gdi32.NewProc("CreateCompatibleBitmap")
	procSelectObject           = gdi32.NewProc("SelectObject")
	procDeleteObject           = gdi32.NewProc("DeleteObject")
	procBitBlt                 = gdi32.NewProc("BitBlt")
	procGetDIBits              = gdi32.NewProc("GetDIBits")
)

const (
	dwmwaExtendedFrameBounds = 9
	pwRenderFullContent      = 0x00000002
	srcCopy                  = 0x00CC0020
	captureBLT               = 0x40000000
	dibRGBColors             = 0
	biRGB                    = 0
)

type rect struct {
	Left   int32
	Top    int32
	Right  int32
	Bottom int32
}

type bitmapInfoHeader struct {
	Size          uint32
	Width         int32
	Height        int32
	Planes        uint16
	BitCount      uint16
	Compression   uint32
	SizeImage     uint32
	XPelsPerMeter int32
	YPelsPerMeter int32
	ClrUsed       uint32
	ClrImportant  uint32
}

type bitmapInfo struct {
	Header bitmapInfoHeader
	Colors [1]uint32
}

// CaptureForegroundWindow captures the complete content of the current
// foreground window. It never captures the whole desktop unless that window
// itself fills the screen. If the foreground window belongs to this process,
// an error is returned instead of sending the assistant UI to OCR.
func CaptureForegroundWindow() (Result, error) {
	hwnd, _, _ := procGetForegroundWindow.Call()
	if hwnd == 0 {
		return Result{}, errors.New("没有找到前台窗口")
	}
	visible, _, _ := procIsWindowVisible.Call(hwnd)
	if visible == 0 {
		return Result{}, errors.New("前台窗口不可见，无法截图")
	}
	iconic, _, _ := procIsIconic.Call(hwnd)
	if iconic != 0 {
		return Result{}, errors.New("前台窗口已最小化，无法截图")
	}

	var pid uint32
	procGetWindowThreadProcessID.Call(hwnd, uintptr(unsafe.Pointer(&pid)))
	if pid == uint32(os.Getpid()) {
		return Result{}, errors.New("当前前台窗口是梦幻西游助手自身，请先切换到目标窗口再按快捷键")
	}

	title := windowTitle(hwnd)

	// First try PrintWindow, which can capture the full window even when it is
	// partially covered or off-screen.
	if winRect, ok := windowRect(hwnd); ok {
		if pixels, ok, err := captureWithDraw(winRect.width(), winRect.height(), func(memDC uintptr) bool {
			result, _, _ := procPrintWindow.Call(hwnd, memDC, pwRenderFullContent)
			return result != 0
		}); err == nil && ok && !looksBlank(pixels) {
			return encodeResult(pixels, winRect.width(), winRect.height(), title)
		}
	}

	// Fallback for DirectX/game windows where PrintWindow returns black:
	// BitBlt only the foreground window's own rectangle from the screen.
	bounds := extendedFrameBounds(hwnd)
	if !bounds.valid() {
		return Result{}, errors.New("无法获取前台窗口边界")
	}
	width, height := bounds.width(), bounds.height()
	if width <= 0 || height <= 0 {
		return Result{}, errors.New("前台窗口尺寸无效")
	}

	var screenDC uintptr
	pixels, ok, err := captureWithDraw(width, height, func(memDC uintptr) bool {
		screenDC, _, _ = procGetDC.Call(0)
		if screenDC == 0 {
			return false
		}
		defer procReleaseDC.Call(0, screenDC)
		result, _, _ := procBitBlt.Call(
			memDC, 0, 0, uintptr(width), uintptr(height),
			screenDC, uintptr(bounds.Left), uintptr(bounds.Top),
			srcCopy|captureBLT,
		)
		return result != 0
	})
	if err != nil {
		return Result{}, fmt.Errorf("窗口截图失败: %w", err)
	}
	if !ok || looksBlank(pixels) {
		return Result{}, errors.New("截图结果为空，目标窗口可能使用独占全屏、硬件加速或受保护内容，无法捕获")
	}
	return encodeResult(pixels, width, height, title)
}

func (r rect) width() int {
	return int(r.Right - r.Left)
}

func (r rect) height() int {
	return int(r.Bottom - r.Top)
}

func (r rect) valid() bool {
	return r.Right > r.Left && r.Bottom > r.Top
}

func windowTitle(hwnd uintptr) string {
	length, _, _ := procGetWindowTextLengthW.Call(hwnd)
	if length == 0 {
		return ""
	}
	buf := make([]uint16, length+1)
	copied, _, _ := procGetWindowTextW.Call(hwnd, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	if copied == 0 {
		return ""
	}
	return strings.TrimSpace(windows.UTF16ToString(buf[:copied]))
}

func windowRect(hwnd uintptr) (rect, bool) {
	var r rect
	result, _, _ := procGetWindowRect.Call(hwnd, uintptr(unsafe.Pointer(&r)))
	if result == 0 || !r.valid() {
		return rect{}, false
	}
	return r, true
}

func extendedFrameBounds(hwnd uintptr) rect {
	var r rect
	size := uintptr(unsafe.Sizeof(r))
	result, _, _ := procDwmGetWindowAttribute.Call(hwnd, dwmwaExtendedFrameBounds, uintptr(unsafe.Pointer(&r)), size)
	if result == 0 && r.valid() {
		return r
	}
	if fallback, ok := windowRect(hwnd); ok {
		return fallback
	}
	return rect{}
}

// captureWithDraw creates a 32-bit top-down DIB, lets draw paint into its
// memory DC, then copies the BGRA pixels into a Go slice.
func captureWithDraw(width, height int, draw func(memDC uintptr) bool) ([]byte, bool, error) {
	if width <= 0 || height <= 0 || width > 32767 || height > 32767 {
		return nil, false, errors.New("窗口尺寸超出限制")
	}

	screenDC, _, _ := procGetDC.Call(0)
	if screenDC == 0 {
		return nil, false, errors.New("无法获取屏幕设备上下文")
	}
	defer procReleaseDC.Call(0, screenDC)

	memDC, _, _ := procCreateCompatibleDC.Call(screenDC)
	if memDC == 0 {
		return nil, false, errors.New("无法创建内存设备上下文")
	}
	defer procDeleteDC.Call(memDC)

	bitmap, _, _ := procCreateCompatibleBitmap.Call(screenDC, uintptr(width), uintptr(height))
	if bitmap == 0 {
		return nil, false, errors.New("无法创建位图")
	}
	defer procDeleteObject.Call(bitmap)

	oldObject, _, _ := procSelectObject.Call(memDC, bitmap)
	if oldObject == 0 {
		return nil, false, errors.New("无法选择位图")
	}
	drawOK := draw(memDC)
	// GetDIBits requires the bitmap not to be selected into a DC.
	procSelectObject.Call(memDC, oldObject)
	if !drawOK {
		return nil, false, nil
	}

	pixels := make([]byte, width*height*4)
	info := bitmapInfo{
		Header: bitmapInfoHeader{
			Size:        uint32(unsafe.Sizeof(bitmapInfoHeader{})),
			Width:       int32(width),
			Height:      -int32(height), // top-down DIB
			Planes:      1,
			BitCount:    32,
			Compression: biRGB,
		},
	}
	lines, _, _ := procGetDIBits.Call(
		memDC, bitmap, 0, uintptr(height),
		uintptr(unsafe.Pointer(&pixels[0])),
		uintptr(unsafe.Pointer(&info)),
		dibRGBColors,
	)
	if int(lines) != height {
		return nil, false, errors.New("读取截图像素失败")
	}
	return pixels, true, nil
}

func looksBlank(pixels []byte) bool {
	if len(pixels) < 4 {
		return true
	}
	total := len(pixels) / 4
	nonBlank := 0
	for i := 0; i+3 < len(pixels); i += 4 {
		if pixels[i] != 0 || pixels[i+1] != 0 || pixels[i+2] != 0 {
			nonBlank++
		}
	}
	// Less than 0.3% non-black pixels is treated as an empty capture.
	return nonBlank*1000 < total*3
}

func bgraToRGBA(pixels []byte, width, height int) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	for y := 0; y < height; y++ {
		srcRow := pixels[y*width*4 : (y+1)*width*4]
		dstRow := img.Pix[y*img.Stride : y*img.Stride+width*4]
		for x := 0; x < width; x++ {
			si := x * 4
			di := x * 4
			dstRow[di] = srcRow[si+2]
			dstRow[di+1] = srcRow[si+1]
			dstRow[di+2] = srcRow[si]
			dstRow[di+3] = 255
		}
	}
	return img
}

func encodeResult(pixels []byte, width, height int, title string) (Result, error) {
	img := bgraToRGBA(pixels, width, height)
	var buf bytes.Buffer
	encoder := png.Encoder{CompressionLevel: png.BestSpeed}
	if err := encoder.Encode(&buf, img); err != nil {
		return Result{}, fmt.Errorf("编码截图失败: %w", err)
	}
	return Result{
		PNG:         buf.Bytes(),
		Width:       width,
		Height:      height,
		WindowTitle: title,
	}, nil
}
