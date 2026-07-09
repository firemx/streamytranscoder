package main

import (
	"log"
	"net/http"
	"os"
	"time"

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

	token := env("STREAMY_TRANSCODER_TOKEN", "")
	if len(token) < 32 {
		log.Fatal("STREAMY_TRANSCODER_TOKEN must be configured with at least 32 characters")
	}
	manager := jobs.NewManager(cfg)
	server := api.NewServer(manager, token)
	addr := env("STREAMY_TRANSCODER_ADDR", "127.0.0.1:9670")

	log.Printf("streamytranscoder listening on %s", addr)
	httpServer := &http.Server{
		Addr:              addr,
		Handler:           server.Router(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	if err := httpServer.ListenAndServe(); err != nil {
		log.Fatal(err)
	}
}
