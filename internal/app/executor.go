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
	provider := "placeholder"
	if e.Gemini.Available() {
		provider = "gemini:" + e.Gemini.TTS + ":" + e.Gemini.Voice
	}
	emo, _ := json.Marshal(sc.Emotion)
	if strings.HasPrefix(sc.AudioHash, "bridge:") && sc.AudioAsset != "" {
		if _, err := os.Stat(e.Store.AssetPath(sc.AudioAsset)); err == nil {
			sc.Status = "cached"
			e.log(p, sc.ID, "voice", "cached", "audio bridge eksternal")
			return nil
		}
	}
	hash := Hash(provider, sc.Text, string(emo))
	if sc.AudioHash == hash && sc.AudioAsset != "" {
		if _, err := os.Stat(e.Store.AssetPath(sc.AudioAsset)); err == nil {
			sc.Status = "cached"
			e.log(p, sc.ID, "voice", "cached", sc.Text)
			return nil
		}
	}
	var wav []byte
	var err error
	if e.Gemini.Available() {
		wav, err = e.Gemini.Speak(*sc)
		if err != nil {
			sc.Status = "failed"
			e.log(p, sc.ID, "voice", "failed", err.Error())
			return err
		}
	} else {
		wav = silentWAV(estimateSeconds(sc.Text))
		e.log(p, sc.ID, "voice", "info", "tanpa GEMINI_API_KEY: audio placeholder senyap")
	}
	name, err := e.Store.SaveAsset(wav, ".wav")
	if err != nil {
		return err
	}
	sc.AudioAsset, sc.AudioHash, sc.Status = name, hash, "voiced"
	sc.DurationSec = audioDurationSec(e.Store.AssetPath(name), wav)
	e.log(p, sc.ID, "voice", "generated", fmt.Sprintf("%.2fs", sc.DurationSec))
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
	ID       string  `json:"id,omitempty"`
	Text     string  `json:"text"`
	Emotion  string  `json:"emotion"`
	Tempo    string  `json:"tempo,omitempty"`
	Audio    string  `json:"audio"`
	Duration float64 `json:"duration"`
	PauseMs  int     `json:"pauseMs"`
}

func (e *Executor) render(p *Project) error {
	var scenes []renderScene
	for _, sc := range p.Scenes {
		audio := ""
		if sc.AudioAsset != "" {
			audio = e.Store.AssetPath(sc.AudioAsset)
		}
		scenes = append(scenes, renderScene{
			ID: sc.ID, Text: sc.Text, Emotion: sc.Emotion.Label, Tempo: sc.Emotion.Tempo,
			Audio:    audio,
			Duration: sc.DurationSec, PauseMs: sc.Emotion.PauseAfterMs,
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
	default:
		script := filepath.Join(e.WorkDir, "workers", "render2d", "render.py")
		cmd = exec.Command("python3", script, manifest, out)
	}
	cmd.Dir = e.WorkDir
	if b, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("render worker (%s): %v: %s", p.Settings.Renderer, err, truncate(string(b), 500))
	}
	// render2d already loudnorms while muxing; the Remotion worker does
	// not, so its output lands ~8 LUFS quieter. Normalize here to the
	// same target. A failure keeps the original render instead of
	// throwing away minutes of work.
	if p.Settings.Renderer == "remotion" {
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
