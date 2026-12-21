// Command devtwitch is a stand-in for Twitch's OAuth and Helix endpoints, for running the site
// locally (HIDEKO_DEV=1 TWITCH_AUTH_BASE=http://127.0.0.1:13181 TWITCH_API_BASE=http://127.0.0.1:13181/helix).
// The sign-in page lets you pick who you are; /mod?login=hidekobot makes an account a moderator.
// EventSub webhooks work like on Twitch: creating one sends the challenge to the callback, and
// /chat?als=someone&text=!dc delivers a signed channel.chat.message to it (&kanal=login: only in
// that channel). /chat alone shows
// the chat as the bot sees it. Everyone who wrote is in the chat list (plus /lurk?als=x).
// /event?typ=channel.cheer&als=x&bits=100 (or channel.follow, channel.subscribe&tier=1000,
// channel.subscription.gift&total=5, channel.hype_train.begin, stream.online) sends other events.
package main

import (
	"bytes"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"html"
	"log"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

type user struct {
	ID      string `json:"id"`
	Login   string `json:"login"`
	Display string `json:"display_name"`
	Avatar  string `json:"profile_image_url"`
	Created string `json:"created_at"`
	Bio     string `json:"description"`
}

var users = []user{
	{"100", "elchi_dev", "Elchi_Dev", "", "2019-04-02T18:00:00Z", "Baut Sachen. Unter anderem HidekoBot."},
	{"200", "kazumihideko", "KazumiHideko", "", "2017-09-14T12:00:00Z", "Gemütliche Streams am Abend."},
	{"300", "hidekobot", "HidekoBot", "", "2026-11-30T12:00:00Z", ""},
	{"400", "nachtfalter_", "nachtfalter_", "", "2021-06-21T20:00:00Z", "Immer zu spät wach. Lurkt meistens, schreibt manchmal."},
	{"500", "someone", "someone", "", "2025-01-05T09:00:00Z", ""},
}

type sub struct {
	ID        string            `json:"id"`
	Status    string            `json:"status"`
	Type      string            `json:"type"`
	Version   string            `json:"version"`
	Condition map[string]string `json:"condition"`
	Transport struct {
		Method   string `json:"method"`
		Callback string `json:"callback"`
		Secret   string `json:"secret,omitempty"`
	} `json:"transport"`
	CreatedAt time.Time `json:"created_at"`
}

type said struct {
	At      time.Time
	Who     string
	Text    string
	Channel string // login of the channel it was said in
}

var (
	mu   sync.Mutex
	mods = map[string]bool{"400": true}
	subs []*sub
	chat []said
	live bool                     // /live?an=1 starts a fake stream
	clip = map[string]time.Time{} // clip id -> when it was asked for
	lurk = map[string]bool{}      // logins in the chat list
)

func token() string {
	b := make([]byte, 8)
	rand.Read(b)
	return hex.EncodeToString(b)
}

// deliver posts a signed EventSub message to a subscription's callback, like Twitch does.
func deliver(s *sub, typ string, payload any) (*http.Response, error) {
	body, _ := json.Marshal(payload)
	id, ts := token(), time.Now().UTC().Format(time.RFC3339Nano)
	m := hmac.New(sha256.New, []byte(s.Transport.Secret))
	m.Write([]byte(id + ts))
	m.Write(body)
	req, _ := http.NewRequest("POST", s.Transport.Callback, bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Twitch-Eventsub-Message-Id", id)
	req.Header.Set("Twitch-Eventsub-Message-Timestamp", ts)
	req.Header.Set("Twitch-Eventsub-Message-Signature", "sha256="+hex.EncodeToString(m.Sum(nil)))
	req.Header.Set("Twitch-Eventsub-Message-Type", typ)
	req.Header.Set("Twitch-Eventsub-Subscription-Type", s.Type)
	return http.DefaultClient.Do(req)
}

func public(s *sub) sub {
	c := *s
	c.Transport.Secret = ""
	return c
}

func loginOf(id string) string {
	for _, u := range users {
		if u.ID == id {
			return u.Login
		}
	}
	return id
}

func byLogin(l string) (user, bool) {
	for _, u := range users {
		if u.Login == strings.ToLower(l) {
			return u, true
		}
	}
	return user{}, false
}

func main() {
	addr := "127.0.0.1:13181"
	m := http.NewServeMux()
	m.HandleFunc("GET /oauth2/authorize", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprintf(w, "<h1>Fake Twitch</h1><p>scope: %s</p>", html.EscapeString(q.Get("scope")))
		for _, u := range users {
			back := q.Get("redirect_uri") + "?" + url.Values{"code": {u.Login}, "state": {q.Get("state")}}.Encode()
			fmt.Fprintf(w, `<p><a id="as-%s" href="%s">Anmelden als %s</a></p>`, u.Login, html.EscapeString(back), u.Display)
		}
	})
	m.HandleFunc("POST /oauth2/token", func(w http.ResponseWriter, r *http.Request) {
		r.ParseForm()
		who := r.Form.Get("code")
		if r.Form.Get("grant_type") == "client_credentials" {
			who = "app"
		}
		if r.Form.Get("grant_type") == "refresh_token" {
			who = strings.TrimPrefix(r.Form.Get("refresh_token"), "ref-")
		}
		scopes := strings.Fields("user:bot user:read:chat user:write:chat moderator:manage:banned_users moderator:manage:chat_messages moderator:manage:shoutouts moderator:manage:announcements moderator:read:chatters moderator:read:followers clips:edit channel:bot moderation:read channel:read:subscriptions bits:read channel:read:redemptions")
		json.NewEncoder(w).Encode(map[string]any{"access_token": "tok-" + who, "refresh_token": "ref-" + who, "expires_in": 14400, "scope": scopes})
	})
	m.HandleFunc("GET /helix/users", func(w http.ResponseWriter, r *http.Request) {
		if ls := r.URL.Query()["login"]; len(ls) > 0 {
			out := []user{}
			for _, l := range ls {
				if u, ok := byLogin(l); ok {
					out = append(out, u)
				}
			}
			json.NewEncoder(w).Encode(map[string]any{"data": out})
			return
		}
		u, ok := byLogin(strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer tok-"))
		if !ok {
			w.WriteHeader(401)
			return
		}
		json.NewEncoder(w).Encode(map[string]any{"data": []user{u}})
	})
	m.HandleFunc("GET /helix/moderation/moderators", func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		type mod struct {
			ID    string `json:"user_id"`
			Login string `json:"user_login"`
			Name  string `json:"user_name"`
		}
		out := []mod{}
		for _, u := range users {
			if mods[u.ID] {
				out = append(out, mod{u.ID, u.Login, u.Display})
			}
		}
		json.NewEncoder(w).Encode(map[string]any{"data": out, "pagination": map[string]string{}})
	})
	m.HandleFunc("GET /helix/eventsub/subscriptions", func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		out := []sub{}
		for _, s := range subs {
			out = append(out, public(s))
		}
		mu.Unlock()
		json.NewEncoder(w).Encode(map[string]any{"data": out, "total": len(out), "pagination": map[string]any{}})
	})
	m.HandleFunc("POST /helix/eventsub/subscriptions", func(w http.ResponseWriter, r *http.Request) {
		s := &sub{}
		if err := json.NewDecoder(r.Body).Decode(s); err != nil || s.Transport.Secret == "" {
			http.Error(w, `{"message":"bad subscription"}`, 400)
			return
		}
		s.ID, s.Status, s.CreatedAt = token(), "webhook_callback_verification_pending", time.Now()
		mu.Lock()
		subs = append(subs, s)
		mu.Unlock()
		w.WriteHeader(202)
		json.NewEncoder(w).Encode(map[string]any{"data": []sub{public(s)}})
		go func() {
			time.Sleep(200 * time.Millisecond)
			challenge := token()
			res, err := deliver(s, "webhook_callback_verification", map[string]any{"challenge": challenge, "subscription": public(s)})
			ok := false
			if err == nil {
				var b bytes.Buffer
				b.ReadFrom(res.Body)
				res.Body.Close()
				ok = res.StatusCode == 200 && b.String() == challenge
			}
			mu.Lock()
			if ok {
				s.Status = "enabled"
			} else {
				s.Status = "webhook_callback_verification_failed"
			}
			mu.Unlock()
			log.Printf("eventsub %s %s: %s", s.Type, s.Condition["broadcaster_user_id"], s.Status)
		}()
	})
	m.HandleFunc("DELETE /helix/eventsub/subscriptions", func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		out := subs[:0]
		for _, s := range subs {
			if s.ID != r.URL.Query().Get("id") {
				out = append(out, s)
			}
		}
		subs = out
		mu.Unlock()
		w.WriteHeader(204)
	})
	m.HandleFunc("POST /helix/chat/messages", func(w http.ResponseWriter, r *http.Request) {
		var b struct {
			Broadcaster string `json:"broadcaster_id"`
			Sender      string `json:"sender_id"`
			Message     string `json:"message"`
		}
		json.NewDecoder(r.Body).Decode(&b)
		mu.Lock()
		chat = append(chat, said{time.Now(), "HidekoBot", b.Message, loginOf(b.Broadcaster)})
		mu.Unlock()
		log.Printf("bot says in %s: %s", b.Broadcaster, b.Message)
		json.NewEncoder(w).Encode(map[string]any{"data": []map[string]any{{"message_id": token(), "is_sent": true}}})
	})
	m.HandleFunc("GET /helix/streams", func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		on := live
		mu.Unlock()
		if !on {
			json.NewEncoder(w).Encode(map[string]any{"data": []any{}})
			return
		}
		at := time.Now().Add(-134 * time.Minute).UTC().Format(time.RFC3339)
		json.NewEncoder(w).Encode(map[string]any{"data": []map[string]string{{"id": "dev-stream-1", "started_at": at, "game_name": "Just Chatting", "title": "gemütlich"}}}) // Twitch always sends the id; without it the bot takes the stream for offline
	})
	m.HandleFunc("GET /live", func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		live = r.URL.Query().Get("an") == "1"
		fmt.Fprintf(w, "live: %v\n", live)
		mu.Unlock()
	})
	m.HandleFunc("POST /helix/chat/shoutouts", func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		if !live {
			w.WriteHeader(400)
			w.Write([]byte(`{"message":"The broadcaster is not streaming live"}`))
			return
		}
		log.Printf("shoutout to %s", r.URL.Query().Get("to_broadcaster_id"))
		w.WriteHeader(204)
	})
	m.HandleFunc("POST /helix/clips", func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		if !live {
			w.WriteHeader(404)
			w.Write([]byte(`{"message":"not live"}`))
			return
		}
		id := "Fuchs" + token()[:6]
		clip[id] = time.Now()
		log.Printf("clip %s, %ss, title %q", id, r.URL.Query().Get("duration"), r.URL.Query().Get("title"))
		w.WriteHeader(202)
		json.NewEncoder(w).Encode(map[string]any{"data": []map[string]string{{"id": id, "edit_url": "https://example.invalid"}}})
	})
	m.HandleFunc("GET /helix/clips", func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		id := r.URL.Query().Get("id")
		data := []map[string]string{}
		if at, ok := clip[id]; ok && time.Since(at) > 4*time.Second { // Twitch takes a few seconds
			data = append(data, map[string]string{"id": id, "url": "https://clips.twitch.tv/" + id})
		}
		json.NewEncoder(w).Encode(map[string]any{"data": data})
	})
	m.HandleFunc("GET /helix/channels", func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(map[string]any{"data": []map[string]string{{"game_name": "Just Chatting", "title": "gemütlich"}}})
	})
	m.HandleFunc("GET /helix/channels/followers", func(w http.ResponseWriter, r *http.Request) {
		at := time.Now().AddDate(0, -7, -3).UTC().Format(time.RFC3339)
		json.NewEncoder(w).Encode(map[string]any{"data": []map[string]string{{"followed_at": at}}})
	})
	m.HandleFunc("GET /chat", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if text := q.Get("text"); text != "" {
			u, ok := byLogin(q.Get("als"))
			if !ok {
				http.Error(w, "unknown user", 400)
				return
			}
			badges := []map[string]string{}
			for _, b := range strings.Split(q.Get("badges"), ",") {
				if b != "" {
					id := "1"
					if b == "subscriber" {
						id = "0"
					}
					badges = append(badges, map[string]string{"set_id": b, "id": id, "info": ""})
				}
			}
			// kanal picks the channel the message is written in (default: every channel the bot reads)
			only := ""
			if k := q.Get("kanal"); k != "" {
				c, ok := byLogin(k)
				if !ok {
					http.Error(w, "unknown kanal", 400)
					return
				}
				only = c.ID
			}
			mu.Lock()
			lurk[u.Login] = true
			chat = append(chat, said{time.Now(), u.Display, text, q.Get("kanal")})
			var targets []*sub
			for _, s := range subs {
				if s.Type == "channel.chat.message" && s.Status == "enabled" && (only == "" || s.Condition["broadcaster_user_id"] == only) {
					targets = append(targets, s)
				}
			}
			mu.Unlock()
			for _, s := range targets {
				ev := map[string]any{
					"broadcaster_user_id": s.Condition["broadcaster_user_id"], "chatter_user_id": u.ID, "chatter_user_login": u.Login,
					"chatter_user_name": u.Display, "broadcaster_user_name": "HidekoBot", "message_id": token(), "message": map[string]any{"text": text}, "badges": badges,
					"color": q.Get("farbe"),
				}
				if src := q.Get("quelle"); src != "" {
					ev["source_broadcaster_user_id"] = src
				}
				if res, err := deliver(s, "notification", map[string]any{"subscription": public(s), "event": ev}); err == nil {
					res.Body.Close()
				}
			}
			time.Sleep(300 * time.Millisecond)
		}
		mu.Lock()
		defer mu.Unlock()
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		for _, c := range chat {
			where := ""
			if c.Channel != "" {
				where = " [" + c.Channel + "]"
			}
			fmt.Fprintf(w, "%s%s %s: %s\n", c.At.Format("15:04:05"), where, c.Who, c.Text)
		}
	})
	m.HandleFunc("GET /helix/chat/badges/global", func(w http.ResponseWriter, r *http.Request) {
		v := func(id, title, img string) map[string]string {
			return map[string]string{"id": id, "title": title, "image_url_1x": img + "/1", "image_url_2x": img + "/2", "image_url_4x": img + "/3"}
		}
		json.NewEncoder(w).Encode(map[string]any{"data": []map[string]any{
			{"set_id": "moderator", "versions": []any{v("1", "Moderator", "https://static-cdn.jtvnw.net/badges/v1/3267646d-33f0-4b17-b3df-f923a41db1d0")}},
			{"set_id": "vip", "versions": []any{v("1", "VIP", "https://static-cdn.jtvnw.net/badges/v1/b817aba4-fad8-49e2-b88a-7cc744dfa6ec")}},
			{"set_id": "broadcaster", "versions": []any{v("1", "Broadcaster", "https://static-cdn.jtvnw.net/badges/v1/5527c58c-fb7d-422d-b71b-f309dcb85cc1")}},
			{"set_id": "subscriber", "versions": []any{v("0", "Subscriber", "https://static-cdn.jtvnw.net/badges/v1/5d9f2208-5dd8-11e7-8513-2ff4adfae661")}},
		}})
	})
	m.HandleFunc("GET /helix/chat/badges", func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(map[string]any{"data": []any{}})
	})
	m.HandleFunc("GET /helix/chat/chatters", func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		data := []map[string]string{}
		for l := range lurk {
			if u, ok := byLogin(l); ok {
				data = append(data, map[string]string{"user_id": u.ID, "user_login": u.Login, "user_name": u.Display})
			}
		}
		json.NewEncoder(w).Encode(map[string]any{"data": data, "pagination": map[string]any{}, "total": len(data)})
	})
	m.HandleFunc("GET /lurk", func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		lurk[r.URL.Query().Get("als")] = true
		mu.Unlock()
	})
	m.HandleFunc("GET /event", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		typ := q.Get("typ")
		ev := map[string]any{"broadcaster_user_id": "300", "tier": q.Get("tier"), "is_anonymous": false, "is_gift": false}
		if u, ok := byLogin(q.Get("als")); ok {
			ev["user_id"], ev["user_login"], ev["user_name"] = u.ID, u.Login, u.Display
		}
		for _, k := range []string{"bits", "total"} {
			if v := q.Get(k); v != "" {
				n := 0
				fmt.Sscan(v, &n)
				ev[k] = n
			}
		}
		if typ == "stream.online" {
			ev["id"], ev["started_at"] = "dev-"+token()[:6], time.Now().UTC().Format(time.RFC3339)
		}
		mu.Lock()
		var targets []*sub
		for _, s := range subs {
			if s.Status == "enabled" && s.Type == typ {
				targets = append(targets, s)
			}
		}
		if len(targets) == 0 && len(subs) > 0 {
			// in test mode the bot does not subscribe to Bits and subs; send them anyway
			c := *subs[0]
			c.Type = typ
			targets = append(targets, &c)
		}
		mu.Unlock()
		for _, s := range targets {
			if res, err := deliver(s, "notification", map[string]any{"subscription": public(s), "event": ev}); err == nil {
				res.Body.Close()
				fmt.Fprintf(w, "%s: %d\n", typ, res.StatusCode)
			}
		}
	})
	m.HandleFunc("GET /mod", func(w http.ResponseWriter, r *http.Request) {
		u, ok := byLogin(r.URL.Query().Get("login"))
		if !ok {
			http.Error(w, "unknown login", 400)
			return
		}
		mu.Lock()
		mods[u.ID] = r.URL.Query().Get("aus") == ""
		mu.Unlock()
		fmt.Fprintf(w, "%s mod: %v\n", u.Login, mods[u.ID])
	})
	log.Println("fake twitch on", addr)
	log.Fatal(http.ListenAndServe(addr, m))
}
