package bot

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/Elchi-dev/hidekobot/internal/store"
)

// The economy: Tokens for watching, chatting, coming back, following, Bits and subs.
// Everything is booked once (by reference), so a repeated webhook never pays twice.
// None of it writes in chat except the one line for the first chatter of a stream.

// berlin is Kazu's time zone: days, months and notes follow it.
var berlin = func() *time.Location {
	if l, err := time.LoadLocation("Europe/Berlin"); err == nil {
		return l
	}
	return time.FixedZone("CET", 3600)
}()

// DeveloperLogin gets the Developer badge. The first account seen with this login binds
// it by user id, so a later account with the same name cannot take it.
const DeveloperLogin = "elchi_dev"

// Bots that sit in many chats; they never earn and never show on the leaderboard.
var knownBots = map[string]bool{
	"nightbot": true, "streamelements": true, "streamlabs": true, "moobot": true, "fossabot": true,
	"sery_bot": true, "wizebot": true, "streame_gg": true, "soundalerts": true, "commanderroot": true,
	"kofistreambot": true, "pokemoncommunitygame": true, "botrixoficial": true, "blerp": true,
	"lurxx": true, "creatisbot": true, "frostytoolsdotcom": true, "streamstickers": true,
}

// EconDefault and TextDefault are the values the bot uses when the panel set none.
func EconDefault(key string) int64  { return econDefaults[key] }
func TextDefault(key string) string { return textDefaults[key] }

// KnownBot reports whether a login is one of the bots that sit in many chats.
func KnownBot(login string) bool { return knownBots[strings.ToLower(login)] }

// Defaults; each can be changed in the settings table under the same key.
var econDefaults = map[string]int64{
	"econ_watch":       2,   // per 5 minutes in the chat list
	"econ_active":      6,   // on top, per 5 minutes, for writing in the last 10 minutes
	"econ_hello":       20,  // first message in a stream
	"econ_first":       50,  // first chatter of the stream
	"econ_streak_step": 5,   // per stream in a row, from the second one
	"econ_streak_max":  25,  //
	"econ_follow":      100, // once
	"econ_bit":         2,   // per Bit
	"econ_sub1":        500, // per month, Tier 1 and Prime
	"econ_sub2":        1000,
	"econ_sub3":        2500,
	"econ_gift":        300, // per gifted Tier 1 sub, to the gifter (Tier 2 and 3 scale like subs)
	"econ_hype":        2,   // multiplier on watching and chatting during a Hype Train
	"econ_give_min":    10,
	"econ_give_day":    1000,
	"econ_active_min":  10, // how long after a message someone counts as active
}

// Texts the bot says on its own, with their defaults; each can be changed under its key.
// {user}, {currency}, {mult}, {level}, {amount} are filled in.
var textDefaults = map[string]string{
	"txt_first":    "{user} ist heute als Erstes im Chat! +{amount} {currency}",
	"txt_hype":     "Hype Train! Solange er fährt, gibt es {mult}-fach {currency} fürs Zuschauen und Chatten.",
	"txt_hype_end": "Der Hype Train ist durch, Level {level}! Danke euch allen.",
	"txt_mythic":   "{user} hat „{achievement}“ freigeschaltet! Mythisch, das haben bisher nur {people}.",
}

func (b *Bot) text(ctx context.Context, key string, vars map[string]string) string {
	t := b.st.Setting(ctx, key, "")
	if strings.TrimSpace(t) == "" {
		t = textDefaults[key]
	}
	for k, v := range vars {
		t = strings.ReplaceAll(t, "{"+k+"}", v)
	}
	return strings.ReplaceAll(t, "{currency}", b.st.Setting(ctx, "currency", "Tokens"))
}

// on reads a switch from the settings; switches are on unless set to "0".
func (b *Bot) on(ctx context.Context, key string) bool { return b.st.Setting(ctx, key, "1") != "0" }

func (b *Bot) rate(ctx context.Context, key string) int64 {
	def := econDefaults[key]
	if v, err := strconv.ParseInt(b.st.Setting(ctx, key, ""), 10, 64); err == nil && v >= 0 {
		return v
	}
	return def
}

type liveState struct {
	ID, Previous string
	Live         bool
	Test         bool
	Started      time.Time
}

// earning returns the stream that earns right now: Kazu's live stream, or in test mode a
// stream per day in the bot's own channel, so Samuel can test without going live.
func (b *Bot) earning() (liveState, bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.stream, b.stream.ID != ""
}

