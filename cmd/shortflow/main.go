package main

import (
	"flag"
	"log"
	"net/http"
	"os"
	"path/filepath"

	"github.com/latifangren/shortflow/internal/app"
)

func main() {
	mcpMode := len(os.Args) > 1 && os.Args[1] == "mcp"
	if mcpMode {
		os.Args = append(os.Args[:1], os.Args[2:]...)
	}
	addr := flag.String("addr", "127.0.0.1:8787", "alamat listen")
	data := flag.String("data", "data", "folder data project/aset")
	flag.Parse()

	wd, _ := os.Getwd()
	store, err := app.NewStore(*data)
	if err != nil {
		log.Fatal(err)
	}
	gemini := app.NewGemini()
	if gemini.Available() {
		log.Print("GEMINI_API_KEY terdeteksi: naskah + TTS berintonasi aktif")
	} else {
		log.Print("tanpa GEMINI_API_KEY: mode manual + audio placeholder")
	}
	if mcpMode {
		m := &app.MCP{Store: store, Exec: &app.Executor{Store: store, Gemini: gemini, WorkDir: wd}}
		if err := m.Serve(os.Stdin, os.Stdout); err != nil {
			log.Fatal(err)
		}
		return
	}
	srv := &app.Server{
		Store: store,
		Exec:  &app.Executor{Store: store, Gemini: gemini, WorkDir: wd},
	}
	abs, _ := filepath.Abs(*data)
	log.Printf("ShortFlow Fase 0 di http://%s (data: %s)", *addr, abs)
	log.Fatal(http.ListenAndServe(*addr, srv.Routes()))
}
