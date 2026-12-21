package app

import "fmt"

// Graph is the Fase 1 node canvas document. Nodes are typed stages;
// edges define execution order. The executor runs stages in
// topological order and skips stages absent from the graph.
type Node struct {
	ID    string  `json:"id"`
	Type  string  `json:"type"` // topic|script|scenes|intonation|voice|visual|caption|gate|render|qc|export
	Label string  `json:"label"`
	X     float64 `json:"x"`
	Y     float64 `json:"y"`
}

type Edge struct {
	From string `json:"from"`
	To   string `json:"to"`
}

type Graph struct {
	Nodes []Node `json:"nodes"`
	Edges []Edge `json:"edges"`
}

var NodeTypes = map[string]bool{
	"topic": true, "script": true, "scenes": true, "intonation": true,
	"voice": true, "visual": true, "caption": true, "gate": true,
	"render": true, "qc": true, "export": true,
}

func (g *Graph) Validate() error {
	seen := map[string]bool{}
	for _, n := range g.Nodes {
		if n.ID == "" || seen[n.ID] {
			return fmt.Errorf("node id kosong/duplikat: %q", n.ID)
		}
		if !NodeTypes[n.Type] {
			return fmt.Errorf("tipe node tidak dikenal: %q", n.Type)
		}
		seen[n.ID] = true
	}
	for _, e := range g.Edges {
		if !seen[e.From] || !seen[e.To] {
			return fmt.Errorf("edge ke node tidak ada: %s->%s", e.From, e.To)
		}
	}
	_, err := g.Topo()
	return err
}

// Topo returns node types in execution order; error on cycle.
func (g *Graph) Topo() ([]Node, error) {
	indeg := map[string]int{}
	byID := map[string]Node{}
	adj := map[string][]string{}
	for _, n := range g.Nodes {
		byID[n.ID] = n
		indeg[n.ID] = 0
	}
	for _, e := range g.Edges {
		adj[e.From] = append(adj[e.From], e.To)
		indeg[e.To]++
	}
	var queue []string
	for _, n := range g.Nodes {
		if indeg[n.ID] == 0 {
			queue = append(queue, n.ID)
		}
	}
	var out []Node
	for len(queue) > 0 {
		id := queue[0]
		queue = queue[1:]
		out = append(out, byID[id])
		for _, nx := range adj[id] {
			indeg[nx]--
			if indeg[nx] == 0 {
				queue = append(queue, nx)
			}
		}
	}
	if len(out) != len(g.Nodes) {
		return nil, fmt.Errorf("graph punya siklus")
	}
	return out, nil
}

func (g *Graph) Has(typ string) bool {
	for _, n := range g.Nodes {
		if n.Type == typ {
			return true
		}
	}
	return false
}

// DefaultGraph is the Fase 0 pipeline as a graph (template bawaan).
func DefaultGraph() *Graph {
	types := []string{"topic", "script", "scenes", "intonation", "voice", "gate", "visual", "caption", "render", "qc", "export"}
	labels := map[string]string{
		"topic": "Topik", "script": "Naskah sarcastic", "scenes": "Pecah scene",
		"intonation": "Intonasi", "voice": "Suara", "gate": "Gate persetujuan",
		"visual": "Visual", "caption": "Caption", "render": "Render",
		"qc": "QC", "export": "Export MP4",
	}
	g := &Graph{}
	for i, t := range types {
		g.Nodes = append(g.Nodes, Node{
			ID: "n_" + t, Type: t, Label: labels[t],
			X: float64(40 + (i%4)*230), Y: float64(40 + (i/4)*150),
		})
		if i > 0 {
			g.Edges = append(g.Edges, Edge{From: "n_" + types[i-1], To: "n_" + t})
		}
	}
	return g
}
