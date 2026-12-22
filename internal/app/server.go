package app

import (
	"embed"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type Server struct {
	Store *Store
	Exec  *Executor
}

func (s *Server) Routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/", s.ui)
	mux.Handle("/canvas/", http.StripPrefix("/canvas/", s.canvasFiles()))
	mux.HandleFunc("/api/projects", s.projects)
	mux.HandleFunc("/api/templates", s.templates)
	mux.HandleFunc("/api/packs", s.packs)
	mux.HandleFunc("/api/projects/", s.project)
	return mux
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

type createReq struct {
	Topic    string  `json:"topic"`
	Template string  `json:"template"`
	Scenes   []Scene `json:"scenes"` // manual script; empty = Gemini
}

func (s *Server) projects(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		list, err := s.Store.ListProjects()
		if err != nil {
			writeJSON(w, 500, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, 200, list)
	case http.MethodPost:
		var req createReq
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSON(w, 400, map[string]string{"error": err.Error()})
			return
		}
		if req.Topic == "" {
			writeJSON(w, 400, map[string]string{"error": "topic wajib"})
			return
		}
		if req.Template == "" {
			req.Template = "karakter-2.5d-sarcastic"
		}
		scenes := req.Scenes
		if len(scenes) == 0 {
			if !s.Exec.Gemini.Available() {
				writeJSON(w, 400, map[string]string{
					"error": "tanpa GEMINI_API_KEY, kirim scenes manual"})
				return
			}
			var err error
			scenes, err = s.Exec.Gemini.Script(req.Topic, req.Template)
			if err != nil {
				writeJSON(w, 502, map[string]string{"error": err.Error()})
				return
			}
		}
		p := &Project{
			ID:    fmt.Sprintf("p%d", time.Now().UnixNano()),
			Topic: req.Topic, Template: req.Template,
			CreatedAt: time.Now(),
		}
		for i := range scenes {
			scenes[i].ID = fmt.Sprintf("sc_%02d", i+1)
			scenes[i].Index = i
			scenes[i].Status = "idle"
			if scenes[i].Emotion.Label == "" {
				scenes[i].Emotion.Label = "mocking"
			}
			if scenes[i].Emotion.Tempo == "" {
				scenes[i].Emotion.Tempo = "fast"
			}
		}
		p.Scenes = scenes
		if err := s.Store.SaveProject(p); err != nil {
			writeJSON(w, 500, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, 201, p)
	default:
		writeJSON(w, 405, map[string]string{"error": "method"})
	}
}

func (s *Server) project(w http.ResponseWriter, r *http.Request) {
	rest := strings.TrimPrefix(r.URL.Path, "/api/projects/")
	parts := strings.Split(rest, "/")
	p, err := s.Store.LoadProject(parts[0])
	if err != nil {
		writeJSON(w, 404, map[string]string{"error": "project tidak ditemukan"})
		return
	}
	if len(parts) == 1 {
		if r.Method == http.MethodPut { // edit scenes (gate manual)
			var body struct {
				Scenes []Scene `json:"scenes"`
			}
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				writeJSON(w, 400, map[string]string{"error": err.Error()})
				return
			}
			for i := range body.Scenes {
				body.Scenes[i].ID = fmt.Sprintf("sc_%02d", i+1)
				body.Scenes[i].Index = i
				// keep audio only if text+emotion unchanged; hash decides
				if i < len(p.Scenes) {
					body.Scenes[i].AudioAsset = p.Scenes[i].AudioAsset
					body.Scenes[i].AudioHash = p.Scenes[i].AudioHash
					body.Scenes[i].DurationSec = p.Scenes[i].DurationSec
				}
			}
			p.Scenes = body.Scenes
			_ = s.Store.SaveProject(p)
		}
		writeJSON(w, 200, p)
		return
	}
	switch parts[1] {
	case "settings":
		var body struct {
			StylePack     string   `json:"stylePack"`
			CharacterPack string   `json:"characterPack"`
			Renderer      string   `json:"renderer"`
			BGMVolume     *float64 `json:"bgmVolume"`
			DuckEnabled   *bool    `json:"duckEnabled"`
			DuckRatio     *float64 `json:"duckRatio"`
			SFXVolume     *float64 `json:"sfxVolume"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeJSON(w, 400, map[string]string{"error": err.Error()})
			return
		}
		if body.StylePack != "" && !ValidPack("style", body.StylePack) ||
			body.CharacterPack != "" && !ValidPack("character", body.CharacterPack) ||
			body.Renderer != "" && !ValidPack("renderer", body.Renderer) {
			writeJSON(w, 400, map[string]string{"error": "pack tidak dikenal"})
			return
		}
		if body.StylePack != "" {
			p.Settings.StylePack = body.StylePack
		}
		if body.CharacterPack != "" {
			p.Settings.CharacterPack = body.CharacterPack
		}
		if body.Renderer != "" {
			p.Settings.Renderer = body.Renderer
		}
		if body.BGMVolume != nil {
			v := *body.BGMVolume
			if v < 0 {
				v = 0
			} else if v > 1 {
				v = 1
			}
			p.Settings.BGMVolume = v
		}
		if body.DuckEnabled != nil {
			v := *body.DuckEnabled
			p.Settings.DuckEnabled = &v
		}
		if body.DuckRatio != nil {
			v := *body.DuckRatio
			if v < 1 {
				v = 1
			} else if v > 20 {
				v = 20
			}
			p.Settings.DuckRatio = v
		}
		if body.SFXVolume != nil {
			v := *body.SFXVolume
			if v < 0 {
				v = 0
			} else if v > 1 {
				v = 1
			}
			p.Settings.SFXVolume = v
		}
		_ = s.Store.SaveProject(p)
		writeJSON(w, 200, p.Settings)
	case "template":
		var body struct {
			ID string `json:"id"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		for _, t := range Templates() {
			if t.ID == body.ID {
				p.Graph = t.Graph
				p.Template = t.ID
				p.GateOK = false
				_ = s.Store.SaveProject(p)
				writeJSON(w, 200, t.Graph)
				return
			}
		}
		writeJSON(w, 404, map[string]string{"error": "template tidak ada"})
	case "graph":
		if r.Method == http.MethodPut {
			var g Graph
			if err := json.NewDecoder(r.Body).Decode(&g); err != nil {
				writeJSON(w, 400, map[string]string{"error": err.Error()})
				return
			}
			if err := g.Validate(); err != nil {
				writeJSON(w, 400, map[string]string{"error": err.Error()})
				return
			}
			p.Graph = &g
			_ = s.Store.SaveProject(p)
		}
		if p.Graph == nil {
			p.Graph = DefaultGraph()
			_ = s.Store.SaveProject(p)
		}
		writeJSON(w, 200, p.Graph)
	case "gate":
		var body struct {
			Approve bool `json:"approve"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		p.GateOK = body.Approve
		_ = s.Store.SaveProject(p)
		writeJSON(w, 200, map[string]bool{"gateOk": p.GateOK})
	case "run":
		if r.Method != http.MethodPost {
			writeJSON(w, 405, map[string]string{"error": "method"})
			return
		}
		if err := s.Exec.Run(p); err != nil {
			writeJSON(w, 500, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, 200, p)
	case "video":
		if p.VideoPath == "" {
			writeJSON(w, 404, map[string]string{"error": "belum render"})
			return
		}
		http.ServeFile(w, r, p.VideoPath)
	case "audio":
		if len(parts) < 3 {
			writeJSON(w, 400, map[string]string{"error": "scene id"})
			return
		}
		if r.Method == http.MethodPost {
			// Bridge mode: an external agent (e.g. Skyla/Muse) supplies
			// voice audio per scene instead of a provider API key.
			data, err := io.ReadAll(io.LimitReader(r.Body, 32<<20))
			if err != nil || len(data) == 0 {
				writeJSON(w, 400, map[string]string{"error": "audio kosong"})
				return
			}
			for i := range p.Scenes {
				if p.Scenes[i].ID == parts[2] {
					name, err := s.Store.SaveAsset(data, ".wav")
					if err != nil {
						writeJSON(w, 500, map[string]string{"error": err.Error()})
						return
					}
					p.Scenes[i].AudioAsset = name
					p.Scenes[i].AudioHash = "bridge:" + Hash(string(data))
					p.Scenes[i].DurationSec = audioDurationSec(s.Store.AssetPath(name), data)
					p.Scenes[i].Status = "voiced"
					s.Exec.log(p, p.Scenes[i].ID, "voice", "generated", "bridge eksternal")
					_ = s.Store.SaveProject(p)
					writeJSON(w, 200, p.Scenes[i])
					return
				}
			}
			writeJSON(w, 404, map[string]string{"error": "scene tidak ada"})
			return
		}
		if len(parts) < 3 {
			writeJSON(w, 400, map[string]string{"error": "scene id"})
			return
		}
		for _, sc := range p.Scenes {
			if sc.ID == parts[2] && sc.AudioAsset != "" {
				http.ServeFile(w, r, s.Store.AssetPath(sc.AudioAsset))
				return
			}
		}
		writeJSON(w, 404, map[string]string{"error": "audio tidak ada"})
	case "bgm":
		switch r.Method {
		case http.MethodPost:
			data, err := io.ReadAll(io.LimitReader(r.Body, 64<<20))
			if err != nil || len(data) == 0 {
				writeJSON(w, 400, map[string]string{"error": "audio BGM kosong"})
				return
			}
			ext := detectAudioExt(data, r.Header.Get("Content-Type"), r.URL.Query().Get("ext"))
			name, err := s.Store.SaveAsset(data, ext)
			if err != nil {
				writeJSON(w, 500, map[string]string{"error": err.Error()})
				return
			}
			p.Settings.BGMAsset = name
			if p.Settings.BGMVolume <= 0 {
				p.Settings.BGMVolume = defaultBGMVolume
			}
			s.Exec.log(p, "", "audio_mix", "info", "BGM diunggah: "+name)
			_ = s.Store.SaveProject(p)
			writeJSON(w, 200, p.Settings)
		case http.MethodDelete:
			p.Settings.BGMAsset = ""
			_ = s.Store.SaveProject(p)
			writeJSON(w, 200, p.Settings)
		case http.MethodGet:
			if p.Settings.BGMAsset == "" {
				writeJSON(w, 404, map[string]string{"error": "BGM tidak ada"})
				return
			}
			http.ServeFile(w, r, s.Store.AssetPath(p.Settings.BGMAsset))
		default:
			writeJSON(w, 405, map[string]string{"error": "method"})
		}
	case "sfx":
		if len(parts) < 3 {
			writeJSON(w, 400, map[string]string{"error": "scene id"})
			return
		}
		idx := -1
		for i := range p.Scenes {
			if p.Scenes[i].ID == parts[2] {
				idx = i
				break
			}
		}
		if idx < 0 {
			writeJSON(w, 404, map[string]string{"error": "scene tidak ada"})
			return
		}
		switch r.Method {
		case http.MethodPost:
			data, err := io.ReadAll(io.LimitReader(r.Body, 16<<20))
			if err != nil || len(data) == 0 {
				writeJSON(w, 400, map[string]string{"error": "audio SFX kosong"})
				return
			}
			ext := detectAudioExt(data, r.Header.Get("Content-Type"), r.URL.Query().Get("ext"))
			name, err := s.Store.SaveAsset(data, ext)
			if err != nil {
				writeJSON(w, 500, map[string]string{"error": err.Error()})
				return
			}
			p.Scenes[idx].SFXAsset = name
			_ = s.Store.SaveProject(p)
			writeJSON(w, 200, p.Scenes[idx])
		case http.MethodDelete:
			p.Scenes[idx].SFXAsset = ""
			_ = s.Store.SaveProject(p)
			writeJSON(w, 200, p.Scenes[idx])
		case http.MethodGet:
			if p.Scenes[idx].SFXAsset == "" {
				writeJSON(w, 404, map[string]string{"error": "SFX tidak ada"})
				return
			}
			http.ServeFile(w, r, s.Store.AssetPath(p.Scenes[idx].SFXAsset))
		default:
			writeJSON(w, 405, map[string]string{"error": "method"})
		}
	default:
		writeJSON(w, 404, map[string]string{"error": "route"})
	}
}

var _ = os.Getenv
var _ = filepath.Join

const uiHTML = `<!doctype html><html lang="id"><head><meta charset="utf-8">
<meta name="viewport" content="width=device-width,initial-scale=1">
<title>ShortFlow Fase 0</title>
<style>body{font-family:system-ui;background:#0d1117;color:#e6edf3;max-width:760px;margin:24px auto;padding:0 16px}
textarea,input{width:100%;background:#161b22;color:#e6edf3;border:1px solid #30363d;border-radius:8px;padding:10px;margin:6px 0}
button{background:#f59e0b;border:0;border-radius:8px;padding:12px 20px;font-weight:700;cursor:pointer}
pre{background:#161b22;padding:12px;border-radius:8px;overflow:auto;white-space:pre-wrap}
video{width:100%;max-height:70vh;background:#000;border-radius:12px}</style></head>
<body><h1>⚡ ShortFlow <small>Fase 0</small></h1>
<p>Topik → naskah sarcastic → intonasi per scene → suara → render.
Tanpa GEMINI_API_KEY, isi naskah manual satu scene per baris.</p>
<input id="topic" placeholder="Topik, mis. HP layar retak jadi server">
<textarea id="script" rows="8" placeholder="Naskah manual (opsional bila ada API key), satu scene per baris"></textarea>
<button onclick="go()">Buat + Render</button>
<p id="status"></p><video id="vid" controls hidden></video><pre id="log"></pre>
<script>
async function go(){
 const topic=document.getElementById('topic').value;
 const lines=document.getElementById('script').value.split('\n').filter(x=>x.trim());
 const scenes=lines.map(text=>({text,emotion:{label:'mocking',tempo:'fast',pauseAfterMs:250}}));
 const st=document.getElementById('status'); st.textContent='Membuat project…';
 let r=await fetch('/api/projects',{method:'POST',headers:{'Content-Type':'application/json'},
   body:JSON.stringify({topic,scenes})});
 let p=await r.json(); if(!r.ok){st.textContent=p.error;return}
 st.textContent='Render…';
 r=await fetch('/api/projects/'+p.id+'/run',{method:'POST'}); p=await r.json();
 if(!r.ok){st.textContent=p.error;return}
 st.textContent='Selesai. QC: '+p.qc;
 const v=document.getElementById('vid'); v.src='/api/projects/'+p.id+'/video'; v.hidden=false;
 document.getElementById('log').textContent=p.logs.map(l=>l.step+' '+l.sceneId+' '+l.result+' '+l.detail).join('\n');
}
</script></body></html>`

func (s *Server) ui(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write([]byte(uiHTML))
}

//go:embed all:webdist
var webdist embed.FS

func (s *Server) canvasFiles() http.Handler {
	sub, _ := fs.Sub(webdist, "webdist")
	return http.FileServer(http.FS(sub))
}

func (s *Server) templates(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, Templates())
}

func (s *Server) packs(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, Packs())
}
