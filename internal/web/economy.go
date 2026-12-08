package web

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/Elchi-dev/hidekobot/internal/bot"
	"github.com/Elchi-dev/hidekobot/internal/store"
	"github.com/Elchi-dev/hidekobot/internal/twitch"
)

// chatBadges returns Twitch's badge pictures, fetched at most every six hours.
func (s *Server) chatBadges(ctx context.Context) map[string]twitch.ChatBadge {
	s.badgeMu.Lock()
	defer s.badgeMu.Unlock()
	if s.badges != nil && s.now().Sub(s.badgesAt) < 6*time.Hour {
		return s.badges
	}
	channel := ""
	if t, err := s.st.Token(ctx, "channel"); err == nil {
		channel = t.UserID
	} else if t, err := s.st.Token(ctx, "bot"); err == nil {
		channel = t.UserID
	}
	if b, err := s.tw.ChatBadges(ctx, channel); err == nil {
		s.badges, s.badgesAt = b, s.now()
	} else if s.badges == nil {
		s.badgesAt = s.now().Add(-5 * time.Hour) // try again in an hour, not on every page view
		return map[string]twitch.ChatBadge{}
	}
	return s.badges
}

/* ---------- the StreamElements watch time import ---------- */

type importResult struct {
	At       time.Time `json:"at"`
	Channel  string    `json:"channel"`
	Found    int       `json:"found"`    // rows StreamElements had
	Imported int       `json:"imported"` // matched to a Twitch account
	Missing  []string  `json:"missing"`  // renamed or deleted accounts
	Bots     int       `json:"bots"`
	Minutes  int64     `json:"minutes"`
}

