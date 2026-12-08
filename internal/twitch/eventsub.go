package twitch

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strconv"
	"time"
)

// EventSub subscriptions and chat, all with the app access token: that is what gives the bot
// the Chat Bot badge and keeps its messages in the channel they belong to.

type Transport struct {
	Method   string `json:"method"`
	Callback string `json:"callback,omitempty"`
	Secret   string `json:"secret,omitempty"`
}

type Subscription struct {
	ID        string            `json:"id,omitempty"`
	Status    string            `json:"status,omitempty"`
	Type      string            `json:"type"`
	Version   string            `json:"version"`
	Condition map[string]string `json:"condition"`
	Transport Transport         `json:"transport"`
}

func (c *Client) doJSON(ctx context.Context, method, u, bearer string, in, out any) error {
	var body *bytes.Reader
	if in != nil {
		b, err := json.Marshal(in)
		if err != nil {
			return err
		}
		body = bytes.NewReader(b)
		return c.do(ctx, method, u, bearer, body, "application/json", out)
	}
	return c.do(ctx, method, u, bearer, nil, "", out)
}

// Subscriptions lists all EventSub subscriptions of the app.
func (c *Client) Subscriptions(ctx context.Context) ([]Subscription, error) {
	app, err := c.AppToken(ctx)
	if err != nil {
		return nil, err
	}
	var out []Subscription
	cursor := ""
	for i := 0; i < 20; i++ {
		u := c.APIBase + "/eventsub/subscriptions"
		if cursor != "" {
			u += "?after=" + url.QueryEscape(cursor)
		}
		var r struct {
			Data       []Subscription
			Pagination struct{ Cursor string }
		}
		if err := c.doJSON(ctx, http.MethodGet, u, app, nil, &r); err != nil {
			return nil, err
		}
		out = append(out, r.Data...)
		if cursor = r.Pagination.Cursor; cursor == "" {
			break
		}
	}
	return out, nil
}

// Subscribe creates a webhook subscription.
func (c *Client) Subscribe(ctx context.Context, s Subscription) (Subscription, error) {
	app, err := c.AppToken(ctx)
	if err != nil {
		return s, err
	}
	var r struct{ Data []Subscription }
	if err := c.doJSON(ctx, http.MethodPost, c.APIBase+"/eventsub/subscriptions", app, s, &r); err != nil {
		return s, err
	}
	if len(r.Data) > 0 {
		return r.Data[0], nil
	}
	return s, nil
}

// Unsubscribe deletes a subscription.
func (c *Client) Unsubscribe(ctx context.Context, id string) error {
	app, err := c.AppToken(ctx)
	if err != nil {
		return err
	}
	return c.doJSON(ctx, http.MethodDelete, c.APIBase+"/eventsub/subscriptions?id="+url.QueryEscape(id), app, nil, nil)
}

