package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The three answers a download can get, as numbers: this file deliberately does
// not import the HTTP package, because scripts/check-network.py keeps network
// code in the one file that is allowed to make a request, and a test is not an
// exception to that.
const (
	statusOK             = 200
	statusPartialContent = 206
	statusRangeNotSat    = 416
)

// A half-downloaded model that is appended to a second full response is a
// corrupt file that still loads and gives wrong words. So where a download
// picks up is not bookkeeping, it is correctness, and it is decided by what the
// server said rather than by what we hoped.
func TestResumeStartNeverAppendsAFullResponseToAPartialFile(t *testing.T) {
	cases := []struct {
		name       string
		partBytes  int64
		status     int
		wantStart  int64
		wantTrunc  bool
		explainWhy string
	}{
		{"a server that honours the range", 1000, statusPartialContent, 1000, false, "continues where it stopped"},
		{"a server that ignores the range", 1000, statusOK, 0, true, "starts again rather than appending"},
		{"a fresh download", 0, statusOK, 0, false, "nothing to throw away"},
		{"a range with no part file", 0, statusPartialContent, 0, false, "asks for everything"},
		{"a part that is already complete", 1000, statusRangeNotSat, 1000, false, "nothing left to fetch"},
	}
	for _, c := range cases {
		start, truncate := resumeStart(c.partBytes, c.status)
		if start != c.wantStart || truncate != c.wantTrunc {
			t.Errorf("%s: got start=%d truncate=%v, want start=%d truncate=%v (%s)",
				c.name, start, truncate, c.wantStart, c.wantTrunc, c.explainWhy)
		}
	}
}

// Every row the window draws comes from modelStatus, so a missing field is a row
// that falls back to placeholder text - which is exactly what shipped in 0.1.5:
// the rows said "goes in the models folder" because the folder was never sent.
func TestModelStatusCarriesWhatARowNeeds(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("MIDAD_DATA_DIR", dir)

	rows := modelStatus()
	if len(rows) != len(modelOrder) {
		t.Fatalf("got %d rows, want %d", len(rows), len(modelOrder))
	}
	for _, row := range rows {
		for _, key := range []string{"name", "label", "file", "folder", "path", "downloaded", "bundled", "bytes", "sizeMb", "note"} {
			if _, ok := row[key]; !ok {
				t.Errorf("%v: no %q in the row", row["name"], key)
			}
		}
		if row["downloaded"] != false {
			t.Errorf("%v: reported downloaded with an empty data folder", row["name"])
		}
	}

	// A file in the user's folder is a downloaded model, with its real size, and
	// it is not the bundled one even though both are on disk somewhere.
	models := filepath.Join(dir, "models")
	if err := os.MkdirAll(models, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := writeFileForTest(filepath.Join(models, "ggml-small.bin"), "0123456789"); err != nil {
		t.Fatal(err)
	}
	for _, row := range modelStatus() {
		if row["name"] != "small" {
			continue
		}
		if row["downloaded"] != true {
			t.Error("small is on disk and the row says it is not")
		}
		if row["bundled"] != false {
			t.Error("a file in the user's folder is being called bundled")
		}
		if row["bytes"] != int64(10) {
			t.Errorf("bytes = %v, want the size on disk, 10", row["bytes"])
		}
	}
}

// Removing a model has to give the space back, and it must not touch the file
// the installer put there: deleting that makes an upgrade look broken and saves
// the user nothing they cannot get by uninstalling.
func TestRemoveModelDeletesOnlyDownloads(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("MIDAD_DATA_DIR", dir)
	models := filepath.Join(dir, "models")
	if err := os.MkdirAll(models, 0o755); err != nil {
		t.Fatal(err)
	}
	downloaded := filepath.Join(models, "ggml-small.bin")
	if err := writeFileForTest(downloaded, "x"); err != nil {
		t.Fatal(err)
	}
	// A half file goes with it, or the disk keeps 400 MB of a model the window
	// says is not there.
	part := filepath.Join(models, "ggml-small.bin.part")
	if err := writeFileForTest(part, "y"); err != nil {
		t.Fatal(err)
	}

	if err := removeModel("small"); err != nil {
		t.Fatalf("removing a downloaded model: %v", err)
	}
	if _, err := os.Stat(downloaded); !os.IsNotExist(err) {
		t.Error("the model file is still there after Remove")
	}
	if _, err := os.Stat(part); !os.IsNotExist(err) {
		t.Error("the .part file is still there after Remove")
	}

	// The bundled copy is refused, even when the same model is also a download.
	bundled := filepath.Join(exeDir(), "models")
	if err := os.MkdirAll(bundled, 0o755); err != nil {
		t.Skipf("cannot write beside the test binary: %v", err)
	}
	base := filepath.Join(bundled, "ggml-base.bin")
	if err := writeFileForTest(base, "z"); err != nil {
		t.Skipf("cannot write beside the test binary: %v", err)
	}
	defer os.Remove(base)
	if err := removeModel("base"); err == nil {
		t.Error("the bundled model was removed; it belongs to the installer")
	}
}

func TestHumanSizeReadsAsMegabytes(t *testing.T) {
	cases := map[int64]string{528 << 20: "528 MB", 1536 << 20: "1.5 GB", 78 << 20: "78 MB"}
	for bytes, want := range cases {
		if got := humanSize(bytes); got != want {
			t.Errorf("humanSize(%d) = %q, want %q", bytes, got, want)
		}
	}
}

// A log line must not leave the log file held open. On Windows a held handle
// stops the file and its folder being deleted, which is exactly how this
// package's tests failed in CI: every assertion passed and the run reddened in
// TempDir cleanup. A Linux run cannot see that, so the check is written here
// where Windows runs it.
func TestLogDoesNotHoldTheFileOpen(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("MIDAD_DATA_DIR", dir)
	logPath := filepath.Join(dir, "midad.log")

	logf("test", "the first line")
	if _, err := os.Stat(logPath); err != nil {
		t.Fatalf("the log line was not written: %v", err)
	}

	// The case that happens on his machine: he deletes the log while the app is
	// running. On Windows that delete fails outright if the file is held open,
	// which is the failure this guards; on Linux it succeeds either way, so the
	// line after it is what proves the file was really closed.
	if err := os.Remove(logPath); err != nil {
		t.Fatalf("the log could not be deleted while the app was running: %v", err)
	}
	logf("test", "the second line")
	data, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatalf("the log was not recreated by the next line: %v", err)
	}
	if !strings.Contains(string(data), "the second line") {
		t.Fatalf("the recreated log does not hold the second line: %q", data)
	}

	// And the folder goes afterwards, which is how the CI run reddened with
	// every assertion passing.
	if err := os.RemoveAll(dir); err != nil {
		t.Fatalf("the log folder could not be removed after logging: %v", err)
	}
}

