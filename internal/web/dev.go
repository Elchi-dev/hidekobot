package web

import (
	"net/http"

	"github.com/Elchi-dev/hidekobot/internal/store"
)

// Dev routes exist only with HIDEKO_DEV=1, for checking pages locally without Twitch.

var devUsers = map[string]store.User{
	"elchi": {ID: "100", Login: "elchi_dev", Display: "Elchi_Dev"},
	"kazu":  {ID: "200", Login: "kazumihideko", Display: "KazumiHideko"},
	"mod":   {ID: "400", Login: "nachtfalter_", Display: "nachtfalter_"},
	"gast":  {ID: "500", Login: "someone", Display: "someone"}, // a viewer, no panel
}

// devLogin signs in as a test user: /dev/login?als=elchi|kazu|mod|gast. Everyone is signed
// in on the site; all but gast also get the panel.
func (s *Server) devLogin(w http.ResponseWriter, r *http.Request) {
	u, ok := devUsers[r.URL.Query().Get("als")]
	if !ok {
		http.Error(w, "als=elchi|kazu|mod|gast", 400)
		return
	}
	ctx := r.Context()
	if err := s.st.UpsertUser(ctx, u); err != nil {
		s.fail(w, r, err)
		return
	}
	if s.cfg.IsOwnerLogin(u.Login) {
		s.st.BindOwner(ctx, u.Login, u.ID)
	} else if r.URL.Query().Get("als") != "gast" {
		mods, _ := s.st.Moderators(ctx)
		found := false
		for _, m := range mods {
			found = found || m.UserID == u.ID
		}
		if !found {
			s.st.ReplaceModerators(ctx, append(mods, store.Moderator{UserID: u.ID, Login: u.Login, Display: u.Display}))
		}
	}
	token := randomToken()
	if err := s.st.CreateSession(ctx, token, u.ID, r.UserAgent(), sessionTTL); err != nil {
		s.fail(w, r, err)
		return
	}
	if r.URL.Query().Get("als") != "gast" {
		http.SetCookie(w, &http.Cookie{Name: s.sessName(), Value: token, Path: "/", MaxAge: int(sessionTTL.Seconds()), HttpOnly: true, Secure: s.cfg.Secure(), SameSite: http.SameSiteLaxMode})
	}
	s.setViewerSession(w, r, u)
	next := r.URL.Query().Get("weiter")
	if next == "" || next[0] != '/' {
		next = "/panel"
	}
	http.Redirect(w, r, next, http.StatusFound)
}

// devGallery shows every component in both themes, to compare them side by side.
func (s *Server) devGallery(w http.ResponseWriter, r *http.Request) {
	s.render(w, r, 200, "dev", view{Title: "Komponenten"})
}
