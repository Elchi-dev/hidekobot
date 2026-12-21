// Package web serves the public site, the panel and the API.
package web

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"embed"
	"encoding/base64"
	"encoding/json"
	"html/template"
	"io/fs"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Elchi-dev/hidekobot/internal/bot"
	"github.com/Elchi-dev/hidekobot/internal/config"
	"github.com/Elchi-dev/hidekobot/internal/secret"
	"github.com/Elchi-dev/hidekobot/internal/store"
	"github.com/Elchi-dev/hidekobot/internal/twitch"
)

//go:embed assets
var assets embed.FS

const (
	sessionCookie = "__Host-hideko"
	oauthCookie   = "__Host-hideko-oauth"
	meCookie      = "__Host-hideko-me" // a viewer signed in on the site; panel access is the other cookie
	themeCookie   = "hideko-theme"
	sessionTTL    = 30 * 24 * time.Hour
)

// berlin is Kazu's time zone, for times shown in the panel.
var berlin = func() *time.Location {
	if l, err := time.LoadLocation("Europe/Berlin"); err == nil {
		return l
	}
	return time.FixedZone("CET", 3600)
}()

type Server struct {
	cfg   *config.Config
	st    *store.Store
	tw    *twitch.Client
	box   *secret.Box
	log   *slog.Logger
	tpl   map[string]*template.Template
	hub   *Hub
	panel *Hub // wakes open panels when something they show changed
	chat  *Hub // wakes open panels when the bot saw a chat line
	bot   *bot.Bot
	stat  http.Handler
	now   func() time.Time

	seBase string // StreamElements API, for the watch time import

	badgeMu   sync.Mutex
	badges    map[string]twitch.ChatBadge // Twitch chat badge pictures, "set/id"
	badgesAt  time.Time
	importing sync.Mutex

	achMu    sync.Mutex
	achN     map[string]int
	achTotal int
	achAt    time.Time
}

func New(cfg *config.Config, st *store.Store, tw *twitch.Client, box *secret.Box, log *slog.Logger) (*Server, error) {
	s := &Server{cfg: cfg, st: st, tw: tw, box: box, log: log, hub: NewHub(), panel: NewHub(), chat: NewHub(), now: time.Now, seBase: "https://api.streamelements.com/kappa/v2"}
	if err := s.parseTemplates(); err != nil {
		return nil, err
	}
	sub, _ := fs.Sub(assets, "assets/static")
	s.stat = http.StripPrefix("/static/", http.FileServer(http.FS(sub)))
	return s, nil
}

func (s *Server) Hub() *Hub { return s.hub }

// SetBot connects the chat bot: it gets the EventSub webhook and is told when accounts change.
func (s *Server) SetBot(b *bot.Bot) {
	s.bot = b
	b.SetLineHook(s.chat.Notify)
	b.SetTokensHook(s.hub.Notify)
}

// NotifyPanel wakes open panels.
func (s *Server) NotifyPanel() { s.panel.Notify() }

func (s *Server) wakeBot() {
	if s.bot != nil {
		s.bot.Wake()
	}
}

// Cookie names carry the __Host- prefix over HTTPS; browsers refuse that prefix on plain HTTP (local dev).
func (s *Server) sessName() string {
	if s.cfg.Secure() {
		return sessionCookie
	}
	return "hideko"
}

func (s *Server) meName() string {
	if s.cfg.Secure() {
		return meCookie
	}
	return "hideko-me"
}

func (s *Server) oauthName() string {
	if s.cfg.Secure() {
		return oauthCookie
	}
	return "hideko-oauth"
}

func (s *Server) parseTemplates() error {
	funcs := template.FuncMap{
		"num": func(n int64) string { return thousands(n) },
		"json": func(v any) template.JS {
			b, _ := json.Marshal(v)
			return template.JS(b)
		},
		"lower": strings.ToLower,
		"clock": func(t time.Time) string { return t.In(berlin).Format("15:04") },
		"date": func(t time.Time) string {
			return t.In(berlin).Format("02.01.2006") + " um " + t.In(berlin).Format("15:04")
		},
		"int64":    func(n int) int64 { return int64(n) },
		"roleName": func(r string) string { return roleNames[r] },
		"div":      func(a, b int64) int64 { return a / max(b, 1) },
		"minus":    func(a, b int) int { return a - b },
		"initial": func(s string) string {
			for _, r := range s {
				return strings.ToUpper(string(r))
			}
			return "?"
		},
	}
	s.tpl = map[string]*template.Template{}
	pages, err := fs.Glob(assets, "assets/templates/page_*.html")
	if err != nil {
		return err
	}
	for _, p := range pages {
		name := strings.TrimSuffix(strings.TrimPrefix(p, "assets/templates/page_"), ".html")
		t, err := template.New("base.html").Funcs(funcs).ParseFS(assets, "assets/templates/base.html", "assets/templates/parts.html", "assets/templates/panel.html", p)
		if err != nil {
			return err
		}
		s.tpl[name] = t
	}
	return nil
}