// 0.1.6 shipped a 141 MB model the app could not see, because the installer
// flattened a layout the search assumed. So the search is tested against every
// shape a model can arrive in: the folder the build makes, beside the exe after
// a packaging slip, a download, and a file dropped into the data folder.
func TestTheModelIsFoundWhereverItWasPut(t *testing.T) {
	shapes := []struct {
		name  string
		where func(exe, data string) string
	}{
		{"models beside the app, the way the build makes it", func(exe, data string) string {
			return filepath.Join(exe, "models", "ggml-base.bin")
		}},
		{"flattened beside the exe, the way 0.1.6 shipped it", func(exe, data string) string {
			return filepath.Join(exe, "ggml-base.bin")
		}},
		{"downloaded into the user's folder", func(exe, data string) string {
			return filepath.Join(data, "models", "ggml-base.bin")
		}},
		{"dropped straight into the data folder", func(exe, data string) string {
			return filepath.Join(data, "ggml-base.bin")
		}},
	}
	for _, sh := range shapes {
		t.Run(sh.name, func(t *testing.T) {
			exe, data := t.TempDir(), t.TempDir()
			want := sh.where(exe, data)
			if err := os.MkdirAll(filepath.Dir(want), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(want, []byte("model"), 0o644); err != nil {
				t.Fatal(err)
			}
			got := modelPathIn(modelDirsIn(exe, data), "base")
			if got != want {
				t.Fatalf("looked in %v and found %q, wanted %q", modelDirsIn(exe, data), got, want)
			}
			// A file the installer put there belongs to the app; a download is
			// the user's to delete, and Remove has to tell them apart.
			underExe := strings.HasPrefix(want, exe+string(filepath.Separator))
			if underExe && !isBundled(got, exe) {
				t.Fatalf("%s came with the app but is not treated as bundled", got)
			}
			if !underExe && isBundled(got, exe) {
				t.Fatalf("%s is a download but is treated as coming with the app", got)
			}
		})
	}
}

// A download that failed leaves a zero-byte file behind. Treating that as a
// model is how a transcript comes back empty with no error.
func TestAZeroByteModelIsNotAModel(t *testing.T) {
	exe, data := t.TempDir(), t.TempDir()
	p := filepath.Join(data, "models", "ggml-base.bin")
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if got := modelPathIn(modelDirsIn(exe, data), "base"); got != "" {
		t.Fatalf("an empty file was taken for a model: %s", got)
	}
}

// Nothing anywhere is not an error, it is the needs-model screen.
func TestNoModelAnywhereIsFoundAsNothing(t *testing.T) {
	if got := modelPathIn(modelDirsIn(t.TempDir(), t.TempDir()), "base"); got != "" {
		t.Fatalf("found a model that does not exist: %s", got)
	}
}
