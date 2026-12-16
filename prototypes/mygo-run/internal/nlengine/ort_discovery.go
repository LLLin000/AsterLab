package nlengine

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// resolveUnixORTLibraryPath discovers ONNX Runtime shared libraries for macOS
// (libonnxruntime.dylib) and Linux/Unix (libonnxruntime.so / libonnxruntime.so.*)
// via explicit env overrides, bundle/executable directories, LD/DYLD library paths,
// and standard system locations. Returns "" if no library is found.
func resolveUnixORTLibraryPath(goos, bundleDir, exeDir, envOverride, envLibPath, homeDir string) string {
	libNames := []string{"libonnxruntime.so"}
	var stdDirs []string
	switch goos {
	case "darwin":
		libNames = []string{"libonnxruntime.dylib"}
		if exeDir != "" {
			stdDirs = append(stdDirs,
				exeDir,
				filepath.Join(exeDir, "..", "Frameworks"),
			)
		}
		if homeDir != "" {
			stdDirs = append(stdDirs,
				filepath.Join(homeDir, "Library", "Application Support", "AsterLab"),
				filepath.Join(homeDir, "Library", "Application Support", "AsterLab", "models", "nl-router"),
			)
		}
		stdDirs = append(stdDirs, "/opt/homebrew/lib", "/usr/local/lib", "/usr/lib")
	default:
		if exeDir != "" {
			stdDirs = append(stdDirs, exeDir, filepath.Join(exeDir, "lib"))
		}
		if homeDir != "" {
			stdDirs = append(stdDirs,
				filepath.Join(homeDir, ".local", "share", "asterlab"),
				filepath.Join(homeDir, ".local", "lib"),
			)
		}
		stdDirs = append(stdDirs,
			"/opt/asterlab",
			"/usr/local/lib",
			"/usr/lib/x86_64-linux-gnu",
			"/usr/lib/aarch64-linux-gnu",
			"/usr/lib64",
			"/usr/lib",
		)
	}

	var candidates []string
	if env := strings.TrimSpace(envOverride); env != "" {
		candidates = append(candidates, env)
	}
	if bd := strings.TrimSpace(bundleDir); bd != "" {
		for _, name := range libNames {
			candidates = append(candidates, filepath.Join(bd, name))
		}
	}
	for _, dir := range stdDirs {
		if strings.TrimSpace(dir) == "" {
			continue
		}
		for _, name := range libNames {
			candidates = append(candidates, filepath.Join(dir, name))
		}
	}
	for _, dir := range filepath.SplitList(envLibPath) {
		if strings.TrimSpace(dir) == "" {
			continue
		}
		for _, name := range libNames {
			candidates = append(candidates, filepath.Join(dir, name))
		}
	}

	for _, cand := range candidates {
		if st, err := os.Stat(cand); err == nil && !st.IsDir() {
			return filepath.Clean(cand)
		}
	}

	// On Linux/Unix, also check versioned shared libraries (libonnxruntime.so.*).
	if goos != "darwin" {
		searchDirs := append([]string{}, strings.TrimSpace(bundleDir))
		searchDirs = append(searchDirs, stdDirs...)
		searchDirs = append(searchDirs, filepath.SplitList(envLibPath)...)
		for _, dir := range searchDirs {
			if dir == "" {
				continue
			}
			matches, err := filepath.Glob(filepath.Join(dir, "libonnxruntime.so.*"))
			if err != nil || len(matches) == 0 {
				continue
			}
			sort.Strings(matches)
			for i := len(matches) - 1; i >= 0; i-- {
				if st, sErr := os.Stat(matches[i]); sErr == nil && !st.IsDir() {
					return filepath.Clean(matches[i])
				}
			}
		}
	}
	return ""
}
