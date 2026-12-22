package app

import (
	"fmt"
	"math"
	"os"
	"os/exec"
	"strconv"
	"strings"
)

const (
	defaultBGMVolume = 0.25
	defaultSFXVolume = 0.55
	defaultDuckRatio = 8.0
)

func (s Settings) bgmVolume() float64 {
	if s.BGMVolume <= 0 {
		return defaultBGMVolume
	}
	return math.Min(1, s.BGMVolume)
}

func (s Settings) sfxVolume() float64 {
	if s.SFXVolume <= 0 {
		return defaultSFXVolume
	}
	return math.Min(1, s.SFXVolume)
}

func (s Settings) duckEnabled() bool {
	if s.DuckEnabled == nil {
		return true
	}
	return *s.DuckEnabled
}

func (s Settings) duckRatio() float64 {
	if s.DuckRatio <= 0 {
		return defaultDuckRatio
	}
	if s.DuckRatio < 1 {
		return 1
	}
	return math.Min(20, s.DuckRatio)
}

func hasAudioMix(p *Project) bool {
	if p.Settings.BGMAsset != "" {
		return true
	}
	for _, sc := range p.Scenes {
		if sc.SFXAsset != "" {
			return true
		}
	}
	return false
}

// detectAudioExt picks a safe audio extension from file magic bytes, hint, or Content-Type.
func detectAudioExt(data []byte, contentType, hint string) string {
	switch strings.ToLower(strings.TrimPrefix(strings.TrimSpace(hint), ".")) {
	case "wav", "mp3", "m4a", "ogg":
		return "." + strings.ToLower(strings.TrimPrefix(strings.TrimSpace(hint), "."))
	}
	if len(data) >= 12 {
		if string(data[:4]) == "RIFF" && string(data[8:12]) == "WAVE" {
			return ".wav"
		}
		if string(data[:4]) == "OggS" {
			return ".ogg"
		}
		if string(data[4:8]) == "ftyp" {
			return ".m4a"
		}
	}
	if len(data) >= 3 && string(data[:3]) == "ID3" {
		return ".mp3"
	}
	if len(data) >= 2 && data[0] == 0xFF && (data[1]&0xE0) == 0xE0 {
		return ".mp3"
	}
	ct := strings.ToLower(contentType)
	switch {
	case strings.Contains(ct, "mpeg"), strings.Contains(ct, "mp3"):
		return ".mp3"
	case strings.Contains(ct, "mp4"), strings.Contains(ct, "m4a"), strings.Contains(ct, "aac"):
		return ".m4a"
	case strings.Contains(ct, "ogg"):
		return ".ogg"
	default:
		return ".wav"
	}
}

// sceneStartOffsetsMs computes each scene's start timestamp using the same
// duration + pauseMs convention as render2d and Remotion timing.ts.
func sceneStartOffsetsMs(scenes []Scene) []int {
	out := make([]int, len(scenes))
	var cursorSec float64
	for i, sc := range scenes {
		out[i] = int(math.Round(cursorSec * 1000))
		dur := sc.DurationSec
		if dur <= 0 {
			dur = estimateSeconds(sc.Text)
		}
		pauseMs := sc.Emotion.PauseAfterMs
		if pauseMs < 0 {
			pauseMs = 0
		}
		cursorSec += dur + float64(pauseMs)/1000.0
	}
	return out
}

func probeVideoInfo(path string) (durationSec float64, hasAudio bool, err error) {
	durOut, err := exec.Command("ffprobe", "-v", "error",
		"-show_entries", "format=duration", "-of", "csv=p=0", path).Output()
	if err != nil {
		return 0, false, fmt.Errorf("ffprobe duration: %v", err)
	}
	durationSec, _ = strconv.ParseFloat(strings.TrimSpace(string(durOut)), 64)
	if durationSec <= 0 {
		return 0, false, fmt.Errorf("durasi video tidak valid: %q", strings.TrimSpace(string(durOut)))
	}
	audOut, err := exec.Command("ffprobe", "-v", "error",
		"-select_streams", "a", "-show_entries", "stream=index",
		"-of", "csv=p=0", path).Output()
	if err != nil {
		return 0, false, fmt.Errorf("ffprobe audio: %v", err)
	}
	hasAudio = strings.TrimSpace(string(audOut)) != ""
	return durationSec, hasAudio, nil
}

