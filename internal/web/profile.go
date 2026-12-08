package web

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"sort"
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

type twBadge struct{ Title, Image string }

type badgeCard struct {
	store.Badge
	Has      bool
	When     string
	Progress int    // percent, for badges on the way
	Left     string // what is missing, "Noch 7 Stunden"
}

type profileFact struct{ Label, Value, Sub string }

type profileData struct {
	V          store.Viewer
	Badges     []store.Badge
	Collection []badgeCard
	Stats      []profileStat
	Facts      []profileFact
	TwBadges   []twBadge
	History    []profileRow
	Currency   string
	Since      string
	Seen       string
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
	if v.ProfileAt == 0 {
		if u, err := s.tw.UserByLogin(ctx, v.Login); err == nil && u.ID == v.ID {
			s.st.SetTwitchInfo(ctx, v.ID, store.TwitchInfo{Avatar: u.Avatar, Created: u.Created, Bio: u.Description}, s.now())
			v.Avatar, v.TwCreated, v.Bio = u.Avatar, u.Created.Unix(), u.Description
		}
	}
	d := profileData{V: v, Currency: s.st.Setting(ctx, "currency", "Tokens")}
	d.Badges, _ = s.st.BadgesOf(ctx, v.ID)
	d.Collection = s.collection(ctx, v, d.Badges)
	d.TwBadges = s.twBadges(ctx, v.TwBadges)
	if v.LastSeen > 0 {
		d.Seen = ago(s.now(), time.Unix(v.LastSeen, 0))
	}
	d.Facts = s.facts(v)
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
	streak := streams(v.Streak) + " am Stück"
	if v.BestStreak > v.Streak {
		streak += ", Rekord " + thousands(int64(v.BestStreak))
	}
	d.Stats = append(d.Stats, watch,
		profileStat{"Nachrichten", thousands(v.Messages), "", "mint"},
		profileStat{"Streak", thousands(int64(v.Streak)), streak, "orange"},
	)
	if !v.Excluded {
		d.Stats = append(d.Stats, profileStat{"Als Erstes im Chat", thousands(int64(v.Firsts)), "mal", "sakura"})
	}
	s.render(w, r, 200, "profil", view{Title: v.Display, Data: d})
}

func streams(n int) string {
	if n == 1 {
		return "Stream"
	}
	return "Streams"
}

// twBadges turns the Twitch badges of someone's last message into pictures.
func (s *Server) twBadges(ctx context.Context, raw string) []twBadge {
	var bs []struct {
		SetID string `json:"set_id"`
		ID    string `json:"id"`
	}
	if json.Unmarshal([]byte(raw), &bs) != nil || len(bs) == 0 {
		return nil
	}
	pics := s.chatBadges(ctx)
	var out []twBadge
	for _, b := range bs {
		if p, ok := pics[b.SetID+"/"+b.ID]; ok && strings.HasPrefix(p.Image, "https://static-cdn.jtvnw.net/") {
			out = append(out, twBadge{Title: p.Title, Image: p.Image})
		}
	}
	return out
}

// collection is every badge one can have on a profile: what someone has, and what is next.
func (s *Server) collection(ctx context.Context, v store.Viewer, has []store.Badge) []badgeCard {
	all, _ := s.st.AllBadges(ctx)
	held := map[string]store.Badge{}
	for _, b := range has {
		held[b.ID] = b
	}
	hours := v.Minutes() / 60
	var out []badgeCard
	nextHour := true
	for _, b := range all {
		h, ok := held[b.ID]
		c := badgeCard{Badge: b, Has: ok}
		if ok {
			c.When = time.Unix(h.At, 0).In(berlin).Format("02.01.2006")
			out = append(out, c)
			continue
		}
		switch {
		case b.Kind != "auto" || b.ID == "early" || b.ID == "broadcaster" || b.ID == "mod" || b.ID == "vip" || b.ID == "sub":
			continue // not something to work towards
		case strings.HasPrefix(b.ID, "h"):
			if !nextHour {
				continue
			}
			nextHour = false
			for _, hb := range store.HourBadges {
				if hb.ID == b.ID {
					c.Progress = int(min(100, hours*100/hb.Hours))
					c.Left = fmt.Sprintf("Noch %s %s", thousands(hb.Hours-hours), map[bool]string{true: "Stunde", false: "Stunden"}[hb.Hours-hours == 1])
				}
			}
		case b.ID == "streak10":
			c.Progress = min(100, v.Streak*10)
			c.Left = fmt.Sprintf("Noch %d %s am Stück", 10-v.Streak, streams(10-v.Streak))
		case b.ID == "first":
			c.Left = "Einmal als Erstes im Chat sein"
		}
		out = append(out, c)
	}
	// what someone has first, then what is next
	sort.SliceStable(out, func(i, j int) bool { return out[i].Has && !out[j].Has })
	return out
}

func (s *Server) facts(v store.Viewer) []profileFact {
	var out []profileFact
	if v.FollowedAt > 0 {
		at := time.Unix(v.FollowedAt, 0)
		out = append(out, profileFact{"Folgt Kazu seit", at.In(berlin).Format("02.01.2006"), since(s.now(), at)})
	}
	if v.TwCreated > 0 {
		at := time.Unix(v.TwCreated, 0)
		out = append(out, profileFact{"Auf Twitch seit", at.In(berlin).Format("02.01.2006"), since(s.now(), at)})
	}
	if v.LastSeen > 0 {
		out = append(out, profileFact{"Zuletzt im Chat", ago(s.now(), time.Unix(v.LastSeen, 0)), ""})
	}
	return out
}

// since says how long ago something was, in years, months or days.
func since(now, t time.Time) string {
	days := int(now.Sub(t).Hours() / 24)
	switch {
	case days >= 730:
		return fmt.Sprintf("%d Jahre", days/365)
	case days >= 365:
		return "Über ein Jahr"
	case days >= 60:
		return fmt.Sprintf("%d Monate", days/30)
	case days >= 30:
		return "Ein Monat"
	case days >= 2:
		return fmt.Sprintf("%d Tage", days)
	}
	return "Ganz neu"
}
