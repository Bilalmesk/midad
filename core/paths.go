package main

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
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
func modelDirs() []string { return modelDirsIn(exeDir(), dataDir()) }

// modelDirsIn is modelDirs with the folders passed in, so the search can be
// tested without an installation on disk.
//
// The bundle is looked for in models\ and beside the executable. The installer
// is supposed to make models\, and it once did not: 0.1.6 put a 141 MB model
// next to the exe and the app could not see it, which made a packaging mistake
// into "there is no model" for the person who installed it. A search that only
// knows one shape turns every packaging change into a product defect.
func modelDirsIn(exe, data string) []string {
	return []string{
		filepath.Join(exe, "models"),
		exe,
		filepath.Join(data, "models"),
		data,
	}
}

// isBundled says whether a model file came with the installation rather than
// from a download. The folder the executable sits in is the installer's,
// whatever layout the installer used, so anything under it is not the user's to
// delete.
func isBundled(p, exe string) bool {
	if p == "" || exe == "" {
		return false
	}
	rel, err := filepath.Rel(exe, p)
	if err != nil {
		return false
	}
	return rel != "." && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

func modelPath(name string) string { return modelPathIn(modelDirs(), name) }

// modelPathIn returns the model file that exists, or "" when none does. A
// zero-byte file is a download that failed, not a model.
func modelPathIn(dirs []string, name string) string {
	file := modelFile(name)
	for _, d := range dirs {
		p := filepath.Join(d, file)
		if st, err := os.Stat(p); err == nil && st.Size() > 0 {
			return p
		}
	}
	return ""
}
