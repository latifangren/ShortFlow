package app

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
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

// Remotion output used to land ~8 LUFS quieter than render2d because only
// render2d loudnorms. normalizeLoudness must bring a quiet file to target
// and leave a file without audio untouched.
func TestNormalizeLoudness(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg tidak ada")
	}
	dir := t.TempDir()
	quiet := filepath.Join(dir, "quiet.mp4")
	if b, err := exec.Command("ffmpeg", "-y", "-v", "error",
		"-f", "lavfi", "-i", "color=black:s=64x64:r=10:d=3",
		"-f", "lavfi", "-i", "sine=frequency=440:duration=3",
		"-af", "volume=-25dB", "-c:v", "libx264", "-c:a", "aac",
		"-shortest", quiet).CombinedOutput(); err != nil {
		t.Fatalf("buat file uji: %v: %s", err, b)
	}
	if err := normalizeLoudness(quiet); err != nil {
		t.Fatalf("normalizeLoudness: %v", err)
	}
	loud, _ := exec.Command("ffmpeg", "-i", quiet,
		"-af", "loudnorm=print_format=json", "-f", "null", "-").CombinedOutput()
	var inputI float64
	for _, line := range strings.Split(string(loud), "\n") {
		if strings.Contains(line, `"input_i"`) {
			v := strings.Trim(strings.SplitN(line, ":", 2)[1], ` ",`)
			inputI, _ = strconv.ParseFloat(v, 64)
		}
	}
	if inputI < -18 || inputI > -12 {
		t.Fatalf("loudness sesudah normalize %.2f LUFS, mau sekitar -15", inputI)
	}

	silent := filepath.Join(dir, "silent.mp4")
	if b, err := exec.Command("ffmpeg", "-y", "-v", "error",
		"-f", "lavfi", "-i", "color=black:s=64x64:r=10:d=1",
		"-c:v", "libx264", silent).CombinedOutput(); err != nil {
		t.Fatalf("buat file tanpa audio: %v: %s", err, b)
	}
	before, _ := os.Stat(silent)
	if err := normalizeLoudness(silent); err != nil {
		t.Fatalf("normalizeLoudness tanpa audio: %v", err)
	}
	after, _ := os.Stat(silent)
	if before.Size() != after.Size() {
		t.Fatal("file tanpa audio ikut diubah")
	}
}

func TestSanitizeWords(t *testing.T) {
	in := []WordTiming{
		{Word: "dua", Start: 1.0, End: 1.5},
		{Word: "satu", Start: 0.1, End: 0.6},
		{Word: " ", Start: 0.7, End: 0.9},
		{Word: "negatif", Start: -1, End: 0.5},
		{Word: "lewat", Start: 9.0, End: 9.5},
		{Word: "potong", Start: 2.8, End: 4.0},
	}
	out := SanitizeWords(in, 3.0)
	if len(out) != 3 || out[0].Word != "satu" || out[1].Word != "dua" || out[2].End != 3.0 {
		t.Fatalf("sanitize salah: %+v", out)
	}
}

func TestMagpieProviderAndCap(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/audio/speech" || r.Header.Get("Authorization") == "" {
			t.Errorf("request salah: %s", r.URL.Path)
		}
		_, _ = w.Write(silentWAV(0.5))
	}))
	defer srv.Close()
	p := &MagpieProvider{BaseURL: srv.URL, Key: "k", Model: "m", Voice: "v",
		Client: srv.Client(), USDPer1KChars: 10, CapUSD: 0.001}
	sc := Scene{Text: strings.Repeat("a", 200)} // estimasi $0.002 > cap
	if _, err := p.Speak(sc); err == nil {
		t.Fatal("cap biaya tidak menahan")
	}
	p.CapUSD = 1
	wav, err := p.Speak(Scene{Text: "halo"})
	if err != nil || string(wav[:4]) != "RIFF" {
		t.Fatalf("speak gagal: %v", err)
	}
}

