// Package config holds the app name and runtime configuration read from env vars.
package config

import (
	"os"
	"path/filepath"
)

// AppName is the single place to rename the app.
const AppName = "Filmkväll"

// Config is the runtime configuration. Secret values are never logged.
type Config struct {
	Port         string
	DataDir      string
	TMDBAPIKey   string // v3 API key or v4 read access token (milestone 2)
	MDBListKey   string // milestone 2
	User1Name    string
	User2Name    string
	CookieSecure bool
}

// Load reads configuration from the environment, applying defaults.
func Load() Config {
	return Config{
		Port:         env("PORT", "8080"),
		DataDir:      env("DATA_DIR", "./data"),
		TMDBAPIKey:   os.Getenv("TMDB_API_KEY"),
		MDBListKey:   os.Getenv("MDBLIST_API_KEY"),
		User1Name:    env("USER1_NAME", "Alexander"),
		User2Name:    env("USER2_NAME", "Malin"),
		CookieSecure: os.Getenv("COOKIE_SECURE") == "true",
	}
}

// DBPath is the SQLite file inside DataDir.
func (c Config) DBPath() string { return filepath.Join(c.DataDir, "filmkvall.db") }

func env(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}
