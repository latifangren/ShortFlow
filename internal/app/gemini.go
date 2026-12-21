package app

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"
)

// Gemini adapter. Uses the user's own AI Studio key from GEMINI_API_KEY.
// Without a key the pipeline falls back to manual script + placeholder
// audio, and says so in the run log. Nothing here is verified against a
// live key yet; the request shapes follow the public Gemini API docs.

type Gemini struct {
	Key    string
	Model  string
	TTS    string
	Voice  string
	Client *http.Client
}

func NewGemini() *Gemini {
	g := &Gemini{
		Key:    os.Getenv("GEMINI_API_KEY"),
		Model:  envOr("GEMINI_MODEL", "gemini-2.5-flash"),
		TTS:    envOr("GEMINI_TTS_MODEL", "gemini-2.5-flash-preview-tts"),
		Voice:  envOr("GEMINI_TTS_VOICE", "Puck"),
		Client: &http.Client{Timeout: 120 * time.Second},
	}
	return g
}

func envOr(k, d string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return d
}

func (g *Gemini) Available() bool { return g.Key != "" }

func (g *Gemini) generate(model string, body any) (map[string]any, error) {
	raw, _ := json.Marshal(body)
	url := fmt.Sprintf("https://generativelanguage.googleapis.com/v1beta/models/%s:generateContent", model)
	req, err := http.NewRequest(http.MethodPost, url, bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("x-goog-api-key", g.Key)
	resp, err := g.Client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(io.LimitReader(resp.Body, 32<<20))
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("gemini %s: %s", resp.Status, truncate(string(data), 300))
	}
	var out map[string]any
	return out, json.Unmarshal(data, &out)
}

func truncate(s string, n int) string {
	if len(s) > n {
		return s[:n]
	}
	return s
}

func firstText(resp map[string]any) (string, error) {
	cands, _ := resp["candidates"].([]any)
	if len(cands) == 0 {
		return "", fmt.Errorf("gemini: tidak ada kandidat")
	}
	content, _ := cands[0].(map[string]any)["content"].(map[string]any)
	parts, _ := content["parts"].([]any)
	for _, p := range parts {
		if t, ok := p.(map[string]any)["text"].(string); ok {
			return t, nil
		}
	}
	return "", fmt.Errorf("gemini: tidak ada teks")
}

// Script asks Gemini for a sarcastic clickbait script split into scenes.
func (g *Gemini) Script(topic, template string) ([]Scene, error) {
	prompt := fmt.Sprintf(`Tulis naskah Shorts Bahasa Indonesia 45-60 detik tentang: %s
Gaya: sarcastic, rada mengejek, clickbait, menantang penonton. Bukan kalem, bukan presenter.
Template visual: %s.
Keluarkan HANYA JSON array, tiap elemen: {"text":"...","emotion":{"label":"mocking|challenging|dismissive|excited","tempo":"fast|normal","emphasis":["kata"],"pauseAfterMs":250},"visualPrompt":"..."}
10-14 scene, tiap scene 1-2 kalimat pendek.`, topic, template)
	resp, err := g.generate(g.Model, map[string]any{
		"contents": []any{map[string]any{"parts": []any{map[string]any{"text": prompt}}}},
	})
	if err != nil {
		return nil, err
	}
	text, err := firstText(resp)
	if err != nil {
		return nil, err
	}
	text = strings.TrimSpace(strings.Trim(strings.TrimSpace(text), "`"))
	text = strings.TrimPrefix(text, "json")
	var scenes []Scene
	if err := json.Unmarshal([]byte(strings.TrimSpace(text)), &scenes); err != nil {
		return nil, fmt.Errorf("parse naskah gemini: %w", err)
	}
	if len(scenes) == 0 {
		return nil, fmt.Errorf("naskah gemini kosong")
	}
	return scenes, nil
}

// Speak synthesizes one scene with an intonation direction. Returns WAV.
func (g *Gemini) Speak(sc Scene) ([]byte, error) {
	style := fmt.Sprintf("Pria Indonesia, kreator tech sarcastic dan menantang, tempo %s, emosi %s. Tekankan: %s. Bukan presenter berita.",
		sc.Emotion.Tempo, sc.Emotion.Label, strings.Join(sc.Emotion.Emphasis, ", "))
	resp, err := g.generate(g.TTS, map[string]any{
		"contents": []any{map[string]any{"parts": []any{
			map[string]any{"text": style + "\nUcapkan: " + sc.Text},
		}}},
		"generationConfig": map[string]any{
			"responseModalities": []string{"AUDIO"},
			"speechConfig": map[string]any{
				"voiceConfig": map[string]any{
					"prebuiltVoiceConfig": map[string]any{"voiceName": g.Voice},
				},
			},
		},
	})
	if err != nil {
		return nil, err
	}
	cands, _ := resp["candidates"].([]any)
	if len(cands) == 0 {
		return nil, fmt.Errorf("gemini tts: tidak ada kandidat")
	}
	content, _ := cands[0].(map[string]any)["content"].(map[string]any)
	parts, _ := content["parts"].([]any)
	for _, p := range parts {
		inline, _ := p.(map[string]any)["inlineData"].(map[string]any)
		if data, ok := inline["data"].(string); ok {
			pcm, err := base64.StdEncoding.DecodeString(data)
			if err != nil {
				return nil, err
			}
			return pcmToWAV(pcm, 24000), nil
		}
	}
	return nil, fmt.Errorf("gemini tts: tidak ada audio")
}

func pcmToWAV(pcm []byte, sampleRate int) []byte {
	var b bytes.Buffer
	dataLen := len(pcm)
	b.WriteString("RIFF")
	writeLE32(&b, uint32(36+dataLen))
	b.WriteString("WAVEfmt ")
	writeLE32(&b, 16)
	writeLE16(&b, 1) // PCM
	writeLE16(&b, 1) // mono
	writeLE32(&b, uint32(sampleRate))
	writeLE32(&b, uint32(sampleRate*2))
	writeLE16(&b, 2)
	writeLE16(&b, 16)
	b.WriteString("data")
	writeLE32(&b, uint32(dataLen))
	b.Write(pcm)
	return b.Bytes()
}

func writeLE16(b *bytes.Buffer, v uint16) { b.Write([]byte{byte(v), byte(v >> 8)}) }
func writeLE32(b *bytes.Buffer, v uint32) {
	b.Write([]byte{byte(v), byte(v >> 8), byte(v >> 16), byte(v >> 24)})
}
