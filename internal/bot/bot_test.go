package bot

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Elchi-dev/hidekobot/internal/store"
	"github.com/Elchi-dev/hidekobot/internal/twitch"
)

type sent struct{ Broadcaster, Sender, Text, Reply string }

type fake struct {
	mu        sync.Mutex
	sent      []sent
	subs      []twitch.Subscription
	live      bool
	shoutouts []string // to_broadcaster_id
	clips     int
	chatters  []map[string]string
	followers map[string]string // user id -> followed_at
	announced []string
	streaming string // the user id whose stream is live for /helix/streams
}

func (f *fake) server(t *testing.T) *httptest.Server {
	m := http.NewServeMux()
	m.HandleFunc("POST /oauth2/token", func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(map[string]any{"access_token": "app", "expires_in": 3600})
	})
	m.HandleFunc("POST /helix/chat/messages", func(w http.ResponseWriter, r *http.Request) {
		var b struct {
			Broadcaster string `json:"broadcaster_id"`
			Sender      string `json:"sender_id"`
			Message     string `json:"message"`
			Reply       string `json:"reply_parent_message_id"`
			Source      bool   `json:"for_source_only"`
		}
		json.NewDecoder(r.Body).Decode(&b)
		if !b.Source {
			t.Error("message sent without for_source_only")
		}
		f.mu.Lock()
		f.sent = append(f.sent, sent{b.Broadcaster, b.Sender, b.Message, b.Reply})
		f.mu.Unlock()
		json.NewEncoder(w).Encode(map[string]any{"data": []map[string]any{{"message_id": "x", "is_sent": true}}})
	})
	m.HandleFunc("GET /helix/eventsub/subscriptions", func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		json.NewEncoder(w).Encode(map[string]any{"data": f.subs, "pagination": map[string]any{}})
	})
	m.HandleFunc("POST /helix/eventsub/subscriptions", func(w http.ResponseWriter, r *http.Request) {
		var s twitch.Subscription
		json.NewDecoder(r.Body).Decode(&s)
		s.ID, s.Status, s.Transport.Secret = "sub-"+s.Type+"-"+s.Condition["broadcaster_user_id"]+s.Condition["to_broadcaster_user_id"], "enabled", "" // unique like Twitch's
		f.mu.Lock()
		f.subs = append(f.subs, s)
		f.mu.Unlock()
		json.NewEncoder(w).Encode(map[string]any{"data": []twitch.Subscription{s}})
	})
	m.HandleFunc("DELETE /helix/eventsub/subscriptions", func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		id := r.URL.Query().Get("id")
		out := f.subs[:0]
		for _, s := range f.subs {
			if s.ID != id {
				out = append(out, s)
			}
		}
		f.subs = out
		w.WriteHeader(204)
	})
	m.HandleFunc("GET /helix/users", func(w http.ResponseWriter, r *http.Request) {
		data := []map[string]string{}
		if l := r.URL.Query().Get("login"); l == "anga" || l == "hidekobot" {
			id := map[string]string{"anga": "700", "hidekobot": "300"}[l]
			data = append(data, map[string]string{"id": id, "login": l, "display_name": strings.ToUpper(l[:1]) + l[1:]})
		}
		json.NewEncoder(w).Encode(map[string]any{"data": data})
	})
	m.HandleFunc("GET /helix/channels/followers", func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		data := []map[string]string{}
		if at, ok := f.followers[r.URL.Query().Get("user_id")]; ok {
			data = append(data, map[string]string{"followed_at": at})
		}
		json.NewEncoder(w).Encode(map[string]any{"data": data})
	})
	m.HandleFunc("POST /helix/chat/announcements", func(w http.ResponseWriter, r *http.Request) {
		var b struct{ Message string }
		json.NewDecoder(r.Body).Decode(&b)
		f.mu.Lock()
		f.announced = append(f.announced, b.Message)
		f.mu.Unlock()
		w.WriteHeader(204)
	})
	m.HandleFunc("GET /helix/chat/chatters", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("moderator_id") != "300" {
			t.Error("chatters without the bot as moderator")
		}
		f.mu.Lock()
		defer f.mu.Unlock()
		json.NewEncoder(w).Encode(map[string]any{"data": f.chatters, "pagination": map[string]any{}})
	})
	m.HandleFunc("GET /helix/streams", func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		on := f.streaming == r.URL.Query().Get("user_id")
		f.mu.Unlock()
		if on {
			json.NewEncoder(w).Encode(map[string]any{"data": []map[string]any{{"id": "kazu-stream-1", "started_at": time.Now().Add(-time.Hour).Format(time.RFC3339), "game_name": "Minecraft", "title": "Hallo"}}})
			return
		}
		json.NewEncoder(w).Encode(map[string]any{"data": []any{}})
	})
	m.HandleFunc("GET /helix/channels", func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(map[string]any{"data": []map[string]string{{"game_name": "League of Legends"}}})
	})
	m.HandleFunc("POST /helix/chat/shoutouts", func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		if r.URL.Query().Get("moderator_id") != "300" {
			t.Error("shoutout without the bot as moderator")
		}
		if !f.live {
			w.WriteHeader(400)
			w.Write([]byte(`{"message":"The broadcaster is not streaming live"}`))
			return
		}
		f.shoutouts = append(f.shoutouts, r.URL.Query().Get("to_broadcaster_id"))
		w.WriteHeader(204)
	})
	m.HandleFunc("POST /helix/clips", func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		if !f.live {
			w.WriteHeader(404)
			w.Write([]byte(`{"message":"not live"}`))
			return
		}
		if r.URL.Query().Get("duration") != "60" {
			t.Errorf("clip duration %q", r.URL.Query().Get("duration"))
		}
		f.clips++
		w.WriteHeader(202)
		json.NewEncoder(w).Encode(map[string]any{"data": []map[string]string{{"id": "Fuchs", "edit_url": "x"}}})
	})
	m.HandleFunc("GET /helix/clips", func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(map[string]any{"data": []map[string]string{{"id": "Fuchs", "url": "https://clips.twitch.tv/Fuchs"}}})
	})
	ts := httptest.NewServer(m)
	t.Cleanup(ts.Close)
	return ts
}

