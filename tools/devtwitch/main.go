// Command devtwitch is a stand-in for Twitch's OAuth and Helix endpoints, for running the site
// locally (HIDEKO_DEV=1 TWITCH_AUTH_BASE=http://127.0.0.1:13181 TWITCH_API_BASE=http://127.0.0.1:13181/helix).
// The sign-in page lets you pick who you are; /mod?login=hidekobot makes an account a moderator.
package main

import (
	"encoding/json"
	"fmt"
	"html"
	"log"
	"net/http"
	"net/url"
	"strings"
	"sync"
)

type user struct {
	ID      string `json:"id"`
	Login   string `json:"login"`
	Display string `json:"display_name"`
	Avatar  string `json:"profile_image_url"`
}

var users = []user{
	{"100", "elchi_dev", "Elchi_Dev", ""},
	{"200", "kazumihideko", "KazumiHideko", ""},
	{"300", "hidekobot", "HidekoBot", ""},
	{"400", "nachtfalter_", "nachtfalter_", ""},
	{"500", "someone", "someone", ""},
}

var (
	mu   sync.Mutex
	mods = map[string]bool{"400": true}
)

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
		if l := r.URL.Query().Get("login"); l != "" {
			u, ok := byLogin(l)
			if !ok {
				json.NewEncoder(w).Encode(map[string]any{"data": []user{}})
				return
			}
			json.NewEncoder(w).Encode(map[string]any{"data": []user{u}})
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