// checkStream finds out whether the channel is live (on start and after each sync).
func (b *Bot) checkStream(ctx context.Context, s Status) {
	if s.ChannelID == "" {
		return
	}
	if !s.TestMode && b.st.Setting(ctx, "economy_live", "") == "" {
		// leaving test mode for good: test chatter must not count in Kazu's channel
		if err := b.st.ResetEconomy(ctx); err != nil {
			b.log.Warn("economy reset", "err", err)
			return
		}
		b.st.SetSetting(ctx, "economy_live", b.now().UTC().Format(time.RFC3339))
		b.mu.Lock()
		b.stream = liveState{}
		b.mu.Unlock()
	}
	if s.TestMode {
		id := "test-" + b.now().In(berlin).Format("2006-01-02")
		prev, _ := b.st.StartStream(ctx, id, b.now())
		b.setStream(liveState{ID: id, Previous: prev, Live: true, Test: true})
		return
	}
	info, err := b.tw.StreamInfo(ctx, s.ChannelID)
	if err != nil {
		return
	}
	if !info.Live || info.ID == "" {
		b.setStream(liveState{})
		return
	}
	prev, _ := b.st.StartStream(ctx, info.ID, info.StartedAt)
	b.setStream(liveState{ID: info.ID, Previous: prev, Live: true, Started: info.StartedAt})
}

func (b *Bot) setStream(l liveState) {
	b.mu.Lock()
	b.stream = l
	if !l.Live {
		b.hype = false
	}
	b.mu.Unlock()
}

// EarnEvery is how often the chat list is paid. Five minutes; dev mode may shorten it to
// try the economy without waiting (the minutes booked stay five per round).
var EarnEvery = 5 * time.Minute

// earnLoop pays everyone in the chat list every five minutes while a stream earns.
func (b *Bot) earnLoop(ctx context.Context) {
	t := time.NewTicker(EarnEvery)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			if err := b.payWatchers(ctx); err != nil {
				b.log.Warn("watch tokens", "err", err)
			}
		}
	}
}

func (b *Bot) payWatchers(ctx context.Context) error {
	ls, ok := b.earning()
	st := b.Status()
	if !ok || st.ChannelID == "" {
		return nil
	}
	access, _, err := b.access(ctx, "bot")
	if err != nil {
		return err
	}
	list, err := b.tw.Chatters(ctx, access, st.ChannelID, st.BotID)
	if err != nil {
		return err
	}
	var who []store.Who
	for _, c := range list {
		if c.ID == st.BotID || c.ID == st.ChannelID || knownBots[c.Login] {
			continue
		}
		who = append(who, store.Who{ID: c.ID, Login: c.Login, Display: c.Name})
	}
	now := b.now()
	if err := b.st.Watched(ctx, who, 5, now); err != nil {
		return err
	}
	watch, active, mult := b.rate(ctx, "econ_watch"), b.rate(ctx, "econ_active"), int64(1)
	b.mu.Lock()
	hype := b.hype
	b.mu.Unlock()
	if hype {
		mult = max(1, b.rate(ctx, "econ_hype"))
	}
	note := streamNote(ls, now)
	checks := 0
	for _, w := range who {
		v, err := b.st.ViewerByID(ctx, w.ID)
		if err != nil || v.Excluded {
			continue
		}
		amount := watch
		if now.Unix()-v.LastChat <= b.rate(ctx, "econ_active_min")*60 {
			amount += active
		}
		b.st.Book(ctx, store.Entry{Who: w, Amount: amount * mult, Reason: "stream", Ref: "stream:" + ls.ID + ":" + w.ID, Note: note, Add: true})
		b.streak(ctx, ls, w)
		b.st.EarnedBadges(ctx, w.ID)
		if mins := b.st.WatchedStream(ctx, ls.ID, w.ID, 5); mins >= 360 {
			b.unlock(ctx, w.ID, w.Display, "marathon")
		} else if mins >= 180 {
			b.unlock(ctx, w.ID, w.Display, "three")
		}
		if hype {
			b.mu.Lock()
			b.hypers[w.ID] = w.Display
			b.mu.Unlock()
		}
		b.achieve(ctx, w.ID, w.Display, false)
		if checks < 50 && b.followCheck(ctx, st, v) {
			checks++
		}
	}
	b.tokensChanged()
	b.log.Info("watch tokens", "stream", ls.ID, "viewers", len(who))
	return nil
}

