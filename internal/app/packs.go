package app

// Modular packs: style (tema), character (tokoh), renderer (mesin).
// Project settings pick one of each; swapping a pack never touches
// script, scenes, or audio.
type Pack struct {
	ID       string `json:"id"`
	Kind     string `json:"kind"` // style|character|renderer
	Name     string `json:"name"`
	Desc     string `json:"desc"`
	Renderer string `json:"renderer,omitempty"` // renderer that can draw it today
	Ready    bool   `json:"ready"`
}

type Settings struct {
	StylePack     string  `json:"stylePack,omitempty"`
	CharacterPack string  `json:"characterPack,omitempty"`
	Renderer      string  `json:"renderer,omitempty"`
	BGMAsset      string  `json:"bgmAsset,omitempty"`
	BGMVolume     float64 `json:"bgmVolume,omitempty"`
	DuckEnabled   *bool   `json:"duckEnabled,omitempty"`
	DuckRatio     float64 `json:"duckRatio,omitempty"`
	SFXVolume     float64 `json:"sfxVolume,omitempty"`
}

func DefaultSettings() Settings {
	return Settings{StylePack: "vox_style_explainer", CharacterPack: "hoodie-2.5d", Renderer: "render2d"}
}

func Packs() []Pack {
	styles := []struct{ id, name string }{
		{"3d-map-explainer", "3D Map Explainer"},
		{"all_answers_science", "All Answers Science"},
		{"cgp-grey-style", "CGP Grey Style"},
		{"engineered_within_3d", "Engineered Within 3D"},
		{"fern_3d_documentary", "Fern 3D Documentary"},
		{"minutephysics_explainer", "MinutePhysics Explainer"},
		{"paint_explainer", "Paint Explainer"},
		{"rick_clips_3d_explainer", "Rick Clips 3D"},
		{"roblox_style_3d", "Roblox Style 3D"},
		{"vox_style_explainer", "Vox Style Explainer"},
		{"zackd_films_explainer", "Zack D Films"},
		{"zelva_parallax_story", "Zelva Parallax Story"},
		{"in-this-town", "In This Town (Roblox viral)"},
	}
	var out []Pack
	for _, s := range styles {
		ready := s.id == "vox_style_explainer" || s.id == "roblox_style_3d" ||
			s.id == "paint_explainer" || s.id == "minutephysics_explainer" || s.id == "in-this-town"
		r := "render2d"
		if s.id == "roblox_style_3d" {
			r = "render2d (blocky) / threejs nanti"
		}
		out = append(out, Pack{ID: s.id, Kind: "style", Name: s.name,
			Desc:     "Style pack dari katalog ZIP Viral Shorts Toolkit",
			Renderer: r, Ready: ready})
	}
	out = append(out,
		Pack{ID: "hoodie-2.5d", Kind: "character", Name: "Hoodie 2.5D",
			Desc: "Karakter berakting mengikuti emosi scene", Renderer: "render2d", Ready: true},
		Pack{ID: "roblox-blocky", Kind: "character", Name: "Roblox Blocky",
			Desc: "Tokoh kotak-kotak gaya Roblox", Renderer: "render2d", Ready: true},
		Pack{ID: "stickman", Kind: "character", Name: "Stickman",
			Desc: "Tokoh garis, lip-sync envelope", Renderer: "render2d", Ready: false},
		Pack{ID: "none", Kind: "character", Name: "Tanpa tokoh",
			Desc: "Editorial murni, grafik dan teks", Renderer: "render2d", Ready: true},
		Pack{ID: "render2d", Kind: "renderer", Name: "Render2D (Pillow)",
			Desc: "Python + Pillow + FFmpeg, ringan tanpa GPU", Ready: true},
		Pack{ID: "threejs", Kind: "renderer", Name: "Three.js WebGL",
			Desc: "3D beneran di browser headless (roblox/fern/map)", Ready: true},
		Pack{ID: "remotion", Kind: "renderer", Name: "Remotion",
			Desc: "React video vertikal 1080x1920, template Editorial Motion", Ready: true},
		Pack{ID: "blender", Kind: "renderer", Name: "Blender",
			Desc: "Render 3D penuh lewat subprocess", Ready: false},
	)
	return out
}

func ValidPack(kind, id string) bool {
	for _, p := range Packs() {
		if p.Kind == kind && p.ID == id {
			return true
		}
	}
	return false
}
