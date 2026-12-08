package web

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/Elchi-dev/hidekobot/internal/store"
)

// The panel's user page: everyone HidekoBot has seen, what the bot treats them as,
// their Tokens, their profile.

type userRow struct {
	store.Viewer
	Watch    string `json:"watch"`
	Seen     string `json:"seen"`
	TwitchAs string `json:"twitchAs"` // what Twitch says they are
}

func twitchRole(roles string) string {
	switch {
	case strings.Contains(roles, "broadcaster"):
		return "broadcaster"
	case strings.Contains(roles, "moderator"):
		return "mod"
	case strings.Contains(roles, "vip"):
		return "vip"
	case strings.Contains(roles, "subscriber"), strings.Contains(roles, "founder"):
		return "sub"
	}
	return "everyone"
}

var roleNames = map[string]string{"broadcaster": "Broadcaster", "mod": "Mod", "vip": "VIP", "sub": "Sub", "everyone": "Zuschauer", "ignore": "Ignoriert"}

func (s *Server) row(v store.Viewer) userRow {
	r := userRow{Viewer: v, Watch: hoursText(v.Minutes()), TwitchAs: twitchRole(v.Roles)}
	if v.LastSeen > 0 {
		r.Seen = ago(s.now(), time.Unix(v.LastSeen, 0))
	} else {
		r.Seen = "Noch nicht im Chat"
	}
	return r
}

func hoursText(min int64) string {
	switch {
	case min < 60:
		return thousands(min) + " Min."
	case min < 600:
		return strconv.FormatFloat(float64(min)/60, 'f', 1, 64) + " Std."
	}
	return thousands(min/60) + " Std."
}

// ago says when something was, the way a person would.
func ago(now, t time.Time) string {
	d := now.Sub(t)
	switch {
	case d < 2*time.Minute:
		return "Gerade eben"
	case d < time.Hour:
		return fmt.Sprintf("Vor %d Minuten", int(d.Minutes()))
	case d < 2*time.Hour:
		return "Vor einer Stunde"
	case d < 24*time.Hour:
		return fmt.Sprintf("Vor %d Stunden", int(d.Hours()))
	case d < 48*time.Hour:
		return "Gestern"
	case d < 30*24*time.Hour:
		return fmt.Sprintf("Vor %d Tagen", int(d.Hours()/24))
	}
	return "Am " + t.In(berlin).Format("02.01.2006")
}

type usersView struct {
	Rows     []userRow
	Total    int
	Currency string
	Q, Sort  string
}

const usersPage = 50

func (s *Server) listUsers(r *http.Request) ([]userRow, int, error) {
	q, sort := r.URL.Query().Get("q"), r.URL.Query().Get("sort")
	off, _ := strconv.Atoi(r.URL.Query().Get("ab"))
	vs, total, err := s.st.Viewers(r.Context(), q, sort, usersPage, max(0, off))
	rows := make([]userRow, 0, len(vs))
	for _, v := range vs {
		rows = append(rows, s.row(v))
	}
	return rows, total, err
}

func (s *Server) panelUsers(w http.ResponseWriter, r *http.Request) {
	u, role, sess, ok := s.inPanel(w, r)
	if !ok {
		return
	}
	rows, total, err := s.listUsers(r)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	v := usersView{Rows: rows, Total: total, Currency: s.st.Setting(r.Context(), "currency", "Tokens"), Q: r.URL.Query().Get("q"), Sort: r.URL.Query().Get("sort")}
	s.panelRender(w, r, 200, "panel_nutzer", "Nutzer", u, role, sess, panelView{Section: "nutzer", Body: v})
}

func (s *Server) apiUsers(w http.ResponseWriter, r *http.Request) {
	if _, _, _, ok := s.apiPanel(w, r); !ok {
		return
	}
	rows, total, err := s.listUsers(r)
	if err != nil {
		writeJSON(w, 500, map[string]string{"problem": "Die Liste konnte nicht geladen werden."})
		return
	}
	writeJSON(w, 200, map[string]any{"users": rows, "total": total, "page": usersPage})
}

type badgeState struct {
	store.Badge
	Has bool
}

type userView struct {
	V        userRow
	Badges   []badgeState
	History  []profileRow
	Currency string
	CanEdit  bool
	Roles    []roleChoice
}

type roleChoice struct{ Key, Label, Hint string }

