package web

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/Elchi-dev/hidekobot/internal/config"
	"github.com/Elchi-dev/hidekobot/internal/secret"
	"github.com/Elchi-dev/hidekobot/internal/store"
	"github.com/Elchi-dev/hidekobot/internal/twitch"
)

// fakeTwitch answers OAuth and Helix: the code names the user who signs in.
func fakeTwitch(t *testing.T) *httptest.Server {
	users := map[string]twitch.User{
		"elchi":  {ID: "100", Login: "elchi_dev", Display: "Elchi_Dev"},
		"kazu":   {ID: "200", Login: "kazumihideko", Display: "KazumiHideko"},
		"bot":    {ID: "300", Login: "hidekobot", Display: "HidekoBot"},
		"mod":    {ID: "400", Login: "nachtfalter_", Display: "nachtfalter_"},
		"random": {ID: "500", Login: "someone", Display: "someone"},
	}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /oauth2/token", func(w http.ResponseWriter, r *http.Request) {
		r.ParseForm()
		code := r.Form.Get("code")
		if r.Form.Get("grant_type") == "client_credentials" {
			code = "app"
		}
		json.NewEncoder(w).Encode(map[string]any{"access_token": "tok-" + code, "refresh_token": "ref-" + code, "expires_in": 3600, "scope": twitch.BotScopes})
	})
	mux.HandleFunc("GET /helix/users", func(w http.ResponseWriter, r *http.Request) {
		who := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer tok-")
		u, ok := users[who]
		if !ok {
			w.WriteHeader(401)
			return
		}
		json.NewEncoder(w).Encode(map[string]any{"data": []twitch.User{u}})
	})
	mux.HandleFunc("GET /helix/moderation/moderators", func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(map[string]any{"data": []twitch.Mod{{ID: "400", Login: "nachtfalter_", Display: "nachtfalter_"}}, "pagination": map[string]string{}})
	})
	ts := httptest.NewServer(mux)
	t.Cleanup(ts.Close)
	return ts
}

type env struct {
	t   *testing.T
	srv *httptest.Server
	st  *store.Store
	app *Server
}

