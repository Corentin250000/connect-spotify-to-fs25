package spotifyclient

import (
	"context"
	"errors"

	"github.com/zmb3/spotify/v2"
	spotifyauth "github.com/zmb3/spotify/v2/auth"
	"golang.org/x/oauth2"

	"server_control_spotify/internal/config"
)

type Client struct {
	api   *spotify.Client
	ready bool
}

func New(cfg config.Config) (*Client, error) {
	if cfg.SpotifyAccessToken == "" {
		return &Client{ready: false}, nil
	}

	if cfg.SpotifyClientID == "" || cfg.SpotifyClientSecret == "" || cfg.SpotifyRedirectURI == "" {
		return nil, errors.New("spotify client credentials are missing")
	}

	auth := spotifyauth.New(
		spotifyauth.WithClientID(cfg.SpotifyClientID),
		spotifyauth.WithClientSecret(cfg.SpotifyClientSecret),
		spotifyauth.WithRedirectURL(cfg.SpotifyRedirectURI),
	)

	token := &oauth2.Token{
		AccessToken: cfg.SpotifyAccessToken,
		TokenType:   "Bearer",
	}

	httpClient := auth.Client(context.Background(), token)
	api := spotify.New(httpClient)

	return &Client{api: api, ready: true}, nil
}

func (c *Client) Ready() bool {
	return c != nil && c.ready
}

func (c *Client) CurrentUser(ctx context.Context) (*spotify.PrivateUser, error) {
	if c == nil || !c.ready {
		return nil, errors.New("spotify client not ready")
	}
	return c.api.CurrentUser(ctx)
}
