package main

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"time"
)

type modelInfo struct {
	SizeMb int
	Langs  string
	Note   string
	URL    string
	File   string // the file on disk; empty means ggml-<name>.bin
	Engine string // whisper, or cohere
}

var modelOrder = []string{"cohere-nano", "tiny", "base", "small", "medium"}

var modelCatalog = map[string]modelInfo{
	// Arabic. Measured on our own clips: no word errors where whisper base
	// makes one in three, and faster than base on the same machine.
	"cohere-nano": {SizeMb: 528, Langs: "14 languages incl. Arabic", Note: "Arabic: the one to use. Also English, French, Spanish and 10 more.",
		URL:  "https://huggingface.co/handy-computer/cohere-transcribe-2.0-nano-gguf/resolve/main/cohere-transcribe-2.0-nano-Q8_0.gguf",
		File: cohereModelFile, Engine: "cohere"},
	"tiny":   {SizeMb: 78, Langs: "any", Note: "Fastest, least accurate. For quick drafts.", URL: "https://huggingface.co/ggerganov/whisper.cpp/resolve/main/ggml-tiny.bin"},
	"base":   {SizeMb: 148, Langs: "any", Note: "Bundled with the app. Good English, rough Arabic.", URL: "https://huggingface.co/ggerganov/whisper.cpp/resolve/main/ggml-base.bin"},
	"small":  {SizeMb: 466, Langs: "any", Note: "Better on hard audio.", URL: "https://huggingface.co/ggerganov/whisper.cpp/resolve/main/ggml-small.bin"},
	"medium": {SizeMb: 1536, Langs: "any", Note: "Best quality, slow on an older machine.", URL: "https://huggingface.co/ggerganov/whisper.cpp/resolve/main/ggml-medium.bin"},
}

func modelStatus() []map[string]any {
	out := make([]map[string]any, 0, len(modelOrder))
	for _, name := range modelOrder {
		info := modelCatalog[name]
		p := modelPath(name)
		out = append(out, map[string]any{
			"name": name, "path": p, "downloaded": p != "",
			"sizeMb": info.SizeMb, "langs": info.Langs, "note": info.Note, "engine": info.Engine,
		})
	}
	return out
}

// downloadModel fetches a bigger model into the user's own folder, with the
// real byte count so the window can show a number that means something.
func downloadModel(ctx context.Context, name string, onProgress func(percent int, detail string)) error {
	info, ok := modelCatalog[name]
	if !ok {
		return errText("unknown model: " + name)
	}
	dir := filepath.Join(dataDir(), "models")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	file := info.File
	if file == "" {
		file = "ggml-" + name + ".bin"
	}
	final := filepath.Join(dir, file)
	part := final + ".part"

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, info.URL, nil)
	if err != nil {
		return err
	}
	client := &http.Client{Timeout: 0}
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("the model download could not start: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("the model download was refused (%d)", resp.StatusCode)
	}
	total := resp.ContentLength
	f, err := os.Create(part)
	if err != nil {
		return err
	}
	buf := make([]byte, 1<<20)
	var done int64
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
				last = time.Now()
				pct := 0
				detail := fmt.Sprintf("%d MB", done/(1<<20))
				if total > 0 {
					pct = int(done * 100 / total)
					detail = fmt.Sprintf("%d of %d MB", done/(1<<20), total/(1<<20))
				}
				onProgress(pct, detail)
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
	onProgress(100, "done")
	return nil
}
