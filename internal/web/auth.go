package web

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/Elchi-dev/hidekobot/internal/store"
	"github.com/Elchi-dev/hidekobot/internal/twitch"
)

// Roles in the panel. Owners (Kazu and Elchi, by Twitch user id) may do everything;
// Kazu's moderators may edit what the bot says and does, not who has access.
const (
	RoleNone  = ""
	RoleMod   = "mod"
	RoleOwner = "owner"
)

func (s *Server) roleOf(ctx context.Context, u store.User) (string, error) {
	if ok, err := s.st.IsOwnerID(ctx, u.ID, s.cfg.Owners); err != nil || ok {
		if ok {
			return RoleOwner, nil
		}
		return RoleNone, err
	}
	if ok, err := s.st.IsModerator(ctx, u.ID); err != nil || ok {
		if ok {
			return RoleMod, nil
		}
		return RoleNone, err
	}
	return RoleNone, nil
}

// current returns the signed-in user and their role, or nil. A user who lost access loses the session at once.
func (s *Server) current(r *http.Request) (*store.User, string, string) {
	c, err := r.Cookie(s.sessName())
	if err != nil || c.Value == "" {
		return nil, RoleNone, ""
	}
	u, err := s.st.Session(r.Context(), c.Value, sessionTTL)
	if err != nil {
		return nil, RoleNone, ""
	}
	role, err := s.roleOf(r.Context(), u)
	if err != nil || role == RoleNone {
		s.st.DeleteSession(r.Context(), c.Value)
		return nil, RoleNone, ""
	}
	return &u, role, c.Value
}

type deniedData struct{ Code, Want, Got string }

type oauthState struct {
	State   string `json:"s"`
	Purpose string `json:"p"`
	Back    string `json:"b,omitempty"`
	Expires int64  `json:"e"`
}

func (s *Server) redirectURI() string { return s.cfg.PublicURL + "/auth/callback" }

func (s *Server) startOAuth(w http.ResponseWriter, r *http.Request, purpose, back string, scopes []string, force bool) {
	st := oauthState{State: randomToken(), Purpose: purpose, Back: back, Expires: s.now().Add(10 * time.Minute).Unix()}
	b, _ := json.Marshal(st)
	http.SetCookie(w, &http.Cookie{Name: s.oauthName(), Value: base64.RawURLEncoding.EncodeToString(b), Path: "/", MaxAge: 600, HttpOnly: true, Secure: s.cfg.Secure(), SameSite: http.SameSiteLaxMode})
	http.Redirect(w, r, s.tw.AuthorizeURL(s.redirectURI(), st.State, scopes, force), http.StatusFound)
}

func (s *Server) login(w http.ResponseWriter, r *http.Request) {
	if u, _, _ := s.current(r); u != nil {
		http.Redirect(w, r, "/panel", http.StatusFound)
		return
	}
	s.startOAuth(w, r, "login", "", nil, r.URL.Query().Get("anderer") == "1")
}

// connect links the bot account or Kazu's channel. It needs no panel access: whoever signs in at
// Twitch must be exactly that account, so nobody else can connect anything. ?zurueck=einrichtung
// returns to the setup wizard afterwards.
func (s *Server) connect(w http.ResponseWriter, r *http.Request) {
	back := ""
	if r.URL.Query().Get("zurueck") == "einrichtung" {
		back = "setup"
	}
	switch r.PathValue("kind") {
	case "bot":
		s.startOAuth(w, r, "bot", back, twitch.BotScopes, true)
	case "channel":
		s.startOAuth(w, r, "channel", back, twitch.ChannelScopes, true)
	default:
		s.notFound(w, r)
	}
}

