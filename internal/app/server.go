package app

import (
	"encoding/json"
	"fmt"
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
	mux.HandleFunc("/api/projects", s.projects)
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
		for _, sc := range p.Scenes {
			if sc.ID == parts[2] && sc.AudioAsset != "" {
				http.ServeFile(w, r, s.Store.AssetPath(sc.AudioAsset))
				return
			}
		}
		writeJSON(w, 404, map[string]string{"error": "audio tidak ada"})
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