func (s *Server) seGet(ctx context.Context, path string, into any) error {
	req, err := http.NewRequestWithContext(ctx, "GET", s.seBase+path, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")
	res, err := (&http.Client{Timeout: 20 * time.Second}).Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode == 404 {
		return errNoChannel
	}
	if res.StatusCode != 200 {
		return fmt.Errorf("StreamElements antwortet mit %d", res.StatusCode)
	}
	return json.NewDecoder(res.Body).Decode(into)
}

var errNoChannel = errors.New("Diesen Kanal kennt StreamElements nicht.")

// importStreamElements copies the watch time StreamElements counted into imported_min.
func (s *Server) importStreamElements(ctx context.Context, login string) (importResult, error) {
	if !s.importing.TryLock() {
		return importResult{}, errors.New("Der Import läuft schon.")
	}
	defer s.importing.Unlock()
	res := importResult{At: s.now(), Channel: login, Missing: []string{}}
	var ch struct {
		ID string `json:"_id"`
	}
	if err := s.seGet(ctx, "/channels/"+url.PathEscape(login), &ch); err != nil {
		return res, err
	}
	minutes := map[string]int64{}
	for offset := 0; offset < 100000; {
		var page struct {
			Total int `json:"_total"`
			Users []struct {
				Minutes  int64  `json:"minutes"`
				Username string `json:"username"`
			} `json:"users"`
		}
		if err := s.seGet(ctx, fmt.Sprintf("/points/%s/watchtime?limit=1000&offset=%d", url.PathEscape(ch.ID), offset), &page); err != nil {
			return res, err
		}
		for _, u := range page.Users {
			l := strings.ToLower(u.Username)
			res.Found++
			if bot.KnownBot(l) || l == strings.ToLower(s.cfg.BotLogin) || l == strings.ToLower(login) {
				res.Bots++
				continue
			}
			if u.Minutes > 0 {
				minutes[l] = u.Minutes
			}
		}
		offset += len(page.Users)
		if len(page.Users) == 0 || offset >= page.Total {
			break
		}
	}
	logins := make([]string, 0, len(minutes))
	for l := range minutes {
		logins = append(logins, l)
	}
	var rows []store.Imported
	seen := map[string]bool{}
	for i := 0; i < len(logins); i += 100 {
		users, err := s.tw.UsersByLogin(ctx, logins[i:min(i+100, len(logins))])
		if err != nil {
			return res, err
		}
		for _, u := range users {
			seen[u.Login] = true
			rows = append(rows, store.Imported{Who: store.Who{ID: u.ID, Login: u.Login, Display: u.Display}, Minutes: minutes[u.Login]})
			res.Minutes += minutes[u.Login]
		}
	}
	for _, l := range logins {
		if !seen[l] {
			res.Missing = append(res.Missing, l)
		}
	}
	if err := s.st.ImportWatch(ctx, rows); err != nil {
		return res, err
	}
	res.Imported = len(rows)
	go s.RefreshProfiles(context.WithoutCancel(ctx)) // their pictures, right away
	if b, err := json.Marshal(res); err == nil {
		s.st.SetSetting(ctx, "se_import", string(b))
	}
	s.hub.Notify()
	return res, nil
}

func (s *Server) lastImport(ctx context.Context) *importResult {
	var r importResult
	if json.Unmarshal([]byte(s.st.Setting(ctx, "se_import", "")), &r) != nil || r.At.IsZero() {
		return nil
	}
	return &r
}

/* ---------- the panel's economy page ---------- */

type econField struct {
	Key, Label, Unit, Hint string
	Min, Max               int64
	Value                  int64
}

type econGroup struct {
	Title, Text string
	Fields      []econField
}

type econText struct {
	Key, Label, Hint, Value, Default string
	Switch                           string // the key of the switch that turns it on
	On                               bool
	Follows                          bool // shares the switch of the text before it
}

func econGroups() []econGroup {
	return []econGroup{
		{"Verdienen", "Alle fünf Minuten bekommt jede Person im Chat etwas. Wer gerade mitschreibt, bekommt mehr.", []econField{
			{Key: "econ_watch", Label: "Fürs Zuschauen", Unit: "pro 5 Minuten", Max: 10000},
			{Key: "econ_active", Label: "Extra fürs Mitschreiben", Unit: "pro 5 Minuten", Max: 10000},
			{Key: "econ_active_min", Label: "Mitschreiben heißt: geschrieben in den letzten", Min: 1, Max: 120},
		}},
		{"Boni", "Einmalige Belohnungen. Der Follow-Bonus gilt auch für alle, die schon vor HidekoBot gefolgt sind.", []econField{
			{Key: "econ_hello", Label: "Erste Nachricht im Stream", Unit: "einmal pro Stream", Max: 100000},
			{Key: "econ_first", Label: "Als Erstes im Chat", Unit: "einmal pro Stream", Max: 100000},
			{Key: "econ_streak_step", Label: "Wieder dabei", Unit: "pro Stream am Stück", Max: 100000, Hint: "Ab dem zweiten Stream in Folge"},
			{Key: "econ_streak_max", Label: "Wieder dabei höchstens", Unit: "pro Stream", Max: 100000},
			{Key: "econ_follow", Label: "Follow", Unit: "einmalig", Max: 1000000},
		}},
		{"Bits und Abos", "Wer Kazu unterstützt, bekommt etwas zurück.", []econField{
			{Key: "econ_bit", Label: "Pro Bit", Max: 10000},
			{Key: "econ_sub1", Label: "Abo Stufe 1 und Prime", Unit: "pro Monat", Max: 10000000},
			{Key: "econ_sub2", Label: "Abo Stufe 2", Unit: "pro Monat", Max: 10000000},
			{Key: "econ_sub3", Label: "Abo Stufe 3", Unit: "pro Monat", Max: 10000000},
			{Key: "econ_gift", Label: "Pro verschenktem Abo", Unit: "Stufe 1, höhere Stufen entsprechend mehr", Max: 10000000},
			{Key: "econ_hype", Label: "Während eines Hype Trains", Unit: "fürs Zuschauen und Mitschreiben", Min: 1, Max: 10},
		}},
		{"Verschenken", "Mit !give @name Anzahl geben Leute einander etwas ab.", []econField{
			{Key: "econ_give_min", Label: "Mindestens", Unit: "pro !give", Min: 1, Max: 1000000},
			{Key: "econ_give_day", Label: "Höchstens", Unit: "pro Person und Tag", Max: 100000000},
		}},
	}
}

func (s *Server) econTexts(ctx context.Context) []econText {
	ts := []econText{
		{Key: "txt_first", Label: "Wenn jemand als Erstes im Chat ist", Hint: "{user}, {amount}, {currency}", Switch: "econ_say_first"},
		{Key: "txt_hype", Label: "Wenn ein Hype Train losgeht", Hint: "{mult}, {currency}. Als Ankündigung im Chat.", Switch: "econ_say_hype"},
		{Key: "txt_hype_end", Label: "Wenn der Hype Train vorbei ist", Hint: "{level}, {mult}, {currency}", Switch: "econ_say_hype", Follows: true},
		{Key: "txt_mythic", Label: "Wenn jemand ein mythisches Achievement freischaltet", Hint: "{user}, {achievement}, {people} (\"3 Leute\"), {count} (nur die Zahl)", Switch: "econ_say_mythic"},
	}
	for i := range ts {
		ts[i].Default = bot.TextDefault(ts[i].Key)
		ts[i].Value = s.st.Setting(ctx, ts[i].Key, "")
		if strings.TrimSpace(ts[i].Value) == "" {
			ts[i].Value = ts[i].Default
		}
		ts[i].On = s.st.Setting(ctx, ts[i].Switch, "1") != "0"
	}
	return ts
}

type economyView struct {
	Groups   []econGroup
	Texts    []econText
	Currency string
	Import   *importResult
	Channel  string
	CanEdit  bool
}

func (s *Server) panelEconomy(w http.ResponseWriter, r *http.Request) {
	u, role, sess, ok := s.inPanel(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	gs := econGroups()
	for gi := range gs {
		for fi := range gs[gi].Fields {
			f := &gs[gi].Fields[fi]
			f.Value = bot.EconDefault(f.Key)
			if v, err := parseInt(s.st.Setting(ctx, f.Key, "")); err == nil {
				f.Value = v
			}
		}
	}
	v := economyView{Groups: gs, Texts: s.econTexts(ctx), Currency: s.st.Setting(ctx, "currency", "Tokens"), Import: s.lastImport(ctx), Channel: s.cfg.ChannelLogin, CanEdit: role == RoleOwner}
	s.panelRender(w, r, 200, "panel_economy", "Economy", u, role, sess, panelView{Section: "economy", Body: v})
}

// apiSaveEconomy stores every value of the economy page at once.
func (s *Server) apiSaveEconomy(w http.ResponseWriter, r *http.Request) {
	u, role, sess, ok := s.apiPanel(w, r)
	if !ok {
		return
	}
	if role != RoleOwner {
		writeJSON(w, 403, map[string]string{"problem": "Das dürfen nur Kazu und Elchi."})
		return
	}
	_ = sess
	var in map[string]json.RawMessage
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&in); err != nil {
		writeJSON(w, 400, map[string]string{"problem": "Das kam nicht richtig an."})
		return
	}
	ctx := r.Context()
	set := map[string]string{}
	for _, g := range econGroups() {
		for _, f := range g.Fields {
			raw, ok := in[f.Key]
			if !ok {
				continue
			}
			var n int64
			if json.Unmarshal(raw, &n) != nil || n < f.Min || n > f.Max {
				writeJSON(w, 400, map[string]string{"problem": fmt.Sprintf("%s: bitte eine Zahl von %s bis %s.", f.Label, thousands(f.Min), thousands(f.Max)), "field": f.Key})
				return
			}
			set[f.Key] = fmt.Sprint(n)
		}
	}
	for _, t := range s.econTexts(ctx) {
		if raw, ok := in[t.Key]; ok {
			var v string
			if json.Unmarshal(raw, &v) != nil || len([]rune(v)) > 400 {
				writeJSON(w, 400, map[string]string{"problem": t.Label + ": höchstens 400 Zeichen.", "field": t.Key})
				return
			}
			set[t.Key] = strings.TrimSpace(v)
		}
		if raw, ok := in[t.Switch]; ok {
			var on bool
			json.Unmarshal(raw, &on)
			set[t.Switch] = map[bool]string{true: "1", false: "0"}[on]
		}
	}
	if raw, ok := in["currency"]; ok {
		var c string
		json.Unmarshal(raw, &c)
		c = strings.TrimSpace(c)
		if l := len([]rune(c)); l < 1 || l > 24 {
			writeJSON(w, 400, map[string]string{"problem": "Der Name der Währung braucht 1 bis 24 Zeichen.", "field": "currency"})
			return
		}
		set["currency"] = c
	}
	for k, v := range set {
		if err := s.st.SetSetting(ctx, k, v); err != nil {
			writeJSON(w, 500, map[string]string{"problem": "Speichern hat nicht geklappt."})
			return
		}
	}
	s.st.Audit(ctx, u.ID, "economy", fmt.Sprintf("%d Werte", len(set)))
	s.panel.Notify()
	s.hub.Notify()
	writeJSON(w, 200, map[string]any{"ok": true})
}

func (s *Server) apiImportEconomy(w http.ResponseWriter, r *http.Request) {
	u, role, _, ok := s.apiPanel(w, r)
	if !ok {
		return
	}
	if role != RoleOwner {
		writeJSON(w, 403, map[string]string{"problem": "Das dürfen nur Kazu und Elchi."})
		return
	}
	var in struct{ Channel string }
	json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&in)
	ch := strings.ToLower(strings.TrimSpace(strings.TrimPrefix(in.Channel, "@")))
	if !reLogin.MatchString(ch) {
		writeJSON(w, 400, map[string]string{"problem": "Bitte den Twitch-Namen des Kanals."})
		return
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 3*time.Minute)
	defer cancel()
	res, err := s.importStreamElements(ctx, ch)
	if err != nil {
		writeJSON(w, 502, map[string]string{"problem": err.Error()})
		return
	}
	s.st.Audit(ctx, u.ID, "import", fmt.Sprintf("StreamElements %s: %d", ch, res.Imported))
	s.panel.Notify()
	writeJSON(w, 200, res)
}

func parseInt(v string) (int64, error) {
	var n int64
	_, err := fmt.Sscan(v, &n)
	return n, err
}
