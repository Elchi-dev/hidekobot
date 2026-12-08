package web

import (
	"context"
	"encoding/json"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/Elchi-dev/hidekobot/internal/achieve"
	"github.com/Elchi-dev/hidekobot/internal/store"
)

// achCard is one achievement as a profile shows it.
type achCard struct {
	achieve.Def
	RarityName string
	Tone       string
	Has        bool
	When       string
	Pct        string // how many viewers have it, "12,4 %"
	pct        float64
	Progress   int    // percent towards it, for the locked ones with a number
	Count      string // "342 / 500"
	Masked     bool   // a secret one not found yet
}

type achGroup struct {
	ID, Name string
	Have, Of int
	Cards    []achCard
}

type achSummary struct {
	Have, Of, Pct int
	ByRarity      []rarityCount
	Showcase      []achCard
	Groups        []achGroup
	Next          []achCard // the closest locked ones, for the viewer's own page
}

type rarityCount struct {
	Name, Tone string
	Have, Of   int
}

// achCounts is how many viewers have each achievement, kept for a minute.
func (s *Server) achCounts(ctx context.Context) (map[string]int, int) {
	s.achMu.Lock()
	defer s.achMu.Unlock()
	if s.achAt.IsZero() || s.now().Sub(s.achAt) > time.Minute {
		s.achN, s.achTotal = s.st.UnlockCounts(ctx)
		s.achAt = s.now()
	}
	return s.achN, s.achTotal
}

func pctText(p float64) string {
	switch {
	case p == 0:
		return "0 %"
	case p < 0.1:
		return "unter 0,1 %"
	case p >= 10:
		return strconv.FormatFloat(p, 'f', 0, 64) + " %"
	}
	return strings.Replace(strconv.FormatFloat(p, 'f', 1, 64), ".", ",", 1) + " %"
}

// achievements builds everything the profile and the viewer's own page show.
func (s *Server) achievements(ctx context.Context, v store.Viewer, currency string) achSummary {
	counts, total := s.achCounts(ctx)
	have := s.st.Unlocks(ctx, v.ID)
	facts := s.st.Facts(ctx, v.ID, s.now())
	sum := achSummary{Of: len(achieve.All)}
	byRarity := make([]rarityCount, len(achieve.RarityNames))
	for i := range byRarity {
		byRarity[i] = rarityCount{Name: achieve.RarityNames[i], Tone: achieve.RarityTones[i]}
	}
	groups := map[string]*achGroup{}
	for _, c := range achieve.Cats {
		groups[c.ID] = &achGroup{ID: c.ID, Name: strings.ReplaceAll(c.Name, "Tokens", currency)}
	}
	var all []achCard
	for _, d := range achieve.All {
		d.About = strings.ReplaceAll(d.About, "Tokens", currency)
		c := achCard{Def: d, RarityName: d.Rarity.Name(), Tone: d.Rarity.Tone()}
		if total > 0 {
			c.pct = float64(counts[d.ID]) * 100 / float64(total)
		}
		c.Pct = pctText(c.pct)
		if at, ok := have[d.ID]; ok {
			c.Has, c.When = true, at.In(berlin).Format("02.01.2006")
			sum.Have++
			byRarity[d.Rarity].Have++
		} else {
			c.Masked = d.Secret
			if d.Metric != "" && d.Need > 1 {
				n := min(facts[d.Metric], d.Need)
				c.Progress = int(n * 100 / d.Need)
				c.Count = thousands(n) + " / " + thousands(d.Need)
			}
		}
		byRarity[d.Rarity].Of++
		g := groups[d.Cat]
		g.Of++
		if c.Has {
			g.Have++
		}
		g.Cards = append(g.Cards, c)
		all = append(all, c)
	}
	for _, c := range achieve.Cats {
		sum.Groups = append(sum.Groups, *groups[c.ID])
	}
	sum.ByRarity = byRarity
	if sum.Of > 0 {
		sum.Pct = sum.Have * 100 / sum.Of
	}
	// the showcase: what they picked, otherwise their rarest
	picked := map[string]bool{}
	for _, id := range strings.Split(v.Showcase, ",") {
		for _, c := range all {
			if c.ID == id && c.Has && !picked[id] && len(sum.Showcase) < 6 {
				sum.Showcase, picked[id] = append(sum.Showcase, c), true
			}
		}
	}
	if len(sum.Showcase) == 0 {
		var got []achCard
		for _, c := range all {
			if c.Has {
				got = append(got, c)
			}
		}
		sort.SliceStable(got, func(i, j int) bool {
			if got[i].Rarity != got[j].Rarity {
				return got[i].Rarity > got[j].Rarity
			}
			return got[i].pct < got[j].pct
		})
		sum.Showcase = got[:min(6, len(got))]
	}
	// the closest locked ones with a number
	var next []achCard
	for _, c := range all {
		if !c.Has && !c.Masked && c.Count != "" {
			next = append(next, c)
		}
	}
	sort.SliceStable(next, func(i, j int) bool { return next[i].Progress > next[j].Progress })
	sum.Next = next[:min(6, len(next))]
	return sum
}

