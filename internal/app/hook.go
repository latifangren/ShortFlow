package app

import (
	"fmt"
	"regexp"
	"strings"
)

// HookScore is a transparent, rule-based virality check of a script
// before render (pattern from AI-Youtube-Shorts-Generator, credited in
// CREDITS.md). Every point names its reason; no black-box number.
type HookScore struct {
	Total   int      `json:"total"` // 0-100
	Verdict string   `json:"verdict"`
	Reasons []string `json:"reasons"`
	Fixes   []string `json:"fixes"`
}

var (
	numberRe    = regexp.MustCompile(`\d`)
	challengeRe = regexp.MustCompile(`(?i)\b(berani|nggak berani|konyol|zonk|rugi|jangan|stop|berhenti|salah|bohong|rahasia|gratis|jual aja|buktikan)\b`)
	ctaRe       = regexp.MustCompile(`(?i)\b(komen|comment|follow|part|lanjut|gas|share|simpan)\b`)
)

func ScoreHook(scenes []Scene) HookScore {
	var s HookScore
	add := func(pts int, reason string) {
		s.Total += pts
		s.Reasons = append(s.Reasons, fmt.Sprintf("+%d %s", pts, reason))
	}
	fix := func(f string) { s.Fixes = append(s.Fixes, f) }
	if len(scenes) == 0 {
		return HookScore{Verdict: "kosong", Fixes: []string{"belum ada scene"}}
	}
	hook := scenes[0].Text
	words := len(strings.Fields(hook))
	switch {
	case words <= 14:
		add(15, "hook pendek, langsung ke konflik")
	case words <= 22:
		add(8, "hook agak panjang")
	default:
		fix("hook kepanjangan: potong jadi satu kalimat konflik di bawah 15 kata")
	}
	if strings.Contains(hook, "?") {
		add(15, "hook berupa pertanyaan, penonton merasa ditantang")
	} else {
		fix("jadikan hook pertanyaan atau tuduhan, bukan pernyataan kalem")
	}
	if numberRe.MatchString(hook) {
		add(10, "ada angka konkret di hook")
	} else {
		fix("selipkan angka konkret di hook (harga, persen, jumlah)")
	}
	if challengeRe.MatchString(hook) {
		add(15, "ada kata tantangan/ejekan di hook")
	} else {
		fix("hook kurang nendang: tambah kata tantangan (berani, konyol, rugi, zonk)")
	}
	// Escalation: numbers or stakes rising across scenes.
	numScenes := 0
	emotions := map[string]bool{}
	for _, sc := range scenes {
		if numberRe.MatchString(sc.Text) {
			numScenes++
		}
		emotions[sc.Emotion.Label] = true
	}
	if numScenes >= 2 {
		add(10, "angka/eskalasi muncul di beberapa scene")
	} else {
		fix("eskalasi lemah: naikkan angka atau taruhan tiap beberapa scene")
	}
	if len(emotions) >= 3 {
		add(10, "emosi bervariasi, tidak monoton")
	} else {
		fix("emosi scene monoton: variasikan mocking/challenging/excited/warning")
	}
	last := scenes[len(scenes)-1].Text
	if ctaRe.MatchString(last) || challengeRe.MatchString(last) {
		add(15, "penutup menantang/CTA, loop dan komentar terpancing")
	} else {
		fix("penutup datar: akhiri dengan tantangan, pilihan biner, atau CTA komentar")
	}
	total := 0.0
	for _, sc := range scenes {
		if sc.DurationSec > 0 {
			total += sc.DurationSec
		} else {
			total += estimateSeconds(sc.Text)
		}
	}
	if total >= 25 && total <= 65 {
		add(10, fmt.Sprintf("durasi %.0f detik, pas untuk Shorts", total))
	} else {
		fix(fmt.Sprintf("durasi estimasi %.0f detik, targetkan 25-65 detik", total))
	}
	if s.Total > 100 {
		s.Total = 100
	}
	switch {
	case s.Total >= 80:
		s.Verdict = "siap render"
	case s.Total >= 55:
		s.Verdict = "lumayan, perbaiki yang kurang"
	default:
		s.Verdict = "lemah, tulis ulang hook-nya"
	}
	return s
}
