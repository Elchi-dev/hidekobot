// Package config reads HidekoBot's settings from the environment.
// Secrets and settings live in one env file on the server (/etc/hidekobot/hidekobot.env).
package config

import (
	"encoding/hex"
	"errors"
	"fmt"
	"net/url"
	"os"
	"strings"
	"time"
)

type Config struct {
	Addr      string // where the HTTP server listens, loopback only
	PublicURL string // https://hideko.cvhmc.net, used for OAuth redirects and cookies
	DataDir   string // the SQLite database lives here

	ClientID     string // Twitch application
	ClientSecret string

	Owners       []string // Twitch logins with full access to the panel
	BotLogin     string   // the bot's Twitch account
	ChannelLogin string   // the channel the bot serves

	// SecretKey encrypts stored Twitch tokens. Rotating it loses them: the bot account and the
	// channel have to be connected again in the panel. Sessions are not affected.
	SecretKey []byte

	UpdateRepo     string // owner/name of the repository whose green CI runs are installed
	UpdateToken    string // fine-grained token: Actions read, Contents read
	UpdateInterval time.Duration
	BinaryPath     string // where the running binary lives, for the updater

	// Dev turns on /dev routes (sign in as a test user, the component gallery) and lets the Twitch
	// endpoints point at a local fake (tools/devtwitch). Never set in production.
	Dev                           bool
	TwitchAuthBase, TwitchAPIBase string

	Commit string // set at build time
}

func env(k, def string) string {
	if v, ok := os.LookupEnv(k); ok && strings.TrimSpace(v) != "" {
		return strings.TrimSpace(v)
	}
	return def
}

// Load reads the environment. Missing required values are listed in one error.
func Load(commit string) (*Config, error) {
	c := &Config{
		Addr:           env("HIDEKO_ADDR", "127.0.0.1:13080"),
		PublicURL:      strings.TrimRight(env("HIDEKO_PUBLIC_URL", "https://hideko.cvhmc.net"), "/"),
		DataDir:        env("HIDEKO_DATA", "/srv/projects/hidekobot/data"),
		ClientID:       env("TWITCH_CLIENT_ID", ""),
		ClientSecret:   env("TWITCH_CLIENT_SECRET", ""),
		BotLogin:       strings.ToLower(env("HIDEKO_BOT_LOGIN", "hidekobot")),
		ChannelLogin:   strings.ToLower(env("HIDEKO_CHANNEL_LOGIN", "kazumihideko")),
		UpdateRepo:     env("HIDEKO_UPDATE_REPO", "Elchi-dev/hidekobot"),
		UpdateToken:    env("HIDEKO_UPDATE_TOKEN", ""),
		BinaryPath:     env("HIDEKO_BINARY", ""),
		Dev:            env("HIDEKO_DEV", "") == "1",
		TwitchAuthBase: env("TWITCH_AUTH_BASE", ""),
		TwitchAPIBase:  env("TWITCH_API_BASE", ""),
		Commit:         commit,
	}
	for _, o := range strings.Split(env("HIDEKO_OWNERS", "elchi_dev,kazumihideko"), ",") {
		if o = strings.ToLower(strings.TrimSpace(o)); o != "" {
			c.Owners = append(c.Owners, o)
		}
	}
	d, err := time.ParseDuration(env("HIDEKO_UPDATE_INTERVAL", "15s"))
	if err != nil {
		return nil, fmt.Errorf("HIDEKO_UPDATE_INTERVAL: %w", err)
	}
	c.UpdateInterval = d

	var missing []string
	if c.ClientID == "" {
		missing = append(missing, "TWITCH_CLIENT_ID")
	}
	if c.ClientSecret == "" {
		missing = append(missing, "TWITCH_CLIENT_SECRET")
	}
	key := env("HIDEKO_SECRET_KEY", "")
	if key == "" {
		missing = append(missing, "HIDEKO_SECRET_KEY (create one with: openssl rand -hex 32)")
	} else if c.SecretKey, err = hex.DecodeString(key); err != nil || len(c.SecretKey) != 32 {
		return nil, errors.New("HIDEKO_SECRET_KEY must be 64 hex characters (openssl rand -hex 32)")
	}
	if len(missing) > 0 {
		return nil, fmt.Errorf("missing in the environment: %s", strings.Join(missing, ", "))
	}
	u, err := url.Parse(c.PublicURL)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return nil, fmt.Errorf("HIDEKO_PUBLIC_URL is not a URL: %q", c.PublicURL)
	}
	return c, nil
}

// Secure reports whether cookies must be Secure (always, except a plain http URL for local work).
func (c *Config) Secure() bool { return strings.HasPrefix(c.PublicURL, "https://") }

// IsOwnerLogin reports whether a Twitch login is configured as an owner.
func (c *Config) IsOwnerLogin(login string) bool {
	login = strings.ToLower(login)
	for _, o := range c.Owners {
		if o == login {
			return true
		}
	}
	return false
}