type SendResult struct {
	ID     string `json:"message_id"`
	Sent   bool   `json:"is_sent"`
	Reason struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"drop_reason"`
}

// Send writes a chat message as the bot (app token: Chat Bot badge). It stays in the
// broadcaster's own chat during a Shared Chat session. replyTo is a message id or empty.
func (c *Client) Send(ctx context.Context, broadcaster, sender, text, replyTo string) (SendResult, error) {
	app, err := c.AppToken(ctx)
	if err != nil {
		return SendResult{}, err
	}
	body := map[string]any{"broadcaster_id": broadcaster, "sender_id": sender, "message": text, "for_source_only": true}
	if replyTo != "" {
		body["reply_parent_message_id"] = replyTo
	}
	var r struct{ Data []SendResult }
	if err := c.doJSON(ctx, http.MethodPost, c.APIBase+"/chat/messages", app, body, &r); err != nil {
		return SendResult{}, err
	}
	if len(r.Data) == 0 {
		return SendResult{}, nil
	}
	return r.Data[0], nil
}

type Stream struct {
	ID        string
	Live      bool
	StartedAt time.Time
	Game      string
	Title     string
}

// StreamInfo returns whether a channel is live, since when, and its category.
func (c *Client) StreamInfo(ctx context.Context, broadcaster string) (Stream, error) {
	app, err := c.AppToken(ctx)
	if err != nil {
		return Stream{}, err
	}
	var s struct {
		Data []struct {
			ID        string    `json:"id"`
			StartedAt time.Time `json:"started_at"`
			GameName  string    `json:"game_name"`
			Title     string    `json:"title"`
		}
	}
	if err := c.doJSON(ctx, http.MethodGet, c.APIBase+"/streams?user_id="+url.QueryEscape(broadcaster), app, nil, &s); err != nil {
		return Stream{}, err
	}
	if len(s.Data) > 0 {
		return Stream{ID: s.Data[0].ID, Live: true, StartedAt: s.Data[0].StartedAt, Game: s.Data[0].GameName, Title: s.Data[0].Title}, nil
	}
	var ch struct {
		Data []struct {
			GameName string `json:"game_name"`
			Title    string `json:"title"`
		}
	}
	if err := c.doJSON(ctx, http.MethodGet, c.APIBase+"/channels?broadcaster_id="+url.QueryEscape(broadcaster), app, nil, &ch); err != nil {
		return Stream{}, err
	}
	if len(ch.Data) > 0 {
		return Stream{Game: ch.Data[0].GameName, Title: ch.Data[0].Title}, nil
	}
	return Stream{}, nil
}

// FollowedAt says since when a user follows a channel (zero if not). Needs a token of the
// broadcaster or a moderator with moderator:read:followers.
func (c *Client) FollowedAt(ctx context.Context, access, broadcaster, user string) (time.Time, error) {
	var r struct {
		Data []struct {
			FollowedAt time.Time `json:"followed_at"`
		}
	}
	u := c.APIBase + "/channels/followers?broadcaster_id=" + url.QueryEscape(broadcaster) + "&user_id=" + url.QueryEscape(user)
	if err := c.doJSON(ctx, http.MethodGet, u, access, nil, &r); err != nil {
		return time.Time{}, err
	}
	if len(r.Data) == 0 {
		return time.Time{}, nil
	}
	return r.Data[0].FollowedAt, nil
}

// Shoutout sends a Twitch Shoutout from one channel to another. access is a user token of
// the moderator (or the broadcaster) with moderator:manage:shoutouts.
func (c *Client) Shoutout(ctx context.Context, access, from, to, moderator string) error {
	q := url.Values{"from_broadcaster_id": {from}, "to_broadcaster_id": {to}, "moderator_id": {moderator}}
	return c.doJSON(ctx, http.MethodPost, c.APIBase+"/chat/shoutouts?"+q.Encode(), access, nil, nil)
}

// CreateClip starts a clip of the last seconds of a live stream and returns its id. Twitch
// makes the clip in the background; ClipURL says when it is there. access needs clips:edit.
func (c *Client) CreateClip(ctx context.Context, access, broadcaster, title string, seconds int) (string, error) {
	q := url.Values{"broadcaster_id": {broadcaster}, "duration": {strconv.Itoa(seconds)}}
	if title != "" {
		q.Set("title", title)
	}
	var r struct{ Data []struct{ ID string } }
	if err := c.doJSON(ctx, http.MethodPost, c.APIBase+"/clips?"+q.Encode(), access, nil, &r); err != nil {
		return "", err
	}
	if len(r.Data) == 0 {
		return "", &APIError{Status: 502, Message: "no clip id"}
	}
	return r.Data[0].ID, nil
}

// ClipURL returns the link of a finished clip, or "" while Twitch is still making it.
func (c *Client) ClipURL(ctx context.Context, id string) (string, error) {
	app, err := c.AppToken(ctx)
	if err != nil {
		return "", err
	}
	var r struct{ Data []struct{ URL string } }
	if err := c.doJSON(ctx, http.MethodGet, c.APIBase+"/clips?id="+url.QueryEscape(id), app, nil, &r); err != nil {
		return "", err
	}
	if len(r.Data) == 0 {
		return "", nil
	}
	return r.Data[0].URL, nil
}

// Chatter is someone in a channel's chat list.
type Chatter struct {
	ID    string `json:"user_id"`
	Login string `json:"user_login"`
	Name  string `json:"user_name"`
}

// Chatters lists everyone connected to a channel's chat. access is a user token of the
// broadcaster or a moderator with moderator:read:chatters; moderator is that user's id.
func (c *Client) Chatters(ctx context.Context, access, broadcaster, moderator string) ([]Chatter, error) {
	var out []Chatter
	cursor := ""
	for i := 0; i < 100; i++ {
		q := url.Values{"broadcaster_id": {broadcaster}, "moderator_id": {moderator}, "first": {"1000"}}
		if cursor != "" {
			q.Set("after", cursor)
		}
		var r struct {
			Data       []Chatter
			Pagination struct{ Cursor string }
		}
		if err := c.doJSON(ctx, http.MethodGet, c.APIBase+"/chat/chatters?"+q.Encode(), access, nil, &r); err != nil {
			return nil, err
		}
		out = append(out, r.Data...)
		if cursor = r.Pagination.Cursor; cursor == "" {
			break
		}
	}
	return out, nil
}

// Announce sends a chat announcement (a highlighted message) as the bot. Colours: blue,
// green, orange, purple or primary. It needs the bot as a moderator with
// moderator:manage:announcements; with the app token it stays in the broadcaster's own chat.
func (c *Client) Announce(ctx context.Context, broadcaster, moderator, text, color string) error {
	app, err := c.AppToken(ctx)
	if err != nil {
		return err
	}
	q := url.Values{"broadcaster_id": {broadcaster}, "moderator_id": {moderator}}
	return c.doJSON(ctx, http.MethodPost, c.APIBase+"/chat/announcements?"+q.Encode(), app, map[string]any{"message": text, "color": color, "for_source_only": true}, nil)
}

// ChatBadge is one version of a Twitch chat badge.
type ChatBadge struct {
	Title string `json:"title"`
	Image string `json:"image_url_2x"`
	Big   string `json:"image_url_4x"`
}

// ChatBadges returns Twitch's global chat badges and a channel's own (sub, bits), keyed
// "set_id/id". The channel's win over the global ones.
func (c *Client) ChatBadges(ctx context.Context, broadcaster string) (map[string]ChatBadge, error) {
	app, err := c.AppToken(ctx)
	if err != nil {
		return nil, err
	}
	out := map[string]ChatBadge{}
	for _, u := range []string{c.APIBase + "/chat/badges/global", c.APIBase + "/chat/badges?broadcaster_id=" + url.QueryEscape(broadcaster)} {
		var r struct {
			Data []struct {
				SetID    string `json:"set_id"`
				Versions []struct {
					ID string `json:"id"`
					ChatBadge
				} `json:"versions"`
			}
		}
		if err := c.doJSON(ctx, http.MethodGet, u, app, nil, &r); err != nil {
			if broadcaster == "" {
				return nil, err
			}
			continue
		}
		for _, set := range r.Data {
			for _, v := range set.Versions {
				out[set.SetID+"/"+v.ID] = v.ChatBadge
			}
		}
	}
	return out, nil
}