func (s *Server) panelUser(w http.ResponseWriter, r *http.Request) {
	u, role, sess, ok := s.inPanel(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	v, err := s.st.ViewerByID(ctx, r.PathValue("id"))
	if err != nil {
		s.notFound(w, r)
		return
	}
	d := userView{V: s.row(v), Currency: s.st.Setting(ctx, "currency", "Tokens"), CanEdit: role == RoleOwner}
	tw := roleNames[d.V.TwitchAs]
	d.Roles = []roleChoice{
		{"", "Wie auf Twitch", "Gerade: " + tw},
		{"everyone", "Zuschauer", "Keine Sub-, VIP- oder Mod-Befehle"},
		{"sub", "Sub", "Befehle für Subs"},
		{"vip", "VIP", "Befehle bis VIP"},
		{"mod", "Mod", "Alle Befehle, kein Cooldown"},
		{"ignore", "Ignorieren", "HidekoBot reagiert auf nichts"},
	}
	all, _ := s.st.AllBadges(ctx)
	has, _ := s.st.BadgesOf(ctx, v.ID)
	held := map[string]bool{}
	for _, b := range has {
		held[b.ID] = true
	}
	for _, b := range all {
		d.Badges = append(d.Badges, badgeState{Badge: b, Has: held[b.ID]})
	}
	hist, _ := s.st.History(ctx, v.ID, 20)
	for _, h := range hist {
		what := h.Note
		if what == "" {
			what = reasonText[h.Reason]
		}
		d.History = append(d.History, profileRow{When: h.At.In(berlin).Format("02.01.2006 15:04"), What: what, Amount: h.Amount})
	}
	s.panelRender(w, r, 200, "panel_nutzer_detail", v.Display, u, role, sess, panelView{Section: "nutzer", Body: d})
}

func (s *Server) ownerAPI(w http.ResponseWriter, r *http.Request) (*store.User, store.Viewer, bool) {
	u, role, _, ok := s.apiPanel(w, r)
	if !ok {
		return nil, store.Viewer{}, false
	}
	if role != RoleOwner {
		writeJSON(w, 403, map[string]string{"problem": "Das dürfen nur Kazu und Elchi."})
		return nil, store.Viewer{}, false
	}
	v, err := s.st.ViewerByID(r.Context(), r.PathValue("id"))
	if err != nil {
		writeJSON(w, 404, map[string]string{"problem": "Diese Person kennt HidekoBot nicht."})
		return nil, v, false
	}
	return u, v, true
}

// apiSaveUser sets role, profile visibility and whether someone earns.
func (s *Server) apiSaveUser(w http.ResponseWriter, r *http.Request) {
	u, v, ok := s.ownerAPI(w, r)
	if !ok {
		return
	}
	var in struct {
		Role     *string `json:"role"`
		Hidden   *bool   `json:"hidden"`
		Excluded *bool   `json:"excluded"`
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&in) != nil {
		writeJSON(w, 400, map[string]string{"problem": "Das kam nicht richtig an."})
		return
	}
	ctx := r.Context()
	var did []string
	if in.Role != nil {
		if err := s.st.SetRole(ctx, v.ID, *in.Role); err != nil {
			writeJSON(w, 400, map[string]string{"problem": "Diese Rolle gibt es nicht."})
			return
		}
		did = append(did, "Rolle "+*in.Role)
	}
	if in.Hidden != nil {
		s.st.SetHidden(ctx, v.ID, *in.Hidden)
		did = append(did, fmt.Sprintf("versteckt %v", *in.Hidden))
	}
	if in.Excluded != nil {
		s.st.Exclude(ctx, store.Who{ID: v.ID, Login: v.Login, Display: v.Display}, *in.Excluded)
		did = append(did, fmt.Sprintf("ausgeschlossen %v", *in.Excluded))
	}
	s.st.Audit(ctx, u.ID, "user", v.Login+": "+strings.Join(did, ", "))
	s.hub.Notify()
	s.panel.Notify()
	nv, _ := s.st.ViewerByID(ctx, v.ID)
	writeJSON(w, 200, s.row(nv))
}

// apiUserTokens adds, takes or sets someone's Tokens, as a booking with a reason.
func (s *Server) apiUserTokens(w http.ResponseWriter, r *http.Request) {
	u, v, ok := s.ownerAPI(w, r)
	if !ok {
		return
	}
	var in struct {
		Mode   string `json:"mode"` // add, take, set
		Amount int64  `json:"amount"`
		Reason string `json:"reason"`
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&in) != nil || in.Amount < 0 || in.Amount > 1_000_000_000 {
		writeJSON(w, 400, map[string]string{"problem": "Bitte eine Zahl von 0 bis 1.000.000.000."})
		return
	}
	delta := in.Amount
	switch in.Mode {
	case "take":
		delta = -min(in.Amount, v.Tokens)
	case "set":
		delta = in.Amount - v.Tokens
	case "add":
	default:
		writeJSON(w, 400, map[string]string{"problem": "Das kam nicht richtig an."})
		return
	}
	if delta == 0 {
		writeJSON(w, 200, s.row(v))
		return
	}
	note := strings.TrimSpace(in.Reason)
	if len([]rune(note)) > 80 {
		note = string([]rune(note)[:80])
	}
	if note == "" {
		note = "Im Panel angepasst"
	}
	note += " (" + u.Display + ")"
	_, _, err := s.st.Book(r.Context(), store.Entry{Who: store.Who{ID: v.ID, Login: v.Login, Display: v.Display}, Amount: delta, Reason: "correction", Note: note})
	if errors.Is(err, store.ErrNotEnough) || err != nil {
		writeJSON(w, 400, map[string]string{"problem": "Das hat nicht geklappt."})
		return
	}
	s.st.Audit(r.Context(), u.ID, "tokens", fmt.Sprintf("%s %+d", v.Login, delta))
	s.hub.Notify()
	nv, _ := s.st.ViewerByID(r.Context(), v.ID)
	writeJSON(w, 200, s.row(nv))
}

// apiUserBadge gives or takes a badge. The Developer badge belongs to one account only.
func (s *Server) apiUserBadge(w http.ResponseWriter, r *http.Request) {
	u, v, ok := s.ownerAPI(w, r)
	if !ok {
		return
	}
	var in struct {
		Badge string `json:"badge"`
		On    bool   `json:"on"`
	}
	json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&in)
	all, _ := s.st.AllBadges(r.Context())
	var b *store.Badge
	for i := range all {
		if all[i].ID == in.Badge {
			b = &all[i]
		}
	}
	if b == nil || b.Kind == "fixed" {
		writeJSON(w, 400, map[string]string{"problem": "Dieses Abzeichen lässt sich nicht vergeben."})
		return
	}
	if in.On {
		s.st.Grant(r.Context(), v.ID, b.ID, u.ID)
	} else {
		s.st.Revoke(r.Context(), v.ID, b.ID)
	}
	s.st.Audit(r.Context(), u.ID, "badge", fmt.Sprintf("%s %s %v", v.Login, b.ID, in.On))
	s.hub.Notify()
	writeJSON(w, 200, map[string]bool{"ok": true})
}
