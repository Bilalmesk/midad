package main

import (
	"path/filepath"
)

// modelInfo describes a model the app loads from disk. There is no address and
// no download: a model is a file already on this computer, either shipped inside
// the installer or put in the models folder by hand. That is the whole promise of
// the app - nothing here reaches for the network.
type modelInfo struct {
	SizeMb int
	Langs  string
	Note   string
	File   string // the file name on disk; empty means ggml-<name>.bin
	Engine string // whisper, or cohere
}

var modelOrder = []string{"cohere-nano", "tiny", "base", "small", "medium"}

var modelCatalog = map[string]modelInfo{
	// Arabic. Measured on our own clips: no word errors where whisper base
	// makes one in three, and faster than base on the same machine.
	"cohere-nano": {SizeMb: 528, Langs: "14 languages incl. Arabic", Note: "Arabic: the one to use. Also English, French, Spanish and 10 more.", File: cohereModelFile, Engine: "cohere"},
	"tiny":        {SizeMb: 78, Langs: "any", Note: "Fastest, least accurate. For quick drafts."},
	"base":        {SizeMb: 148, Langs: "any", Note: "Bundled with the app. Good English, rough Arabic."},
	"small":       {SizeMb: 466, Langs: "any", Note: "Better on hard audio. Put ggml-small.bin in the models folder."},
	"medium":      {SizeMb: 1536, Langs: "any", Note: "Best quality, slow on an older machine. Put ggml-medium.bin in the models folder."},
}

func modelStatus() []map[string]any {
	out := make([]map[string]any, 0, len(modelOrder))
	for _, name := range modelOrder {
		info := modelCatalog[name]
		p := modelPath(name)
		file := info.File
		if file == "" {
			file = "ggml-" + name + ".bin"
		}
		out = append(out, map[string]any{
			"name": name, "path": p, "downloaded": p != "",
			"sizeMb": info.SizeMb, "langs": info.Langs, "note": info.Note, "engine": info.Engine,
			// Where the file has to go, in words a person can act on.
			"file": file, "folder": filepath.Join(dataDir(), "models"),
		})
	}
	return out
}