func streamNote(ls liveState, at time.Time) string {
	if ls.Test {
		return "Test im Bot-Kanal am " + at.In(berlin).Format("02.01.")
	}
	return "Stream am " + at.In(berlin).Format("02.01.2006")
}

// streak counts a viewer into the stream and pays for coming back.
func (b *Bot) streak(ctx context.Context, ls liveState, w store.Who) {
	n, fresh, err := b.st.Present(ctx, w.ID, ls.ID, ls.Previous)
	if err != nil || !fresh {
		return
	}
	b.st.Incr(ctx, w.ID, "streams", 1)
	if n < 2 {
		return
	}
	bonus := min(b.rate(ctx, "econ_streak_step")*int64(n-1), b.rate(ctx, "econ_streak_max"))
	b.st.Book(ctx, store.Entry{Who: w, Amount: bonus, Reason: "streak", Ref: "streak:" + ls.ID + ":" + w.ID, Note: fmt.Sprintf("%d Streams am Stück", n)})
	if n >= 10 {
		b.st.Grant(ctx, w.ID, "streak10", "")
	}
}

func roles(m ChatMessage) string {
	var r []string
	for _, b := range m.Badges {
		switch b.SetID {
		case "broadcaster", "moderator", "vip", "subscriber", "founder":
			r = append(r, b.SetID)
		}
	}
	return strings.Join(r, ",")
}

// econChat books what a chat message earns. It runs before commands, for every message,
// and returns what the store knows about the writer (the panel's role for them, say).
func (b *Bot) econChat(ctx context.Context, st Status, m ChatMessage) store.Viewer {
	if knownBots[m.ChatterLogin] {
		return store.Viewer{}
	}
	w := store.Who{ID: m.ChatterID, Login: m.ChatterLogin, Display: m.ChatterName}
	badges, _ := json.Marshal(m.Badges)
	before, err := b.st.Chatted(ctx, w, store.Chat{Roles: roles(m), Color: m.Color, Badges: string(badges)}, b.now())
	if err != nil {
		b.log.Warn("chatted", "err", err)
		return before
	}
	b.roleBadges(ctx, m, before)
	if m.ChatterID == st.ChannelID && !st.TestMode && !before.Excluded {
		b.st.Exclude(ctx, w, true) // the broadcaster does not compete with her own chat
		return before
	}
	ls, ok := b.earning()
	if !ok || before.Excluded {
		return before
	}
	defer b.tokensChanged()
	if fresh, _, _ := b.st.Book(ctx, store.Entry{Who: w, Amount: b.rate(ctx, "econ_hello"), Reason: "hello", Ref: "hello:" + ls.ID + ":" + w.ID, Note: "Erste Nachricht im Stream"}); fresh {
		b.streak(ctx, ls, w)
		if b.st.ClaimFirst(ctx, ls.ID, w.ID) {
			if ls.Previous != "" && b.st.FirstChatter(ctx, ls.Previous) == w.ID {
				if b.st.Incr(ctx, w.ID, "first_run", 1) >= 3 {
					b.unlock(ctx, w.ID, m.ChatterName, "triplefirst")
				}
			} else {
				b.st.SetStat(ctx, w.ID, "first_run", 1)
			}
			bonus := b.rate(ctx, "econ_first")
			b.st.Book(ctx, store.Entry{Who: w, Amount: bonus, Reason: "first", Ref: "first:" + ls.ID, Note: "Als Erstes im Chat"})
			b.st.Grant(ctx, w.ID, "first", "")
			if b.on(ctx, "econ_say_first") {
				b.say(ctx, st, b.text(ctx, "txt_first", map[string]string{"user": m.ChatterName, "amount": thousands(bonus)}), m.MessageID)
			}
		}
		b.followCheck(ctx, st, before)
	}
	return before
}