/* ---------- the viewer's own page ---------- */

type meStat struct{ Label, Value, Tone string }

type meStream struct {
	When, Minutes, Tokens string
}

type meView struct {
	V        store.Viewer
	Known    bool
	Currency string
	Ach      achSummary
	Unlocked []achCard // to pick the showcase from
	Picked   map[string]bool
	Stats    []meStat
	Streams  []meStream
	History  []profileRow
}

func (s *Server) mePage(w http.ResponseWriter, r *http.Request) {
	me, _ := s.viewer(r)
	if me == nil {
		http.Redirect(w, r, "/anmelden?weiter=/ich", http.StatusFound)
		return
	}
	ctx := r.Context()
	d := meView{Currency: s.st.Setting(ctx, "currency", "Tokens"), Picked: map[string]bool{}}
	v, err := s.st.ViewerByID(ctx, me.ID)
	if err == nil {
		d.V, d.Known = v, true
	} else {
		d.V = store.Viewer{ID: me.ID, Login: me.Login, Display: me.Display, Avatar: me.Avatar}
	}
	if d.Known {
		d.Ach = s.achievements(ctx, v, d.Currency)
		for _, g := range d.Ach.Groups {
			for _, c := range g.Cards {
				if c.Has {
					d.Unlocked = append(d.Unlocked, c)
				}
			}
		}
		for _, id := range strings.Split(v.Showcase, ",") {
			if id != "" {
				d.Picked[id] = true
			}
		}
		f := s.st.Facts(ctx, v.ID, s.now())
		d.Stats = []meStat{
			{d.Currency + " verdient", thousands(f["earned"]), "lemon"},
			{"Verschenkt", thousands(f["given"]), "sakura"},
			{"Geschenkt bekommen", thousands(f["received_tokens"]), "mint"},
			{"Streams dabei", thousands(f["streams"]), "sky"},
			{"Befehle benutzt", thousands(f["commands"]), "violet"},
			{"Clips gemacht", thousands(f["clips"]), "orange"},
			{"Bits gegeben", thousands(f["bits"]), "violet"},
			{"Abos verschenkt", thousands(f["gifted"]), "sakura"},
			{"Hype Trains", thousands(f["hype"]), "orange"},
		}
		for _, st := range s.st.StreamsOf(ctx, v.ID, 20) {
			when := "Test"
			if st.Started.Unix() > 0 {
				when = st.Started.In(berlin).Format("02.01.2006")
			}
			if strings.HasPrefix(st.ID, "test-") {
				when += " (Test)"
			}
			d.Streams = append(d.Streams, meStream{When: when, Minutes: hoursText(st.Minutes), Tokens: thousands(st.Tokens)})
		}
		hist, _ := s.st.History(ctx, v.ID, 100)
		for _, h := range hist {
			what := h.Note
			if what == "" {
				what = reasonText[h.Reason]
			}
			d.History = append(d.History, profileRow{When: h.At.In(berlin).Format("02.01.2006 15:04"), What: what, Amount: h.Amount})
		}
	}
	s.render(w, r, 200, "ich", view{Title: "Mein Bereich", Data: d})
}

// saveShowcase stores the achievements a viewer picked for their profile (up to six).
func (s *Server) saveShowcase(w http.ResponseWriter, r *http.Request) {
	me, tok := s.viewer(r)
	if me == nil || !s.sameOrigin(r) || r.Header.Get("X-CSRF") != csrfFor(tok) {
		writeJSON(w, 403, map[string]string{"problem": "Bitte neu anmelden."})
		return
	}
	var in struct{ IDs []string }
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&in) != nil || len(in.IDs) > 6 {
		writeJSON(w, 400, map[string]string{"problem": "Höchstens sechs."})
		return
	}
	have := s.st.Unlocks(r.Context(), me.ID)
	var ok []string
	for _, id := range in.IDs {
		if _, has := have[id]; has {
			ok = append(ok, id)
		}
	}
	if err := s.st.SetShowcase(r.Context(), me.ID, ok); err != nil {
		writeJSON(w, 500, map[string]string{"problem": "Speichern hat nicht geklappt."})
		return
	}
	s.hub.Notify()
	writeJSON(w, 200, map[string]any{"ok": true, "ids": ok})
}
