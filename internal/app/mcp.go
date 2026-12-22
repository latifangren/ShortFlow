package app

import (
	"bufio"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"time"
)

// Minimal MCP server over stdio (JSON-RPC 2.0), so AI agents can
// drive ShortFlow like a Blender plugin: create projects, pick
// packs, supply voice, approve gates, render, fetch results.
type MCP struct {
	Store *Store
	Exec  *Executor
}

type rpcReq struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

func (m *MCP) Serve(in io.Reader, out io.Writer) error {
	sc := bufio.NewScanner(in)
	sc.Buffer(make([]byte, 1<<20), 64<<20)
	enc := json.NewEncoder(out)
	for sc.Scan() {
		var req rpcReq
		if err := json.Unmarshal(sc.Bytes(), &req); err != nil {
			continue
		}
		if len(req.ID) == 0 { // notification
			continue
		}
		result, err := m.handle(req)
		resp := map[string]any{"jsonrpc": "2.0", "id": json.RawMessage(req.ID)}
		if err != nil {
			resp["error"] = map[string]any{"code": -32000, "message": err.Error()}
		} else {
			resp["result"] = result
		}
		if err := enc.Encode(resp); err != nil {
			return err
		}
	}
	return sc.Err()
}

func tool(name, desc string, props map[string]any, required ...string) map[string]any {
	return map[string]any{
		"name": name, "description": desc,
		"inputSchema": map[string]any{
			"type": "object", "properties": props, "required": required,
		},
	}
}

func strProp(desc string) map[string]any {
	return map[string]any{"type": "string", "description": desc}
}

func (m *MCP) tools() []map[string]any {
	pid := map[string]any{"projectId": strProp("id project")}
	return []map[string]any{
		tool("list_packs", "Daftar style/character/renderer pack modular", map[string]any{}),
		tool("list_templates", "Daftar template graph 06/07/08", map[string]any{}),
		tool("list_projects", "Daftar project", map[string]any{}),
		tool("get_project", "Detail project termasuk scene, settings, log", pid, "projectId"),
		tool("create_project", "Buat project dari topik + scene + settings pack",
			map[string]any{
				"topic": strProp("topik video"),
				"scenes": map[string]any{"type": "array", "items": map[string]any{
					"type": "object",
					"properties": map[string]any{
						"text":         strProp("teks scene"),
						"emotion":      strProp("mocking|challenging|excited|warning|dismissive|serious"),
						"visualPrompt": strProp("prompt gambar scene (opsional)"),
					}, "required": []string{"text"}}},
				"stylePack":     strProp("id style pack"),
				"characterPack": strProp("hoodie-2.5d|roblox-blocky|none"),
				"renderer":      strProp("render2d|remotion"),
			}, "topic", "scenes"),
		tool("set_settings", "Ganti style/character/renderer pack project",
			map[string]any{"projectId": strProp("id"), "stylePack": strProp("id"),
				"characterPack": strProp("id"), "renderer": strProp("id")}, "projectId"),
		tool("apply_template", "Terapkan template graph ke project",
			map[string]any{"projectId": strProp("id"), "templateId": strProp("06-editorial|07-lowpoly|08-hp-cloud")},
			"projectId", "templateId"),
		tool("approve_gate", "Setujui gate persetujuan manusia", pid, "projectId"),
		tool("upload_voice", "Suplai audio WAV base64 untuk satu scene (bridge mode)",
			map[string]any{"projectId": strProp("id"), "sceneId": strProp("sc_01"),
				"wavBase64": strProp("isi WAV ter-encode base64")},
			"projectId", "sceneId", "wavBase64"),
		tool("upload_image", "Suplai gambar PNG/JPEG base64 untuk satu scene (bridge mode)",
			map[string]any{"projectId": strProp("id"), "sceneId": strProp("sc_01"),
				"imageBase64": strProp("isi gambar ter-encode base64")},
			"projectId", "sceneId", "imageBase64"),
		tool("set_words", "Isi timestamp per kata satu scene (highlight caption mengikuti pengucapan)",
			map[string]any{"projectId": strProp("id"), "sceneId": strProp("sc_01"),
				"words": map[string]any{"type": "array", "items": map[string]any{
					"type": "object",
					"properties": map[string]any{
						"word":  strProp("kata"),
						"start": map[string]any{"type": "number"},
						"end":   map[string]any{"type": "number"},
					}, "required": []string{"word", "start", "end"}}}},
			"projectId", "sceneId", "words"),
		tool("score_hook", "Skor hook transparan naskah project sebelum render", pid, "projectId"),
		tool("upload_bgm", "Unggah musik latar (BGM) base64 untuk project; otomatis di-duck saat vokal aktif",
			map[string]any{
				"projectId":   strProp("id project"),
				"audioBase64": strProp("isi file audio WAV/MP3/M4A/OGG ter-encode base64"),
				"ext":         strProp("ekstensi opsional: wav|mp3|m4a|ogg"),
				"bgmVolume":   map[string]any{"type": "number", "description": "0..1 (default 0.25)"},
				"duckEnabled": map[string]any{"type": "boolean", "description": "auto-duck saat vokal aktif (default true)"},
			}, "projectId", "audioBase64"),
		tool("upload_sfx", "Unggah efek suara (SFX) base64 yang diputar di awal satu scene",
			map[string]any{
				"projectId":   strProp("id project"),
				"sceneId":     strProp("sc_01"),
				"audioBase64": strProp("isi file audio WAV/MP3/M4A/OGG ter-encode base64"),
				"ext":         strProp("ekstensi opsional: wav|mp3|m4a|ogg"),
			}, "projectId", "sceneId", "audioBase64"),
		tool("set_audio_mix", "Atur volume BGM/SFX dan auto-ducking project",
			map[string]any{
				"projectId":   strProp("id project"),
				"bgmVolume":   map[string]any{"type": "number", "description": "0..1"},
				"sfxVolume":   map[string]any{"type": "number", "description": "0..1"},
				"duckEnabled": map[string]any{"type": "boolean"},
				"duckRatio":   map[string]any{"type": "number", "description": "rasio kompresi sidechain 1..20 (default 8)"},
				"clearBgm":    map[string]any{"type": "boolean"},
			}, "projectId"),
		tool("run_project", "Render + QC project (gate harus disetujui bila ada)", pid, "projectId"),
	}
}

