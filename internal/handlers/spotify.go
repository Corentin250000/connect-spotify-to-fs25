package handlers

import (
	"context"
	"errors"
	"net/http"

	"github.com/zmb3/spotify/v2"
)

type SpotifyService interface {
	Ready() bool
	CurrentUser(ctx context.Context) (*spotify.PrivateUser, error)
}

type Handler struct {
	Spotify SpotifyService
}

func New(spotify SpotifyService) *Handler {
	return &Handler{Spotify: spotify}
}

func (h *Handler) SpotifyMe(w http.ResponseWriter, r *http.Request) {
	if h.Spotify == nil || !h.Spotify.Ready() {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{
			"error": "spotify client not configured",
		})
		return
	}

	user, err := h.Spotify.CurrentUser(r.Context())
	if err != nil {
		status := http.StatusBadGateway
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			status = http.StatusRequestTimeout
		}
		writeJSON(w, status, map[string]string{"error": err.Error()})
		return
	}

	writeJSON(w, http.StatusOK, user)
}
