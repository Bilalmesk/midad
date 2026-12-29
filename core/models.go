package main

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type modelInfo struct {
	SizeMb  int
	Langs   string
	Note    string
	URL     string
	File    string // the file on disk; empty means ggml-<name>.bin
	Engine  string // whisper, or cohere
	Label   string // what the row is called in the window
	LabelAr string
	NoteAr  string
}

var modelOrder = []string{"cohere-nano", "tiny", "base", "small", "medium"}

var modelCatalog = map[string]modelInfo{
	// Arabic. Measured on our own clips: no word errors where whisper base
	// makes one in three, and faster than base on the same machine.
	"cohere-nano": {SizeMb: 528, Langs: "14 languages incl. Arabic", Label: "Arabic engine",
		LabelAr: "المحرّك العربي",
		Note:    "Arabic runs on this one. Also English, French, Spanish and 10 more. Download it once and Arabic works offline.",
		NoteAr:  "العربية تعمل على هذا النموذج. ويعمل أيضاً مع الإنجليزية والفرنسية والإسبانية وعشر لغات أخرى. نزّله مرة واحدة لتعمل العربية دون إنترنت.",
		URL:     "https://huggingface.co/handy-computer/cohere-transcribe-2.0-nano-gguf/resolve/main/cohere-transcribe-2.0-nano-Q8_0.gguf",
		File:    cohereModelFile, Engine: "cohere"},
	"tiny": {SizeMb: 78, Langs: "any", Note: "Fastest, least accurate. For quick drafts.",
		NoteAr: "الأسرع وأقلّها دقة. للمسوّدات السريعة.",
		URL:    "https://huggingface.co/ggerganov/whisper.cpp/resolve/main/ggml-tiny.bin"},
	"base": {SizeMb: 148, Langs: "any", Note: "Comes with Midad. Good English, rough Arabic.",
		NoteAr: "مرفق مع مداد. جيد للإنجليزية، وخشن للعربية.",
		URL:    "https://huggingface.co/ggerganov/whisper.cpp/resolve/main/ggml-base.bin"},
	"small": {SizeMb: 466, Langs: "any", Note: "Better on hard audio. About three times base for the same file.",
		NoteAr: "أفضل في الصوت الصعب. نحو ثلاثة أضعاف base لنفس الملف.",
		URL:    "https://huggingface.co/ggerganov/whisper.cpp/resolve/main/ggml-small.bin"},
	"medium": {SizeMb: 1536, Langs: "any", Note: "Best quality, slow on an older machine.",
		NoteAr: "أفضل جودة، لكنه بطيء على جهاز قديم.",
		URL:    "https://huggingface.co/ggerganov/whisper.cpp/resolve/main/ggml-medium.bin"},
}

// modelFile is the name the file has on disk, which is not always the model's
// name: the Arabic engine is a .gguf with its own name.
func modelFile(name string) string {
	if info, ok := modelCatalog[name]; ok && info.File != "" {
		return info.File
	}
	return "ggml-" + name + ".bin"
}

// downloadDir is the folder downloads go to, which is the user's own folder and
// never the install folder: a per-user install may sit somewhere read-only, and
// an upgrade replaces what the installer put there.
func downloadDir() string { return filepath.Join(dataDir(), "models") }

// modelStatus is everything the window needs to draw a row without guessing:
// whether the file is there, whether it came with the app, and how big it
// actually is on disk rather than how big the catalog says it should be.
func modelStatus() []map[string]any {
	out := make([]map[string]any, 0, len(modelOrder))
	bundledDir := filepath.Join(exeDir(), "models")
	for _, name := range modelOrder {
		info := modelCatalog[name]
		p := modelPath(name)
		bytes := int64(0)
		if p != "" {
			if st, err := os.Stat(p); err == nil {
				bytes = st.Size()
			}
		}
		label := info.Label
		if label == "" {
			label = name
		}
		labelAr := info.LabelAr
		if labelAr == "" {
			labelAr = label
		}
		out = append(out, map[string]any{
			"name": name, "label": label, "labelAr": labelAr, "file": modelFile(name),
			"folder": downloadDir(), "path": p, "downloaded": p != "",
			"bundled": p != "" && strings.HasPrefix(p, bundledDir),
			"bytes":   bytes, "sizeMb": info.SizeMb,
			"langs": info.Langs, "note": info.Note, "noteAr": info.NoteAr, "engine": info.Engine,
		})
	}
	return out
}

// resumeStart decides where a download picks up, given what is already on disk
// and what the server just said. A server that ignores the Range header answers
// 200 with the whole file, and appending that to a half file produces a corrupt
// model that loads and gives wrong words - so the part is thrown away instead.
func resumeStart(partBytes int64, status int) (start int64, truncate bool) {
	switch status {
	case http.StatusPartialContent:
		if partBytes > 0 {
			return partBytes, false
		}
		return 0, false
	case http.StatusRequestedRangeNotSatisfiable:
		// The part is already as big as the file: nothing to fetch.
		return partBytes, false
	default:
		return 0, partBytes > 0
	}
}