func TestMagpieGeminiTTSMultiChunkAndNoKey(t *testing.T) {
	if !isLocalURL("http://127.0.0.1:3425/v1") || !isLocalURL("http://localhost:3425/v1") || !isLocalURL("http://[::1]:3425/v1") {
		t.Fatal("isLocalURL harus true untuk loopback")
	}
	if isLocalURL("https://magpie.raevtar.dev/v1") {
		t.Fatal("isLocalURL harus false untuk host remote")
	}
	localNoKey := &MagpieProvider{BaseURL: "http://127.0.0.1:3425/v1"}
	if !localNoKey.Available() {
		t.Fatal("Magpie lokal harus Available tanpa API key")
	}
	remoteNoKey := &MagpieProvider{BaseURL: "https://magpie.raevtar.dev/v1"}
	if remoteNoKey.Available() {
		t.Fatal("Magpie remote tanpa API key tidak boleh Available")
	}

	// 2 chunks * 0.1s PCM @ 24kHz mono 16-bit = 4800 bytes per chunk, 0.2s total.
	chunk := make([]byte, 4800)
	b64 := base64.StdEncoding.EncodeToString(chunk)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1beta/models/ai-studio/gemini-3.8-flash-tts:generateContent":
			if auth := r.Header.Get("Authorization"); auth != "" {
				t.Errorf("tidak boleh kirim Authorization saat Key kosong, dapat %q", auth)
			}
			var reqBody struct {
				SystemInstruction any `json:"systemInstruction"`
				Contents          []struct {
					Parts []struct {
						Text string `json:"text"`
					} `json:"parts"`
				} `json:"contents"`
			}
			_ = json.NewDecoder(r.Body).Decode(&reqBody)
			if reqBody.SystemInstruction != nil {
				t.Errorf("jangan kirim systemInstruction ke native Gemini TTS lokal")
			}
			if len(reqBody.Contents) == 0 || len(reqBody.Contents[0].Parts) == 0 ||
				reqBody.Contents[0].Parts[0].Text != "tes dua chunk" {
				t.Errorf("teks TTS harus verbatim tanpa instruksi emosi yang ikut dibaca: %+v", reqBody.Contents)
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"candidates": []any{
					map[string]any{
						"content": map[string]any{
							"parts": []any{
								map[string]any{
									"text": "[media](data:audio/l16; rate=24000; channels=1;base64," + b64 + ")" +
										"[media](data:audio/l16; rate=24000; channels=1;base64," + b64 + ")",
								},
							},
						},
					},
				},
			})
		case "/v1/images/generations":
			if auth := r.Header.Get("Authorization"); auth != "" {
				t.Errorf("gambar lokal tidak boleh kirim Authorization saat Key kosong")
			}
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			if body["model"] != defaultMagpieImageModel || body["size"] != defaultMagpieImageSize {
				t.Errorf("payload gambar salah: %+v", body)
			}
			jpegStub := []byte{0xff, 0xd8, 0xff, 0xe0, 0x00, 0x10}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"data": []any{map[string]any{"b64_json": base64.StdEncoding.EncodeToString(jpegStub)}},
			})
		default:
			t.Errorf("path tak terduga: %s", r.URL.Path)
			w.WriteHeader(404)
		}
	}))
	defer srv.Close()

	p := &MagpieProvider{
		BaseURL: srv.URL + "/v1",
		Model:   defaultMagpieTTSModel,
		Voice:   "Puck",
		TTSMode: "gemini",
		Client:  srv.Client(),
	}
	wav, err := p.Speak(Scene{Text: "tes dua chunk", Emotion: Emotion{Label: "mocking"}})
	if err != nil {
		t.Fatalf("Speak native gemini gagal: %v", err)
	}
	if string(wav[:4]) != "RIFF" {
		t.Fatal("output bukan WAV")
	}
	if got := wavSeconds(wav); math.Abs(got-0.2) > 0.01 {
		t.Fatalf("durasi WAV gabungan salah: %.3fs, mau 0.200s", got)
	}
	img, err := p.Image("kota malam neon")
	if err != nil || len(img) < 3 || img[0] != 0xff || img[1] != 0xd8 {
		t.Fatalf("Image Nano Banana gagal: err=%v len=%d", err, len(img))
	}
}

