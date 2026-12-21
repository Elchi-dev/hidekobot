package web

import (
	"context"

	"encoding/json"
	"errors"
	"github.com/Elchi-dev/hidekobot/internal/bot"
	"io"
	"net/http"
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
	Section  string
	Currency string
	Owner    bool
	Flash    string
	Problem  string
	Body     any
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
	pv.Currency = s.st.Setting(r.Context(), "currency", "Tokens")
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
	Bot           *bot.Status
	Lines         []bot.Line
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
	if s.bot != nil {
		st := s.bot.Status()
		o.Bot, o.Lines = &st, s.bot.Lines()
		if len(o.Lines) > 12 {
			o.Lines = o.Lines[len(o.Lines)-12:] // the newest, oldest on top like in a chat
		}
	}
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

type person struct {
	Login, Display, Avatar, Role string
	Never                        bool
}

func (s *Server) panelAccess(w http.ResponseWriter, r *http.Request) {
	u, role, sess, ok := s.inPanel(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	profiles, _ := s.st.Profiles(ctx)
	bound, _ := s.st.Owners(ctx)
	mk := func(login, display, role string) person {
		p := person{Login: strings.ToLower(login), Display: display, Role: role}
		if pr, ok := profiles[p.Login]; ok {
			p.Display, p.Avatar = pr.Display, pr.Avatar
		}
		if p.Display == "" {
			p.Display = login
		}
		return p
	}
	var owners, mods []person
	for _, login := range s.cfg.Owners {
		p := mk(login, "", "owner")
		p.Never = true
		for _, b := range bound {
			if b.Login == login {
				p.Never = false
			}
		}
		owners = append(owners, p)
	}
	ms, _ := s.st.Moderators(ctx)
	for _, m := range ms {
		if !strings.EqualFold(m.Login, s.cfg.BotLogin) {
			mods = append(mods, mk(m.Login, m.Display, "mod"))
		}
	}
	s.panelRender(w, r, 200, "panel_zugriff", "Zugriff", u, role, sess, panelView{Section: "zugriff", Body: struct{ Owners, Mods []person }{owners, mods}})
}

/* ---------- commands: the page loads the list once, then everything goes through the API and live events ---------- */

type commandsView struct {
	Commands []store.Command
	Currency string
}

func (s *Server) panelCommands(w http.ResponseWriter, r *http.Request) {
	u, role, sess, ok := s.inPanel(w, r)
	if !ok {
		return
	}
	cmds, err := s.st.Commands(r.Context(), false)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.panelRender(w, r, 200, "panel_befehle", "Befehle", u, role, sess, panelView{Section: "befehle", Body: commandsView{Commands: cmds, Currency: s.st.Setting(r.Context(), "currency", "Tokens")}})
}

// apiAuth checks a panel API call: a session, the same origin and, for changes, the CSRF header.
func (s *Server) apiAuth(w http.ResponseWriter, r *http.Request) (*store.User, bool) {
	u, _, sess := s.current(r)
	if u == nil {
		writeJSON(w, 401, map[string]string{"problem": "Bitte neu anmelden."})
		return nil, false
	}
	if r.Method != http.MethodGet && (!s.sameOrigin(r) || r.Header.Get("X-CSRF") != csrfFor(sess)) {
		writeJSON(w, 403, map[string]string{"problem": "Kein Zugriff."})
		return nil, false
	}
	return u, true
}

// apiPanel is apiAuth with the role and session.
func (s *Server) apiPanel(w http.ResponseWriter, r *http.Request) (*store.User, string, string, bool) {
	u, role, sess := s.current(r)
	if u == nil {
		writeJSON(w, 401, map[string]string{"problem": "Bitte neu anmelden."})
		return nil, "", "", false
	}
	if r.Method != http.MethodGet && (!s.sameOrigin(r) || r.Header.Get("X-CSRF") != csrfFor(sess)) {
		writeJSON(w, 403, map[string]string{"problem": "Kein Zugriff."})
		return nil, "", "", false
	}
	return u, role, sess, true
}

func (s *Server) apiPanelCommands(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.apiAuth(w, r); !ok {
		return
	}
	cmds, err := s.st.Commands(r.Context(), false)
	if err != nil {
		writeJSON(w, 500, map[string]string{"problem": "Die Befehle konnten nicht geladen werden."})
		return
	}
	if cmds == nil {
		cmds = []store.Command{}
	}
	writeJSON(w, 200, map[string]any{"commands": cmds})
}

func (s *Server) apiSaveCommand(w http.ResponseWriter, r *http.Request) {
	u, ok := s.apiAuth(w, r)
	if !ok {
		return
	}
	var c store.Command
	if err := json.NewDecoder(io.LimitReader(r.Body, 16<<10)).Decode(&c); err != nil {
		writeJSON(w, 400, map[string]string{"problem": "Das hat nicht geklappt."})
		return
	}
	name := r.PathValue("name")
	if name != "" {
		c.Name = name
	}
	if err := s.st.SaveCommand(r.Context(), c, name == ""); err != nil {
		var inv store.ErrInvalid
		switch {
		case errors.As(err, &inv):
			writeJSON(w, 400, map[string]string{"problem": inv.Msg})
		case errors.Is(err, store.ErrNotFound):
			writeJSON(w, 404, map[string]string{"problem": "Diesen Befehl gibt es nicht mehr."})
		default:
			s.log.Error("save command", "err", err)
			writeJSON(w, 500, map[string]string{"problem": "Speichern hat nicht geklappt."})
		}
		return
	}
	store.ValidateCommand(&c)
	saved, _ := s.st.Command(r.Context(), c.Name)
	s.st.Audit(r.Context(), u.ID, "command", c.Name)
	s.panel.Notify()
	writeJSON(w, 200, map[string]any{"command": saved})
}

func (s *Server) apiToggleCommand(w http.ResponseWriter, r *http.Request) {
	u, ok := s.apiAuth(w, r)
	if !ok {
		return
	}
	var body struct {
		Enabled bool `json:"enabled"`
	}
	json.NewDecoder(io.LimitReader(r.Body, 1<<10)).Decode(&body)
	name := r.PathValue("name")
	if err := s.st.SetCommandEnabled(r.Context(), name, body.Enabled); err != nil {
		writeJSON(w, 404, map[string]string{"problem": "Diesen Befehl gibt es nicht mehr."})
		return
	}
	s.st.Audit(r.Context(), u.ID, "command switch", name)
	s.panel.Notify()
	writeJSON(w, 200, map[string]bool{"enabled": body.Enabled})
}

func (s *Server) apiDeleteCommand(w http.ResponseWriter, r *http.Request) {
	u, ok := s.apiAuth(w, r)
	if !ok {
		return
	}
	name := r.PathValue("name")
	if err := s.st.DeleteCommand(r.Context(), name); err != nil {
		writeJSON(w, 404, map[string]string{"problem": "Eingebaute Befehle lassen sich nur ausschalten."})
		return
	}
	s.st.Audit(r.Context(), u.ID, "command delete", name)
	s.panel.Notify()
	writeJSON(w, 200, map[string]bool{"deleted": true})
}

// apiBulkCommands switches several commands on or off, or deletes them (built-in ones only switch).
func (s *Server) apiBulkCommands(w http.ResponseWriter, r *http.Request) {
	u, ok := s.apiAuth(w, r)
	if !ok {
		return
	}
	var body struct {
		Names  []string `json:"names"`
		Action string   `json:"action"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 64<<10)).Decode(&body); err != nil || len(body.Names) > 500 {
		writeJSON(w, 400, map[string]string{"problem": "Das hat nicht geklappt."})
		return
	}
	done := 0
	for _, n := range body.Names {
		var err error
		switch body.Action {
		case "on", "off":
			err = s.st.SetCommandEnabled(r.Context(), n, body.Action == "on")
		case "delete":
			err = s.st.DeleteCommand(r.Context(), n)
		default:
			writeJSON(w, 400, map[string]string{"problem": "Unbekannte Aktion."})
			return
		}
		if err == nil {
			done++
		}
	}
	s.st.Audit(r.Context(), u.ID, "command bulk "+body.Action, strings.Join(body.Names, " "))
	s.panel.Notify()
	writeJSON(w, 200, map[string]int{"done": done})
}

// panelEvents tells an open panel when something it shows changed, and ends when access ends.
func (s *Server) panelEvents(w http.ResponseWriter, r *http.Request) {
	u, _, _ := s.current(r)
	fl, ok := w.(http.Flusher)
	if u == nil || !ok {
		http.Error(w, "unauthorized", 401)
		return
	}
	h := w.Header()
	h.Set("Content-Type", "text/event-stream")
	h.Set("Cache-Control", "no-store")
	h.Set("X-Accel-Buffering", "no")
	ch, cancel := s.panel.Subscribe()
	defer cancel()
	said, cancelChat := s.chat.Subscribe()
	defer cancelChat()
	w.Write([]byte("retry: 2000\n\n"))
	fl.Flush()
	ping := time.NewTicker(20 * time.Second)
	defer ping.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-ch:
			if v, _, _ := s.current(r); v == nil {
				w.Write([]byte("event: gone\ndata: {}\n\n"))
				fl.Flush()
				return
			}
			if _, err := w.Write([]byte("event: change\ndata: {}\n\n")); err != nil {
				return
			}
			fl.Flush()
		case <-said:
			if _, err := w.Write([]byte("event: chat\ndata: {}\n\n")); err != nil {
				return
			}
			fl.Flush()
		case <-ping.C:
			if v, _, _ := s.current(r); v == nil {
				w.Write([]byte("event: gone\ndata: {}\n\n"))
				fl.Flush()
				return
			}
			if _, err := w.Write([]byte("event: ping\ndata: {}\n\n")); err != nil {
				return
			}
			fl.Flush()
		}
	}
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

// apiTestRun switches the test run: HidekoBot keeps earning in Kazu's channel but answers and
// writes only in its own. Owners only.
func (s *Server) apiTestRun(w http.ResponseWriter, r *http.Request) {
	u, role, sess, ok := s.inPanel(w, r)
	if !ok || role != RoleOwner || !s.checkPost(w, r, sess) {
		if ok {
			http.Error(w, "forbidden", 403)
		}
		return
	}
	on := r.FormValue("an") != ""
	val, what := "", "test run off"
	if on {
		val, what = s.now().UTC().Format(time.RFC3339), "test run on"
	}
	s.st.SetSetting(r.Context(), bot.QuietSetting, val)
	s.st.Audit(r.Context(), u.ID, what, "")
	if s.bot != nil {
		s.bot.Wake()
		// the bot moves its subscriptions in the background; show the page once it has
		for end := time.Now().Add(5 * time.Second); time.Now().Before(end) && s.bot.Status().Quiet != on; {
			time.Sleep(100 * time.Millisecond)
		}
	}
	s.panel.Notify()
	http.Redirect(w, r, "/panel", http.StatusSeeOther)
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
	s.panel.Notify()
	s.st.Audit(r.Context(), u.ID, "setup done", "")
	if r.FormValue("weiter") == "befehle" {
		http.Redirect(w, r, "/panel/befehle?b=neu", http.StatusSeeOther)
		return
	}
	http.Redirect(w, r, "/panel", http.StatusSeeOther)
}
