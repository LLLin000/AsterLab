//go:build !windows

package nlengine

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// ORTSession wraps ONNX Runtime session state on non-Windows platforms.
// Under CGO_ENABLED=0 builds, ResolveORTLibraryPath discovers platform shared libraries
// cleanly while NewORTSession returns an informative error so SemanticAdvisor/NLOnnxRouter
// degrade gracefully without failing compilation or startup.
type ORTSession struct {
	libPath string
}

// ResolveORTLibraryPath searches for libonnxruntime.dylib (macOS) or libonnxruntime.so (Linux)
// via ASTERLAB_ORT_LIB / ASTERLAB_ORT_DLL, bundle/executable paths, DYLD/LD_LIBRARY_PATH,
// and standard system library directories.
func ResolveORTLibraryPath(bundleDir string) string {
	exeDir := ""
	if exe, err := os.Executable(); err == nil {
		exeDir = filepath.Dir(exe)
	}
	homeDir, _ := os.UserHomeDir()
	envOverride := strings.TrimSpace(os.Getenv("ASTERLAB_ORT_LIB"))
	if envOverride == "" {
		envOverride = strings.TrimSpace(os.Getenv("ASTERLAB_ORT_DLL"))
	}
	envLibPath := os.Getenv("LD_LIBRARY_PATH")
	if runtime.GOOS == "darwin" {
		if dyld := strings.TrimSpace(os.Getenv("DYLD_LIBRARY_PATH")); dyld != "" {
			if envLibPath != "" {
				envLibPath = dyld + string(os.PathListSeparator) + envLibPath
			} else {
				envLibPath = dyld
			}
		}
	}
	return resolveUnixORTLibraryPath(runtime.GOOS, bundleDir, exeDir, envOverride, envLibPath, homeDir)
}

func NewORTSession(bundleDir, modelPath string, inputNames []string, outputName string, embedDim int) (*ORTSession, error) {
	libPath := ResolveORTLibraryPath(bundleDir)
	if libPath == "" {
		return nil, fmt.Errorf("ONNX Runtime shared library not found on %s (checked ASTERLAB_ORT_LIB, bundle dir, exe dir, and standard paths)", runtime.GOOS)
	}
	return nil, fmt.Errorf("found ONNX Runtime shared library at %s, but CGO_ENABLED=0 dynamic ORT inference is currently only enabled on Windows; falling back gracefully", libPath)
}

func (s *ORTSession) ORTVersion() string { return "" }

func (s *ORTSession) EncodeIDs(inputIDs, attentionMask []int64) ([]float32, error) {
	return nil, fmt.Errorf("ORT unsupported on %s under CGO_ENABLED=0", runtime.GOOS)
}

func (s *ORTSession) Close() error { return nil }
