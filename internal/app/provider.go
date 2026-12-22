package app

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"
)

// VoiceProvider is one tier of voice synthesis. Tiers are tried in
// order; a failing or unavailable tier falls through to the next, so
// ShortFlow never depends on any single API. Bridge audio (Tier 0,
// supplied by the operator agent) and the silent placeholder bracket
// the chain in the executor.
type VoiceProvider interface {
	Name() string // cache-key identity, e.g. "magpie:gemini-3.8-flash-tts"
	Available() bool
	Speak(sc Scene) ([]byte, error)
}

// GeminiProvider adapts the direct Gemini adapter (Tier 1b).
type GeminiProvider struct{ G *Gemini }

func (p GeminiProvider) Name() string {
	return "gemini:" + p.G.TTS + ":" + p.G.Voice
}
func (p GeminiProvider) Available() bool                { return p.G.Available() }
func (p GeminiProvider) Speak(sc Scene) ([]byte, error) { return p.G.Speak(sc) }

// MagpieProvider talks to the owner's Magpie gateway (Tier 1a), an
// OpenAI-compatible endpoint pooling Google AI Studio keys. The key
// comes from the environment only, never from project files.
type MagpieProvider struct {
	BaseURL string
	Key     string
	Model   string
	Voice   string
	Client  *http.Client
	// Cost guard: estimated spend is tracked per run; synthesis stops
	// (and falls through) once the cap would be exceeded. Rate 0
	// disables the guard but usage is still logged by the executor.
	USDPer1KChars float64
	CapUSD        float64
	SpentUSD      float64
}

func NewMagpie() *MagpieProvider {
	rate, _ := strconv.ParseFloat(os.Getenv("MAGPIE_TTS_USD_PER_1K_CHARS"), 64)
	capUSD, _ := strconv.ParseFloat(os.Getenv("SHORTFLOW_COST_CAP_USD"), 64)
	return &MagpieProvider{
		BaseURL:       envOr("MAGPIE_BASE_URL", "https://magpie.raevtar.dev/v1"),
		Key:           os.Getenv("MAGPIE_API_KEY"),
		Model:         envOr("MAGPIE_TTS_MODEL", "gemini-3.8-flash-tts"),
		Voice:         envOr("MAGPIE_TTS_VOICE", "Puck"),
		Client:        &http.Client{Timeout: 120 * time.Second},
		USDPer1KChars: rate,
		CapUSD:        capUSD,
	}
}

func (p *MagpieProvider) Name() string    { return "magpie:" + p.Model + ":" + p.Voice }
func (p *MagpieProvider) Available() bool { return p.Key != "" }

// EstimateUSD is the projected cost of synthesizing this scene.
func (p *MagpieProvider) EstimateUSD(sc Scene) float64 {
	return float64(len([]rune(sc.Text))) / 1000 * p.USDPer1KChars
}

func (p *MagpieProvider) Speak(sc Scene) ([]byte, error) {
	est := p.EstimateUSD(sc)
	if p.CapUSD > 0 && p.SpentUSD+est > p.CapUSD {
		return nil, fmt.Errorf("batas biaya tercapai: estimasi $%.4f melewati cap $%.2f", est, p.CapUSD)
	}
	prompt := sc.Text
	if sc.Emotion.Label != "" {
		prompt = "Ucapkan dengan nada " + sc.Emotion.Label +
			", sarcastic dan clickbait, jangan kalem: " + sc.Text
	}
	body, _ := json.Marshal(map[string]any{
		"model": p.Model, "input": prompt, "voice": p.Voice,
		"response_format": "wav",
	})
	req, err := http.NewRequest("POST",
		strings.TrimRight(p.BaseURL, "/")+"/audio/speech", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+p.Key)
	resp, err := p.Client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 64<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("magpie %d: %s", resp.StatusCode, truncate(string(data), 300))
	}
	if len(data) < 44 || string(data[:4]) != "RIFF" {
		return nil, fmt.Errorf("magpie: respons bukan WAV (%d byte)", len(data))
	}
	p.SpentUSD += est
	return data, nil
}

// Image generates one scene image via Magpie (Nano Banana pool).
// Returns PNG/JPEG bytes. Same cost cap as voice, rate per image.
func (p *MagpieProvider) Image(prompt string) ([]byte, error) {
	rate, _ := strconv.ParseFloat(os.Getenv("MAGPIE_IMAGE_USD_PER_IMAGE"), 64)
	if p.CapUSD > 0 && p.SpentUSD+rate > p.CapUSD {
		return nil, fmt.Errorf("batas biaya tercapai untuk gambar")
	}
	model := envOr("MAGPIE_IMAGE_MODEL", "gemini-2.5-flash-image")
	body, _ := json.Marshal(map[string]any{
		"model": model, "prompt": prompt, "response_format": "b64_json",
	})
	req, err := http.NewRequest("POST",
		strings.TrimRight(p.BaseURL, "/")+"/images/generations", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+p.Key)
	resp, err := p.Client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 64<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("magpie image %d: %s", resp.StatusCode, truncate(string(data), 300))
	}
	var out struct {
		Data []struct {
			B64 string `json:"b64_json"`
		} `json:"data"`
	}
	if err := json.Unmarshal(data, &out); err != nil || len(out.Data) == 0 {
		return nil, fmt.Errorf("magpie image: respons tanpa data gambar")
	}
	img, err := base64.StdEncoding.DecodeString(out.Data[0].B64)
	if err != nil {
		return nil, err
	}
	p.SpentUSD += rate
	return img, nil
}

// VoiceChain builds the provider order from SHORTFLOW_VOICE_TIERS
// (comma list of magpie|gemini), default "magpie,gemini".
func VoiceChain(g *Gemini) []VoiceProvider {
	byName := map[string]VoiceProvider{
		"magpie": NewMagpie(),
		"gemini": GeminiProvider{G: g},
	}
	var chain []VoiceProvider
	for _, name := range strings.Split(envOr("SHORTFLOW_VOICE_TIERS", "magpie,gemini"), ",") {
		if p, ok := byName[strings.TrimSpace(name)]; ok && p.Available() {
			chain = append(chain, p)
		}
	}
	return chain
}
