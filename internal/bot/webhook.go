package bot

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"time"
)

// ServeHTTP is the EventSub webhook. Every call is checked against the shared secret,
// must be fresh, and is handled once even if Twitch sends it again.
func (b *Bot) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", 405)
		return
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		http.Error(w, "bad request", 400)
		return
	}
	id, ts, sig := r.Header.Get("Twitch-Eventsub-Message-Id"), r.Header.Get("Twitch-Eventsub-Message-Timestamp"), r.Header.Get("Twitch-Eventsub-Message-Signature")
	if !b.signed(id, ts, body, sig) {
		http.Error(w, "forbidden", 403)
		return
	}
	at, err := time.Parse(time.RFC3339Nano, ts)
	if err != nil || b.now().Sub(at) > 10*time.Minute || at.Sub(b.now()) > time.Minute {
		http.Error(w, "stale", 403)
		return
	}
	var msg struct {
		Challenge    string                            `json:"challenge"`
		Subscription struct{ ID, Type, Status string } `json:"subscription"`
		Event        json.RawMessage                   `json:"event"`
	}
	if err := json.Unmarshal(body, &msg); err != nil {
		http.Error(w, "bad request", 400)
		return
	}
	switch r.Header.Get("Twitch-Eventsub-Message-Type") {
	case "webhook_callback_verification":
		w.Header().Set("Content-Type", "text/plain")
		w.Write([]byte(msg.Challenge))
		go func() { time.Sleep(3 * time.Second); b.Wake() }()
		return
	case "revocation":
		b.log.Warn("eventsub revoked", "type", msg.Subscription.Type, "status", msg.Subscription.Status)
		w.WriteHeader(http.StatusNoContent)
		b.Wake()
		return
	case "notification":
	default:
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if b.duplicate(id) {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	w.WriteHeader(http.StatusNoContent) // answer at once; the work happens after
	b.mu.Lock()
	b.status.LastEvent = b.now()
	b.mu.Unlock()
	typ, ev := msg.Subscription.Type, msg.Event
	select {
	case b.queue <- func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		b.event(ctx, typ, id, ev)
	}:
	default:
		b.log.Warn("event queue full, dropped", "type", typ)
	}
}

// work handles events one after another, in the order they came, like a chat reads.
func (b *Bot) work() {
	for f := range b.queue {
		func() {
			defer func() {
				if p := recover(); p != nil {
					b.log.Error("event panic", "panic", p)
				}
			}()
			f()
		}()
	}
}

func (b *Bot) signed(id, ts string, body []byte, sig string) bool {
	if id == "" || ts == "" || len(sig) < 8 {
		return false
	}
	m := hmac.New(sha256.New, []byte(b.secret))
	m.Write([]byte(id))
	m.Write([]byte(ts))
	m.Write(body)
	want := "sha256=" + hex.EncodeToString(m.Sum(nil))
	return hmac.Equal([]byte(want), []byte(sig))
}

func (b *Bot) duplicate(id string) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	now := b.now()
	if _, ok := b.seen[id]; ok {
		return true
	}
	b.seen[id] = now
	if len(b.seen) > 2000 {
		for k, t := range b.seen {
			if now.Sub(t) > 15*time.Minute {
				delete(b.seen, k)
			}
		}
	}
	return false
}

func (b *Bot) event(ctx context.Context, typ, id string, raw json.RawMessage) {
	switch typ {
	case "channel.chat.message":
		var m ChatMessage
		if err := json.Unmarshal(raw, &m); err != nil {
			b.log.Warn("chat message", "err", err)
			return
		}
		b.onChat(ctx, m)
	case "channel.raid":
		b.onRaid(ctx, raw)
	case "channel.moderator.add", "channel.moderator.remove":
		if b.onModerators != nil {
			b.onModerators(ctx)
		}
	default:
		b.econEvent(ctx, typ, id, raw)
	}
}
