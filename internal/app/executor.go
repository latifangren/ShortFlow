package app

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

type Executor struct {
	Store   *Store
	Gemini  *Gemini
	WorkDir string // repo root, for workers/render2d
}

func (e *Executor) log(p *Project, sceneID, step, result, detail string) {
	p.Logs = append(p.Logs, RunLog{At: time.Now(), SceneID: sceneID, Step: step, Result: result, Detail: detail})
}

// VoiceScene generates or reuses cached audio for one scene.
// Cache key covers text + emotion + provider, so editing one scene
// never regenerates the others.
func (e *Executor) VoiceScene(p *Project, sc *Scene) error {
	emo, _ := json.Marshal(sc.Emotion)
	if strings.HasPrefix(sc.AudioHash, "bridge:") && sc.AudioAsset != "" {
		if _, err := os.Stat(e.Store.AssetPath(sc.AudioAsset)); err == nil {
			sc.Status = "cached"
			e.log(p, sc.ID, "voice", "cached", "audio bridge eksternal")
			return nil
		}
	}
	// Tier chain: each provider's cache is checked before paying for
	// synthesis; a failing tier falls through to the next one.
	for _, prov := range VoiceChain(e.Gemini) {
		hash := Hash(prov.Name(), sc.Text, string(emo))
		if sc.AudioHash == hash && sc.AudioAsset != "" {
			if _, err := os.Stat(e.Store.AssetPath(sc.AudioAsset)); err == nil {
				sc.Status = "cached"
				e.log(p, sc.ID, "voice", "cached", prov.Name())
				return nil
			}
		}
		wav, err := prov.Speak(*sc)
		if err != nil {
			e.log(p, sc.ID, "voice", "failed", prov.Name()+": "+err.Error())
			continue
		}
		return e.saveVoice(p, sc, wav, hash, prov.Name())
	}
	hash := Hash("placeholder", sc.Text, string(emo))
	if sc.AudioHash == hash && sc.AudioAsset != "" {
		if _, err := os.Stat(e.Store.AssetPath(sc.AudioAsset)); err == nil {
			sc.Status = "cached"
			e.log(p, sc.ID, "voice", "cached", "placeholder")
			return nil
		}
	}
	e.log(p, sc.ID, "voice", "info", "tidak ada provider suara: audio placeholder senyap")
	return e.saveVoice(p, sc, silentWAV(estimateSeconds(sc.Text)), hash, "placeholder")
}

func (e *Executor) saveVoice(p *Project, sc *Scene, wav []byte, hash, provider string) error {
	name, err := e.Store.SaveAsset(wav, ".wav")
	if err != nil {
		return err
	}
	sc.AudioAsset, sc.AudioHash, sc.Status = name, hash, "voiced"
	sc.Words = nil // timings belong to the previous audio
	sc.DurationSec = audioDurationSec(e.Store.AssetPath(name), wav)
	e.log(p, sc.ID, "voice", "generated", fmt.Sprintf("%s %.2fs", provider, sc.DurationSec))
	return nil
}

func estimateSeconds(text string) float64 {
	words := len(strings.Fields(text))
	return math.Max(1.2, float64(words)/2.6)
}

func silentWAV(seconds float64) []byte {
	n := int(seconds * 24000)
	return pcmToWAV(make([]byte, n*2), 24000)
}

// audioDurationSec measures real audio duration via ffprobe, falling back to
// RIFF/WAV header parsing when ffprobe is unavailable or fails.
func audioDurationSec(path string, raw []byte) float64 {
	if path != "" {
		out, err := exec.Command("ffprobe",
			"-v", "error",
			"-show_entries", "format=duration",
			"-of", "default=noprint_wrappers=1:nokey=1",
			path,
		).Output()
		if err == nil {
			if d, err := strconv.ParseFloat(strings.TrimSpace(string(out)), 64); err == nil && d > 0 && !math.IsNaN(d) && !math.IsInf(d, 0) {
				return d
			}
		}
	}
	return wavSeconds(raw)
}