// followCheck pays the follow bonus to someone who followed before HidekoBot was there,
// so long-time followers are not worse off than new ones. Twitch is asked at most once a
// day per viewer who does not follow (yet).
func (b *Bot) followCheck(ctx context.Context, st Status, v store.Viewer) bool {
	if v.ID == "" || v.FollowedAt > 0 || b.now().Unix()-v.FollowCheck < 86400 || v.ID == st.ChannelID {
		return false
	}
	access, _, err := b.access(ctx, "bot")
	if err != nil {
		return false
	}
	at, err := b.tw.FollowedAt(ctx, access, st.ChannelID, v.ID)
	if err != nil {
		return false
	}
	b.st.Followed(ctx, v.ID, at, b.now())
	if !at.IsZero() {
		b.st.Book(ctx, store.Entry{Who: store.Who{ID: v.ID, Login: v.Login, Display: v.Display}, Amount: b.rate(ctx, "econ_follow"), Reason: "follow",
			Ref: "follow:" + v.ID, Note: "Folgt seit " + at.In(berlin).Format("02.01.2006")})
	}
	return true
}

// roleBadges keeps the role badges in step with what Twitch shows on the message.
func (b *Bot) roleBadges(ctx context.Context, m ChatMessage, before store.Viewer) {
	// mod and VIP follow what the bot treats someone as, so a role set in the panel shows
	r := m.rank(before.Role)
	have := map[string]bool{
		"broadcaster": r == 4,
		"mod":         r == 3,
		"vip":         r == 2,
		"sub":         m.has("subscriber", "founder"),
	}
	for id, on := range have {
		if on {
			b.st.Grant(ctx, m.ChatterID, id, "")
		} else {
			b.st.Revoke(ctx, m.ChatterID, id)
		}
	}
	if m.ChatterLogin == DeveloperLogin {
		dev := b.st.Setting(ctx, "developer_id", "")
		if dev == "" {
			b.st.SetSetting(ctx, "developer_id", m.ChatterID)
			dev = m.ChatterID
		}
		if dev == m.ChatterID {
			b.st.Grant(ctx, m.ChatterID, "developer", "")
		}
	}
	if before.ImportedMin > 0 {
		b.st.Grant(ctx, m.ChatterID, "early", "")
	}
}

type eventUser struct {
	ID    string `json:"user_id"`
	Login string `json:"user_login"`
	Name  string `json:"user_name"`
}

func (u eventUser) who() store.Who { return store.Who{ID: u.ID, Login: u.Login, Display: u.Name} }

func tierRate(ctx context.Context, b *Bot, tier string) int64 {
	switch tier {
	case "2000":
		return b.rate(ctx, "econ_sub2")
	case "3000":
		return b.rate(ctx, "econ_sub3")
	}
	return b.rate(ctx, "econ_sub1")
}

