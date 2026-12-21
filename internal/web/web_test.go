package web

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/Elchi-dev/hidekobot/internal/bot"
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
		if logins := r.URL.Query()["login"]; len(logins) > 0 {
			out := []twitch.User{}
			for _, l := range logins {
				for _, u := range users {
					if u.Login == l {
						out = append(out, u)
					}
				}
				if l == "lotte9372" {
					out = append(out, twitch.User{ID: "900", Login: "lotte9372", Display: "Lotte9372"})
				}
			}
			json.NewEncoder(w).Encode(map[string]any{"data": out})
			return
		}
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
	for path, want := range map[string]string{"/": "HidekoBot", "/befehle": "!gamble", "/rangliste": "Noch keine Einträge", "/verbinden": "Account verbinden", "/panel": "Mit Twitch anmelden"} {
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
	if b := body(res); res.StatusCode != 404 || !strings.Contains(b, "Nicht gefunden") {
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
	if !strings.Contains(b, "Hallo Elchi_Dev") || !strings.Contains(b, "Voller Zugriff") {
		t.Fatal("panel does not greet the owner")
	}
}

func TestStrangerIsRefused(t *testing.T) {
	e := newEnv(t)
	c := e.client()
	res := e.signIn(c, "/auth/login", "random")
	if b := body(res); res.StatusCode != 403 || !strings.Contains(b, "hat keinen Zugriff auf das Panel") || strings.Contains(b, "Elchi") {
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
	if res := e.signIn(owner, "/auth/connect/bot", "bot"); res.StatusCode != 302 || res.Header.Get("Location") != "/verbinden?ok=bot" {
		t.Fatalf("bot connect: %d %s", res.StatusCode, res.Header.Get("Location"))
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
	if b := body(res); !strings.Contains(b, "Hallo nachtfalter_") || !strings.Contains(b, "<small>Mod</small>") || strings.Contains(b, "/panel/einrichtung") {
		t.Fatal("mod panel")
	}
	// a mod may not disconnect accounts
	u, _ := url.Parse(e.srv.URL)
	var sess string
	for _, ck := range mod.Jar.Cookies(u) {
		if ck.Name == e.app.sessName() {
			sess = ck.Value
		}
	}
	req, _ := http.NewRequest("POST", e.srv.URL+"/panel/disconnect/bot", strings.NewReader("csrf="+csrfFor(sess)))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Origin", e.srv.URL)
	if res, _ := mod.Do(req); res.StatusCode != 403 {
		t.Fatalf("mod disconnect: %d", res.StatusCode)
	}
	// demodded: the session ends at once
	e.st.ReplaceModerators(context.Background(), nil)
	res, _ = mod.Get(e.srv.URL + "/panel")
	if b := body(res); !strings.Contains(b, "Mit Twitch anmelden") {
		t.Fatal("demodded mod kept the panel")
	}
}

func TestConnectWithoutPanelAccess(t *testing.T) {
	e := newEnv(t)
	anyone := e.client()
	// the bot account has no panel access; signing in with it leads to the connect page
	if res := e.signIn(anyone, "/auth/login", "bot"); res.StatusCode != 302 || res.Header.Get("Location") != "/verbinden?hinweis=bot" {
		t.Fatalf("bot login: %d %s", res.StatusCode, res.Header.Get("Location"))
	}
	// connecting needs no session, only the right Twitch account
	if res := e.signIn(anyone, "/auth/connect/bot", "random"); res.StatusCode != 400 {
		t.Fatalf("wrong account: %d", res.StatusCode)
	}
	if _, err := e.st.Token(context.Background(), "bot"); err == nil {
		t.Fatal("a wrong account was stored")
	}
	if res := e.signIn(anyone, "/auth/connect/bot", "bot"); res.StatusCode != 302 {
		t.Fatalf("bot connect: %d", res.StatusCode)
	}
	if tk, err := e.st.Token(context.Background(), "bot"); err != nil || tk.Login != "hidekobot" {
		t.Fatalf("bot token: %+v %v", tk, err)
	}
	res, _ := anyone.Get(e.srv.URL + "/verbinden")
	if b := body(res); !strings.Contains(b, "Erneut verbinden") {
		t.Fatal("connect page does not show the connection")
	}
}

func TestKazuGetsTheWizardOnce(t *testing.T) {
	e := newEnv(t)
	kazu := e.client()
	if res := e.signIn(kazu, "/auth/login", "kazu"); res.Header.Get("Location") != "/panel/einrichtung" {
		t.Fatalf("first login: %s", res.Header.Get("Location"))
	}
	res, _ := kazu.Get(e.srv.URL + "/panel")
	if res.StatusCode != 302 || res.Header.Get("Location") != "/panel/einrichtung" {
		t.Fatalf("panel before setup: %d %s", res.StatusCode, res.Header.Get("Location"))
	}
	res, _ = kazu.Get(e.srv.URL + "/panel/einrichtung")
	b := body(res)
	if res.StatusCode != 200 || !strings.Contains(b, "/mod HidekoBot") {
		t.Fatalf("wizard: %d", res.StatusCode)
	}
	// "Später" must lead out: a link to /panel would come straight back here
	if !strings.Contains(b, `<form method="post" action="/panel/einrichtung/fertig"><input type="hidden" name="csrf"`) || strings.Contains(b, `href="/panel">Später`) {
		t.Fatal("Später does not finish the wizard")
	}
	res, _ = kazu.Get(e.srv.URL + "/panel/einrichtung/status")
	var st setupStatus
	json.NewDecoder(res.Body).Decode(&st)
	res.Body.Close()
	if st.Channel || st.Mod {
		t.Fatalf("status before connecting: %+v", st)
	}
	e.signIn(kazu, "/auth/connect/channel?zurueck=einrichtung", "kazu")
	res, _ = kazu.Get(e.srv.URL + "/panel/einrichtung/status")
	json.NewDecoder(res.Body).Decode(&st)
	res.Body.Close()
	if !st.Channel {
		t.Fatalf("status after connecting: %+v", st)
	}
	u, _ := url.Parse(e.srv.URL)
	var sess string
	for _, ck := range kazu.Jar.Cookies(u) {
		if ck.Name == e.app.sessName() {
			sess = ck.Value
		}
	}
	req, _ := http.NewRequest("POST", e.srv.URL+"/panel/einrichtung/fertig", strings.NewReader("csrf="+csrfFor(sess)))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Origin", e.srv.URL)
	kazu.Do(req)
	res, _ = kazu.Get(e.srv.URL + "/panel")
	if res.StatusCode != 200 {
		t.Fatalf("panel after setup: %d", res.StatusCode)
	}
}

func TestEditCommands(t *testing.T) {
	e := newEnv(t)
	c := e.client()
	e.signIn(c, "/auth/login", "mod")
	// the mod needs the channel's mod list; connect it as the owner first
	owner := e.client()
	e.signIn(owner, "/auth/login", "elchi")
	e.signIn(owner, "/auth/connect/channel", "kazu")
	e.signIn(c, "/auth/login", "mod")
	u, _ := url.Parse(e.srv.URL)
	var sess string
	for _, ck := range c.Jar.Cookies(u) {
		if ck.Name == e.app.sessName() {
			sess = ck.Value
		}
	}
	call := func(path, csrf string, body any) (int, map[string]any) {
		b, _ := json.Marshal(body)
		req, _ := http.NewRequest("POST", e.srv.URL+path, bytes.NewReader(b))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Origin", e.srv.URL)
		req.Header.Set("X-CSRF", csrf)
		res, err := c.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		var out map[string]any
		json.NewDecoder(res.Body).Decode(&out)
		res.Body.Close()
		return res.StatusCode, out
	}
	// a live panel hears about the change
	events, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(events, "GET", e.srv.URL+"/panel/events", nil)
	stream, err := c.Do(req)
	if err != nil || stream.StatusCode != 200 {
		t.Fatalf("events: %v", err)
	}
	defer stream.Body.Close()
	cmd := map[string]any{"name": "!dc", "kind": "info", "group": "Links", "summary": "Kazus Discord", "response": "discord.gg/abc", "level": "everyone", "cooldown": 10, "enabled": true}
	if code, out := call("/panel/api/befehle", csrfFor(sess), cmd); code != 200 {
		t.Fatalf("create: %d %v", code, out)
	}
	sc := bufio.NewScanner(stream.Body)
	heard := false
	for sc.Scan() {
		if sc.Text() == "event: change" {
			heard = true
			break
		}
	}
	if !heard {
		t.Fatal("the panel was not told about the change")
	}
	if code, _ := call("/panel/api/befehle/dc/schalten", "wrong", map[string]bool{"enabled": false}); code != 403 {
		t.Fatalf("switch without csrf: %d", code)
	}
	if code, _ := call("/panel/api/befehle/dc/schalten", csrfFor(sess), map[string]bool{"enabled": false}); code != 200 {
		t.Fatalf("switch: %d", code)
	}
	if got, _ := e.st.Command(context.Background(), "dc"); got.Enabled || got.Group != "Links" {
		t.Fatalf("after switch: %+v", got)
	}
	cmd["summary"] = ""
	if code, out := call("/panel/api/befehle/dc", csrfFor(sess), cmd); code != 400 || !strings.Contains(fmt.Sprint(out["problem"]), "Beschreibung") {
		t.Fatalf("invalid update: %d %v", code, out)
	}
	if code, _ := call("/panel/api/befehle/lurk/loeschen", csrfFor(sess), nil); code != 404 {
		t.Fatalf("deleted a builtin: %d", code)
	}
	if code, _ := call("/panel/api/befehle/dc/loeschen", csrfFor(sess), nil); code != 200 {
		t.Fatalf("delete: %d", code)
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
		if ck.Name == e.app.sessName() {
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

func TestPanelPagesRenderCompletely(t *testing.T) {
	e := newEnv(t)
	c := e.client()
	e.signIn(c, "/auth/login", "elchi")
	for _, path := range []string{"/panel", "/panel/befehle", "/panel/verbindungen", "/panel/zugriff", "/panel/einrichtung", "/verbinden", "/", "/befehle", "/rangliste"} {
		res, err := c.Get(e.srv.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		if b := body(res); res.StatusCode != 200 || !strings.HasSuffix(strings.TrimSpace(b), "</html>") {
			t.Errorf("%s: %d, page cut off (template error?)", path, res.StatusCode)
		}
	}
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

func TestProfilePage(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	e.st.Book(ctx, store.Entry{Who: store.Who{ID: "1", Login: "Anna_", Display: "Anna_"}, Amount: 120, Reason: "follow", Ref: "follow:1"})
	e.st.Grant(ctx, "1", "developer", "")
	noRedirect := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, _ := noRedirect.Get(e.srv.URL + "/p/ANNA_")
	if res.StatusCode != 301 || res.Header.Get("Location") != "/p/@anna_" {
		t.Fatalf("redirect: %d %q", res.StatusCode, res.Header.Get("Location"))
	}
	res, _ = http.Get(e.srv.URL + "/p/@anna_")
	b := body(res)
	for _, want := range []string{"Anna_", "@anna_", "Developer", "120", "Gefolgt", "#1", "</html>"} {
		if !strings.Contains(b, want) {
			t.Errorf("profile misses %q", want)
		}
	}
	for _, path := range []string{"/p/@niemand", "/p/@b%C3%B6se", "/p/@" + strings.Repeat("a", 30)} {
		if res, _ := http.Get(e.srv.URL + path); res.StatusCode != 404 {
			t.Errorf("%s: %d", path, res.StatusCode)
		}
	}
}

// owner signs in as Elchi and returns a JSON caller for the panel API.
func (e *env) owner(who string) func(path string, body any) (int, map[string]any) {
	c := e.client()
	e.signIn(c, "/auth/login", who)
	u, _ := url.Parse(e.srv.URL)
	var sess string
	for _, ck := range c.Jar.Cookies(u) {
		if ck.Name == e.app.sessName() {
			sess = ck.Value
		}
	}
	return func(path string, body any) (int, map[string]any) {
		b, _ := json.Marshal(body)
		req, _ := http.NewRequest("POST", e.srv.URL+path, bytes.NewReader(b))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Origin", e.srv.URL)
		req.Header.Set("X-CSRF", csrfFor(sess))
		res, err := c.Do(req)
		if err != nil {
			e.t.Fatal(err)
		}
		var out map[string]any
		json.NewDecoder(res.Body).Decode(&out)
		res.Body.Close()
		return res.StatusCode, out
	}
}

func TestEconomySettingsAndImport(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	se := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/channels/kazumihideko":
			w.Write([]byte(`{"_id":"abc"}`))
		case r.URL.Path == "/points/abc/watchtime" && r.URL.Query().Get("offset") == "0":
			w.Write([]byte(`{"_total":4,"users":[{"minutes":16940,"username":"nightbot"},{"minutes":10480,"username":"lotte9372"},{"minutes":600,"username":"umbenannt_"},{"minutes":0,"username":"leer"}]}`))
		default:
			w.WriteHeader(404)
		}
	}))
	defer se.Close()
	e.app.seBase = se.URL
	call := e.owner("elchi")
	if code, out := call("/panel/api/economy", map[string]any{"econ_watch": 3, "currency": "Fuchstaler", "txt_first": "Hallo {user}", "econ_say_hype": false}); code != 200 {
		t.Fatalf("save: %d %v", code, out)
	}
	if e.st.Setting(ctx, "econ_watch", "") != "3" || e.st.Setting(ctx, "currency", "") != "Fuchstaler" || e.st.Setting(ctx, "econ_say_hype", "") != "0" {
		t.Fatal("settings not stored")
	}
	if code, out := call("/panel/api/economy", map[string]any{"econ_hype": 50}); code != 400 || out["field"] != "econ_hype" {
		t.Fatalf("out of range: %d %v", code, out)
	}
	code, out := call("/panel/api/economy/import", map[string]any{"channel": "@KazumiHideko"})
	if code != 200 || out["imported"] != float64(1) || out["bots"] != float64(1) || fmt.Sprint(out["missing"]) != "[umbenannt_]" {
		t.Fatalf("import: %d %v", code, out)
	}
	v, _ := e.st.ViewerByLogin(ctx, "lotte9372")
	if v.ImportedMin != 10480 {
		t.Fatalf("imported: %+v", v)
	}
	if res, _ := http.Get(e.srv.URL + "/p/@lotte9372"); !strings.Contains(body(res), "Schon vor HidekoBot") {
		t.Fatal("profile does not show the import")
	}
	// mods may look but not change
	mod := e.owner("mod")
	if code, _ := mod("/panel/api/economy", map[string]any{"econ_watch": 9}); code == 200 {
		t.Fatalf("mod saved economy: %d", code)
	}
}

func TestUserAdmin(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	e.st.Book(ctx, store.Entry{Who: store.Who{ID: "7", Login: "mia", Display: "Mia"}, Amount: 100, Reason: "test"})
	call := e.owner("elchi")
	if code, out := call("/panel/api/nutzer/7", map[string]any{"role": "ignore", "hidden": true}); code != 200 || out["role"] != "ignore" || out["hidden"] != true {
		t.Fatalf("save: %d %v", code, out)
	}
	if code, _ := call("/panel/api/nutzer/7", map[string]any{"role": "admin"}); code != 400 {
		t.Fatal("unknown role")
	}
	for _, c := range []struct {
		mode string
		n    int64
		want float64
	}{{"add", 50, 150}, {"take", 500, 0}, {"set", 42, 42}} {
		if code, out := call("/panel/api/nutzer/7/tokens", map[string]any{"mode": c.mode, "amount": c.n, "reason": "Test"}); code != 200 || out["tokens"] != c.want {
			t.Fatalf("%s %d: %d %v", c.mode, c.n, code, out)
		}
	}
	h, _ := e.st.History(ctx, "7", 1)
	if !strings.HasPrefix(h[0].Note, "Test (") {
		t.Fatalf("note: %q", h[0].Note)
	}
	if code, _ := call("/panel/api/nutzer/7/abzeichen", map[string]any{"badge": "developer", "on": true}); code != 400 {
		t.Fatal("the developer badge was given away")
	}
	if code, _ := call("/panel/api/nutzer/7/abzeichen", map[string]any{"badge": "early", "on": true}); code != 200 {
		t.Fatal("badge")
	}
	if res, _ := http.Get(e.srv.URL + "/p/@mia"); res.StatusCode != 404 {
		t.Fatal("hidden profile is public")
	}
	// the pages render whole
	c := e.client()
	e.signIn(c, "/auth/login", "elchi")
	for _, p := range []string{"/panel/nutzer", "/panel/nutzer/7", "/panel/economy", "/panel/nutzer?q=mi&sort=tokens"} {
		res, _ := c.Get(e.srv.URL + p)
		if b := body(res); res.StatusCode != 200 || !strings.Contains(b, "</html>") {
			t.Fatalf("%s: %d", p, res.StatusCode)
		}
	}
	res, _ := c.Get(e.srv.URL + "/panel/api/nutzer?q=mia")
	var list struct{ Total int }
	json.NewDecoder(res.Body).Decode(&list)
	if list.Total != 1 {
		t.Fatalf("search: %+v", list)
	}
}

// The test run switch: owners only, and it needs the form's CSRF token.
func TestTestRunSwitch(t *testing.T) {
	e := newEnv(t)
	owner := e.client()
	e.signIn(owner, "/auth/login", "elchi")
	e.signIn(owner, "/auth/connect/channel", "kazu")
	mod := e.client()
	e.signIn(mod, "/auth/login", "mod")
	u, _ := url.Parse(e.srv.URL)
	sessOf := func(c *http.Client) string {
		for _, ck := range c.Jar.Cookies(u) {
			if ck.Name == e.app.sessName() {
				return ck.Value
			}
		}
		return ""
	}
	post := func(c *http.Client, form string) int {
		req, _ := http.NewRequest("POST", e.srv.URL+"/panel/testbetrieb", strings.NewReader(form))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.Header.Set("Origin", e.srv.URL)
		res, err := c.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		return res.StatusCode
	}
	ctx := context.Background()
	if code := post(mod, "csrf="+csrfFor(sessOf(mod))+"&an=1"); code != 403 || e.st.Setting(ctx, bot.QuietSetting, "") != "" {
		t.Fatalf("a mod switched the test run on: %d", code)
	}
	if code := post(owner, "an=1"); code == 303 || e.st.Setting(ctx, bot.QuietSetting, "") != "" {
		t.Fatalf("switched without csrf: %d", code)
	}
	if code := post(owner, "csrf="+csrfFor(sessOf(owner))+"&an=1"); code != 303 || e.st.Setting(ctx, bot.QuietSetting, "") == "" {
		t.Fatalf("owner could not switch it on: %d", code)
	}
	if code := post(owner, "csrf="+csrfFor(sessOf(owner))); code != 303 || e.st.Setting(ctx, bot.QuietSetting, "") != "" {
		t.Fatalf("owner could not switch it off: %d", code)
	}
}