// wavSeconds parses RIFF/WAV fmt and data chunks so non-24kHz or stereo audio
// reports its real duration instead of assuming 24kHz 16-bit mono.
func wavSeconds(wav []byte) float64 {
	if len(wav) < 12 || string(wav[0:4]) != "RIFF" || string(wav[8:12]) != "WAVE" {
		return 0
	}
	var byteRate uint32
	var dataSize uint32
	for pos := 12; pos+8 <= len(wav); {
		chunkID := string(wav[pos : pos+4])
		chunkSize := binary.LittleEndian.Uint32(wav[pos+4 : pos+8])
		payload := pos + 8
		if payload+int(chunkSize) > len(wav) {
			if chunkID == "data" && byteRate > 0 {
				dataSize = uint32(len(wav) - payload)
			}
			break
		}
		switch chunkID {
		case "fmt ":
			if chunkSize >= 16 {
				channels := binary.LittleEndian.Uint16(wav[payload+2 : payload+4])
				sampleRate := binary.LittleEndian.Uint32(wav[payload+4 : payload+8])
				br := binary.LittleEndian.Uint32(wav[payload+8 : payload+12])
				bits := binary.LittleEndian.Uint16(wav[payload+14 : payload+16])
				if br > 0 {
					byteRate = br
				} else if channels > 0 && sampleRate > 0 && bits > 0 {
					byteRate = sampleRate * uint32(channels) * uint32(bits/8)
				}
			}
		case "data":
			dataSize = chunkSize
		}
		pos = payload + int(chunkSize)
		if chunkSize%2 == 1 {
			pos++
		}
	}
	if byteRate == 0 || dataSize == 0 {
		return 0
	}
	return float64(dataSize) / float64(byteRate)
}

// Run executes voice for every scene, then renders and QCs the video.
func (e *Executor) Run(p *Project) error {
	if p.Graph != nil {
		if err := p.Graph.Validate(); err != nil {
			return err
		}
		order, _ := p.Graph.Topo()
		names := ""
		for _, n := range order {
			names += n.Type + ">"
		}
		e.log(p, "", "graph", "info", names)
		if p.Graph.Has("gate") && !p.GateOK {
			e.log(p, "", "gate", "info", "menunggu persetujuan manusia")
			_ = e.Store.SaveProject(p)
			return ErrGatePending
		}
		if !p.Graph.Has("voice") {
			e.log(p, "", "voice", "info", "node voice tidak ada di graph, dilewati")
			goto render
		}
	}
	for i := range p.Scenes {
		if err := e.VoiceScene(p, &p.Scenes[i]); err != nil {
			_ = e.Store.SaveProject(p)
			return err
		}
	}
render:
	if p.Graph != nil && !p.Graph.Has("render") {
		e.log(p, "", "render", "info", "node render tidak ada di graph, dilewati")
		return e.Store.SaveProject(p)
	}
	e.visuals(p)
	e.alignWords(p)
	if err := e.render(p); err != nil {
		e.log(p, "", "render", "failed", err.Error())
		_ = e.Store.SaveProject(p)
		return err
	}
	e.log(p, "", "render", "generated", p.VideoPath)
	p.QC = e.qc(p)
	e.log(p, "", "qc", "info", p.QC)
	return e.Store.SaveProject(p)
}

type renderScene struct {
	ID       string       `json:"id,omitempty"`
	Text     string       `json:"text"`
	Emotion  string       `json:"emotion"`
	Tempo    string       `json:"tempo,omitempty"`
	Audio    string       `json:"audio"`
	Duration float64      `json:"duration"`
	PauseMs  int          `json:"pauseMs"`
	Words    []WordTiming `json:"words,omitempty"`
	Image    string       `json:"image,omitempty"`
}

