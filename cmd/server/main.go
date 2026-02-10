package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"server_control_spotify/internal/config"
	"server_control_spotify/internal/handlers"
	"server_control_spotify/internal/httpserver"
	"server_control_spotify/internal/spotifyclient"
)

func main() {
	cfg := config.Load()

	spotifyClient, err := spotifyclient.New(cfg)
	if err != nil {
		log.Fatalf("spotify client init failed: %v", err)
	}

	h := handlers.New(spotifyClient)
	router := httpserver.NewRouter(h)
	server := httpserver.New(cfg.Addr, router)

	shutdownCh := make(chan os.Signal, 1)
	signal.Notify(shutdownCh, os.Interrupt, syscall.SIGTERM)

	go func() {
		<-shutdownCh
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := server.Shutdown(ctx); err != nil {
			log.Printf("server shutdown failed: %v", err)
		}
	}()

	log.Printf("listening on %s", cfg.Addr)
	if err := server.Start(); err != nil && err != http.ErrServerClosed {
		log.Fatalf("server stopped: %v", err)
	}
}