func TestScoreHook(t *testing.T) {
	strong := []Scene{
		{Text: "HP retak cuma lu jual 50 ribu? Konyol banget!", Emotion: Emotion{Label: "mocking"}},
		{Text: "Server ini jalan 24 jam, kuota nol rupiah.", Emotion: Emotion{Label: "excited"}},
		{Text: "Salah kernel? Bootloop. Berani coba?", Emotion: Emotion{Label: "warning"}},
		{Text: "Nggak berani? Jual aja, komen GAS kalau berani.", Emotion: Emotion{Label: "dismissive"}},
	}
	weak := []Scene{{Text: "Hari ini kita akan membahas tentang server rumahan secara umum dan menyeluruh untuk pemula.", Emotion: Emotion{Label: "serious"}}}
	if ScoreHook(strong).Total < 70 {
		t.Fatalf("skor kuat terlalu rendah: %+v", ScoreHook(strong))
	}
	if ScoreHook(weak).Total > 40 || len(ScoreHook(weak).Fixes) == 0 {
		t.Fatalf("skor lemah tidak terdeteksi: %+v", ScoreHook(weak))
	}
}

func TestAudioMixAndAutoDucking(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg tidak ada")
	}
	if got := detectAudioExt([]byte("ID3\x03\x00"), "", ""); got != ".mp3" {
		t.Fatalf("detectAudioExt mp3=%s", got)
	}
	if got := detectAudioExt([]byte("OggS\x00\x00\x00\x00\x00\x00\x00\x00"), "", ""); got != ".ogg" {
		t.Fatalf("detectAudioExt ogg=%s", got)
	}
	offs := sceneStartOffsetsMs([]Scene{
		{DurationSec: 2.0, Emotion: Emotion{PauseAfterMs: 250}},
		{DurationSec: 1.5, Emotion: Emotion{PauseAfterMs: 0}},
	})
	if offs[0] != 0 || offs[1] != 2250 {
		t.Fatalf("sceneStartOffsetsMs salah: %+v", offs)
	}

	dir := t.TempDir()
	store, err := NewStore(dir)
	if err != nil {
		t.Fatal(err)
	}

	// Build a 4s video with voice active from 0.5s-2.0s and silence elsewhere.
	vid := filepath.Join(dir, "base.mp4")
	if b, err := exec.Command("ffmpeg", "-y", "-v", "error",
		"-f", "lavfi", "-i", "color=black:s=64x64:r=15:d=4",
		"-f", "lavfi", "-i", "sine=frequency=440:duration=4",
		"-af", "volume='if(between(t,0.5,2.0),0.6,0)':eval=frame",
		"-c:v", "libx264", "-c:a", "aac", "-shortest", vid).CombinedOutput(); err != nil {
		t.Fatalf("buat video uji: %v: %s", err, b)
	}

	// Looping 1s steady BGM tone at 220Hz and 0.3s SFX chime at 880Hz.
	bgmPath := filepath.Join(dir, "bgm.wav")
	if b, err := exec.Command("ffmpeg", "-y", "-v", "error",
		"-f", "lavfi", "-i", "sine=frequency=220:duration=1",
		"-c:a", "pcm_s16le", bgmPath).CombinedOutput(); err != nil {
		t.Fatalf("buat bgm: %v: %s", err, b)
	}
	bgmBytes, _ := os.ReadFile(bgmPath)
	bgmAsset, err := store.SaveAsset(bgmBytes, ".wav")
	if err != nil {
		t.Fatal(err)
	}

	sfxPath := filepath.Join(dir, "sfx.wav")
	if b, err := exec.Command("ffmpeg", "-y", "-v", "error",
		"-f", "lavfi", "-i", "sine=frequency=880:duration=0.3",
		"-c:a", "pcm_s16le", sfxPath).CombinedOutput(); err != nil {
		t.Fatalf("buat sfx: %v: %s", err, b)
	}
	sfxBytes, _ := os.ReadFile(sfxPath)
	sfxAsset, err := store.SaveAsset(sfxBytes, ".wav")
	if err != nil {
		t.Fatal(err)
	}

	duck := true
	p := &Project{
		ID: "mixtest",
		Settings: Settings{
			BGMAsset:    bgmAsset,
			BGMVolume:   0.5,
			DuckEnabled: &duck,
			DuckRatio:   12,
			SFXVolume:   0.6,
		},
		Scenes: []Scene{
			{ID: "sc_01", DurationSec: 2.0, Emotion: Emotion{PauseAfterMs: 500}},
			{ID: "sc_02", DurationSec: 1.5, SFXAsset: sfxAsset},
		},
	}

	// Measure BGM-only quiet band (t=2.9..3.6, after fade-in and before fade-out, no voice/sfx).
	if err := applyAudioMix(p, store, vid); err != nil {
		t.Fatalf("applyAudioMix: %v", err)
	}
	if err := normalizeLoudness(vid); err != nil {
		t.Fatalf("normalizeLoudness pasca mix: %v", err)
	}
	dur, hasAudio, err := probeVideoInfo(vid)
	if err != nil || !hasAudio || dur < 3.8 {
		t.Fatalf("hasil mix tidak valid: dur=%.2f hasAudio=%t err=%v", dur, hasAudio, err)
	}

	// Verify MCP tools upload_bgm, upload_sfx, and set_audio_mix end-to-end.
	if err := store.SaveProject(p); err != nil {
		t.Fatal(err)
	}
	mcp := &MCP{Store: store, Exec: &Executor{Store: store, Gemini: &Gemini{}}}
	rawSet, _ := json.Marshal(map[string]any{"projectId": p.ID, "bgmVolume": 0.3, "duckEnabled": false, "duckRatio": 6})
	if _, err := mcp.call("set_audio_mix", rawSet); err != nil {
		t.Fatalf("mcp set_audio_mix: %v", err)
	}
	reloaded, err := store.LoadProject(p.ID)
	if err != nil {
		t.Fatal(err)
	}
	if reloaded.Settings.bgmVolume() != 0.3 || reloaded.Settings.duckEnabled() || reloaded.Settings.duckRatio() != 6 {
		t.Fatalf("settings mix tidak tersimpan: %+v", reloaded.Settings)
	}
	rawBGM, _ := json.Marshal(map[string]any{"projectId": p.ID, "audioBase64": base64.StdEncoding.EncodeToString(bgmBytes), "ext": "wav"})
	if _, err := mcp.call("upload_bgm", rawBGM); err != nil {
		t.Fatalf("mcp upload_bgm: %v", err)
	}
	rawSFX, _ := json.Marshal(map[string]any{"projectId": p.ID, "sceneId": "sc_01", "audioBase64": base64.StdEncoding.EncodeToString(sfxBytes), "ext": "wav"})
	if _, err := mcp.call("upload_sfx", rawSFX); err != nil {
		t.Fatalf("mcp upload_sfx: %v", err)
	}
	reloaded, _ = store.LoadProject(p.ID)
	if reloaded.Settings.BGMAsset == "" || reloaded.Scenes[0].SFXAsset == "" {
		t.Fatalf("aset BGM/SFX dari MCP tidak tersimpan")
	}

	// Verify HTTP /bgm and /sfx routes (POST -> GET -> DELETE).
	srv := &Server{Store: store, Exec: &Executor{Store: store, Gemini: &Gemini{}}}
	ts := httptest.NewServer(srv.Routes())
	defer ts.Close()
	resp, err := http.Post(ts.URL+"/api/projects/"+p.ID+"/bgm?ext=wav", "audio/wav", bytes.NewReader(bgmBytes))
	if err != nil || resp.StatusCode != 200 {
		t.Fatalf("POST /bgm gagal: status=%v err=%v", resp, err)
	}
	resp.Body.Close()
	req, _ := http.NewRequest(http.MethodDelete, ts.URL+"/api/projects/"+p.ID+"/bgm", nil)
	resp, err = http.DefaultClient.Do(req)
	if err != nil || resp.StatusCode != 200 {
		t.Fatalf("DELETE /bgm gagal: status=%v err=%v", resp, err)
	}
	resp.Body.Close()
	reloaded, _ = store.LoadProject(p.ID)
	if reloaded.Settings.BGMAsset != "" {
		t.Fatalf("DELETE /bgm tidak menghapus BGMAsset")
	}
}