func (e *Executor) render(p *Project) error {
	var scenes []renderScene
	for _, sc := range p.Scenes {
		audio := ""
		if sc.AudioAsset != "" {
			audio = e.Store.AssetPath(sc.AudioAsset)
		}
		image := ""
		if sc.ImageAsset != "" {
			image = e.Store.AssetPath(sc.ImageAsset)
		}
		scenes = append(scenes, renderScene{
			ID: sc.ID, Text: sc.Text, Emotion: sc.Emotion.Label, Tempo: sc.Emotion.Tempo,
			Audio:    audio,
			Duration: sc.DurationSec, PauseMs: sc.Emotion.PauseAfterMs,
			Words: SanitizeWords(sc.Words, sc.DurationSec), Image: image,
		})
	}
	manifest := filepath.Join(e.Store.Root, "out", p.ID+"-manifest.json")
	raw, _ := json.Marshal(map[string]any{"topic": p.Topic, "scenes": scenes, "settings": p.Settings})
	if err := os.WriteFile(manifest, raw, 0o644); err != nil {
		return err
	}
	out := filepath.Join(e.Store.Root, "out", p.ID+".mp4")
	var cmd *exec.Cmd
	switch p.Settings.Renderer {
	case "remotion":
		script := filepath.Join(e.WorkDir, "workers", "remotion", "render.mjs")
		cmd = exec.Command("node", script, manifest, out)
	case "threejs":
		script := filepath.Join(e.WorkDir, "workers", "threejs", "render.mjs")
		cmd = exec.Command("node", script, manifest, out)
	default:
		script := filepath.Join(e.WorkDir, "workers", "render2d", "render.py")
		cmd = exec.Command("python3", script, manifest, out)
	}
	cmd.Dir = e.WorkDir
	if b, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("render worker (%s): %v: %s", p.Settings.Renderer, err, truncate(string(b), 500))
	}
	// Optional Fase 2 audio mix (looping BGM with sidechain auto-ducking
	// under voice + per-scene SFX), uniform across all renderers.
	mixed := false
	if hasAudioMix(p) {
		if err := applyAudioMix(p, e.Store, out); err != nil {
			e.log(p, "", "audio_mix", "failed", err.Error())
		} else {
			mixed = true
			duck := "off"
			if p.Settings.duckEnabled() {
				duck = fmt.Sprintf("on(r=%.1f)", p.Settings.duckRatio())
			}
			e.log(p, "", "audio_mix", "generated",
				fmt.Sprintf("bgm=%t vol=%.2f duck=%s", p.Settings.BGMAsset != "", p.Settings.bgmVolume(), duck))
		}
	}
	// render2d already loudnorms while muxing; Remotion output lands ~8 LUFS
	// quieter, and any post-mix should be re-normalized to the same target.
	// A failure keeps the rendered file instead of throwing away minutes of work.
	if p.Settings.Renderer == "remotion" || mixed {
		if err := normalizeLoudness(out); err != nil {
			e.log(p, "", "loudnorm", "failed", err.Error())
		} else {
			e.log(p, "", "loudnorm", "generated", "I=-15 TP=-1")
		}
	}
	p.VideoPath = out
	return nil
}

// normalizeLoudness rewrites the audio track of an MP4 to the ShortFlow
// loudness target (same parameters render2d uses), copying video as-is.
// Files without an audio stream are left untouched.
func normalizeLoudness(path string) error {
	probe, err := exec.Command("ffprobe", "-v", "error",
		"-select_streams", "a", "-show_entries", "stream=index",
		"-of", "csv=p=0", path).Output()
	if err != nil {
		return fmt.Errorf("ffprobe audio: %v", err)
	}
	if strings.TrimSpace(string(probe)) == "" {
		return nil
	}
	tmp := path + ".loudnorm.mp4"
	defer os.Remove(tmp)
	if b, err := exec.Command("ffmpeg", "-y", "-v", "error",
		"-i", path, "-map", "0:v", "-map", "0:a",
		"-c:v", "copy", "-af", "loudnorm=I=-15:TP=-1",
		"-c:a", "aac", "-b:a", "192k", tmp).CombinedOutput(); err != nil {
		return fmt.Errorf("ffmpeg loudnorm: %v: %s", err, truncate(string(b), 300))
	}
	return os.Rename(tmp, path)
}

func (e *Executor) qc(p *Project) string {
	out, err := exec.Command("ffprobe", "-v", "error",
		"-show_entries", "format=duration,size",
		"-show_entries", "stream=codec_type,width,height",
		"-of", "compact", p.VideoPath).CombinedOutput()
	if err != nil {
		return "ffprobe gagal: " + err.Error()
	}
	loud, _ := exec.Command("ffmpeg", "-i", p.VideoPath,
		"-af", "loudnorm=print_format=json", "-f", "null", "-").CombinedOutput()
	summary := strings.TrimSpace(string(out))
	for _, line := range strings.Split(string(loud), "\n") {
		if strings.Contains(line, `"input_i"`) || strings.Contains(line, `"input_tp"`) {
			summary += " " + strings.TrimSpace(line)
		}
	}
	return summary
}

var _ = strconv.Itoa

