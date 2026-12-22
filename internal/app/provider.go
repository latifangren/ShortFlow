package app

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const (
	defaultMagpieBaseURL    = "https://magpie.raevtar.dev/v1"
	defaultMagpieTTSModel   = "ai-studio/gemini-3.8-flash-tts"
	defaultMagpieImageModel = "ai-studio/gemini-nano-banana-3"
	defaultMagpieImageSize  = "1024x1792"
)

var (
	audioDataURIRe = regexp.MustCompile(`data:(audio/[^,]+);base64,([A-Za-z0-9+/=]+)`)
	audioRateRe    = regexp.MustCompile(`rate=(\d+)`)
	audioChanRe    = regexp.MustCompile(`channels=(\d+)`)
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
	// TTSMode selects "gemini" (/v1beta/models/...:generateContent, required
	// by Magpie's local ai-studio plugin) or "openai" (/audio/speech).
	// When empty, models starting with "ai-studio/" or containing "gemini"
	// default to "gemini"; others use "openai".
	TTSMode    string
	ImageModel string
	ImageSize  string
	Client     *http.Client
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
		BaseURL:       envOr("MAGPIE_BASE_URL", defaultMagpieBaseURL),
		Key:           os.Getenv("MAGPIE_API_KEY"),
		Model:         envOr("MAGPIE_TTS_MODEL", defaultMagpieTTSModel),
		Voice:         envOr("MAGPIE_TTS_VOICE", "Puck"),
		TTSMode:       strings.ToLower(strings.TrimSpace(os.Getenv("MAGPIE_TTS_MODE"))),
		ImageModel:    envOr("MAGPIE_IMAGE_MODEL", defaultMagpieImageModel),
		ImageSize:     envOr("MAGPIE_IMAGE_SIZE", defaultMagpieImageSize),
		Client:        &http.Client{Timeout: 120 * time.Second},
		USDPer1KChars: rate,
		CapUSD:        capUSD,
	}
}

