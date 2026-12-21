package app

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"math"
	"sync"
	"testing"
)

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

func makeTestWAV(sampleRate uint32, channels, bitsPerSample uint16, seconds float64, withJunk bool) []byte {
	bytesPerSample := uint32(bitsPerSample / 8)
	frameSize := uint32(channels) * bytesPerSample
	numFrames := uint32(math.Round(seconds * float64(sampleRate)))
	dataSize := numFrames * frameSize
	byteRate := sampleRate * frameSize

	var body bytes.Buffer
	body.WriteString("WAVE")

	if withJunk {
		body.WriteString("JUNK")
		_ = binary.Write(&body, binary.LittleEndian, uint32(10))
		body.Write(make([]byte, 10))
	}

	body.WriteString("fmt ")
	_ = binary.Write(&body, binary.LittleEndian, uint32(16))
	_ = binary.Write(&body, binary.LittleEndian, uint16(1)) // PCM
	_ = binary.Write(&body, binary.LittleEndian, channels)
	_ = binary.Write(&body, binary.LittleEndian, sampleRate)
	_ = binary.Write(&body, binary.LittleEndian, byteRate)
	_ = binary.Write(&body, binary.LittleEndian, uint16(frameSize))
	_ = binary.Write(&body, binary.LittleEndian, bitsPerSample)

	body.WriteString("data")
	_ = binary.Write(&body, binary.LittleEndian, dataSize)
	body.Write(make([]byte, dataSize))

	var out bytes.Buffer
	out.WriteString("RIFF")
	_ = binary.Write(&out, binary.LittleEndian, uint32(body.Len()))
	out.Write(body.Bytes())
	return out.Bytes()
}

func TestAudioDurationSecMultiFormat(t *testing.T) {
	store, err := NewStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name string
		sr   uint32
		ch   uint16
		bits uint16
		sec  float64
		junk bool
	}{
		{"24kHz-mono-16bit", 24000, 1, 16, 1.5, false},
		{"44.1kHz-stereo-16bit", 44100, 2, 16, 1.25, false},
		{"48kHz-mono-16bit-junk-chunk", 48000, 1, 16, 0.75, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			wav := makeTestWAV(tc.sr, tc.ch, tc.bits, tc.sec, tc.junk)
			if got := wavSeconds(wav); math.Abs(got-tc.sec) > 0.01 {
				t.Fatalf("wavSeconds=%f want=%f", got, tc.sec)
			}
			asset, err := store.SaveAsset(wav, ".wav")
			if err != nil {
				t.Fatal(err)
			}
			got := audioDurationSec(store.AssetPath(asset), wav)
			if math.Abs(got-tc.sec) > 0.02 {
				t.Fatalf("audioDurationSec=%f want=%f", got, tc.sec)
			}
		})
	}
}

func TestStoreConcurrentSaveLoad(t *testing.T) {
	store, err := NewStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	errs := make(chan error, 40)
	for g := 0; g < 8; g++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			for i := 0; i < 25; i++ {
				p := &Project{
					ID:    "shared",
					Topic: fmt.Sprintf("worker-%d-iter-%d", id, i),
				}
				if err := store.SaveProject(p); err != nil {
					errs <- err
					return
				}
				if _, err := store.LoadProject("shared"); err != nil {
					errs <- err
					return
				}
			}
		}(g)
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatalf("concurrent store error: %v", err)
	}
}

func TestRemotionPackReady(t *testing.T) {
	found := false
	for _, pk := range Packs() {
		if pk.Kind == "renderer" && pk.ID == "remotion" {
			found = true
			if !pk.Ready {
				t.Fatal("remotion renderer pack harus Ready=true")
			}
		}
	}
	if !found {
		t.Fatal("remotion renderer pack tidak ditemukan")
	}
}