// downloadModel fetches a model into the user's own folder, with the real byte
// count so the window can show a number that means something. A download that
// stops part-way leaves its .part file and continues from there next time
// rather than starting the 528 MB again.
func downloadModel(ctx context.Context, name string, onProgress func(percent int, detail string)) error {
	info, ok := modelCatalog[name]
	if !ok {
		return errText("unknown model: " + name)
	}
	dir := downloadDir()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	final := filepath.Join(dir, modelFile(name))
	part := final + ".part"

	var partBytes int64
	if st, err := os.Stat(part); err == nil {
		partBytes = st.Size()
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, info.URL, nil)
	if err != nil {
		return err
	}
	// Hugging Face serves the file through a redirect to its own storage; a
	// plain client is enough, but it does want a name to put in its logs.
	req.Header.Set("User-Agent", "Midad/"+appVersion)
	if partBytes > 0 {
		req.Header.Set("Range", fmt.Sprintf("bytes=%d-", partBytes))
	}
	client := &http.Client{Timeout: 0}
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("the model download could not start: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusPartialContent &&
		resp.StatusCode != http.StatusRequestedRangeNotSatisfiable {
		return fmt.Errorf("the model download was refused (%d)", resp.StatusCode)
	}

	start, truncate := resumeStart(partBytes, resp.StatusCode)
	var f *os.File
	if truncate {
		f, err = os.Create(part)
	} else {
		f, err = os.OpenFile(part, os.O_CREATE|os.O_WRONLY, 0o644)
	}
	if err != nil {
		return err
	}
	if !truncate && start > 0 {
		if _, err := f.Seek(start, io.SeekStart); err != nil {
			f.Close()
			return err
		}
	}
	// A 416 means the part already holds the whole file; the check after the
	// copy is what decides whether it is complete.
	total := int64(0)
	if resp.StatusCode == http.StatusPartialContent {
		total = start + resp.ContentLength
	} else if resp.StatusCode == http.StatusOK {
		total = resp.ContentLength
	} else {
		total = start
	}

	buf := make([]byte, 1<<20)
	done := start
	lastAt := time.Now()
	lastBytes := done
	last := time.Now()
	for {
		n, readErr := resp.Body.Read(buf)
		if n > 0 {
			if _, err := f.Write(buf[:n]); err != nil {
				f.Close()
				return err
			}
			done += int64(n)
			if time.Since(last) > 200*time.Millisecond {
				// Speed over the window since the last line, so a stalled
				// download shows 0 rather than the average of a better minute.
				elapsed := time.Since(lastAt).Seconds()
				speed := float64(done-lastBytes) / elapsed
				lastAt, lastBytes, last = time.Now(), done, time.Now()
				onProgress(percentOf(done, total), progressDetail(done, total, speed))
			}
		}
		if readErr == io.EOF {
			break
		}
		if readErr != nil {
			f.Close()
			return fmt.Errorf("the model download stopped: %w", readErr)
		}
	}
	if err := f.Close(); err != nil {
		return err
	}
	if total > 0 {
		if st, err := os.Stat(part); err != nil || st.Size() != total {
			return errText("the model download was incomplete")
		}
	}
	if err := os.Rename(part, final); err != nil {
		return err
	}
	logf("model", "%s downloaded, %s", name, humanSize(done))
	onProgress(100, "done")
	return nil
}

func percentOf(done, total int64) int {
	if total <= 0 {
		return 0
	}
	p := int(done * 100 / total)
	if p > 99 {
		p = 99
	}
	return p
}

// progressDetail is the line under the bar: how far, and how fast, because a
// percentage alone cannot tell a slow download from a stuck one.
func progressDetail(done, total int64, speed float64) string {
	size := humanSize(done)
	if total > 0 {
		size = fmt.Sprintf("%s of %s", humanSize(done), humanSize(total))
	}
	if speed <= 0 {
		return size
	}
	return fmt.Sprintf("%s · %s/s", size, humanSize(int64(speed)))
}

func humanSize(b int64) string {
	switch {
	case b >= 1<<30:
		return fmt.Sprintf("%.1f GB", float64(b)/(1<<30))
	case b >= 1<<20:
		return fmt.Sprintf("%.0f MB", float64(b)/(1<<20))
	case b >= 1<<10:
		return fmt.Sprintf("%.0f KB", float64(b)/(1<<10))
	default:
		return fmt.Sprintf("%d B", b)
	}
}

// removeModel deletes a downloaded model to give the space back. It refuses the
// one that came with the app: that file belongs to the installer, and deleting
// it would make an upgrade look broken rather than save anyone anything.
func removeModel(name string) error {
	if _, ok := modelCatalog[name]; !ok {
		return errText("unknown model: " + name)
	}
	final := filepath.Join(downloadDir(), modelFile(name))
	bundled := filepath.Join(exeDir(), "models", modelFile(name))
	if same, _ := filepath.Abs(final); same == bundled {
		return errText("that model came with Midad, so it cannot be removed here")
	}
	if _, err := os.Stat(final); err != nil {
		return errText("that model is not downloaded")
	}
	if err := os.Remove(final); err != nil {
		return err
	}
	// A half-finished download of the same model goes too, or the row would say
	// "not downloaded" while the disk still holds most of it.
	os.Remove(final + ".part")
	logf("model", "%s removed", name)
	return nil
}
