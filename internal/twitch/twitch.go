// Package twitch talks to Twitch's OAuth and Helix APIs: exactly the calls HidekoBot needs.
package twitch

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

// Scopes the bot account grants: chatting with the Chat Bot badge, and acting as a moderator.
var BotScopes = []string{
	"user:bot", "user:read:chat", "user:write:chat",
	"moderator:manage:banned_users", "moderator:manage:chat_messages", "moderator:manage:shoutouts",
	"moderator:manage:announcements", "moderator:read:chatters", "moderator:read:followers", "clips:edit",
}

// Scopes Kazu grants for her channel: the bot may join, and the panel may read her moderators and events.
var ChannelScopes = []string{
	"channel:bot", "moderation:read", "channel:read:subscriptions", "bits:read", "channel:read:redemptions", "channel:read:hype_train",
}

type Client struct {
	ID, Secret string
	AuthBase   string // https://id.twitch.tv
	APIBase    string // https://api.twitch.tv/helix
	HTTP       *http.Client

	mu       sync.Mutex
	appToken string
	appExp   time.Time
}

func New(id, secret string) *Client {
	return &Client{ID: id, Secret: secret, AuthBase: "https://id.twitch.tv", APIBase: "https://api.twitch.tv/helix",
		HTTP: &http.Client{Timeout: 15 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
}

// AuthorizeURL is where a person is sent to sign in or to grant scopes.
func (c *Client) AuthorizeURL(redirect, state string, scopes []string, forceVerify bool) string {
	q := url.Values{"client_id": {c.ID}, "redirect_uri": {redirect}, "response_type": {"code"}, "state": {state}, "scope": {strings.Join(scopes, " ")}}
	if forceVerify {
		q.Set("force_verify", "true")
	}
	return c.AuthBase + "/oauth2/authorize?" + q.Encode()
}

type Tokens struct {
	Access    string   `json:"access_token"`
	Refresh   string   `json:"refresh_token"`
	ExpiresIn int      `json:"expires_in"`
	Scope     []string `json:"scope"`
}

func (t Tokens) ExpiresAt() time.Time {
	return time.Now().Add(time.Duration(t.ExpiresIn) * time.Second)
}

// APIError carries Twitch's answer so callers can tell a revoked grant from an outage.
type APIError struct {
	Status  int
	Message string
}

func (e *APIError) Error() string { return fmt.Sprintf("twitch: %d %s", e.Status, e.Message) }

// Revoked reports whether the error means the grant is gone and the account must be connected again.
func Revoked(err error) bool {
	var e *APIError
	return errors.As(err, &e) && (e.Status == 400 || e.Status == 401)
}

func (c *Client) token(ctx context.Context, form url.Values) (Tokens, error) {
	form.Set("client_id", c.ID)
	form.Set("client_secret", c.Secret)
	var t Tokens
	err := c.do(ctx, http.MethodPost, c.AuthBase+"/oauth2/token", "", strings.NewReader(form.Encode()), "application/x-www-form-urlencoded", &t)
	return t, err
}

func (c *Client) Exchange(ctx context.Context, code, redirect string) (Tokens, error) {
	return c.token(ctx, url.Values{"code": {code}, "grant_type": {"authorization_code"}, "redirect_uri": {redirect}})
}

func (c *Client) Refresh(ctx context.Context, refresh string) (Tokens, error) {
	return c.token(ctx, url.Values{"refresh_token": {refresh}, "grant_type": {"refresh_token"}})
}

// AppToken returns a cached app access token (client credentials).
func (c *Client) AppToken(ctx context.Context) (string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.appToken != "" && time.Until(c.appExp) > 5*time.Minute {
		return c.appToken, nil
	}
	t, err := c.token(ctx, url.Values{"grant_type": {"client_credentials"}})
	if err != nil {
		return "", err
	}
	c.appToken, c.appExp = t.Access, t.ExpiresAt()
	return c.appToken, nil
}

type User struct {
	ID          string    `json:"id"`
	Login       string    `json:"login"`
	Display     string    `json:"display_name"`
	Avatar      string    `json:"profile_image_url"`
	Created     time.Time `json:"created_at"`
	Description string    `json:"description"`
	Type        string    `json:"broadcaster_type"`
}

// Me returns the user a user access token belongs to.
func (c *Client) Me(ctx context.Context, access string) (User, error) {
	var r struct{ Data []User }
	if err := c.do(ctx, http.MethodGet, c.APIBase+"/users", access, nil, "", &r); err != nil {
		return User{}, err
	}
	if len(r.Data) != 1 {
		return User{}, errors.New("twitch: users answered without the user")
	}
	return r.Data[0], nil
}

// UserByLogin looks a user up with the app token.
func (c *Client) UserByLogin(ctx context.Context, login string) (User, error) {
	app, err := c.AppToken(ctx)
	if err != nil {
		return User{}, err
	}
	var r struct{ Data []User }
	if err := c.do(ctx, http.MethodGet, c.APIBase+"/users?login="+url.QueryEscape(login), app, nil, "", &r); err != nil {
		return User{}, err
	}
	if len(r.Data) != 1 {
		return User{}, errors.New("twitch: no such user")
	}
	return r.Data[0], nil
}

// UsersByLogin looks up to 100 users at once with the app token.
func (c *Client) UsersByLogin(ctx context.Context, logins []string) ([]User, error) {
	if len(logins) == 0 {
		return nil, nil
	}
	app, err := c.AppToken(ctx)
	if err != nil {
		return nil, err
	}
	q := url.Values{}
	for i, l := range logins {
		if i == 100 {
			break
		}
		q.Add("login", l)
	}
	var r struct{ Data []User }
	if err := c.do(ctx, http.MethodGet, c.APIBase+"/users?"+q.Encode(), app, nil, "", &r); err != nil {
		return nil, err
	}
	return r.Data, nil
}

type Mod struct {
	ID      string `json:"user_id"`
	Login   string `json:"user_login"`
	Display string `json:"user_name"`
}

// Moderators lists a channel's moderators with the broadcaster's token (moderation:read).
func (c *Client) Moderators(ctx context.Context, access, broadcaster string) ([]Mod, error) {
	var out []Mod
	cursor := ""
	for i := 0; i < 20; i++ {
		q := url.Values{"broadcaster_id": {broadcaster}, "first": {"100"}}
		if cursor != "" {
			q.Set("after", cursor)
		}
		var r struct {
			Data       []Mod
			Pagination struct{ Cursor string }
		}
		if err := c.do(ctx, http.MethodGet, c.APIBase+"/moderation/moderators?"+q.Encode(), access, nil, "", &r); err != nil {
			return nil, err
		}
		out = append(out, r.Data...)
		if cursor = r.Pagination.Cursor; cursor == "" {
			return out, nil
		}
	}
	return out, nil
}

func (c *Client) do(ctx context.Context, method, u, bearer string, body io.Reader, ctype string, into any) error {
	req, err := http.NewRequestWithContext(ctx, method, u, body)
	if err != nil {
		return err
	}
	if ctype != "" {
		req.Header.Set("Content-Type", ctype)
	}
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
		req.Header.Set("Client-Id", c.ID)
	}
	res, err := c.HTTP.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if res.StatusCode/100 != 2 {
		var e struct{ Message string }
		json.Unmarshal(raw, &e)
		if e.Message == "" {
			e.Message = http.StatusText(res.StatusCode)
		}
		return &APIError{Status: res.StatusCode, Message: e.Message}
	}
	if into == nil {
		return nil
	}
	return json.Unmarshal(raw, into)
}
