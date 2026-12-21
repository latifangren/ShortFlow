package app

import "testing"

func TestVoiceCachePerScene(t *testing.T) {
	store, err := NewStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	ex := &Executor{Store: store, Gemini: &Gemini{}}
	p := &Project{ID: "test", Topic: "x"}
	sc := Scene{ID: "sc_01", Text: "Halo dunia", Emotion: Emotion{Label: "mocking", Tempo: "fast"}}
	if err := ex.VoiceScene(p, &sc); err != nil {
		t.Fatal(err)
	}
	if sc.Status != "voiced" || sc.DurationSec <= 0 {
		t.Fatalf("status=%s dur=%f", sc.Status, sc.DurationSec)
	}
	if err := ex.VoiceScene(p, &sc); err != nil {
		t.Fatal(err)
	}
	if sc.Status != "cached" {
		t.Fatalf("run kedua harus cached, dapat %s", sc.Status)
	}
	sc.Text = "Halo dunia yang lain"
	if err := ex.VoiceScene(p, &sc); err != nil {
		t.Fatal(err)
	}
	if sc.Status != "voiced" {
		t.Fatalf("teks berubah harus generate ulang, dapat %s", sc.Status)
	}
}

func TestAssetDedupe(t *testing.T) {
	store, _ := NewStore(t.TempDir())
	a, _ := store.SaveAsset([]byte("sama"), ".wav")
	b, _ := store.SaveAsset([]byte("sama"), ".wav")
	if a != b {
		t.Fatalf("aset identik harus satu nama: %s vs %s", a, b)
	}
}

func TestGraphTopoAndCycle(t *testing.T) {
	g := DefaultGraph()
	order, err := g.Topo()
	if err != nil || len(order) != len(g.Nodes) || order[0].Type != "topic" {
		t.Fatalf("topo: %v %v", order, err)
	}
	g.Edges = append(g.Edges, Edge{From: "n_export", To: "n_topic"})
	if err := g.Validate(); err == nil {
		t.Fatal("siklus harus ditolak")
	}
}
