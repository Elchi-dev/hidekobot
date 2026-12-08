package web

import (
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/Elchi-dev/hidekobot/internal/store"
)

var reLogin = regexp.MustCompile(`^[a-z0-9_]{1,25}$`)

type profileRow struct {
	When   string
	What   string
	Amount int64
}

type profileStat struct {
	Label, Value, Unit, Tone string
}

type profileData struct {
	V        store.Viewer
	Badges   []store.Badge
	Stats    []profileStat
	History  []profileRow
	Currency string
	Since    string
}

// what a booking says on the profile, when its note does not say it already
var reasonText = map[string]string{
	"stream": "Zuschauen und Chatten", "hello": "Erste Nachricht im Stream", "first": "Als Erstes im Chat",
	"streak": "Wieder dabei", "follow": "Gefolgt", "bits": "Bits", "sub": "Abo", "gift": "Abos verschenkt",
	"give_out": "Verschenkt", "give_in": "Geschenkt bekommen", "correction": "Korrektur", "import": "Übernommen",
}

func (s *Server) profile(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	login := strings.ToLower(strings.TrimPrefix(r.PathValue("name"), "@"))
	if !reLogin.MatchString(login) {
		s.notFound(w, r)
		return
	}
	v, err := s.st.ViewerByLogin(ctx, login)
	if err != nil || v.Hidden {
		s.notFound(w, r)
		return
	}
	if r.PathValue("name") != "@"+v.Login {
		http.Redirect(w, r, "/p/@"+v.Login, http.StatusMovedPermanently)
		return
	}
	if v.Avatar == "" {
		if u, err := s.tw.UserByLogin(ctx, v.Login); err == nil && u.ID == v.ID {
			s.st.SetAvatars(ctx, map[string]string{v.ID: u.Avatar})
			v.Avatar = u.Avatar
		}
	}
	d := profileData{V: v, Currency: s.st.Setting(ctx, "currency", "Tokens")}
	d.Badges, _ = s.st.BadgesOf(ctx, v.ID)
	hist, _ := s.st.History(ctx, v.ID, 30)
	for _, h := range hist {
		what := h.Note
		if what == "" {
			what = reasonText[h.Reason]
		}
		d.History = append(d.History, profileRow{When: h.At.In(berlin).Format("02.01.2006"), What: what, Amount: h.Amount})
	}
	if v.ImportedMin > 0 {
		d.Since = "Schon vor HidekoBot"
	} else if v.FirstSeen > 0 {
		d.Since = "Seit " + time.Unix(v.FirstSeen, 0).In(berlin).Format("02.01.2006")
	}
	if !v.Excluded {
		place := "Noch keiner"
		if v.Rank > 0 {
			place = "#" + thousands(int64(v.Rank))
		}
		d.Stats = append(d.Stats, profileStat{d.Currency, thousands(v.Tokens), "", "lemon"}, profileStat{"Platz", place, "", "sky"})
	}
	hours := v.Minutes() / 60
	watch := profileStat{"Zugeschaut", thousands(hours), "Stunden", "violet"}
	if hours == 1 {
		watch.Unit = "Stunde"
	}
	if hours == 0 {
		watch = profileStat{"Zugeschaut", thousands(v.Minutes()), "Minuten", "violet"}
	}
	d.Stats = append(d.Stats, watch,
		profileStat{"Nachrichten", thousands(v.Messages), "", "mint"},
		profileStat{"Streak", thousands(int64(v.Streak)), streams(v.Streak), "orange"},
		profileStat{"Beste Streak", thousands(int64(v.BestStreak)), streams(v.BestStreak), "sakura"},
	)
	s.render(w, r, 200, "profil", view{Title: v.Display, Data: d})
}

func streams(n int) string {
	if n == 1 {
		return "Stream"
	}
	return "Streams"
}
