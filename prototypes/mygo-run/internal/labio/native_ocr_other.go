//go:build !windows

package labio

import (
	"context"
	"fmt"
	"runtime"
)

// nativeOCRPlatform is the non-Windows entrypoint for Route 2 native OS OCR.
// On macOS/iOS (darwin), this signature is the reserved bridge point for an
// Apple Vision (VNRecognizeTextRequest) cgo/helper implementation. On Linux and
// other targets, it returns ErrNativeOCRUnavailable cleanly.
func nativeOCRPlatform(ctx context.Context, absImagePath string) (*OCRDocument, error) {
	_ = ctx
	_ = absImagePath
	if runtime.GOOS == "darwin" || runtime.GOOS == "ios" {
		return nil, fmt.Errorf("%w: Apple Vision bridge not yet wired for %s", ErrNativeOCRUnavailable, runtime.GOOS)
	}
	return nil, ErrNativeOCRUnavailable
}

// CloseNativeOCRWorker is a no-op on non-Windows platforms.
func CloseNativeOCRWorker() {}
