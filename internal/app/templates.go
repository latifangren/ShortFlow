package app

// Template is a ready-made graph from the rea-video-template
// collection. Applying one replaces the project graph; scenes and
// audio stay untouched.
type Template struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Desc  string `json:"desc"`
	Graph *Graph `json:"graph"`
}

func chain(stages [][2]string) *Graph {
	g := &Graph{}
	for i, s := range stages {
		g.Nodes = append(g.Nodes, Node{
			ID: "n_" + s[0], Type: s[0], Label: s[1],
			X: float64(40 + (i%4)*230), Y: float64(40 + (i/4)*150),
		})
		if i > 0 {
			g.Edges = append(g.Edges, Edge{From: "n_" + stages[i-1][0], To: "n_" + s[0]})
		}
	}
	return g
}

func Templates() []Template {
	return []Template{
		{
			ID: "06-editorial", Name: "06 Editorial Explainer",
			Desc: "Gaya Vox: hook angka, grafik animasi, highlighter, vonis di akhir.",
			Graph: chain([][2]string{
				{"topic", "Topik + angka hook"}, {"script", "Naskah sarcastic"},
				{"scenes", "Pecah scene"}, {"intonation", "Intonasi"},
				{"voice", "Suara"}, {"gate", "Gate persetujuan"},
				{"visual", "Grafik editorial"}, {"caption", "Caption kinetik"},
				{"render", "Render"}, {"qc", "QC"}, {"export", "Export MP4"},
			}),
		},
		{
			ID: "07-lowpoly", Name: "07 3D Low-Poly Sketch",
			Desc: "Karakter persisten + panel UI, eskalasi angka, punchline loop.",
			Graph: chain([][2]string{
				{"topic", "Topik + eskalasi"}, {"script", "Dialog sarcastic"},
				{"scenes", "Beat per punchline"}, {"intonation", "Intonasi per tokoh"},
				{"voice", "Suara multi-tokoh"}, {"gate", "Gate persetujuan"},
				{"visual", "Karakter 2.5D + UI"}, {"caption", "Caption 1-3 kata"},
				{"render", "Render"}, {"qc", "QC"}, {"export", "Export MP4"},
			}),
		},
		{
			ID: "08-hp-cloud", Name: "08 HP Bekas Cloud",
			Desc: "Hook rugi bandar, janji 3 langkah, pilihan biner, CTA komentar.",
			Graph: chain([][2]string{
				{"topic", "Topik + hook rugi"}, {"script", "Naskah 3 langkah"},
				{"scenes", "Scene per langkah"}, {"intonation", "Intonasi"},
				{"voice", "Suara"}, {"gate", "Gate persetujuan"},
				{"visual", "Kartu langkah + avatar"}, {"caption", "Headline per scene"},
				{"render", "Render"}, {"qc", "QC"}, {"export", "Export MP4"},
			}),
		},
	}
}
