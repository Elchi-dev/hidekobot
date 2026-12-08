package web

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Elchi-dev/hidekobot/internal/store"
	"github.com/Elchi-dev/hidekobot/internal/twitch"
)

/* ---------- connections (shared by the public connect page and the panel) ---------- */

type connection struct {
	Kind, Label, Want, Login, Since string
	Connected, Missing              bool
}

func (s *Server) connections(ctx context.Context) []connection {
	var out []connection
	for _, k := range []struct {
		kind, label, want string
		scopes            []string
	}{
		{"bot", "Bot-Account", s.cfg.BotLogin, twitch.BotScopes},
		{"channel", "Kanal", s.cfg.ChannelLogin, twitch.ChannelScopes},
	} {
		c := connection{Kind: k.kind, Label: k.label, Want: k.want}
		if t, err := s.st.Token(ctx, k.kind); err == nil {
			c.Connected, c.Login, c.Since = true, t.Login, t.UpdatedAt.Format("02.01.2006")
			have := " " + t.Scopes + " "
			for _, sc := range k.scopes {
				if !strings.Contains(have, " "+sc+" ") {
					c.Missing = true
				}
			}
		}
		out = append(out, c)
	}
	return out
}

// botIsMod reports whether the bot account is among the channel's moderators, as last synced.
func (s *Server) botIsMod(ctx context.Context) bool {
	mods, _ := s.st.Moderators(ctx)
	for _, m := range mods {
		if strings.EqualFold(m.Login, s.cfg.BotLogin) {
			return true
		}
	}
	return false
}

/* ---------- the public connect page ---------- */

type connectNote struct {
	OK, Hint, Wrong, Got, Want string
}

type connectData struct {
	Note        connectNote
	Connections []connection
}

func (s *Server) connectPage(w http.ResponseWriter, r *http.Request, status int, note connectNote) {
	q := r.URL.Query()
	if note.OK == "" {
		note.OK = q.Get("ok")
	}
	if note.Hint == "" {
		note.Hint = q.Get("hinweis")
	}
	s.render(w, r, status, "verbinden", view{Title: "Account verbinden", Data: connectData{Note: note, Connections: s.connections(r.Context())}})
}

func (s *Server) verbinden(w http.ResponseWriter, r *http.Request) {
	s.connectPage(w, r, 200, connectNote{})
}

/* ---------- the panel ---------- */

type panelView struct {
	Section string
	Owner   bool
	Flash   string
	Problem string
	Body    any
}

// inPanel returns the signed-in user, or shows the sign-in page and returns false.
func (s *Server) inPanel(w http.ResponseWriter, r *http.Request) (*store.User, string, string, bool) {
	u, role, sess := s.current(r)
	if u == nil {
		if r.Method == http.MethodGet {
			s.render(w, r, 200, "login", view{Title: "Panel"})
		} else {
			http.Error(w, "forbidden", 403)
		}
		return nil, "", "", false
	}
	return u, role, sess, true
}

func (s *Server) panelRender(w http.ResponseWriter, r *http.Request, status int, page, title string, u *store.User, role, sess string, pv panelView) {
	pv.Owner = role == RoleOwner
	if pv.Flash == "" {
		pv.Flash = r.URL.Query().Get("ok")
	}
	s.render(w, r, status, page, view{Title: title, User: u, Role: role, CSRF: csrfFor(sess), Data: pv})
}

// checkPost guards every panel form: same origin and the session's CSRF token.
func (s *Server) checkPost(w http.ResponseWriter, r *http.Request, sess string) bool {
	if !s.sameOrigin(r) || r.FormValue("csrf") != csrfFor(sess) {
		http.Error(w, "forbidden", 403)
		return false
	}
	return true
}

type overview struct {
	Connections   []connection
	BotMod        bool
	Commands      int
	Viewers       int
	SetupDone     bool
	ChannelOwner  bool
	ReadyForChat  bool
	ConnectedBoth bool
}

func (s *Server) needsSetup(ctx context.Context, u store.User) bool {
	return strings.EqualFold(u.Login, s.cfg.ChannelLogin) && s.st.Setting(ctx, "setup_done", "") == ""
}