func (s *Server) callback(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	c, err := r.Cookie(s.oauthName())
	http.SetCookie(w, &http.Cookie{Name: s.oauthName(), Value: "", Path: "/", MaxAge: -1, HttpOnly: true, Secure: s.cfg.Secure(), SameSite: http.SameSiteLaxMode})
	var st oauthState
	if err == nil {
		if b, err2 := base64.RawURLEncoding.DecodeString(c.Value); err2 == nil {
			json.Unmarshal(b, &st)
		}
	}
	q := r.URL.Query()
	if st.State == "" || q.Get("state") != st.State || st.Expires < s.now().Unix() {
		s.render(w, r, 400, "denied", view{Title: "Anmeldung abgelaufen", Data: deniedData{Code: "state"}})
		return
	}
	if q.Get("error") != "" {
		if st.Purpose == "login" {
			http.Redirect(w, r, "/panel", http.StatusFound)
		} else {
			http.Redirect(w, r, "/verbinden", http.StatusFound)
		}
		return
	}
	tok, err := s.tw.Exchange(ctx, q.Get("code"), s.redirectURI())
	if err != nil {
		s.log.Warn("oauth exchange", "err", err)
		s.render(w, r, 502, "denied", view{Title: "Twitch antwortet nicht", Data: deniedData{Code: "twitch"}})
		return
	}
	me, err := s.tw.Me(ctx, tok.Access)
	if err != nil {
		s.log.Warn("oauth me", "err", err)
		s.render(w, r, 502, "denied", view{Title: "Twitch antwortet nicht", Data: deniedData{Code: "twitch"}})
		return
	}
	switch st.Purpose {
	case "login":
		s.finishLogin(w, r, me)
	case "me":
		s.finishSignIn(w, r, me, st.Back)
	case "bot", "channel":
		s.finishConnect(w, r, st.Purpose, st.Back, me, tok)
	default:
		s.render(w, r, 400, "denied", view{Title: "Anmeldung abgelaufen", Data: deniedData{Code: "state"}})
	}
}

func (s *Server) finishLogin(w http.ResponseWriter, r *http.Request, me twitch.User) {
	ctx := r.Context()
	u := store.User{ID: me.ID, Login: me.Login, Display: me.Display, Avatar: me.Avatar}
	if err := s.st.UpsertUser(ctx, u); err != nil {
		s.fail(w, r, err)
		return
	}
	if s.cfg.IsOwnerLogin(me.Login) {
		if _, err := s.st.BindOwner(ctx, me.Login, me.ID); err != nil {
			s.fail(w, r, err)
			return
		}
	}
	role, err := s.roleOf(ctx, u)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if role == RoleNone {
		if strings.EqualFold(me.Login, s.cfg.BotLogin) {
			http.Redirect(w, r, "/verbinden?hinweis=bot", http.StatusFound)
			return
		}
		s.log.Info("panel access refused", "login", me.Login)
		s.render(w, r, 403, "denied", view{Title: "Kein Zugriff", Data: deniedData{Code: "nobody"}, User: &u})
		return
	}
	token := randomToken()
	if err := s.st.CreateSession(ctx, token, u.ID, r.UserAgent(), sessionTTL); err != nil {
		s.fail(w, r, err)
		return
	}
	http.SetCookie(w, &http.Cookie{Name: s.sessName(), Value: token, Path: "/", MaxAge: int(sessionTTL.Seconds()), HttpOnly: true, Secure: s.cfg.Secure(), SameSite: http.SameSiteLaxMode})
	s.setViewerSession(w, r, u) // signed in to the panel means signed in on the site too
	s.st.Audit(ctx, u.ID, "login", role)
	if s.needsSetup(ctx, u) {
		http.Redirect(w, r, "/panel/einrichtung", http.StatusFound)
		return
	}
	http.Redirect(w, r, "/panel", http.StatusFound)
}

func (s *Server) finishConnect(w http.ResponseWriter, r *http.Request, kind, back string, me twitch.User, tok twitch.Tokens) {
	ctx := r.Context()
	want := s.cfg.BotLogin
	if kind == "channel" {
		want = s.cfg.ChannelLogin
	}
	if !strings.EqualFold(me.Login, want) {
		s.connectPage(w, r, 400, connectNote{Wrong: kind, Got: me.Display, Want: want})
		return
	}
	if err := s.saveToken(ctx, kind, me, tok); err != nil {
		s.fail(w, r, err)
		return
	}
	s.st.Audit(ctx, me.ID, "connect", kind+" "+me.Login)
	if kind == "channel" {
		if err := s.SyncModerators(ctx); err != nil {
			s.log.Warn("moderator sync", "err", err)
		}
	}
	go s.RefreshProfiles(context.WithoutCancel(ctx))
	s.wakeBot()
	s.panel.Notify()
	if back == "setup" {
		http.Redirect(w, r, "/panel/einrichtung", http.StatusFound)
		return
	}
	http.Redirect(w, r, "/verbinden?ok="+kind, http.StatusFound)
}

func (s *Server) saveToken(ctx context.Context, kind string, me twitch.User, tok twitch.Tokens) error {
	return s.st.SaveToken(ctx, store.Token{
		Kind: kind, UserID: me.ID, Login: me.Login, Scopes: strings.Join(tok.Scope, " "),
		Access: s.box.Seal(kind+" access", []byte(tok.Access)), Refresh: s.box.Seal(kind+" refresh", []byte(tok.Refresh)),
		ExpiresAt: tok.ExpiresAt(),
	})
}

