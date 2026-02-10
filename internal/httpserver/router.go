package httpserver

import (
	"net/http"

	"server_control_spotify/internal/handlers"
)

func NewRouter(h *handlers.Handler) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/health", h.Health)
	mux.HandleFunc("/spotify/me", h.SpotifyMe)
	return mux
}