func (s *Server) panelHome(w http.ResponseWriter, r *http.Request) {
	u, role, sess, ok := s.inPanel(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	if s.needsSetup(ctx, *u) {
		http.Redirect(w, r, "/panel/einrichtung", http.StatusFound)
		return
	}
	o := overview{Connections: s.connections(ctx), BotMod: s.botIsMod(ctx), SetupDone: s.st.Setting(ctx, "setup_done", "") != "", ChannelOwner: strings.EqualFold(u.Login, s.cfg.ChannelLogin)}
	o.Commands, o.Viewers = s.st.Counts(ctx)
	o.ConnectedBoth = o.Connections[0].Connected && o.Connections[1].Connected
	o.ReadyForChat = o.ConnectedBoth && o.BotMod
	s.panelRender(w, r, 200, "panel_home", "Übersicht", u, role, sess, panelView{Section: "home", Body: o})
}

func (s *Server) panelConnections(w http.ResponseWriter, r *http.Request) {
	u, role, sess, ok := s.inPanel(w, r)
	if !ok {
		return
	}
	s.panelRender(w, r, 200, "panel_verbindungen", "Verbindungen", u, role, sess, panelView{Section: "verbindungen", Body: struct {
		Connections []connection
		BotMod      bool
		Link        string
	}{s.connections(r.Context()), s.botIsMod(r.Context()), s.cfg.PublicURL + "/verbinden"}})
}

type access struct {
	Owners []store.Owner
	Mods   []store.Moderator
	Bot    string
}

func (s *Server) panelAccess(w http.ResponseWriter, r *http.Request) {
	u, role, sess, ok := s.inPanel(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	bound, _ := s.st.Owners(ctx)
	var owners []store.Owner
	for _, login := range s.cfg.Owners {
		o := store.Owner{Login: login}
		for _, b := range bound {
			if b.Login == login {
				o.UserID = b.UserID
			}
		}
		owners = append(owners, o)
	}
	mods, _ := s.st.Moderators(ctx)
	var people []store.Moderator
	for _, m := range mods {
		if !strings.EqualFold(m.Login, s.cfg.BotLogin) {
			people = append(people, m)
		}
	}
	s.panelRender(w, r, 200, "panel_zugriff", "Zugriff", u, role, sess, panelView{Section: "zugriff", Body: access{Owners: owners, Mods: people, Bot: s.cfg.BotLogin}})
}

/* ---------- commands ---------- */

type commandsView struct {
	Commands []store.Command
	Current  store.Command
	New      bool
	Currency string
}

func (s *Server) panelCommands(w http.ResponseWriter, r *http.Request) {
	u, role, sess, ok := s.inPanel(w, r)
	if !ok {
		return
	}
	s.showCommands(w, r, 200, u, role, sess, r.URL.Query().Get("b"), nil, "")
}

func (s *Server) showCommands(w http.ResponseWriter, r *http.Request, status int, u *store.User, role, sess, pick string, draft *store.Command, problem string) {
	ctx := r.Context()
	cmds, err := s.st.Commands(ctx, false)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	cv := commandsView{Commands: cmds, Currency: s.st.Setting(ctx, "currency", "Tokens")}
	switch {
	case draft != nil:
		cv.Current, cv.New = *draft, pick == ""
	case pick == "neu":
		cv.New, cv.Current = true, store.Command{Kind: "info", Level: "everyone", Cooldown: 10, Enabled: true}
	default:
		for _, c := range cmds {
			if c.Name == pick || (pick == "" && cv.Current.Name == "") {
				cv.Current = c
			}
		}
		if cv.Current.Name == "" {
			cv.New, cv.Current = true, store.Command{Kind: "info", Level: "everyone", Cooldown: 10, Enabled: true}
		}
	}
	s.panelRender(w, r, status, "panel_befehle", "Befehle", u, role, sess, panelView{Section: "befehle", Problem: problem, Body: cv})
}

func commandFromForm(r *http.Request) store.Command {
	cd, _ := strconv.Atoi(r.FormValue("cooldown"))
	return store.Command{
		Name: r.FormValue("name"), Kind: r.FormValue("kind"), Summary: r.FormValue("summary"), Response: r.FormValue("response"),
		Level: r.FormValue("level"), Cooldown: cd, Enabled: r.FormValue("enabled") == "1",
	}
}

func (s *Server) saveCommand(w http.ResponseWriter, r *http.Request) {
	u, role, sess, ok := s.inPanel(w, r)
	if !ok || !s.checkPost(w, r, sess) {
		return
	}
	name := r.PathValue("name")
	c := commandFromForm(r)
	create := name == ""
	if !create {
		c.Name = name
	}
	if err := s.st.SaveCommand(r.Context(), c, create); err != nil {
		var inv store.ErrInvalid
		if errors.As(err, &inv) {
			s.showCommands(w, r, 400, u, role, sess, name, &c, inv.Msg)
			return
		}
		if errors.Is(err, store.ErrNotFound) {
			s.notFound(w, r)
			return
		}
		s.fail(w, r, err)
		return
	}
	store.ValidateCommand(&c)
	s.st.Audit(r.Context(), u.ID, "command", c.Name)
	http.Redirect(w, r, "/panel/befehle?b="+url.QueryEscape(c.Name)+"&ok=Gespeichert", http.StatusSeeOther)
}

func (s *Server) deleteCommand(w http.ResponseWriter, r *http.Request) {
	u, _, sess, ok := s.inPanel(w, r)
	if !ok || !s.checkPost(w, r, sess) {
		return
	}
	name := r.PathValue("name")
	if err := s.st.DeleteCommand(r.Context(), name); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			s.notFound(w, r)
			return
		}
		s.fail(w, r, err)
		return
	}
	s.st.Audit(r.Context(), u.ID, "command delete", name)
	http.Redirect(w, r, "/panel/befehle?ok=Gel%C3%B6scht", http.StatusSeeOther)
}