func newEnv(t *testing.T) *env {
	t.Helper()
	ctx := context.Background()
	st, err := store.OpenMemory(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	ft := fakeTwitch(t)
	tw := twitch.New("cid", "csecret")
	tw.AuthBase, tw.APIBase = ft.URL, ft.URL+"/helix"
	box, _ := secret.New(bytes.Repeat([]byte{1}, 32))
	cfg := &config.Config{Owners: []string{"elchi_dev", "kazumihideko"}, BotLogin: "hidekobot", ChannelLogin: "kazumihideko", Commit: "test"}
	app, err := New(cfg, st, tw, box, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(app.Handler())
	t.Cleanup(srv.Close)
	cfg.PublicURL = srv.URL
	return &env{t: t, srv: srv, st: st, app: app}
}

func (e *env) client() *http.Client {
	jar, _ := cookiejar.New(nil)
	return &http.Client{Jar: jar, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
}

// signIn runs the OAuth dance for purpose (login, bot, channel) as the given fake user.
func (e *env) signIn(c *http.Client, path, who string) *http.Response {
	e.t.Helper()
	res, err := c.Get(e.srv.URL + path)
	if err != nil {
		e.t.Fatal(err)
	}
	res.Body.Close()
	loc, _ := url.Parse(res.Header.Get("Location"))
	if loc == nil || loc.Query().Get("state") == "" {
		return res
	}
	res, err = c.Get(e.srv.URL + "/auth/callback?code=" + who + "&state=" + loc.Query().Get("state"))
	if err != nil {
		e.t.Fatal(err)
	}
	return res
}

func body(res *http.Response) string {
	b, _ := io.ReadAll(res.Body)
	res.Body.Close()
	return string(b)
}

func TestPublicPages(t *testing.T) {
	e := newEnv(t)
	for path, want := range map[string]string{"/": "HidekoBot", "/befehle": "!gamble", "/rangliste": "Noch ist alles offen", "/panel": "Mit Twitch anmelden"} {
		res, err := http.Get(e.srv.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		b := body(res)
		if res.StatusCode != 200 || !strings.Contains(b, want) {
			t.Errorf("%s: %d, %q missing", path, res.StatusCode, want)
		}
		if csp := res.Header.Get("Content-Security-Policy"); !strings.Contains(csp, "script-src 'self'") || strings.Contains(csp, "unsafe-inline") {
			t.Errorf("%s: csp %q", path, csp)
		}
	}
	res, _ := http.Get(e.srv.URL + "/gibts-nicht")
	if b := body(res); res.StatusCode != 404 || !strings.Contains(b, "Hier ist nichts") {
		t.Errorf("404 page: %d", res.StatusCode)
	}
}

func TestOwnerSignsIn(t *testing.T) {
	e := newEnv(t)
	c := e.client()
	res := e.signIn(c, "/auth/login", "elchi")
	if res.StatusCode != 302 || res.Header.Get("Location") != "/panel" {
		t.Fatalf("login: %d %s", res.StatusCode, res.Header.Get("Location"))
	}
	res, _ = c.Get(e.srv.URL + "/panel")
	b := body(res)
	if !strings.Contains(b, "Hallo Elchi_Dev") || !strings.Contains(b, "Du hast hier alle Rechte") {
		t.Fatal("panel does not greet the owner")
	}
}

func TestStrangerIsRefused(t *testing.T) {
	e := newEnv(t)
	c := e.client()
	res := e.signIn(c, "/auth/login", "random")
	if b := body(res); res.StatusCode != 403 || !strings.Contains(b, "nur für Kazu, Elchi und Kazus Mods") {
		t.Fatalf("stranger: %d", res.StatusCode)
	}
	res, _ = c.Get(e.srv.URL + "/panel")
	if b := body(res); !strings.Contains(b, "Mit Twitch anmelden") {
		t.Fatal("stranger got a session")
	}
}

func TestStateMustMatch(t *testing.T) {
	e := newEnv(t)
	c := e.client()
	c.Get(e.srv.URL + "/auth/login")
	res, _ := c.Get(e.srv.URL + "/auth/callback?code=elchi&state=forged")
	if res.StatusCode != 400 {
		t.Fatalf("forged state: %d", res.StatusCode)
	}
}

func TestConnectAndModerators(t *testing.T) {
	e := newEnv(t)
	owner := e.client()
	e.signIn(owner, "/auth/login", "elchi")

	// the wrong account for the bot is refused, the right one is stored sealed
	if res := e.signIn(owner, "/auth/connect/bot", "random"); res.StatusCode != 400 {
		t.Fatalf("wrong bot account: %d", res.StatusCode)
	}
	if res := e.signIn(owner, "/auth/connect/bot", "bot"); res.StatusCode != 302 {
		t.Fatalf("bot connect: %d", res.StatusCode)
	}
	tk, err := e.st.Token(context.Background(), "bot")
	if err != nil || tk.Login != "hidekobot" || bytes.Contains(tk.Access, []byte("tok-bot")) {
		t.Fatalf("bot token stored badly: %+v %v", tk, err)
	}
	access, _, err := e.app.Access(context.Background(), "bot")
	if err != nil || access != "tok-bot" {
		t.Fatalf("access: %q %v", access, err)
	}

	// connecting the channel syncs the moderators; a mod may then sign in
	if res := e.signIn(owner, "/auth/connect/channel", "kazu"); res.StatusCode != 302 {
		t.Fatalf("channel connect: %d", res.StatusCode)
	}
	mod := e.client()
	if res := e.signIn(mod, "/auth/login", "mod"); res.StatusCode != 302 {
		t.Fatalf("mod login: %d", res.StatusCode)
	}
	res, _ := mod.Get(e.srv.URL + "/panel")
	if b := body(res); !strings.Contains(b, "Du bist hier als Mod von Kazu") {
		t.Fatal("mod panel")
	}
	// a mod may not connect accounts
	res, _ = mod.Get(e.srv.URL + "/auth/connect/bot")
	if res.StatusCode != 403 {
		t.Fatalf("mod connect: %d", res.StatusCode)
	}
	// demodded: the session ends at once
	e.st.ReplaceModerators(context.Background(), nil)
	res, _ = mod.Get(e.srv.URL + "/panel")
	if b := body(res); !strings.Contains(b, "Mit Twitch anmelden") {
		t.Fatal("demodded mod kept the panel")
	}
}

func TestLogoutNeedsCSRFAndOrigin(t *testing.T) {
	e := newEnv(t)
	c := e.client()
	e.signIn(c, "/auth/login", "elchi")
	post := func(form url.Values, origin string) {
		req, _ := http.NewRequest("POST", e.srv.URL+"/auth/logout", strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		if origin != "" {
			req.Header.Set("Origin", origin)
		}
		res, _ := c.Do(req)
		res.Body.Close()
	}
	post(url.Values{"csrf": {"x"}}, "https://evil.example")
	res, _ := c.Get(e.srv.URL + "/panel")
	if b := body(res); !strings.Contains(b, "Hallo") {
		t.Fatal("cross-site logout worked")
	}
	u, _ := url.Parse(e.srv.URL)
	var sess string
	for _, ck := range c.Jar.Cookies(u) {
		if ck.Name == sessionCookie {
			sess = ck.Value
		}
	}
	post(url.Values{"csrf": {csrfFor(sess)}}, e.srv.URL)
	res, _ = c.Get(e.srv.URL + "/panel")
	if b := body(res); !strings.Contains(b, "Mit Twitch anmelden") {
		t.Fatal("logout did not end the session")
	}
}

func TestLeaderboardAPIAndStream(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	e.st.AddTokens(ctx, "1", "a", "Anna", 50)
	e.st.AddTokens(ctx, "2", "b", "Ben", 80)
	res, _ := http.Get(e.srv.URL + "/api/v1/leaderboard")
	var lb struct {
		Currency string
		Ranks    []store.Rank
	}
	json.NewDecoder(res.Body).Decode(&lb)
	res.Body.Close()
	if lb.Currency != "Tokens" || len(lb.Ranks) != 2 || lb.Ranks[0].Display != "Ben" {
		t.Fatalf("leaderboard: %+v", lb)
	}
	sctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(sctx, "GET", e.srv.URL+"/api/v1/leaderboard/stream", nil)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	sc := bufio.NewScanner(res.Body)
	got := 0
	for sc.Scan() {
		if strings.HasPrefix(sc.Text(), "data: [") {
			got++
			if got == 1 {
				e.st.AddTokens(ctx, "1", "a", "Anna", 100)
				e.app.Hub().Notify()
			} else {
				if !strings.Contains(sc.Text(), `"name":"Anna","tokens":150`) {
					t.Fatalf("second event: %s", sc.Text())
				}
				return
			}
		}
	}
	t.Fatal("stream ended before the update")
}

func TestHealth(t *testing.T) {
	e := newEnv(t)
	res, _ := http.Get(e.srv.URL + "/healthz")
	if b := body(res); res.StatusCode != 200 || !strings.Contains(b, `"status":"ok"`) {
		t.Fatalf("health: %d %s", res.StatusCode, b)
	}
}

func TestThousands(t *testing.T) {
	for n, want := range map[int64]string{0: "0", 999: "999", 1000: "1.000", 4820: "4.820", 1234567: "1.234.567", -1500: "-1.500"} {
		if got := thousands(n); got != want {
			t.Errorf("%d: %q", n, got)
		}
	}
}