// messages are the bot's answers; the line for the first chatter of a stream is left out
// (TestEconomy checks it), so command tests count only what the commands said.
func (f *fake) messages() []sent {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []sent
	for _, m := range f.sent {
		if !strings.Contains(m.Text, "ist heute als Erstes im Chat") {
			out = append(out, m)
		}
	}
	return out
}

func (f *fake) all() []sent {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]sent(nil), f.sent...)
}

func setup(t *testing.T) (*Bot, *fake, *store.Store) {
	t.Helper()
	ctx := context.Background()
	st, err := store.OpenMemory(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	f := &fake{}
	srv := f.server(t)
	tw := twitch.New("cid", "sec")
	tw.AuthBase, tw.APIBase = srv.URL, srv.URL+"/helix"
	st.SaveToken(ctx, store.Token{Kind: "bot", UserID: "300", Login: "hidekobot", Access: []byte("a"), Refresh: []byte("r"), ExpiresAt: time.Now().Add(time.Hour)})
	access := func(ctx context.Context, kind string) (string, store.Token, error) {
		tok, err := st.Token(ctx, kind)
		return "user-" + kind, tok, err
	}
	b, err := New(st, tw, slog.New(slog.NewTextHandler(io.Discard, nil)), access, "https://hideko.example", bytes.Repeat([]byte{7}, 32), nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := b.sync(ctx); err != nil {
		t.Fatal(err)
	}
	return b, f, st
}

func (b *Bot) post(t *testing.T, typ, id string, payload any) *httptest.ResponseRecorder {
	t.Helper()
	body, _ := json.Marshal(payload)
	ts := b.now().UTC().Format(time.RFC3339Nano)
	m := hmac.New(sha256.New, []byte(b.secret))
	m.Write([]byte(id + ts))
	m.Write(body)
	req := httptest.NewRequest("POST", "/eventsub", bytes.NewReader(body))
	req.Header.Set("Twitch-Eventsub-Message-Id", id)
	req.Header.Set("Twitch-Eventsub-Message-Timestamp", ts)
	req.Header.Set("Twitch-Eventsub-Message-Signature", "sha256="+hex.EncodeToString(m.Sum(nil)))
	req.Header.Set("Twitch-Eventsub-Message-Type", typ)
	rec := httptest.NewRecorder()
	b.ServeHTTP(rec, req)
	return rec
}

var seq int

func chat(user, text string, badges ...string) map[string]any {
	seq++
	bs := []map[string]string{}
	for _, b := range badges {
		bs = append(bs, map[string]string{"set_id": b})
	}
	return map[string]any{"subscription": map[string]string{"type": "channel.chat.message"}, "event": map[string]any{
		"broadcaster_user_id": "300", "chatter_user_id": "u-" + user, "chatter_user_login": strings.ToLower(user), "chatter_user_name": user,
		"broadcaster_user_name": "HidekoBot", "message_id": "m" + string(rune('a'+seq)), "message": map[string]string{"text": text}, "badges": bs}}
}

func waitSent(t *testing.T, f *fake, n int) []sent {
	t.Helper()
	for i := 0; i < 100; i++ {
		if got := f.messages(); len(got) >= n {
			return got
		}
		time.Sleep(10 * time.Millisecond)
	}
	return f.messages()
}

func TestTestModeSubscribesToItsOwnChat(t *testing.T) {
	b, f, _ := setup(t)
	s := b.Status()
	if !s.TestMode || s.Channel != "hidekobot" || !s.Ready {
		t.Fatalf("status: %+v", s)
	}
	if len(f.subs) != 4 || f.subs[0].Condition["broadcaster_user_id"] != "300" || f.subs[0].Transport.Callback != "https://hideko.example/eventsub" {
		t.Fatalf("subs: %+v", f.subs)
	}
	// once Kazu connects, the bot moves to her channel and drops the old subscription
	b.st.SaveToken(context.Background(), store.Token{Kind: "channel", UserID: "200", Login: "kazumihideko", Access: []byte("a"), Refresh: []byte("r"), ExpiresAt: time.Now().Add(time.Hour)})
	b.sync(context.Background())
	for _, sub := range f.subs {
		if sub.Condition["broadcaster_user_id"] == "300" {
			t.Fatal("old test mode subscription kept")
		}
	}
	if s := b.Status(); s.TestMode || s.Channel != "kazumihideko" || len(f.subs) != 13 {
		t.Fatalf("after connect: %+v %d", s, len(f.subs))
	}
}

// chatIn is a chat message in another channel than the bot's own (Kazu's is 200).
func chatIn(channel, user, text string) map[string]any {
	m := chat(user, text)
	m["event"].(map[string]any)["broadcaster_user_id"] = channel
	return m
}

// The test run: Tokens come from Kazu's channel, but HidekoBot writes nothing there. Commands
// work in its own channel, and what it would say in Kazu's chat goes there, without a reply.
func TestQuietRun(t *testing.T) {
	b, f, st := setup(t)
	ctx := context.Background()
	st.SaveCommand(ctx, store.Command{Name: "dc", Kind: "info", Summary: "Discord", Response: "Discord: discord.gg/kazu", Level: "everyone", Reply: "reply", Enabled: true}, true)
	f.mu.Lock()
	f.streaming = "200"
	f.mu.Unlock()
	st.SaveToken(ctx, store.Token{Kind: "channel", UserID: "200", Login: "kazumihideko", Access: []byte("a"), Refresh: []byte("r"), ExpiresAt: time.Now().Add(time.Hour)})
	st.SetSetting(ctx, QuietSetting, "2026-12-21T12:00:00Z")
	b.sync(ctx)
	s := b.Status()
	if !s.Quiet || s.TestMode || s.Channel != "kazumihideko" || s.Talk != "hidekobot" {
		t.Fatalf("status: %+v", s)
	}
	chats := map[string]bool{}
	for _, sub := range f.subs {
		if sub.Type == "channel.chat.message" {
			chats[sub.Condition["broadcaster_user_id"]] = true
		}
	}
	if !chats["200"] || !chats["300"] || len(f.subs) != 14 {
		t.Fatalf("subscriptions: %v, %d in all", chats, len(f.subs))
	}
	// Kazu's chat: the first message earns and would get the first-chatter line; !dc is not answered
	b.post(t, "notification", "q1", chatIn("200", "Anna", "hallo"))
	b.post(t, "notification", "q2", chatIn("200", "Anna", "!dc"))
	wait(t, func() bool { return tokens(t, st, "u-Anna") == 70 })
	if got := tokens(t, st, "u-Anna"); got != 70 {
		t.Fatalf("Anna earned %d in Kazu's channel", got)
	}
	// the bot's own channel: !dc is answered there, as a reply, and earns nothing
	b.post(t, "notification", "q3", chat("Ben", "!dc"))
	got := waitSent(t, f, 1)
	wait(t, func() bool { return len(f.all()) >= 2 })
	for _, m := range f.all() {
		if m.Broadcaster != "300" {
			t.Fatalf("wrote in Kazu's channel: %+v", m)
		}
	}
	if len(got) != 1 || got[0].Text != "Discord: discord.gg/kazu" || got[0].Reply == "" {
		t.Fatalf("answers in the test channel: %+v", got)
	}
	for _, m := range f.all() {
		if strings.Contains(m.Text, "als Erstes") && m.Reply != "" {
			t.Fatalf("first-chatter line replies to a message from Kazu's chat: %+v", m)
		}
	}
	if tokens(t, st, "u-Ben") != 0 {
		t.Fatal("the test channel earned Tokens")
	}
	notes := ""
	for _, l := range b.Lines() {
		notes += l.Note + "|"
	}
	if !strings.Contains(notes, "Testbetrieb: Befehle nur in twitch.tv/hidekobot") || !strings.Contains(notes, "Im Testkanal hidekobot") {
		t.Fatalf("panel notes: %s", notes)
	}
	// switched off: back to Kazu's channel only
	st.SetSetting(ctx, QuietSetting, "")
	b.sync(ctx)
	if s := b.Status(); s.Quiet || s.Talk != "kazumihideko" || len(f.subs) != 13 {
		t.Fatalf("after switching off: %+v %d", s, len(f.subs))
	}
}

func TestWebhookSecurity(t *testing.T) {
	b, _, _ := setup(t)
	rec := b.post(t, "webhook_callback_verification", "v1", map[string]any{"challenge": "pong"})
	if rec.Code != 200 || rec.Body.String() != "pong" {
		t.Fatalf("challenge: %d %q", rec.Code, rec.Body.String())
	}
	req := httptest.NewRequest("POST", "/eventsub", strings.NewReader(`{"challenge":"x"}`))
	req.Header.Set("Twitch-Eventsub-Message-Id", "a")
	req.Header.Set("Twitch-Eventsub-Message-Timestamp", time.Now().UTC().Format(time.RFC3339))
	req.Header.Set("Twitch-Eventsub-Message-Signature", "sha256=00")
	req.Header.Set("Twitch-Eventsub-Message-Type", "webhook_callback_verification")
	rec = httptest.NewRecorder()
	b.ServeHTTP(rec, req)
	if rec.Code != 403 {
		t.Fatalf("unsigned call: %d", rec.Code)
	}
}

func TestCommands(t *testing.T) {
	b, f, st := setup(t)
	ctx := context.Background()
	st.SaveCommand(ctx, store.Command{Name: "dc", Kind: "info", Summary: "Discord", Response: "Discord: discord.gg/kazu, {user}", Level: "everyone", Cooldown: 30, UserCooldown: 60, Aliases: []string{"discord"}, Reply: "reply", Enabled: true}, true)
	st.SaveCommand(ctx, store.Command{Name: "secret", Kind: "mods", Summary: "x", Response: "nur für Mods", Level: "mod", Enabled: true}, true)

	b.post(t, "notification", "n1", chat("Anna", "!discord"))
	got := waitSent(t, f, 1)
	if len(got) != 1 || got[0].Text != "Discord: discord.gg/kazu, Anna" || got[0].Reply == "" || got[0].Broadcaster != "300" || got[0].Sender != "300" {
		t.Fatalf("alias with reply: %+v", got)
	}
	// the same message id again is ignored, and the cooldown holds for everyone else
	b.post(t, "notification", "n1", chat("Anna", "!dc"))
	b.post(t, "notification", "n2", chat("Ben", "!dc"))
	// mods have no cooldown and may use mod commands; others may not
	b.post(t, "notification", "n3", chat("Mia", "!dc", "moderator"))
	b.post(t, "notification", "n4", chat("Ben", "!secret"))
	b.post(t, "notification", "n5", chat("Mia", "!secret", "moderator"))
	got = waitSent(t, f, 3)
	time.Sleep(50 * time.Millisecond)
	got = f.messages()
	if len(got) != 3 || got[1].Text != "Discord: discord.gg/kazu, Mia" || got[2].Text != "nur für Mods" {
		t.Fatalf("cooldown and levels: %+v", got)
	}
	// Shared Chat: a message from the partner channel gets nothing
	m := chat("Partner", "!secret", "moderator")
	m["event"].(map[string]any)["source_broadcaster_user_id"] = "999"
	b.post(t, "notification", "n6", m)
	time.Sleep(50 * time.Millisecond)
	if len(f.messages()) != 3 {
		t.Fatal("answered a Shared Chat message from the partner channel")
	}
	lines := b.Lines()
	if last := lines[len(lines)-1]; !last.Shared {
		t.Fatalf("shared message not marked: %+v", last)
	}
	// the built-ins that run already
	st.AddTokens(ctx, "u-Lea", "lea", "Lea", 1200)
	b.post(t, "notification", "n7", chat("Lea", "!tokens"))
	got = waitSent(t, f, 4)
	if got[3].Text != "@Lea du hast 1.220 Tokens, Platz 1. hideko.example/p/lea" {
		t.Fatalf("tokens: %q", got[3].Text)
	}
}

func TestDuration(t *testing.T) {
	for d, want := range map[time.Duration]string{30 * time.Second: "gerade eben", 61 * time.Minute: "1 Stunde 1 Minute", 134 * time.Minute: "2 Stunden 14 Minuten", 400 * 24 * time.Hour: "1 Jahr 1 Monat"} {
		if got := duration(d); got != want {
			t.Errorf("%v: %q", d, got)
		}
	}
}

func TestShoutoutAndClip(t *testing.T) {
	b, f, _ := setup(t)
	clipWait, clipPoll = time.Second, 10*time.Millisecond
	mod := func(text string) map[string]any { return chat("Mia", text, "moderator") }

	// offline: the chat shoutout still goes out, Twitch's own one cannot
	b.post(t, "notification", "s1", mod("!so @Anga"))
	got := waitSent(t, f, 1)
	if want := "Schaut unbedingt bei Anga vorbei! Zuletzt gestreamt: League of Legends · twitch.tv/anga"; len(got) != 1 || got[0].Text != want {
		t.Fatalf("offline shoutout: %+v", got)
	}
	b.post(t, "notification", "s2", mod("!so niemand_hier"))
	b.post(t, "notification", "s3", mod("!clip"))
	got = waitSent(t, f, 3)
	if got[1].Text != "@Mia Einen Kanal namens niemand_hier gibt es auf Twitch nicht." || got[2].Text != "@Mia HidekoBot ist gerade nicht live, da gibt es nichts zu clippen." {
		t.Fatalf("errors: %+v", got[1:])
	}

	// live: Twitch's Shoutout is sent and the clip link comes once Twitch has it
	f.mu.Lock()
	f.live = true
	f.mu.Unlock()
	b.post(t, "notification", "s4", mod("!so anga"))
	b.post(t, "notification", "s5", mod("!clip was für ein Fail"))
	got = waitSent(t, f, 5)
	f.mu.Lock()
	so, clips := f.shoutouts, f.clips
	f.mu.Unlock()
	if len(so) != 1 || so[0] != "700" || clips != 1 {
		t.Fatalf("shoutouts %v clips %d", so, clips)
	}
	if last := got[len(got)-1].Text; last != "Mia hat die letzten 60 Sekunden geclippt: https://clips.twitch.tv/Fuchs" {
		t.Fatalf("clip message: %q", last)
	}
	for _, l := range b.Lines() {
		if l.Text == "!so anga" && l.Note != "Twitch-Shoutout an Anga gesendet" {
			t.Fatalf("shoutout note: %q", l.Note)
		}
	}
}