/* ---------- the setup wizard ---------- */

type setupView struct {
	Bot, Channel string
	Status       setupStatus
}

type setupStatus struct {
	Bot     bool `json:"bot"`
	Channel bool `json:"channel"`
	Mod     bool `json:"mod"`
}

var modCheck struct {
	sync.Mutex
	at time.Time
}

func (s *Server) setupStatus(ctx context.Context, fresh bool) setupStatus {
	st := setupStatus{}
	for _, c := range s.connections(ctx) {
		if c.Kind == "bot" {
			st.Bot = c.Connected
		} else {
			st.Channel = c.Connected
		}
	}
	if st.Channel && fresh {
		modCheck.Lock()
		if time.Since(modCheck.at) > 3*time.Second {
			modCheck.at = time.Now()
			if err := s.SyncModerators(ctx); err != nil {
				s.log.Warn("moderator sync", "err", err)
			}
		}
		modCheck.Unlock()
	}
	st.Mod = s.botIsMod(ctx)
	return st
}

func (s *Server) setup(w http.ResponseWriter, r *http.Request) {
	u, role, sess, ok := s.inPanel(w, r)
	if !ok {
		return
	}
	if role != RoleOwner {
		http.Redirect(w, r, "/panel", http.StatusFound)
		return
	}
	s.render(w, r, 200, "setup", view{Title: "Einrichtung", User: u, Role: role, CSRF: csrfFor(sess), Data: setupView{Bot: s.cfg.BotLogin, Channel: s.cfg.ChannelLogin, Status: s.setupStatus(r.Context(), false)}})
}

func (s *Server) setupStatusAPI(w http.ResponseWriter, r *http.Request) {
	u, role, _ := s.current(r)
	if u == nil || role != RoleOwner {
		writeJSON(w, 403, map[string]string{"problem": "Kein Zugriff"})
		return
	}
	writeJSON(w, 200, s.setupStatus(r.Context(), true))
}

func (s *Server) setupDone(w http.ResponseWriter, r *http.Request) {
	u, role, sess, ok := s.inPanel(w, r)
	if !ok || role != RoleOwner || !s.checkPost(w, r, sess) {
		if ok {
			http.Error(w, "forbidden", 403)
		}
		return
	}
	s.st.SetSetting(r.Context(), "setup_done", s.now().Format(time.RFC3339))
	s.st.Audit(r.Context(), u.ID, "setup done", "")
	if r.FormValue("weiter") == "befehle" {
		http.Redirect(w, r, "/panel/befehle?b=neu", http.StatusSeeOther)
		return
	}
	http.Redirect(w, r, "/panel", http.StatusSeeOther)
}