func (s *Server) Handler() http.Handler {
	m := http.NewServeMux()
	m.HandleFunc("GET /{$}", s.page("start"))
	m.HandleFunc("GET /befehle", s.page("befehle"))
	m.HandleFunc("GET /rangliste", s.page("rangliste"))
	m.HandleFunc("GET /p/{name}", s.profile)
	m.HandleFunc("GET /verbinden", s.verbinden)
	m.HandleFunc("GET /panel", s.panelHome)
	m.HandleFunc("GET /panel/befehle", s.panelCommands)
	m.HandleFunc("GET /panel/events", s.panelEvents)
	m.HandleFunc("GET /panel/api/befehle", s.apiPanelCommands)
	m.HandleFunc("POST /panel/api/befehle", s.apiSaveCommand)
	m.HandleFunc("POST /panel/api/befehle-sammel", s.apiBulkCommands)
	m.HandleFunc("POST /panel/api/befehle/{name}", s.apiSaveCommand)
	m.HandleFunc("POST /panel/api/befehle/{name}/schalten", s.apiToggleCommand)
	m.HandleFunc("POST /panel/api/befehle/{name}/loeschen", s.apiDeleteCommand)
	m.HandleFunc("GET /panel/economy", s.panelEconomy)
	m.HandleFunc("POST /panel/api/economy", s.apiSaveEconomy)
	m.HandleFunc("POST /panel/api/economy/import", s.apiImportEconomy)
	m.HandleFunc("GET /panel/nutzer", s.panelUsers)
	m.HandleFunc("GET /panel/nutzer/{id}", s.panelUser)
	m.HandleFunc("GET /panel/api/nutzer", s.apiUsers)
	m.HandleFunc("POST /panel/api/nutzer/{id}", s.apiSaveUser)
	m.HandleFunc("POST /panel/api/nutzer/{id}/tokens", s.apiUserTokens)
	m.HandleFunc("POST /panel/api/nutzer/{id}/abzeichen", s.apiUserBadge)
	m.HandleFunc("GET /panel/verbindungen", s.panelConnections)
	m.HandleFunc("GET /panel/zugriff", s.panelAccess)
	m.HandleFunc("GET /panel/einrichtung", s.setup)
	m.HandleFunc("GET /panel/einrichtung/status", s.setupStatusAPI)
	m.HandleFunc("POST /panel/einrichtung/fertig", s.setupDone)
	m.HandleFunc("POST /panel/testbetrieb", s.apiTestRun)
	m.HandleFunc("GET /auth/login", s.login)
	m.HandleFunc("GET /auth/connect/{kind}", s.connect)
	m.HandleFunc("GET /auth/callback", s.callback)
	m.HandleFunc("POST /auth/logout", s.logout)
	m.HandleFunc("GET /anmelden", s.signIn)
	m.HandleFunc("POST /abmelden", s.signOut)
	m.HandleFunc("GET /ich", s.mePage)
	m.HandleFunc("POST /ich/vitrine", s.saveShowcase)
	m.HandleFunc("POST /panel/disconnect/{kind}", s.disconnect)
	m.HandleFunc("POST /theme", s.setTheme)
	m.HandleFunc("GET /api/v1/leaderboard", s.apiLeaderboard)
	m.HandleFunc("GET /api/v1/leaderboard/stream", s.apiLeaderboardStream)
	m.HandleFunc("GET /api/v1/commands", s.apiCommands)
	m.HandleFunc("GET /healthz", s.health)
	m.HandleFunc("POST /eventsub", func(w http.ResponseWriter, r *http.Request) {
		if s.bot == nil {
			http.Error(w, "not ready", 503)
			return
		}
		s.bot.ServeHTTP(w, r)
	})
	m.HandleFunc("GET /favicon.ico", func(w http.ResponseWriter, r *http.Request) {
		r.URL.Path = "/static/img/logo-64.png"
		s.cached(s.stat).ServeHTTP(w, r)
	})
	if s.cfg.Dev {
		m.HandleFunc("GET /dev/login", s.devLogin)
		m.HandleFunc("GET /dev/stil", s.devGallery)
	}
	m.Handle("GET /static/", s.cached(s.stat))
	m.HandleFunc("/", s.notFound)
	return s.headers(m)
}

