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
	c, err := r.Cookie(sessionCookie)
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
	Expires int64  `json:"e"`
}

func (s *Server) redirectURI() string { return s.cfg.PublicURL + "/auth/callback" }

func (s *Server) startOAuth(w http.ResponseWriter, r *http.Request, purpose string, scopes []string, force bool) {
	st := oauthState{State: randomToken(), Purpose: purpose, Expires: s.now().Add(10 * time.Minute).Unix()}
	b, _ := json.Marshal(st)
	http.SetCookie(w, &http.Cookie{Name: oauthCookie, Value: base64.RawURLEncoding.EncodeToString(b), Path: "/", MaxAge: 600, HttpOnly: true, Secure: s.cfg.Secure(), SameSite: http.SameSiteLaxMode})
	http.Redirect(w, r, s.tw.AuthorizeURL(s.redirectURI(), st.State, scopes, force), http.StatusFound)
}

func (s *Server) login(w http.ResponseWriter, r *http.Request) {
	if u, _, _ := s.current(r); u != nil {
		http.Redirect(w, r, "/panel", http.StatusFound)
		return
	}
	s.startOAuth(w, r, "login", nil, false)
}

// connect lets an owner link the bot account or Kazu's channel.
func (s *Server) connect(w http.ResponseWriter, r *http.Request) {
	u, role, _ := s.current(r)
	if u == nil {
		http.Redirect(w, r, "/panel", http.StatusFound)
		return
	}
	if role != RoleOwner {
		s.render(w, r, 403, "denied", view{Title: "Kein Zugang", Data: deniedData{Code: "owner"}})
		return
	}
	switch r.PathValue("kind") {
	case "bot":
		s.startOAuth(w, r, "bot", twitch.BotScopes, true)
	case "channel":
		s.startOAuth(w, r, "channel", twitch.ChannelScopes, true)
	default:
		s.notFound(w, r)
	}
}

func (s *Server) callback(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	c, err := r.Cookie(oauthCookie)
	http.SetCookie(w, &http.Cookie{Name: oauthCookie, Value: "", Path: "/", MaxAge: -1, HttpOnly: true, Secure: s.cfg.Secure(), SameSite: http.SameSiteLaxMode})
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
		http.Redirect(w, r, "/panel", http.StatusFound)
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
	case "bot", "channel":
		s.finishConnect(w, r, st.Purpose, me, tok)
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
		s.log.Info("panel access refused", "login", me.Login)
		s.render(w, r, 403, "denied", view{Title: "Kein Zugang", Data: deniedData{Code: "nobody"}, User: &u})
		return
	}
	token := randomToken()
	if err := s.st.CreateSession(ctx, token, u.ID, r.UserAgent(), sessionTTL); err != nil {
		s.fail(w, r, err)
		return
	}
	http.SetCookie(w, &http.Cookie{Name: sessionCookie, Value: token, Path: "/", MaxAge: int(sessionTTL.Seconds()), HttpOnly: true, Secure: s.cfg.Secure(), SameSite: http.SameSiteLaxMode})
	s.st.Audit(ctx, u.ID, "login", role)
	http.Redirect(w, r, "/panel", http.StatusFound)
}

func (s *Server) finishConnect(w http.ResponseWriter, r *http.Request, kind string, me twitch.User, tok twitch.Tokens) {
	ctx := r.Context()
	u, role, _ := s.current(r)
	if u == nil || role != RoleOwner {
		s.render(w, r, 403, "denied", view{Title: "Kein Zugang", Data: deniedData{Code: "owner"}})
		return
	}
	want := s.cfg.BotLogin
	if kind == "channel" {
		want = s.cfg.ChannelLogin
	}
	if !strings.EqualFold(me.Login, want) {
		s.render(w, r, 400, "denied", view{Title: "Falsches Konto", Data: deniedData{Code: "wrong", Want: want, Got: me.Login}, User: u, Role: role})
		return
	}
	if err := s.saveToken(ctx, kind, me, tok); err != nil {
		s.fail(w, r, err)
		return
	}
	s.st.Audit(ctx, u.ID, "connect", kind+" "+me.Login)
	if kind == "channel" {
		if err := s.SyncModerators(ctx); err != nil {
			s.log.Warn("moderator sync", "err", err)
		}
	}
	http.Redirect(w, r, "/panel", http.StatusFound)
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
	for _, id := range gone {
		if ok, _ := s.st.IsOwnerID(ctx, id, s.cfg.Owners); !ok {
			s.st.DeleteUserSessions(ctx, id)
		}
	}
	return nil
}

func (s *Server) logout(w http.ResponseWriter, r *http.Request) {
	if !s.sameOrigin(r) {
		http.Error(w, "forbidden", 403)
		return
	}
	if c, err := r.Cookie(sessionCookie); err == nil {
		if r.FormValue("csrf") == csrfFor(c.Value) {
			s.st.DeleteSession(r.Context(), c.Value)
		}
	}
	http.SetCookie(w, &http.Cookie{Name: sessionCookie, Value: "", Path: "/", MaxAge: -1, HttpOnly: true, Secure: s.cfg.Secure(), SameSite: http.SameSiteLaxMode})
	http.Redirect(w, r, "/panel", http.StatusSeeOther)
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
	http.Redirect(w, r, "/panel", http.StatusSeeOther)
}

/* ---------- the panel page ---------- */

type connection struct {
	Kind, Label, Want, Login, Scopes, Since string
	Connected, Missing                      bool
}

type panelData struct {
	Connections []connection
	Owners      []store.Owner
	Mods        []store.Moderator
}

func (s *Server) panel(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	u, role, sess := s.current(r)
	if u == nil {
		s.render(w, r, 200, "login", view{Title: "Panel"})
		return
	}
	var conns []connection
	for _, k := range []struct {
		kind, label, want string
		scopes            []string
	}{
		{"bot", "Bot-Account", s.cfg.BotLogin, twitch.BotScopes},
		{"channel", "Kazus Kanal", s.cfg.ChannelLogin, twitch.ChannelScopes},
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
		conns = append(conns, c)
	}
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
	s.render(w, r, 200, "panel", view{Title: "Panel", User: u, Role: role, CSRF: csrfFor(sess), Data: panelData{Connections: conns, Owners: owners, Mods: mods}})
}