// Access returns a valid user access token for the bot account or the channel, refreshed when it runs out.
func (s *Server) Access(ctx context.Context, kind string) (string, store.Token, error) {
	t, err := s.st.Token(ctx, kind)
	if err != nil {
		return "", t, err
	}
	access, err := s.box.Open(kind+" access", t.Access)
	if err != nil {
		return "", t, err
	}
	if time.Until(t.ExpiresAt) > 5*time.Minute {
		return string(access), t, nil
	}
	refresh, err := s.box.Open(kind+" refresh", t.Refresh)
	if err != nil {
		return "", t, err
	}
	nt, err := s.tw.Refresh(ctx, string(refresh))
	if err != nil {
		return "", t, err
	}
	if err := s.saveToken(ctx, kind, twitch.User{ID: t.UserID, Login: t.Login}, nt); err != nil {
		return "", t, err
	}
	return nt.Access, t, nil
}

// SyncModerators fetches Kazu's moderators and ends the sessions of anyone who lost the role.
func (s *Server) SyncModerators(ctx context.Context) error {
	access, t, err := s.Access(ctx, "channel")
	if errors.Is(err, store.ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	mods, err := s.tw.Moderators(ctx, access, t.UserID)
	if err != nil {
		return err
	}
	list := make([]store.Moderator, 0, len(mods))
	for _, m := range mods {
		list = append(list, store.Moderator{UserID: m.ID, Login: m.Login, Display: m.Display})
	}
	gone, err := s.st.ReplaceModerators(ctx, list)
	if err != nil {
		return err
	}
	s.panel.Notify()
	for _, id := range gone {
		if ok, _ := s.st.IsOwnerID(ctx, id, s.cfg.Owners); !ok {
			s.st.DeleteUserSessions(ctx, id)
		}
	}
	return nil
}

// RefreshProfiles fetches the Twitch names and pictures of everyone the panel shows.
func (s *Server) RefreshProfiles(ctx context.Context) error {
	logins := append([]string{s.cfg.BotLogin, s.cfg.ChannelLogin}, s.cfg.Owners...)
	mods, _ := s.st.Moderators(ctx)
	for _, m := range mods {
		logins = append(logins, m.Login)
	}
	users, err := s.tw.UsersByLogin(ctx, logins)
	if err != nil {
		return err
	}
	ps := make([]store.Profile, 0, len(users))
	for _, u := range users {
		ps = append(ps, store.Profile{Login: u.Login, UserID: u.ID, Display: u.Display, Avatar: u.Avatar})
	}
	if err := s.st.SaveProfiles(ctx, ps); err != nil {
		return err
	}
	s.panel.Notify()
	// chatters' pictures and Twitch details for profiles, a hundred at a time, each once a week
	stale, _ := s.st.StaleProfiles(ctx, s.now().Add(-7*24*time.Hour), 500)
	for i := 0; i < len(stale); i += 100 {
		users, err := s.tw.UsersByLogin(ctx, stale[i:min(i+100, len(stale))])
		if err != nil {
			break
		}
		for _, u := range users {
			s.st.SetTwitchInfo(ctx, u.ID, store.TwitchInfo{Avatar: u.Avatar, Created: u.Created, Bio: u.Description}, s.now())
		}
	}
	if len(stale) > 0 {
		s.hub.Notify()
	}
	return nil
}

func (s *Server) logout(w http.ResponseWriter, r *http.Request) {
	if !s.sameOrigin(r) {
		http.Error(w, "forbidden", 403)
		return
	}
	if c, err := r.Cookie(s.sessName()); err == nil {
		if r.FormValue("csrf") == csrfFor(c.Value) {
			s.st.DeleteSession(r.Context(), c.Value)
			s.endViewerSession(w, r)
		}
	}
	http.SetCookie(w, &http.Cookie{Name: s.sessName(), Value: "", Path: "/", MaxAge: -1, HttpOnly: true, Secure: s.cfg.Secure(), SameSite: http.SameSiteLaxMode})
	http.Redirect(w, r, "/panel", http.StatusSeeOther)
}

/* ---------- viewers: signing in on the site ---------- */

// viewer returns who is signed in on the site (anyone with a Twitch account), or nil.
func (s *Server) viewer(r *http.Request) (*store.User, string) {
	c, err := r.Cookie(s.meName())
	if err != nil || c.Value == "" {
		return nil, ""
	}
	u, err := s.st.Session(r.Context(), c.Value, sessionTTL)
	if err != nil {
		return nil, ""
	}
	return &u, c.Value
}

// localBack accepts only a path on this site to return to after signing in.
func localBack(p string) string {
	if !strings.HasPrefix(p, "/") || strings.HasPrefix(p, "//") || strings.ContainsAny(p, "\\\r\n") || len(p) > 200 {
		return ""
	}
	return p
}

// signIn sends a viewer to Twitch. It asks for no scopes: Twitch only says who they are.
func (s *Server) signIn(w http.ResponseWriter, r *http.Request) {
	back := localBack(r.URL.Query().Get("weiter"))
	if me, _ := s.viewer(r); me != nil {
		if back == "" {
			back = "/ich"
		}
		http.Redirect(w, r, back, http.StatusFound)
		return
	}
	s.startOAuth(w, r, "me", back, nil, false)
}

func (s *Server) finishSignIn(w http.ResponseWriter, r *http.Request, me twitch.User, back string) {
	ctx := r.Context()
	u := store.User{ID: me.ID, Login: me.Login, Display: me.Display, Avatar: me.Avatar}
	if err := s.st.UpsertUser(ctx, u); err != nil {
		s.fail(w, r, err)
		return
	}
	if s.cfg.IsOwnerLogin(me.Login) {
		s.st.BindOwner(ctx, me.Login, me.ID)
	}
	if err := s.setViewerSession(w, r, u); err != nil {
		s.fail(w, r, err)
		return
	}
	// owners and mods get the panel with the same sign-in
	if role, err := s.roleOf(ctx, u); err == nil && role != RoleNone {
		token := randomToken()
		if s.st.CreateSession(ctx, token, u.ID, r.UserAgent(), sessionTTL) == nil {
			http.SetCookie(w, &http.Cookie{Name: s.sessName(), Value: token, Path: "/", MaxAge: int(sessionTTL.Seconds()), HttpOnly: true, Secure: s.cfg.Secure(), SameSite: http.SameSiteLaxMode})
		}
	}
	if back = localBack(back); back == "" {
		back = "/ich"
	}
	http.Redirect(w, r, back, http.StatusFound)
}

func (s *Server) setViewerSession(w http.ResponseWriter, r *http.Request, u store.User) error {
	token := randomToken()
	if err := s.st.CreateSession(r.Context(), token, u.ID, r.UserAgent(), sessionTTL); err != nil {
		return err
	}
	http.SetCookie(w, &http.Cookie{Name: s.meName(), Value: token, Path: "/", MaxAge: int(sessionTTL.Seconds()), HttpOnly: true, Secure: s.cfg.Secure(), SameSite: http.SameSiteLaxMode})
	return nil
}

func (s *Server) endViewerSession(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(s.meName()); err == nil {
		s.st.DeleteSession(r.Context(), c.Value)
	}
	http.SetCookie(w, &http.Cookie{Name: s.meName(), Value: "", Path: "/", MaxAge: -1, HttpOnly: true, Secure: s.cfg.Secure(), SameSite: http.SameSiteLaxMode})
}

// signOut ends the viewer's session and, if there is one, the panel session too.
func (s *Server) signOut(w http.ResponseWriter, r *http.Request) {
	_, tok := s.viewer(r)
	if !s.sameOrigin(r) || tok == "" || r.FormValue("csrf") != csrfFor(tok) {
		http.Error(w, "forbidden", 403)
		return
	}
	s.endViewerSession(w, r)
	if c, err := r.Cookie(s.sessName()); err == nil {
		s.st.DeleteSession(r.Context(), c.Value)
		http.SetCookie(w, &http.Cookie{Name: s.sessName(), Value: "", Path: "/", MaxAge: -1, HttpOnly: true, Secure: s.cfg.Secure(), SameSite: http.SameSiteLaxMode})
	}
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func (s *Server) disconnect(w http.ResponseWriter, r *http.Request) {
	u, role, sess := s.current(r)
	if u == nil || role != RoleOwner || !s.sameOrigin(r) || r.FormValue("csrf") != csrfFor(sess) {
		http.Error(w, "forbidden", 403)
		return
	}
	kind := r.PathValue("kind")
	if kind != "bot" && kind != "channel" {
		s.notFound(w, r)
		return
	}
	if err := s.st.DeleteToken(r.Context(), kind); err != nil {
		s.fail(w, r, err)
		return
	}
	s.st.Audit(r.Context(), u.ID, "disconnect", kind)
	s.wakeBot()
	s.panel.Notify()
	http.Redirect(w, r, "/panel/verbindungen", http.StatusSeeOther)
}