func (m *MCP) handle(req rpcReq) (any, error) {
	switch req.Method {
	case "initialize":
		return map[string]any{
			"protocolVersion": "2024-11-05",
			"capabilities":    map[string]any{"tools": map[string]any{}},
			"serverInfo":      map[string]any{"name": "shortflow", "version": "0.1.0"},
		}, nil
	case "tools/list":
		return map[string]any{"tools": m.tools()}, nil
	case "tools/call":
		var p struct {
			Name      string          `json:"name"`
			Arguments json.RawMessage `json:"arguments"`
		}
		if err := json.Unmarshal(req.Params, &p); err != nil {
			return nil, err
		}
		text, err := m.call(p.Name, p.Arguments)
		if err != nil {
			return map[string]any{"isError": true,
				"content": []map[string]any{{"type": "text", "text": err.Error()}}}, nil
		}
		return map[string]any{
			"content": []map[string]any{{"type": "text", "text": text}}}, nil
	}
	return nil, fmt.Errorf("method tidak dikenal: %s", req.Method)
}

func (m *MCP) project(id string) (*Project, error) {
	if id == "" {
		return nil, fmt.Errorf("projectId kosong")
	}
	return m.Store.LoadProject(id)
}

func (m *MCP) call(name string, raw json.RawMessage) (string, error) {
	var a map[string]any
	_ = json.Unmarshal(raw, &a)
	get := func(k string) string { s, _ := a[k].(string); return s }
	out := func(v any) (string, error) { b, err := json.Marshal(v); return string(b), err }

	switch name {
	case "list_packs":
		return out(Packs())
	case "list_templates":
		return out(Templates())
	case "list_projects":
		ps, err := m.Store.ListProjects()
		if err != nil {
			return "", err
		}
		return out(ps)
	case "get_project":
		p, err := m.project(get("projectId"))
		if err != nil {
			return "", err
		}
		return out(p)
	case "create_project":
		var in struct {
			Topic         string `json:"topic"`
			StylePack     string `json:"stylePack"`
			CharacterPack string `json:"characterPack"`
			Renderer      string `json:"renderer"`
			Scenes        []struct {
				Text         string `json:"text"`
				Emotion      string `json:"emotion"`
				VisualPrompt string `json:"visualPrompt"`
			} `json:"scenes"`
		}
		if err := json.Unmarshal(raw, &in); err != nil {
			return "", err
		}
		p := &Project{
			ID: fmt.Sprintf("p%d", time.Now().UnixNano()), Topic: in.Topic,
			Template: "mcp", Graph: DefaultGraph(), Settings: DefaultSettings(),
			CreatedAt: time.Now(), UpdatedAt: time.Now(),
		}
		if in.StylePack != "" {
			p.Settings.StylePack = in.StylePack
		}
		if in.CharacterPack != "" {
			p.Settings.CharacterPack = in.CharacterPack
		}
		if in.Renderer != "" {
			p.Settings.Renderer = in.Renderer
		}
		for i, s := range in.Scenes {
			emo := s.Emotion
			if emo == "" {
				emo = "mocking"
			}
			p.Scenes = append(p.Scenes, Scene{
				ID: fmt.Sprintf("sc_%02d", i+1), Index: i, Text: s.Text,
				Emotion:      Emotion{Label: emo, Tempo: "fast", PauseAfterMs: 220},
				VisualPrompt: s.VisualPrompt,
				Status:       "idle",
			})
		}
		if err := m.Store.SaveProject(p); err != nil {
			return "", err
		}
		return out(p)
	case "set_settings":
		p, err := m.project(get("projectId"))
		if err != nil {
			return "", err
		}
		if v := get("stylePack"); v != "" {
			if !ValidPack("style", v) {
				return "", fmt.Errorf("style pack tidak dikenal: %s", v)
			}
			p.Settings.StylePack = v
		}
		if v := get("characterPack"); v != "" {
			if !ValidPack("character", v) {
				return "", fmt.Errorf("character pack tidak dikenal: %s", v)
			}
			p.Settings.CharacterPack = v
		}
		if v := get("renderer"); v != "" {
			if !ValidPack("renderer", v) {
				return "", fmt.Errorf("renderer tidak dikenal: %s", v)
			}
			p.Settings.Renderer = v
		}
		if err := m.Store.SaveProject(p); err != nil {
			return "", err
		}
		return out(p.Settings)
	case "apply_template":
		p, err := m.project(get("projectId"))
		if err != nil {
			return "", err
		}
		for _, t := range Templates() {
			if t.ID == get("templateId") {
				p.Graph, p.Template, p.GateOK = t.Graph, t.ID, false
				if err := m.Store.SaveProject(p); err != nil {
					return "", err
				}
				return out(t.Graph)
			}
		}
		return "", fmt.Errorf("template tidak ada")
	case "approve_gate":
		p, err := m.project(get("projectId"))
		if err != nil {
			return "", err
		}
		p.GateOK = true
		if err := m.Store.SaveProject(p); err != nil {
			return "", err
		}
		return out(map[string]bool{"gateOk": true})
	case "upload_voice":
		p, err := m.project(get("projectId"))
		if err != nil {
			return "", err
		}
		data, err := base64.StdEncoding.DecodeString(get("wavBase64"))
		if err != nil {
			return "", err
		}
		for i := range p.Scenes {
			if p.Scenes[i].ID == get("sceneId") {
				asset, err := m.Store.SaveAsset(data, ".wav")
				if err != nil {
					return "", err
				}
				p.Scenes[i].AudioAsset = asset
				p.Scenes[i].AudioHash = "bridge:" + Hash(string(data))
				p.Scenes[i].DurationSec = audioDurationSec(m.Store.AssetPath(asset), data)
				p.Scenes[i].Status = "voiced"
				if err := m.Store.SaveProject(p); err != nil {
					return "", err
				}
				return out(p.Scenes[i])
			}
		}
		return "", fmt.Errorf("scene tidak ada")
	case "upload_image":
		p, err := m.project(get("projectId"))
		if err != nil {
			return "", err
		}
		data, err := base64.StdEncoding.DecodeString(get("imageBase64"))
		if err != nil {
			return "", err
		}
		ext := ".png"
		if len(data) > 2 && data[0] == 0xFF && data[1] == 0xD8 {
			ext = ".jpg"
		} else if len(data) < 8 || string(data[1:4]) != "PNG" {
			return "", fmt.Errorf("gambar harus PNG atau JPEG")
		}
		for i := range p.Scenes {
			if p.Scenes[i].ID == get("sceneId") {
				asset, err := m.Store.SaveAsset(data, ext)
				if err != nil {
					return "", err
				}
				p.Scenes[i].ImageAsset = asset
				p.Scenes[i].ImageHash = "bridge:" + Hash(string(data))
				if err := m.Store.SaveProject(p); err != nil {
					return "", err
				}
				return out(p.Scenes[i])
			}
		}
		return "", fmt.Errorf("scene tidak ada")
	case "set_words":
		p, err := m.project(get("projectId"))
		if err != nil {
			return "", err
		}
		raw, _ := json.Marshal(a["words"])
		var words []WordTiming
		if err := json.Unmarshal(raw, &words); err != nil {
			return "", err
		}
		for i := range p.Scenes {
			if p.Scenes[i].ID == get("sceneId") {
				p.Scenes[i].Words = SanitizeWords(words, p.Scenes[i].DurationSec)
				if err := m.Store.SaveProject(p); err != nil {
					return "", err
				}
				return out(p.Scenes[i])
			}
		}
		return "", fmt.Errorf("scene tidak ada")
	case "score_hook":
		p, err := m.project(get("projectId"))
		if err != nil {
			return "", err
		}
		return out(ScoreHook(p.Scenes))
	case "upload_bgm":
		p, err := m.project(get("projectId"))
		if err != nil {
			return "", err
		}
		data, err := base64.StdEncoding.DecodeString(get("audioBase64"))
		if err != nil || len(data) == 0 {
			return "", fmt.Errorf("audioBase64 tidak valid")
		}
		ext := detectAudioExt(data, "", get("ext"))
		asset, err := m.Store.SaveAsset(data, ext)
		if err != nil {
			return "", err
		}
		p.Settings.BGMAsset = asset
		if v, ok := a["bgmVolume"].(float64); ok {
			if v < 0 {
				v = 0
			} else if v > 1 {
				v = 1
			}
			p.Settings.BGMVolume = v
		} else if p.Settings.BGMVolume <= 0 {
			p.Settings.BGMVolume = defaultBGMVolume
		}
		if d, ok := a["duckEnabled"].(bool); ok {
			p.Settings.DuckEnabled = &d
		}
		if err := m.Store.SaveProject(p); err != nil {
			return "", err
		}
		return out(p.Settings)
	case "upload_sfx":
		p, err := m.project(get("projectId"))
		if err != nil {
			return "", err
		}
		data, err := base64.StdEncoding.DecodeString(get("audioBase64"))
		if err != nil || len(data) == 0 {
			return "", fmt.Errorf("audioBase64 tidak valid")
		}
		ext := detectAudioExt(data, "", get("ext"))
		for i := range p.Scenes {
			if p.Scenes[i].ID == get("sceneId") {
				asset, err := m.Store.SaveAsset(data, ext)
				if err != nil {
					return "", err
				}
				p.Scenes[i].SFXAsset = asset
				if err := m.Store.SaveProject(p); err != nil {
					return "", err
				}
				return out(p.Scenes[i])
			}
		}
		return "", fmt.Errorf("scene tidak ada")
	case "set_audio_mix":
		p, err := m.project(get("projectId"))
		if err != nil {
			return "", err
		}
		if v, ok := a["bgmVolume"].(float64); ok {
			if v < 0 {
				v = 0
			} else if v > 1 {
				v = 1
			}
			p.Settings.BGMVolume = v
		}
		if v, ok := a["sfxVolume"].(float64); ok {
			if v < 0 {
				v = 0
			} else if v > 1 {
				v = 1
			}
			p.Settings.SFXVolume = v
		}
		if d, ok := a["duckEnabled"].(bool); ok {
			p.Settings.DuckEnabled = &d
		}
		if r, ok := a["duckRatio"].(float64); ok {
			if r < 1 {
				r = 1
			} else if r > 20 {
				r = 20
			}
			p.Settings.DuckRatio = r
		}
		if c, ok := a["clearBgm"].(bool); ok && c {
			p.Settings.BGMAsset = ""
		}
		if err := m.Store.SaveProject(p); err != nil {
			return "", err
		}
		return out(p.Settings)
	case "run_project":
		p, err := m.project(get("projectId"))
		if err != nil {
			return "", err
		}
		if err := m.Exec.Run(p); err != nil {
			return "", err
		}
		return out(map[string]any{"videoPath": p.VideoPath, "qc": p.QC})
	}
	return "", fmt.Errorf("tool tidak dikenal: %s", name)
}