// applyAudioMix mixes optional looping BGM (with waveform sidechain auto-ducking
// under voice) and per-scene SFX into videoPath while copying the video stream.
func applyAudioMix(p *Project, store *Store, videoPath string) error {
	totalDur, hasVoice, err := probeVideoInfo(videoPath)
	if err != nil {
		return err
	}

	args := []string{"-y", "-v", "error", "-i", videoPath}
	var filters []string
	var mixLabels []string
	inputIdx := 1

	// Normalize voice (or silent base when the video has no audio stream) to 48kHz stereo
	// so sidechaincompress and amix always share matching format and layout.
	if hasVoice {
		if p.Settings.BGMAsset != "" && p.Settings.duckEnabled() {
			filters = append(filters,
				"[0:a]aformat=sample_rates=48000:channel_layouts=stereo,asplit=2[vo][sc]")
		} else {
			filters = append(filters,
				"[0:a]aformat=sample_rates=48000:channel_layouts=stereo[vo]")
		}
		mixLabels = append(mixLabels, "[vo]")
	} else {
		filters = append(filters,
			fmt.Sprintf("anullsrc=r=48000:cl=stereo:d=%.3f[vo]", totalDur))
		mixLabels = append(mixLabels, "[vo]")
	}

	added := 0
	if p.Settings.BGMAsset != "" {
		bgmPath := store.AssetPath(p.Settings.BGMAsset)
		if _, err := os.Stat(bgmPath); err != nil {
			return fmt.Errorf("file BGM tidak ditemukan: %s", p.Settings.BGMAsset)
		}
		args = append(args, "-stream_loop", "-1", "-i", bgmPath)
		bgmIdx := inputIdx
		inputIdx++
		fadeOut := math.Min(0.8, totalDur*0.2)
		fadeStart := math.Max(0, totalDur-fadeOut)
		bgmVol := p.Settings.bgmVolume()
		filters = append(filters, fmt.Sprintf(
			"[%d:a]aformat=sample_rates=48000:channel_layouts=stereo,atrim=0:%.3f,asetpts=PTS-STARTPTS,afade=t=in:st=0:d=0.25,afade=t=out:st=%.3f:d=%.3f,volume=%.3f[bgmraw]",
			bgmIdx, totalDur, fadeStart, fadeOut, bgmVol))
		if hasVoice && p.Settings.duckEnabled() {
			ratio := p.Settings.duckRatio()
			filters = append(filters, fmt.Sprintf(
				"[bgmraw][sc]sidechaincompress=threshold=0.025:ratio=%.2f:attack=40:release=350:makeup=1[bgm]",
				ratio))
		} else {
			filters = append(filters, "[bgmraw]anull[bgm]")
		}
		mixLabels = append(mixLabels, "[bgm]")
		added++
	}

	offsets := sceneStartOffsetsMs(p.Scenes)
	sfxVol := p.Settings.sfxVolume()
	for i, sc := range p.Scenes {
		if sc.SFXAsset == "" {
			continue
		}
		sfxPath := store.AssetPath(sc.SFXAsset)
		if _, err := os.Stat(sfxPath); err != nil {
			return fmt.Errorf("file SFX scene %s tidak ditemukan: %s", sc.ID, sc.SFXAsset)
		}
		args = append(args, "-i", sfxPath)
		sfxIdx := inputIdx
		inputIdx++
		delay := offsets[i]
		label := fmt.Sprintf("[sfx%d]", i)
		filters = append(filters, fmt.Sprintf(
			"[%d:a]aformat=sample_rates=48000:channel_layouts=stereo,volume=%.3f,adelay=%d|%d%s",
			sfxIdx, sfxVol, delay, delay, label))
		mixLabels = append(mixLabels, label)
		added++
	}

	if added == 0 {
		return nil
	}

	filters = append(filters, fmt.Sprintf(
		"%samix=inputs=%d:duration=first:dropout_transition=0:normalize=0[aout]",
		strings.Join(mixLabels, ""), len(mixLabels)))

	tmp := videoPath + ".mix.mp4"
	defer os.Remove(tmp)
	args = append(args,
		"-filter_complex", strings.Join(filters, ";"),
		"-map", "0:v", "-map", "[aout]",
		"-c:v", "copy", "-c:a", "aac", "-b:a", "192k",
		"-shortest", tmp)

	if b, err := exec.Command("ffmpeg", args...).CombinedOutput(); err != nil {
		return fmt.Errorf("ffmpeg audio mix: %v: %s", err, truncate(string(b), 400))
	}
	return os.Rename(tmp, videoPath)
}
