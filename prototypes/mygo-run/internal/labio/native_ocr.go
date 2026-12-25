package labio

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// ErrNativeOCRUnavailable is returned when the host OS does not provide a native
// offline OCR engine (or no recognizer language pack is installed).
var ErrNativeOCRUnavailable = errors.New("labio: native OS OCR unavailable on this platform")

// OCRWord is a single word/token returned by a native OS OCR engine with its
// bounding box in source-image pixel coordinates.
type OCRWord struct {
	Text string  `json:"text"`
	X    float64 `json:"x"`
	Y    float64 `json:"y"`
	W    float64 `json:"w"`
	H    float64 `json:"h"`
}

// OCRLine is a visually reconstructed text row clustered by Y-coordinate.
type OCRLine struct {
	Text   string    `json:"text"`
	Words  []OCRWord `json:"words,omitempty"`
	Y      float64   `json:"y"`
	Height float64   `json:"height"`
}

// OCRWarn flags potentially misread units, zero values, or single-language-pack
// artifacts so callers can highlight them for human review instead of silently
// mutating lab measurements.
type OCRWarn struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	LineIdx int    `json:"lineIdx"`
	Token   string `json:"token,omitempty"`
}

// OCRDocument is the unified cross-platform result returned by NativeOCR.
type OCRDocument struct {
	Lines      []OCRLine `json:"lines"`
	EngineLang string    `json:"engineLang"`
	ElapsedMs  int64     `json:"elapsedMs"`
	RawText    string    `json:"rawText,omitempty"`
	Warnings   []OCRWarn `json:"warnings,omitempty"`
}

// NativeOCR runs the host operating system's zero-download native OCR engine on
// imagePath, clusters word bounding boxes into reading-order rows, applies
// strict-boundary CJK/scientific normalization, and attaches safety warnings.
func NativeOCR(ctx context.Context, imagePath string) (*OCRDocument, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	trimmed := strings.TrimSpace(imagePath)
	if trimmed == "" {
		return nil, errors.New("labio: image path is required")
	}
	absPath, err := filepath.Abs(trimmed)
	if err != nil {
		return nil, fmt.Errorf("labio: resolve image path: %w", err)
	}
	info, err := os.Stat(absPath)
	if err != nil {
		return nil, fmt.Errorf("labio: stat image: %w", err)
	}
	if info.IsDir() {
		return nil, fmt.Errorf("labio: image path is a directory: %s", absPath)
	}

	doc, err := nativeOCRPlatform(ctx, absPath)
	if err != nil {
		return nil, err
	}
	if doc == nil {
		return nil, errors.New("labio: native OCR returned empty document")
	}
	PostProcessOCRDocument(doc)
	return doc, nil
}