/* ---------- middleware ---------- */

func (s *Server) headers(next http.Handler) http.Handler {
	csp := strings.Join([]string{
		"default-src 'self'", "script-src 'self'", "style-src 'self'", "img-src 'self' data: blob: https://static-cdn.jtvnw.net",
		"font-src 'self'", "connect-src 'self'", "form-action 'self'", "frame-ancestors 'none'", "base-uri 'none'", "object-src 'none'",
	}, "; ")
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", csp)
		h.Set("Referrer-Policy", "same-origin")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Permissions-Policy", "camera=(), microphone=(), geolocation=(), interest-cohort=()")
		if s.cfg.Secure() {
			h.Set("Strict-Transport-Security", "max-age=31536000")
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) cached(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("v") != "" {
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		} else {
			w.Header().Set("Cache-Control", "public, max-age=300")
		}
		next.ServeHTTP(w, r)
	})
}

// sameOrigin rejects state-changing requests from other sites.
func (s *Server) sameOrigin(r *http.Request) bool {
	o := r.Header.Get("Origin")
	if o == "" {
		o = r.Header.Get("Referer")
	}
	return o != "" && (o == s.cfg.PublicURL || strings.HasPrefix(o, s.cfg.PublicURL+"/"))
}

/* ---------- pages ---------- */

type view struct {
	Page, Title, Theme, Version, Base string
	Under                             bool // below the ground: the panel and its doors, one calm colour
	User                              *store.User
	Role                              string
	CSRF                              string
	Path                              string      // the page's own path, to come back to after signing in
	Me                                *store.User // the viewer signed in on the site, on every page
	MeCSRF                            string
	MePanel                           bool // that viewer may open the panel
	Data                              any
}

func (s *Server) theme(r *http.Request) string {
	if c, err := r.Cookie(themeCookie); err == nil && c.Value == "light" {
		return "light"
	}
	return "dark"
}

func (s *Server) render(w http.ResponseWriter, r *http.Request, status int, page string, v view) {
	t, ok := s.tpl[page]
	if !ok {
		http.Error(w, "page missing", 500)
		return
	}
	v.Page, v.Theme, v.Version, v.Base = page, s.theme(r), s.cfg.Commit, s.cfg.PublicURL
	v.Path = localBack(r.URL.Path)
	if me, tok := s.viewer(r); me != nil {
		v.Me, v.MeCSRF = me, csrfFor(tok)
		if role, err := s.roleOf(r.Context(), *me); err == nil && role != RoleNone {
			v.MePanel = true
		}
	}
	v.Under = !(page == "start" || page == "befehle" || page == "rangliste" || page == "profil" || page == "ich" || page == "missing")
	if v.Version == "" {
		v.Version = "dev"
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	if err := t.Execute(w, v); err != nil {
		s.log.Error("render", "page", page, "err", err)
	}
}

type startData struct{}

type befehleData struct {
	Commands []store.Command
	Currency string
}

type ranglisteData struct {
	Ranks    []store.Rank
	Currency string
}

func (s *Server) page(name string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		v := view{}
		switch name {
		case "start":
			v.Title = "HidekoBot"
		case "befehle":
			cmds, err := s.st.Commands(ctx, true)
			if err != nil {
				s.fail(w, r, err)
				return
			}
			v.Title, v.Data = "Befehle", befehleData{Commands: cmds, Currency: s.st.Setting(ctx, "currency", "Tokens")}
		case "rangliste":
			ranks, err := s.st.Leaderboard(ctx, 50)
			if err != nil {
				s.fail(w, r, err)
				return
			}
			v.Title, v.Data = "Rangliste", ranglisteData{Ranks: ranks, Currency: s.st.Setting(ctx, "currency", "Tokens")}
		}
		s.render(w, r, 200, name, v)
	}
}

func (s *Server) notFound(w http.ResponseWriter, r *http.Request) {
	s.render(w, r, 404, "missing", view{Title: "Nicht gefunden"})
}