var ErrGatePending = errors.New("gate persetujuan belum disetujui")

// SanitizeWords drops empty/negative timings, clamps to the scene
// duration, and sorts by start. Renderers can trust the result.
func SanitizeWords(words []WordTiming, duration float64) []WordTiming {
	var out []WordTiming
	for _, w := range words {
		w.Word = strings.TrimSpace(w.Word)
		if w.Word == "" || w.Start < 0 || w.End <= w.Start {
			continue
		}
		if duration > 0 {
			if w.Start >= duration {
				continue
			}
			if w.End > duration {
				w.End = duration
			}
		}
		out = append(out, w)
	}
	for i := 1; i < len(out); i++ {
		for j := i; j > 0 && out[j].Start < out[j-1].Start; j-- {
			out[j], out[j-1] = out[j-1], out[j]
		}
	}
	return out
}

// alignWords fills per-word timings via the optional faster-whisper
// worker when SHORTFLOW_WHISPER=1. Scenes that already carry words
// (agent-supplied or cached from a previous run) are left alone, and
// any failure only logs: captions fall back to linear interpolation.
func whisperPython(workDir string) string {
	if py := os.Getenv("SHORTFLOW_PYTHON"); py != "" {
		return py
	}
	for _, rel := range []string{
		filepath.Join("workers", "whisper", ".venv", "bin", "python"),
		filepath.Join("workers", "whisper", ".venv", "Scripts", "python.exe"),
	} {
		cand := filepath.Join(workDir, rel)
		if _, err := os.Stat(cand); err == nil {
			return cand
		}
	}
	return "python3"
}

func (e *Executor) alignWords(p *Project) {
	if os.Getenv("SHORTFLOW_WHISPER") != "1" {
		return
	}
	script := filepath.Join(e.WorkDir, "workers", "whisper", "words.py")
	py := whisperPython(e.WorkDir)
	for i := range p.Scenes {
		sc := &p.Scenes[i]
		if len(sc.Words) > 0 || sc.AudioAsset == "" {
			continue
		}
		cmd := exec.Command(py, script, e.Store.AssetPath(sc.AudioAsset))
		cmd.Dir = e.WorkDir
		b, err := cmd.Output()
		if err != nil {
			e.log(p, sc.ID, "words", "failed", "whisper: "+err.Error())
			continue
		}
		var words []WordTiming
		if err := json.Unmarshal(b, &words); err != nil {
			e.log(p, sc.ID, "words", "failed", "whisper json: "+err.Error())
			continue
		}
		sc.Words = SanitizeWords(words, sc.DurationSec)
		e.log(p, sc.ID, "words", "generated", fmt.Sprintf("%d kata", len(sc.Words)))
	}
}

// visuals fills scene images: bridge/uploaded images are kept, scenes
// with a visualPrompt generate via Magpie when available, cached by
// prompt+model so re-renders never pay twice. Failure only logs; the
// template renders fine without an image.
func (e *Executor) visuals(p *Project) {
	magpie := NewMagpie()
	for i := range p.Scenes {
		sc := &p.Scenes[i]
		if sc.VisualPrompt == "" || strings.HasPrefix(sc.ImageHash, "bridge:") {
			continue
		}
		hash := Hash("image", envOr("MAGPIE_IMAGE_MODEL", defaultMagpieImageModel), sc.VisualPrompt)
		if sc.ImageHash == hash && sc.ImageAsset != "" {
			if _, err := os.Stat(e.Store.AssetPath(sc.ImageAsset)); err == nil {
				e.log(p, sc.ID, "visual", "cached", sc.VisualPrompt)
				continue
			}
		}
		if !magpie.Available() {
			continue
		}
		img, err := magpie.Image(sc.VisualPrompt)
		if err != nil {
			e.log(p, sc.ID, "visual", "failed", err.Error())
			continue
		}
		ext := ".png"
		if len(img) > 2 && img[0] == 0xFF && img[1] == 0xD8 {
			ext = ".jpg"
		}
		name, err := e.Store.SaveAsset(img, ext)
		if err != nil {
			e.log(p, sc.ID, "visual", "failed", err.Error())
			continue
		}
		sc.ImageAsset, sc.ImageHash = name, hash
		e.log(p, sc.ID, "visual", "generated", sc.VisualPrompt)
	}
}
