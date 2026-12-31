package config

import (
	"os"
	"path/filepath"
)

type Config struct {
	Addr                string
	SpotifyClientID     string
	SpotifyClientSecret string
	SpotifyRedirectURI  string
	SpotifyAccessToken  string
	SoloistWebSocketURL string
	SoloistDataDir      string
}

func Load() Config {
	return Config{
		Addr:                getEnv("PORT", ":8080"),
		SpotifyClientID:     os.Getenv("SPOTIFY_CLIENT_ID"),
		SpotifyClientSecret: os.Getenv("SPOTIFY_CLIENT_SECRET"),
		SpotifyRedirectURI:  os.Getenv("SPOTIFY_REDIRECT_URI"),
		SpotifyAccessToken:  os.Getenv("SPOTIFY_ACCESS_TOKEN"),
		SoloistWebSocketURL: os.Getenv("SOLOIST_WS_URL"),
		SoloistDataDir:      getEnv("SOLOIST_DATA_DIR", defaultSoloistDataDir()),
	}
}

func defaultSoloistDataDir() string {
	if localAppData := os.Getenv("LOCALAPPDATA"); localAppData != "" {
		return filepath.Join(localAppData, "soloist", "data")
	}

	configDir, err := os.UserConfigDir()
	if err != nil {
		return ""
	}

	return filepath.Join(configDir, "soloist", "data")
}

func getEnv(key, defaultValue string) string {
	value := os.Getenv(key)
	if value == "" {
		return defaultValue
	}
	return value
}