func (s *Server) fail(w http.ResponseWriter, r *http.Request, err error) {
	s.log.Error("request", "path", r.URL.Path, "err", err)
	s.render(w, r, 500, "missing", view{Title: "Fehler", Data: "error"})
}

func (s *Server) setTheme(w http.ResponseWriter, r *http.Request) {
	if !s.sameOrigin(r) {
		http.Error(w, "forbidden", 403)
		return
	}
	t := "dark"
	if r.FormValue("theme") == "light" {
		t = "light"
	}
	http.SetCookie(w, &http.Cookie{Name: themeCookie, Value: t, Path: "/", MaxAge: 365 * 86400, SameSite: http.SameSiteLaxMode, Secure: s.cfg.Secure()})
	w.WriteHeader(http.StatusNoContent)
}

/* ---------- API ---------- */

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

func (s *Server) apiLeaderboard(w http.ResponseWriter, r *http.Request) {
	ranks, err := s.st.Leaderboard(r.Context(), 50)
	if err != nil {
		writeJSON(w, 500, map[string]string{"problem": "Die Rangliste konnte nicht geladen werden."})
		return
	}
	w.Header().Set("Access-Control-Allow-Origin", "*")
	writeJSON(w, 200, map[string]any{"currency": s.st.Setting(r.Context(), "currency", "Tokens"), "ranks": ranks})
}

func (s *Server) apiCommands(w http.ResponseWriter, r *http.Request) {
	cmds, err := s.st.Commands(r.Context(), true)
	if err != nil {
		writeJSON(w, 500, map[string]string{"problem": "Die Befehle konnten nicht geladen werden."})
		return
	}
	type c struct {
		Name    string `json:"name"`
		Kind    string `json:"kind"`
		Summary string `json:"summary"`
		Example string `json:"example"`
		Level   string `json:"level"`
	}
	out := []c{}
	for _, x := range cmds {
		out = append(out, c{x.Name, x.Kind, x.Summary, x.Example, x.Level})
	}
	w.Header().Set("Access-Control-Allow-Origin", "*")
	writeJSON(w, 200, map[string]any{"commands": out})
}

// apiLeaderboardStream sends the leaderboard whenever it changes, and a ping every 25 seconds.
func (s *Server) apiLeaderboardStream(w http.ResponseWriter, r *http.Request) {
	fl, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming unsupported", 500)
		return
	}
	h := w.Header()
	h.Set("Content-Type", "text/event-stream")
	h.Set("Cache-Control", "no-store")
	h.Set("X-Accel-Buffering", "no")
	ch, cancel := s.hub.Subscribe()
	defer cancel()
	send := func() bool {
		ranks, err := s.st.Leaderboard(r.Context(), 50)
		if err != nil {
			return true
		}
		b, _ := json.Marshal(ranks)
		if _, err := w.Write([]byte("event: ranks\ndata: " + string(b) + "\n\n")); err != nil {
			return false
		}
		fl.Flush()
		return true
	}
	w.Write([]byte("retry: 3000\n\n"))
	if !send() {
		return
	}
	ping := time.NewTicker(25 * time.Second)
	defer ping.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-ch:
			if !send() {
				return
			}
		case <-ping.C:
			if _, err := w.Write([]byte("event: ping\ndata: {}\n\n")); err != nil {
				return
			}
			fl.Flush()
		}
	}
}

func (s *Server) health(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()
	checks, status := map[string]string{"database": "ok"}, "ok"
	if err := s.st.Ping(ctx); err != nil {
		checks["database"], status = "down", "down"
	}
	code := 200
	if status != "ok" {
		code = 503
	}
	writeJSON(w, code, map[string]any{"status": status, "checks": checks, "commit": s.cfg.Commit})
}

/* ---------- small helpers ---------- */

func randomToken() string {
	b := make([]byte, 32)
	rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}

func csrfFor(session string) string {
	h := sha256.Sum256([]byte("csrf:" + session))
	return base64.RawURLEncoding.EncodeToString(h[:18])
}

func thousands(n int64) string {
	str := strconv.FormatInt(n, 10)
	neg := strings.HasPrefix(str, "-")
	str = strings.TrimPrefix(str, "-")
	var b strings.Builder
	for i, c := range str {
		if i > 0 && (len(str)-i)%3 == 0 {
			b.WriteByte('.')
		}
		b.WriteRune(c)
	}
	if neg {
		return "-" + b.String()
	}
	return b.String()
}
