package main

import (
	"log"
	"net/http"
	"os"

	"github.com/firemx/streamytranscoder/internal/api"
	"github.com/firemx/streamytranscoder/internal/jobs"
)

func env(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

func main() {
	cfg := jobs.Config{
		Mode:       jobs.ModeTranscoder,
		DefaultBin: env("STREAMY_TRANSCODER_BIN", "/opt/xcodecore/bin/xcodecore"),
		SRTBin:     env("STREAMY_TRANSCODER_SRT_BIN", ""),
		RISTBin:    env("STREAMY_TRANSCODER_RIST_BIN", ""),
		RTMPBin:    env("STREAMY_TRANSCODER_RTMP_BIN", ""),
	}

	manager := jobs.NewManager(cfg)
	server := api.NewServer(manager, env("STREAMY_TRANSCODER_TOKEN", ""))
	addr := env("STREAMY_TRANSCODER_ADDR", "127.0.0.1:9670")

	log.Printf("streamytranscoder listening on %s", addr)
	if err := http.ListenAndServe(addr, server.Router()); err != nil {
		log.Fatal(err)
	}
}
