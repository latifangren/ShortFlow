package app

import (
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
	sc.DurationSec = wavSeconds(wav)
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

func wavSeconds(wav []byte) float64 {
	if len(wav) <= 44 {
		return 0
	}
	return float64(len(wav)-44) / 2 / 24000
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
	Text     string  `json:"text"`
	Emotion  string  `json:"emotion"`
	Audio    string  `json:"audio"`
	Duration float64 `json:"duration"`
	PauseMs  int     `json:"pauseMs"`
}

func (e *Executor) render(p *Project) error {
	var scenes []renderScene
	for _, sc := range p.Scenes {
		scenes = append(scenes, renderScene{
			Text: sc.Text, Emotion: sc.Emotion.Label,
			Audio:    e.Store.AssetPath(sc.AudioAsset),
			Duration: sc.DurationSec, PauseMs: sc.Emotion.PauseAfterMs,
		})
	}
	manifest := filepath.Join(e.Store.Root, "out", p.ID+"-manifest.json")
	raw, _ := json.Marshal(map[string]any{"topic": p.Topic, "scenes": scenes, "settings": p.Settings})
	if err := os.WriteFile(manifest, raw, 0o644); err != nil {
		return err
	}
	out := filepath.Join(e.Store.Root, "out", p.ID+".mp4")
	script := filepath.Join(e.WorkDir, "workers", "render2d", "render.py")
	cmd := exec.Command("python3", script, manifest, out)
	cmd.Dir = e.WorkDir
	if b, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("render worker: %v: %s", err, truncate(string(b), 500))
	}
	p.VideoPath = out
	return nil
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