// econEvent handles the EventSub events of the economy.
func (b *Bot) econEvent(ctx context.Context, typ, id string, raw json.RawMessage) {
	defer b.tokensChanged()
	cur := b.st.Setting(ctx, "currency", "Tokens")
	month := b.now().In(berlin).Format("2006-01")
	switch typ {
	case "stream.online":
		var e struct {
			ID        string    `json:"id"`
			StartedAt time.Time `json:"started_at"`
		}
		json.Unmarshal(raw, &e)
		if st := b.Status(); !st.TestMode && e.ID != "" {
			prev, _ := b.st.StartStream(ctx, e.ID, e.StartedAt)
			b.setStream(liveState{ID: e.ID, Previous: prev, Live: true, Started: e.StartedAt})
			b.addLine(Line{At: b.now(), User: "Twitch", Text: "Stream ist live", Note: "Ab jetzt gibt es " + cur})
		}
	case "stream.offline":
		if ls, ok := b.earning(); ok && !ls.Test {
			for _, id := range b.st.StillThere(ctx, ls.ID, b.now().Add(-6*time.Minute)) {
				if v, err := b.st.ViewerByID(ctx, id); err == nil {
					b.unlock(ctx, id, v.Display, "tillend")
				}
			}
			b.st.EndStream(ctx, ls.ID, b.now())
			b.setStream(liveState{})
			b.addLine(Line{At: b.now(), User: "Twitch", Text: "Stream ist offline"})
		}
	case "channel.follow":
		var e struct {
			eventUser
			At time.Time `json:"followed_at"`
		}
		if json.Unmarshal(raw, &e) == nil && e.ID != "" && !knownBots[e.Login] {
			if e.At.IsZero() {
				e.At = b.now()
			}
			b.st.Book(ctx, store.Entry{Who: e.who(), Amount: b.rate(ctx, "econ_follow"), Reason: "follow", Ref: "follow:" + e.ID, Note: "Gefolgt"})
			b.st.Followed(ctx, e.ID, e.At, b.now())
			b.achieve(ctx, e.ID, e.Name, false)
		}
	case "channel.cheer":
		var e struct {
			eventUser
			Anonymous bool `json:"is_anonymous"`
			Bits      int64
		}
		if json.Unmarshal(raw, &e) == nil && !e.Anonymous && e.ID != "" && e.Bits > 0 {
			if fresh, _, _ := b.st.Book(ctx, store.Entry{Who: e.who(), Amount: e.Bits * b.rate(ctx, "econ_bit"), Reason: "bits", Ref: "bits:" + id, Note: fmt.Sprintf("%d Bits", e.Bits)}); fresh {
				b.st.Incr(ctx, e.ID, "bits", e.Bits)
			}
			b.achieve(ctx, e.ID, e.Name, false)
		}
	case "channel.subscribe", "channel.subscription.message":
		var e struct {
			eventUser
			Tier   string `json:"tier"`
			Months int64  `json:"cumulative_months"`
		}
		if json.Unmarshal(raw, &e) == nil && e.ID != "" {
			b.st.Book(ctx, store.Entry{Who: e.who(), Amount: tierRate(ctx, b, e.Tier), Reason: "sub", Ref: "sub:" + e.ID + ":" + month, Note: "Abo " + tierName(e.Tier)})
			b.st.Grant(ctx, e.ID, "sub", "")
			b.st.Raise(ctx, e.ID, "sub_months", max(1, e.Months))
			b.achieve(ctx, e.ID, e.Name, false)
		}
	case "channel.subscription.gift":
		var e struct {
			eventUser
			Total     int64  `json:"total"`
			Tier      string `json:"tier"`
			Anonymous bool   `json:"is_anonymous"`
		}
		if json.Unmarshal(raw, &e) == nil && !e.Anonymous && e.ID != "" && e.Total > 0 {
			per := b.rate(ctx, "econ_gift") * tierRate(ctx, b, e.Tier) / max(1, b.rate(ctx, "econ_sub1"))
			if fresh, _, _ := b.st.Book(ctx, store.Entry{Who: e.who(), Amount: e.Total * per, Reason: "gift", Ref: "gift:" + id, Note: fmt.Sprintf("%d Abos verschenkt", e.Total)}); fresh {
				b.st.Incr(ctx, e.ID, "gifted", e.Total)
			}
			b.achieve(ctx, e.ID, e.Name, false)
		}
	case "channel.hype_train.begin", "channel.hype_train.end":
		on := typ == "channel.hype_train.begin"
		b.mu.Lock()
		was := b.hype
		b.hype = on
		b.mu.Unlock()
		var e struct {
			Level int `json:"level"`
		}
		json.Unmarshal(raw, &e)
		mult := b.rate(ctx, "econ_hype")
		st := b.Status()
		switch {
		case on && !was:
			b.addLine(Line{At: b.now(), User: "Twitch", Text: "Hype Train!", Note: fmt.Sprintf("Zuschauen und Chatten zählen %d-fach", mult)})
			if b.on(ctx, "econ_say_hype") && mult > 1 {
				b.announce(ctx, st, b.text(ctx, "txt_hype", map[string]string{"mult": strconv.FormatInt(mult, 10)}))
			}
		case !on && was:
			b.mu.Lock()
			riders := b.hypers
			b.hypers = map[string]string{}
			b.mu.Unlock()
			for rid, rname := range riders {
				b.st.Incr(ctx, rid, "hype", 1)
				if e.Level >= 5 {
					b.unlock(ctx, rid, rname, "hypelvl5")
				}
				b.achieve(ctx, rid, rname, false)
			}
			if b.on(ctx, "econ_say_hype") && mult > 1 {
				b.announce(ctx, st, b.text(ctx, "txt_hype_end", map[string]string{"level": strconv.Itoa(max(1, e.Level)), "mult": strconv.FormatInt(mult, 10)}))
			}
		}
	}
}

// announce sends a highlighted chat announcement; if Twitch refuses it (the bot is no
// mod, say), it says the same as a normal message.
func (b *Bot) announce(ctx context.Context, st Status, text string) {
	if st.ChannelID == "" {
		return
	}
	if !b.budget() {
		b.addLine(Line{At: b.now(), User: "HidekoBot", Text: text, Bot: true, Note: "Nicht gesendet: zu viele Bot-Nachrichten in kurzer Zeit"})
		return
	}
	if err := b.tw.Announce(ctx, st.ChannelID, st.BotID, text, "purple"); err != nil {
		b.log.Warn("announce", "err", err)
		b.mu.Lock()
		b.sent = b.sent[:max(0, len(b.sent)-1)] // say counts it again
		b.mu.Unlock()
		b.say(ctx, st, text, "")
		return
	}
	b.addLine(Line{At: b.now(), User: "HidekoBot", Text: text, Bot: true, Note: "Als Ankündigung"})
}

