package main

import (
	"os"
	"path/filepath"
	"runtime"
)

// exeDir is the folder the program lives in: the installer puts the tools and
// the bundled model beside the executable.
func exeDir() string {
	exe, err := os.Executable()
	if err != nil {
		return "."
	}
	if p, err := filepath.EvalSymlinks(exe); err == nil {
		exe = p
	}
	return filepath.Dir(exe)
}

func dataDir() string {
	if v := os.Getenv("MIDAD_DATA_DIR"); v != "" {
		return v
	}
	var base string
	switch runtime.GOOS {
	case "windows":
		base = os.Getenv("APPDATA")
		if base == "" {
			base = filepath.Join(os.Getenv("USERPROFILE"), "AppData", "Roaming")
		}
	case "darwin":
		base = filepath.Join(os.Getenv("HOME"), "Library", "Application Support")
	default:
		base = os.Getenv("XDG_CONFIG_HOME")
		if base == "" {
			base = filepath.Join(os.Getenv("HOME"), ".config")
		}
	}
	return filepath.Join(base, "Midad")
}

func transcriptsDir() string { return filepath.Join(dataDir(), "transcripts") }

// toolPath finds a bundled tool first (next to the exe, or in tools/), then PATH.
func toolPath(name string) string {
	names := []string{name}
	if runtime.GOOS == "windows" {
		names = []string{name + ".exe", name}
	}
	dirs := []string{
		filepath.Join(exeDir(), "tools"),
		exeDir(),
		filepath.Join(exeDir(), "..", "tools"),
	}
	for _, d := range dirs {
		for _, n := range names {
			p := filepath.Join(d, n)
			if st, err := os.Stat(p); err == nil && !st.IsDir() {
				abs, _ := filepath.Abs(p)
				return abs
			}
		}
	}
	for _, n := range names {
		if p, err := lookPath(n); err == nil {
			return p
		}
	}
	return ""
}

func lookPath(name string) (string, error) {
	for _, d := range filepath.SplitList(os.Getenv("PATH")) {
		p := filepath.Join(d, name)
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			return p, nil
		}
	}
	return "", os.ErrNotExist
}

// modelDirs is where ggml models are looked for: the bundle first, then the
// user's own downloads (a bigger model arrives there on request).
func modelDirs() []string {
	return []string{
		filepath.Join(exeDir(), "models"),
		filepath.Join(dataDir(), "models"),
	}
}

func modelPath(name string) string {
	file := "ggml-" + name + ".bin"
	if info, ok := modelCatalog[name]; ok && info.File != "" {
		file = info.File
	}
	for _, d := range modelDirs() {
		p := filepath.Join(d, file)
		if st, err := os.Stat(p); err == nil && st.Size() > 0 {
			return p
		}
	}
	return ""
}
