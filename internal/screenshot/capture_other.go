//go:build !windows

package screenshot

import "errors"

// CaptureForegroundWindow is currently implemented for Windows only.
func CaptureForegroundWindow() (Result, error) {
	return Result{}, errors.New("当前平台暂不支持前台窗口截图")
}