func tierName(t string) string {
	switch t {
	case "2000":
		return "Stufe 2"
	case "3000":
		return "Stufe 3"
	}
	return "Stufe 1"
}

// give: "!give @name 100".
func (b *Bot) give(ctx context.Context, st Status, c store.Command, m ChatMessage, args []string) string {
	cur := b.st.Setting(ctx, "currency", "Tokens")
	var target string
	var amount int64 = -1
	for _, a := range args {
		if n, err := strconv.ParseInt(strings.ReplaceAll(a, ".", ""), 10, 64); err == nil && amount < 0 {
			amount = n
		} else if target == "" {
			target = strings.ToLower(strings.TrimPrefix(a, "@"))
		}
	}
	oops := func(text, note string) string {
		if b.errorBudget(m.ChatterID) {
			b.answer(ctx, st, c, m, "@"+m.ChatterName+" "+text, true)
		}
		return note
	}
	if target == "" || amount < 0 {
		return oops("So geht's: !give @name Anzahl", "Falsch benutzt")
	}
	if target == m.ChatterLogin {
		return "An sich selbst"
	}
	to, err := b.st.ViewerByLogin(ctx, target)
	if err != nil || to.Excluded || knownBots[target] || to.ID == st.BotID {
		return oops(target+" kenne ich hier im Chat noch nicht.", target+" unbekannt")
	}
	if minimum := b.rate(ctx, "econ_give_min"); amount < minimum {
		return oops(fmt.Sprintf("Verschenken geht ab %d %s.", minimum, cur), "Zu wenig")
	}
	day := b.now().In(berlin)
	day = time.Date(day.Year(), day.Month(), day.Day(), 0, 0, 0, 0, berlin)
	if left := b.rate(ctx, "econ_give_day") - b.st.GivenSince(ctx, m.ChatterID, day); amount > left {
		if left <= 0 {
			return oops("Für heute hast du genug verschenkt, morgen wieder.", "Tageslimit erreicht")
		}
		return oops(fmt.Sprintf("Heute kannst du noch %s %s verschenken.", thousands(left), cur), "Über dem Tageslimit")
	}
	from := store.Who{ID: m.ChatterID, Login: m.ChatterLogin, Display: m.ChatterName}
	_, err = b.st.Transfer(ctx, from, store.Who{ID: to.ID, Login: to.Login, Display: to.Display}, amount, "give:"+m.MessageID)
	if errors.Is(err, store.ErrNotEnough) {
		have, _ := b.st.Balance(ctx, m.ChatterID)
		return oops(fmt.Sprintf("Du hast nur %s %s.", thousands(have), cur), "Nicht genug")
	}
	if err != nil {
		return "Fehler: " + err.Error()
	}
	b.tokensChanged()
	b.answer(ctx, st, c, m, b.fill(ctx, c.Response, m, to.Display, map[string]string{"amount": thousands(amount)}), false)
	if left, _ := b.st.Balance(ctx, m.ChatterID); left == 0 {
		b.unlock(ctx, m.ChatterID, m.ChatterName, "broke")
	}
	b.achieve(ctx, m.ChatterID, m.ChatterName, false)
	b.achieve(ctx, to.ID, to.Display, false)
	return fmt.Sprintf("%s an %s", thousands(amount), to.Display)
}

// errorBudget lets a person get one error message per minute; the rest stay quiet.
func (b *Bot) errorBudget(user string) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	k := "err:" + user
	if t, ok := b.cooldown[k]; ok && b.now().Before(t) {
		return false
	}
	b.cooldown[k] = b.now().Add(time.Minute)
	return true
}

// watchtime says a viewer's watch time the way a person would.
func watchtime(min int64) string {
	switch {
	case min < 1:
		return "seit gerade eben"
	case min < 60:
		if min == 1 {
			return "eine Minute"
		}
		return strconv.FormatInt(min, 10) + " Minuten"
	case min < 120:
		return "eine Stunde"
	}
	return thousands(min/60) + " Stunden"
}
