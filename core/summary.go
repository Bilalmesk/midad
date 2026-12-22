package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// publikOrigin is where the summary comes from. The app has no server of its
// own: publik's API answers with the key the sign-in gate provisioned.
func publikOrigin() string {
	if v := os.Getenv("PUBLIK_ORIGIN"); v != "" {
		return v
	}
	return "https://publikhq.com"
}

func publikBaseURL() string {
	if v := os.Getenv("PUBLIK_API_BASE_URL"); v != "" {
		return v
	}
	return publikOrigin() + "/api/v1"
}

// publikKey reads the key the gate stored: PUBLIK_API_KEY wins (development),
// then the per-app credential file the publik module writes.
func publikKey() string {
	if k := strings.TrimSpace(os.Getenv("PUBLIK_API_KEY")); k != "" {
		return k
	}
	for _, p := range credentialPaths() {
		raw, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		var c struct {
			Key string `json:"key"`
		}
		if json.Unmarshal(raw, &c) == nil && strings.HasPrefix(c.Key, "pk_") {
			return c.Key
		}
	}
	return ""
}

func credentialPaths() []string {
	var base string
	switch runtime.GOOS {
	case "windows":
		base = os.Getenv("LOCALAPPDATA")
		if base == "" {
			base = filepath.Join(os.Getenv("USERPROFILE"), "AppData", "Local")
		}
	case "darwin":
		base = filepath.Join(os.Getenv("HOME"), "Library", "Application Support")
	default:
		base = os.Getenv("XDG_CONFIG_HOME")
		if base == "" {
			base = filepath.Join(os.Getenv("HOME"), ".config")
		}
	}
	return []string{filepath.Join(base, "publik", "apps", "sard.json")}
}

type chatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type chatRequest struct {
	Model    string        `json:"model"`
	Messages []chatMessage `json:"messages"`
}

type chatResponse struct {
	Choices []struct {
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
	} `json:"choices"`
	Error struct {
		Type    string `json:"type"`
		Message string `json:"message"`
	} `json:"error"`
}

// summarize asks publik for a summary in the transcript's own language. The
// transcript is the only thing that leaves the machine, and only when the
// person presses Summarise.
func summarize(ctx context.Context, text, lang string) (string, error) {
	key := publikKey()
	if key == "" {
		return "", errText("Sign in with publik first: the summary runs on publik's AI, the transcript itself stays on your machine.")
	}
	text = strings.TrimSpace(text)
	if text == "" {
		return "", errText("there is no text to summarise")
	}
	if r := []rune(text); len(r) > 24000 {
		text = string(r[:24000])
	}
	language := "English"
	if strings.HasPrefix(strings.ToLower(lang), "ar") {
		language = "Arabic"
	}
	system := "You summarise transcripts. Answer in " + language + ". Use short sections: a two sentence overview, then Key points as bullets, then Action items as bullets (say None if there are none). Do not invent anything that is not in the transcript."
	body, err := json.Marshal(chatRequest{
		Model: "publik-balanced",
		Messages: []chatMessage{
			{Role: "system", Content: system},
			{Role: "user", Content: text},
		},
	})
	if err != nil {
		return "", err
	}
	reqCtx, cancel := context.WithTimeout(ctx, 120*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodPost, publikBaseURL()+"/chat/completions", bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("content-type", "application/json")
	req.Header.Set("authorization", "Bearer "+key)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("publik could not be reached: %w", err)
	}
	defer resp.Body.Close()
	var parsed chatResponse
	if err := json.NewDecoder(resp.Body).Decode(&parsed); err != nil {
		return "", fmt.Errorf("publik sent an answer this app could not read (%d)", resp.StatusCode)
	}
	if resp.StatusCode == http.StatusPaymentRequired {
		msg := parsed.Error.Message
		if msg == "" {
			msg = "The publik account behind this app has no use left this month."
		}
		return "", errText(msg + " Get a plan in Settings, or use your own key.")
	}
	if resp.StatusCode != http.StatusOK {
		msg := parsed.Error.Message
		if msg == "" {
			msg = fmt.Sprintf("publik answered %d", resp.StatusCode)
		}
		return "", errText(msg)
	}
	if len(parsed.Choices) == 0 {
		return "", errText("publik sent an empty summary")
	}
	return strings.TrimSpace(parsed.Choices[0].Message.Content), nil
}
