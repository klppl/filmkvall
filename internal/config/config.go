// Package config holds the app name and runtime configuration read from env vars.
package config

import (
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
)

// AppName is the single place to rename the app.
const AppName = "Filmkväll"

// Config is the runtime configuration. Secret values are never logged.
type Config struct {
	Port          string
	DataDir       string
	TMDBAPIKey    string // v3 API key or v4 read access token (milestone 2)
	MDBListKey    string // milestone 2
	AuthMode      string // password | magiclink | link (AUTH_MODE)
	Signup        string // invite | open | closed (SIGNUP)
	PublicURL     string // e.g. https://film.example.se, no trailing slash
	ResendAPIKey  string
	MailFrom      string
	AdminUsername string
	AdminPassword string
	CookieSecure  bool

	// Dev/test overrides for the upstream APIs (see cmd/devfake).
	TMDBBaseURL    string
	TMDBImageURL   string
	MDBListBaseURL string
	ResendBaseURL  string
}

// Load reads configuration from the environment, applying defaults.
func Load() Config {
	return Config{
		Port:          env("PORT", "8080"),
		DataDir:       env("DATA_DIR", "./data"),
		TMDBAPIKey:    os.Getenv("TMDB_API_KEY"),
		MDBListKey:    os.Getenv("MDBLIST_API_KEY"),
		AuthMode:      strings.ToLower(env("AUTH_MODE", AuthPassword)),
		Signup:        strings.ToLower(env("SIGNUP", SignupInvite)),
		PublicURL:     strings.TrimRight(os.Getenv("PUBLIC_URL"), "/"),
		ResendAPIKey:  os.Getenv("RESEND_API_KEY"),
		MailFrom:      os.Getenv("MAIL_FROM"),
		AdminUsername: os.Getenv("ADMIN_USERNAME"),
		AdminPassword: os.Getenv("ADMIN_PASSWORD"),
		CookieSecure:  os.Getenv("COOKIE_SECURE") == "true",

		TMDBBaseURL:    os.Getenv("TMDB_BASE_URL"),
		TMDBImageURL:   os.Getenv("TMDB_IMAGE_URL"),
		MDBListBaseURL: os.Getenv("MDBLIST_BASE_URL"),
		ResendBaseURL:  os.Getenv("RESEND_BASE_URL"),
	}
}

// Login methods (AUTH_MODE).
const (
	AuthPassword  = "password"
	AuthMagicLink = "magiclink"
	AuthLink      = "link"
)

// Sign-up modes (SIGNUP).
const (
	SignupInvite = "invite" // a sign-up code from the admin, or a board invite
	SignupOpen   = "open"
	SignupClosed = "closed" // only the admin creates accounts
)

// Validate checks the enumerated settings. Whether a login method is actually
// implemented is up to the server.
func (c Config) Validate() error {
	switch c.AuthMode {
	case AuthPassword, AuthMagicLink, AuthLink:
	default:
		return fmt.Errorf("AUTH_MODE=%s is not valid (password, magiclink or link)", c.AuthMode)
	}
	switch c.Signup {
	case SignupInvite, SignupOpen, SignupClosed:
	default:
		return fmt.Errorf("SIGNUP=%s is not valid (invite, open or closed)", c.Signup)
	}
	if c.PublicURL != "" && !strings.HasPrefix(c.PublicURL, "http://") && !strings.HasPrefix(c.PublicURL, "https://") {
		return fmt.Errorf("PUBLIC_URL must start with http:// or https://")
	}
	if c.AuthMode == AuthMagicLink {
		for _, setting := range []struct{ name, value string }{
			{"RESEND_API_KEY", c.ResendAPIKey},
			{"MAIL_FROM", c.MailFrom},
			{"PUBLIC_URL", c.PublicURL},
		} {
			if strings.TrimSpace(setting.value) == "" {
				return fmt.Errorf("%s is required with AUTH_MODE=magiclink", setting.name)
			}
		}
		u, err := url.Parse(c.PublicURL)
		if err != nil || u.Hostname() == "" || u.User != nil || u.ForceQuery || u.RawQuery != "" || u.Fragment != "" ||
			strings.Trim(u.Path, "/") != "" {
			return fmt.Errorf("PUBLIC_URL must be an absolute HTTP(S) origin with AUTH_MODE=magiclink")
		}
	}
	return nil
}

// Deprecated lists set environment variables that are no longer used.
func Deprecated() []string {
	var out []string
	for _, k := range []string{"USER1_NAME", "USER2_NAME"} {
		if os.Getenv(k) != "" {
			out = append(out, k)
		}
	}
	return out
}

// DBPath is the SQLite file inside DataDir.
func (c Config) DBPath() string { return filepath.Join(c.DataDir, "filmkvall.db") }

func env(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}
