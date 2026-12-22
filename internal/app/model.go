package app

import "time"

type Emotion struct {
	Label        string   `json:"label"`
	Tempo        string   `json:"tempo"`
	Emphasis     []string `json:"emphasis,omitempty"`
	PauseAfterMs int      `json:"pauseAfterMs"`
}

// WordTiming is one spoken word with its real start/end in the scene
// audio, from faster-whisper or supplied by an agent. Empty means the
// renderer falls back to linear interpolation.
type WordTiming struct {
	Word  string  `json:"word"`
	Start float64 `json:"start"`
	End   float64 `json:"end"`
}

type Scene struct {
	ID           string       `json:"id"`
	Index        int          `json:"index"`
	Text         string       `json:"text"`
	Emotion      Emotion      `json:"emotion"`
	VisualPrompt string       `json:"visualPrompt,omitempty"`
	AudioAsset   string       `json:"audioAsset,omitempty"`
	AudioHash    string       `json:"audioHash,omitempty"`
	DurationSec  float64      `json:"durationSec,omitempty"`
	Status       string       `json:"status"` // idle|voiced|cached|failed
	Words        []WordTiming `json:"words,omitempty"`
	ImageAsset   string       `json:"imageAsset,omitempty"`
	ImageHash    string       `json:"imageHash,omitempty"`
	SFXAsset     string       `json:"sfxAsset,omitempty"`
}

type RunLog struct {
	At      time.Time `json:"at"`
	SceneID string    `json:"sceneId,omitempty"`
	Step    string    `json:"step"`
	Result  string    `json:"result"` // generated|cached|failed|info
	Detail  string    `json:"detail,omitempty"`
}

type Project struct {
	ID        string    `json:"id"`
	Topic     string    `json:"topic"`
	Template  string    `json:"template"`
	Scenes    []Scene   `json:"scenes"`
	VideoPath string    `json:"videoPath,omitempty"`
	QC        string    `json:"qc,omitempty"`
	Logs      []RunLog  `json:"logs,omitempty"`
	Graph     *Graph    `json:"graph,omitempty"`
	GateOK    bool      `json:"gateOk,omitempty"`
	Settings  Settings  `json:"settings,omitempty"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}
