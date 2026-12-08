package twitch

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/url"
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
			StartedAt time.Time `json:"started_at"`
			GameName  string    `json:"game_name"`
			Title     string    `json:"title"`
		}
	}
	if err := c.doJSON(ctx, http.MethodGet, c.APIBase+"/streams?user_id="+url.QueryEscape(broadcaster), app, nil, &s); err != nil {
		return Stream{}, err
	}
	if len(s.Data) > 0 {
		return Stream{Live: true, StartedAt: s.Data[0].StartedAt, Game: s.Data[0].GameName, Title: s.Data[0].Title}, nil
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
