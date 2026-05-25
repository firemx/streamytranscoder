package main

import (
	"log"
	"net/http"
	"os"

	"github.com/firemx/streamytranscoder/internal/api"
	"github.com/firemx/streamytranscoder/internal/jobs"
)

func main() {
	addr := getenv("STREAMY_TRANSCODER_ADDR", ":9670")
	ffmpeg := getenv("STREAMY_TRANSCODER_FFMPEG", "/opt/xcodecore/bin/xcodecore")

	manager := jobs.NewManager(ffmpeg)
	server := api.NewServer(manager)

	log.Printf("streamytranscoder listening on %s", addr)
	if err := http.ListenAndServe(addr, server.Routes()); err != nil {
		log.Fatal(err)
	}
}

func getenv(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}