func isLocalURL(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil {
		return false
	}
	host := strings.Trim(u.Hostname(), "[]")
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

func stripAPIVersion(base string) string {
	b := strings.TrimRight(base, "/")
	for _, suf := range []string{"/v1beta", "/v1"} {
		if strings.HasSuffix(b, suf) {
			return strings.TrimSuffix(b, suf)
		}
	}
	return b
}

func (p *MagpieProvider) setAuthHeader(req *http.Request) {
	if p.Key != "" {
		req.Header.Set("Authorization", "Bearer "+p.Key)
	}
}

func (p *MagpieProvider) useGeminiTTS() bool {
	if p.TTSMode == "gemini" {
		return true
	}
	if p.TTSMode == "openai" {
		return false
	}
	return strings.HasPrefix(p.Model, "ai-studio/") || strings.Contains(strings.ToLower(p.Model), "gemini")
}

func (p *MagpieProvider) Name() string    { return "magpie:" + p.Model + ":" + p.Voice }
func (p *MagpieProvider) Available() bool { return p.Key != "" || isLocalURL(p.BaseURL) }

// EstimateUSD is the projected cost of synthesizing this scene.
func (p *MagpieProvider) EstimateUSD(sc Scene) float64 {
	return float64(len([]rune(sc.Text))) / 1000 * p.USDPer1KChars
}

func (p *MagpieProvider) Speak(sc Scene) ([]byte, error) {
	est := p.EstimateUSD(sc)
	if p.CapUSD > 0 && p.SpentUSD+est > p.CapUSD {
		return nil, fmt.Errorf("batas biaya tercapai: estimasi $%.4f melewati cap $%.2f", est, p.CapUSD)
	}
	var (
		wav []byte
		err error
	)
	if p.useGeminiTTS() {
		// Native Gemini TTS reads contents text verbatim (and rejects
		// systemInstruction with HTTP 400 on Magpie's ai-studio backend).
		wav, err = p.speakGeminiNative(sc.Text)
	} else {
		prompt := sc.Text
		if sc.Emotion.Label != "" {
			prompt = "Ucapkan dengan nada " + sc.Emotion.Label +
				", sarcastic dan clickbait, jangan kalem: " + sc.Text
		}
		wav, err = p.speakOpenAI(prompt)
	}
	if err != nil {
		return nil, err
	}
	p.SpentUSD += est
	return wav, nil
}

func (p *MagpieProvider) speakOpenAI(prompt string) ([]byte, error) {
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
	p.setAuthHeader(req)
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
	return data, nil
}

func (p *MagpieProvider) speakGeminiNative(prompt string) ([]byte, error) {
	voice := p.Voice
	if voice == "" {
		voice = "Puck"
	}
	body, _ := json.Marshal(map[string]any{
		"contents": []any{map[string]any{"parts": []any{map[string]any{"text": prompt}}}},
		"generationConfig": map[string]any{
			"responseModalities": []string{"AUDIO"},
			"speechConfig": map[string]any{
				"voiceConfig": map[string]any{
					"prebuiltVoiceConfig": map[string]any{"voiceName": voice},
				},
			},
		},
	})
	endpoint := stripAPIVersion(p.BaseURL) + "/v1beta/models/" + p.Model + ":generateContent"
	req, err := http.NewRequest("POST", endpoint, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	p.setAuthHeader(req)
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
		return nil, fmt.Errorf("magpie gemini-tts %d: %s", resp.StatusCode, truncate(string(data), 300))
	}
	return extractGeminiTTSWAV(data)
}

func parseAudioFormat(mime string) (sampleRate, channels int) {
	sampleRate, channels = 24000, 1
	if m := audioRateRe.FindStringSubmatch(mime); len(m) == 2 {
		if r, err := strconv.Atoi(m[1]); err == nil && r > 0 {
			sampleRate = r
		}
	}
	if m := audioChanRe.FindStringSubmatch(mime); len(m) == 2 {
		if c, err := strconv.Atoi(m[1]); err == nil && c > 0 {
			channels = c
		}
	}
	return sampleRate, channels
}

func wrapPCMWAV(pcm []byte, sampleRate, channels int) []byte {
	byteRate := sampleRate * channels * 2
	blockAlign := channels * 2
	var b bytes.Buffer
	b.WriteString("RIFF")
	_ = binary.Write(&b, binary.LittleEndian, uint32(36+len(pcm)))
	b.WriteString("WAVEfmt ")
	_ = binary.Write(&b, binary.LittleEndian, uint32(16))
	_ = binary.Write(&b, binary.LittleEndian, uint16(1))
	_ = binary.Write(&b, binary.LittleEndian, uint16(channels))
	_ = binary.Write(&b, binary.LittleEndian, uint32(sampleRate))
	_ = binary.Write(&b, binary.LittleEndian, uint32(byteRate))
	_ = binary.Write(&b, binary.LittleEndian, uint16(blockAlign))
	_ = binary.Write(&b, binary.LittleEndian, uint16(16))
	b.WriteString("data")
	_ = binary.Write(&b, binary.LittleEndian, uint32(len(pcm)))
	b.Write(pcm)
	return b.Bytes()
}

// extractGeminiTTSWAV decodes both native inlineData and Magpie's
// multi-chunk Markdown data-URI text format ("[media](data:audio/l16;...;base64,...)").
func extractGeminiTTSWAV(data []byte) ([]byte, error) {
	var out struct {
		Candidates []struct {
			Content struct {
				Parts []struct {
					Text       string `json:"text"`
					InlineData *struct {
						MimeType string `json:"mimeType"`
						Data     string `json:"data"`
					} `json:"inlineData"`
				} `json:"parts"`
			} `json:"content"`
		} `json:"candidates"`
	}
	if err := json.Unmarshal(data, &out); err != nil {
		return nil, fmt.Errorf("magpie gemini-tts: JSON tidak valid: %w", err)
	}
	var pcm []byte
	sampleRate, channels := 24000, 1
	fmtSet := false
	appendChunk := func(mime, b64 string) error {
		raw, err := base64.StdEncoding.DecodeString(b64)
		if err != nil {
			return err
		}
		if !fmtSet {
			sampleRate, channels = parseAudioFormat(mime)
			fmtSet = true
		}
		pcm = append(pcm, raw...)
		return nil
	}
	for _, cand := range out.Candidates {
		for _, part := range cand.Content.Parts {
			if part.InlineData != nil && part.InlineData.Data != "" {
				if err := appendChunk(part.InlineData.MimeType, part.InlineData.Data); err != nil {
					return nil, fmt.Errorf("magpie gemini-tts inlineData: %w", err)
				}
				continue
			}
			for _, m := range audioDataURIRe.FindAllStringSubmatch(part.Text, -1) {
				if err := appendChunk(m[1], m[2]); err != nil {
					return nil, fmt.Errorf("magpie gemini-tts chunk: %w", err)
				}
			}
		}
	}
	if len(pcm) == 0 {
		return nil, fmt.Errorf("magpie gemini-tts: respons tidak berisi audio")
	}
	if len(pcm) >= 44 && string(pcm[:4]) == "RIFF" {
		return pcm, nil
	}
	return wrapPCMWAV(pcm, sampleRate, channels), nil
}

// Image generates one scene image via Magpie (Nano Banana pool).
// Returns PNG/JPEG bytes. Same cost cap as voice, rate per image.
func (p *MagpieProvider) Image(prompt string) ([]byte, error) {
	rate, _ := strconv.ParseFloat(os.Getenv("MAGPIE_IMAGE_USD_PER_IMAGE"), 64)
	if p.CapUSD > 0 && p.SpentUSD+rate > p.CapUSD {
		return nil, fmt.Errorf("batas biaya tercapai untuk gambar")
	}
	model := p.ImageModel
	if model == "" {
		model = envOr("MAGPIE_IMAGE_MODEL", defaultMagpieImageModel)
	}
	size := p.ImageSize
	if size == "" {
		size = envOr("MAGPIE_IMAGE_SIZE", defaultMagpieImageSize)
	}
	body, _ := json.Marshal(map[string]any{
		"model": model, "prompt": prompt, "size": size, "response_format": "b64_json",
	})
	req, err := http.NewRequest("POST",
		strings.TrimRight(p.BaseURL, "/")+"/images/generations", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	p.setAuthHeader(req)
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
	if err := json.Unmarshal(data, &out); err != nil || len(out.Data) == 0 || out.Data[0].B64 == "" {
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
