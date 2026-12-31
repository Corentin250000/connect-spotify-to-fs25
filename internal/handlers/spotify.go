package handlers

import (
	"context"
	"errors"
	"net/http"

	"github.com/zmb3/spotify/v2"

	"server_control_spotify/internal/soloistclient"
)

type SpotifyService interface {
	Ready() bool
	CurrentUser(ctx context.Context) (*spotify.PrivateUser, error)
}

type SoloistStatusService interface {
	Status() soloistclient.Status
}

type Handler struct {
	Spotify SpotifyService
	Soloist SoloistStatusService
}

func New(spotify SpotifyService, soloist SoloistStatusService) *Handler {
	return &Handler{Spotify: spotify, Soloist: soloist}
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
