package bot

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/Elchi-dev/hidekobot/internal/store"
)

func event(typ string, ev map[string]any) map[string]any {
	return map[string]any{"subscription": map[string]string{"type": typ}, "event": ev}
}

func tokens(t *testing.T, st *store.Store, id string) int64 {
	t.Helper()
	v, err := st.ViewerByID(context.Background(), id)
	if err != nil {
		return 0
	}
	return v.Tokens
}

func wait(t *testing.T, cond func() bool) {
	t.Helper()
	for i := 0; i < 600 && !cond(); i++ {
		time.Sleep(5 * time.Millisecond)
	}
}

// settle sends one more chat message and waits until the bot has written it down. Events
// are handled in order, so everything posted before it is done by then.
func settle(t *testing.T, b *Bot, id string) {
	t.Helper()
	b.post(t, "notification", id, chat("Zaungast", "settle "+id))
	wait(t, func() bool {
		for _, l := range b.Lines() {
			if l.Text == "settle "+id {
				return true
			}
		}
		return false
	})
}

func TestEconomy(t *testing.T) {
	b, f, st := setup(t)
	ctx := context.Background()

	// chatting: a hello bonus per stream, and the very first chatter gets a line in chat
	b.post(t, "notification", "e1", chat("Anna", "hallo"))
	b.post(t, "notification", "e2", chat("Ben", "huhu"))
	b.post(t, "notification", "e3", chat("Anna", "noch was"))
	wait(t, func() bool { return tokens(t, st, "u-Ben") == 20 })
	if a, bn := tokens(t, st, "u-Anna"), tokens(t, st, "u-Ben"); a != 70 || bn != 20 {
		t.Fatalf("hello and first: Anna %d Ben %d", a, bn)
	}
	if all := f.all(); len(all) != 1 || all[0].Text != "Anna ist heute als Erstes im Chat! +50 Tokens" {
		t.Fatalf("first chatter line: %+v", all)
	}
	wait(t, func() bool { return len(st.Unlocks(ctx, "u-Anna")) >= 3 })
	if u := st.Unlocks(ctx, "u-Anna"); u["msg1"].IsZero() || u["first1"].IsZero() || u["streams1"].IsZero() {
		t.Fatalf("achievements: %v", u)
	}

	// watching: everyone in the list, more for those who wrote lately, bots never
	f.mu.Lock()
	f.chatters = []map[string]string{
		{"user_id": "u-Anna", "user_login": "anna", "user_name": "Anna"},
		{"user_id": "u-Lurk", "user_login": "lurk", "user_name": "Lurk"},
		{"user_id": "9", "user_login": "nightbot", "user_name": "Nightbot"},
		{"user_id": "300", "user_login": "hidekobot", "user_name": "HidekoBot"},
	}
	f.mu.Unlock()
	if err := b.payWatchers(ctx); err != nil {
		t.Fatal(err)
	}
	if a, l := tokens(t, st, "u-Anna"), tokens(t, st, "u-Lurk"); a != 78 || l != 2 {
		t.Fatalf("watching: Anna %d Lurk %d", a, l)
	}
	if _, err := st.ViewerByID(ctx, "9"); err == nil {
		t.Fatal("nightbot got a row")
	}
	b.post(t, "notification", "h1", event("channel.hype_train.begin", map[string]any{}))
	wait(t, func() bool { b.mu.Lock(); defer b.mu.Unlock(); return b.hype })
	wait(t, func() bool { f.mu.Lock(); defer f.mu.Unlock(); return len(f.announced) == 1 })
	if f.announced[0] != "Hype Train! Solange er fährt, gibt es 2-fach Tokens fürs Zuschauen und Chatten." {
		t.Fatalf("announcement: %q", f.announced)
	}
	b.payWatchers(ctx)
	if a := tokens(t, st, "u-Anna"); a != 94 {
		t.Fatalf("hype train: %d", a)
	}
	h, _ := st.History(ctx, "u-Anna", 10)
	if h[0].Reason != "stream" || h[0].Amount != 24 {
		t.Fatalf("one line per stream: %+v", h)
	}
	if v, _ := st.ViewerByID(ctx, "u-Lurk"); v.WatchMin != 10 {
		t.Fatalf("watch minutes: %d", v.WatchMin)
	}

	// follows, Bits and subs, each once
	b.post(t, "notification", "f1", event("channel.follow", map[string]any{"user_id": "u-Cara", "user_login": "cara", "user_name": "Cara"}))
	b.post(t, "notification", "c1", event("channel.cheer", map[string]any{"user_id": "u-Cara", "user_login": "cara", "user_name": "Cara", "bits": 100, "is_anonymous": false}))
	b.post(t, "notification", "s1", event("channel.subscribe", map[string]any{"user_id": "u-Cara", "user_login": "cara", "user_name": "Cara", "tier": "1000"}))
	b.post(t, "notification", "s2", event("channel.subscription.message", map[string]any{"user_id": "u-Cara", "user_login": "cara", "user_name": "Cara", "tier": "1000"}))
	b.post(t, "notification", "g1", event("channel.subscription.gift", map[string]any{"user_id": "u-Dan", "user_login": "dan", "user_name": "Dan", "tier": "1000", "total": 5}))
	wait(t, func() bool { return tokens(t, st, "u-Dan") > 0 })
	if c, d := tokens(t, st, "u-Cara"), tokens(t, st, "u-Dan"); c != 100+200+500 || d != 1500 {
		t.Fatalf("follow, bits, sub: Cara %d, gift: Dan %d", c, d)
	}

	// !give: to known viewers only, never more than one has, with a daily limit
	give := func(id, text string) {
		time.Sleep(20 * time.Millisecond)
		b.mu.Lock()
		for k := range b.cooldown {
			if !strings.HasPrefix(k, "err:") {
				delete(b.cooldown, k)
			}
		}
		b.mu.Unlock()
		b.post(t, "notification", id, chat("Anna", text))
	}
	give("g2", "!give @Ben 30")
	wait(t, func() bool { return tokens(t, st, "u-Ben") == 50 })
	if a := tokens(t, st, "u-Anna"); a != 64 {
		t.Fatalf("after give: Anna %d", a)
	}
	give("g3", "!give @niemand 30")
	give("g4", "!give @Ben 5000")
	settle(t, b, "s-g4")
	msgs := f.messages()
	if len(msgs) < 2 {
		t.Fatalf("messages %+v lines %+v", f.all(), b.Lines())
	}
	// one error message per minute and person: the second refusal stays quiet
	if last := msgs[len(msgs)-1].Text; last != "@Anna niemand kenne ich hier im Chat noch nicht." {
		t.Fatalf("give errors: %+v", msgs)
	}
	if tokens(t, st, "u-Anna") != 64 {
		t.Fatal("a refused give still moved tokens")
	}
	st.SetSetting(ctx, "econ_give_day", "40")
	give("g5", "!give Ben 20")
	time.Sleep(50 * time.Millisecond)
	if tokens(t, st, "u-Anna") != 64 {
		t.Fatal("the daily limit did not hold")
	}

	// !watchtime, also for someone who just arrived
	b.post(t, "notification", "w0", chat("Neu", "!watchtime"))
	wait(t, func() bool { m := f.messages(); return strings.Contains(m[len(m)-1].Text, "angekommen") })
	if m := f.messages(); m[len(m)-1].Text != "@Neu du bist gerade erst angekommen, ab jetzt zählt jede Minute mit." {
		t.Fatalf("watchtime for a newcomer: %q", m[len(m)-1].Text)
	}
	b.mu.Lock()
	b.cooldown = map[string]time.Time{}
	b.mu.Unlock()
	b.post(t, "notification", "w1", chat("Lurk", "!watchtime"))
	wait(t, func() bool { m := f.messages(); return strings.Contains(m[len(m)-1].Text, "Minuten") })
	if m := f.messages(); m[len(m)-1].Text != "@Lurk du schaust Kazu schon 10 Minuten zu." {
		t.Fatalf("watchtime: %q", m[len(m)-1].Text)
	}

	// Kazu connects: what happened in test mode is wiped once
	st.SaveToken(ctx, store.Token{Kind: "channel", UserID: "200", Login: "kazumihideko", Access: []byte("a"), Refresh: []byte("r"), ExpiresAt: time.Now().Add(time.Hour)})
	b.sync(ctx)
	if tokens(t, st, "u-Anna") != 0 || tokens(t, st, "u-Cara") != 0 {
		t.Fatal("test mode tokens survived")
	}
	if bs, _ := st.BadgesOf(ctx, "u-Anna"); len(bs) != 0 || len(st.Unlocks(ctx, "u-Anna")) != 0 {
		t.Fatalf("test badges or achievements survived: %+v", bs)
	}
	if _, ok := b.earning(); ok {
		t.Fatal("earning while Kazu is offline")
	}
}

func TestDeveloperBadge(t *testing.T) {
	b, _, st := setup(t)
	ctx := context.Background()
	m := chat("Elchi_Dev", "hi")
	m["event"].(map[string]any)["chatter_user_id"] = "100"
	b.post(t, "notification", "d1", m)
	// someone who takes the name later does not get it
	m = chat("Elchi_Dev", "hi")
	m["event"].(map[string]any)["chatter_user_id"] = "666"
	b.post(t, "notification", "d2", m)
	wait(t, func() bool { _, err := st.ViewerByID(ctx, "666"); return err == nil })
	time.Sleep(20 * time.Millisecond)
	if bs, _ := st.BadgesOf(ctx, "100"); len(bs) == 0 || bs[0].ID != "developer" {
		t.Fatalf("developer: %+v", bs)
	}
	if bs, _ := st.BadgesOf(ctx, "666"); len(bs) != 0 {
		t.Fatalf("impostor: %+v", bs)
	}
}

func TestFollowBeforeTheBot(t *testing.T) {
	b, f, st := setup(t)
	f.mu.Lock()
	f.followers = map[string]string{"u-Old": "2024-03-12T18:00:00Z"}
	f.mu.Unlock()
	b.post(t, "notification", "o1", chat("Old", "hallo"))
	b.post(t, "notification", "n1", chat("New", "hallo"))
	wait(t, func() bool { return tokens(t, st, "u-Old") >= 120 && tokens(t, st, "u-New") >= 20 })
	time.Sleep(30 * time.Millisecond)
	if o, n := tokens(t, st, "u-Old"), tokens(t, st, "u-New"); o != 50+20+100 || n != 20 {
		t.Fatalf("Old %d New %d", o, n)
	}
	h, _ := st.History(context.Background(), "u-Old", 5)
	if h[0].Note != "Folgt seit 12.03.2024" {
		t.Fatalf("note: %+v", h[0])
	}
	// asked once; the next message does not ask Twitch again
	f.mu.Lock()
	f.followers["u-New"] = "2026-12-01T10:00:00Z"
	f.mu.Unlock()
	b.post(t, "notification", "n2", chat("New", "nochmal"))
	time.Sleep(30 * time.Millisecond)
	if n := tokens(t, st, "u-New"); n != 20 {
		t.Fatalf("asked Twitch again within a day: %d", n)
	}
}

func TestRoleOverride(t *testing.T) {
	b, f, st := setup(t)
	ctx := context.Background()
	st.SaveCommand(ctx, store.Command{Name: "geheim", Kind: "mods", Summary: "x", Response: "psst", Level: "mod", Enabled: true}, true)
	// a mod whose role the panel set to viewer loses mod commands
	b.post(t, "notification", "r1", chat("Mia", "hallo", "moderator"))
	wait(t, func() bool { _, err := st.ViewerByID(ctx, "u-Mia"); return err == nil })
	st.SetRole(ctx, "u-Mia", "everyone")
	b.post(t, "notification", "r2", chat("Mia", "!geheim", "moderator"))
	// a viewer set to mod gets them
	b.post(t, "notification", "r3", chat("Tom", "hallo"))
	wait(t, func() bool { _, err := st.ViewerByID(ctx, "u-Tom"); return err == nil })
	st.SetRole(ctx, "u-Tom", "mod")
	b.post(t, "notification", "r4", chat("Tom", "!geheim"))
	// someone ignored gets nothing at all
	b.post(t, "notification", "r5", chat("Zed", "hallo"))
	wait(t, func() bool { _, err := st.ViewerByID(ctx, "u-Zed"); return err == nil })
	st.SetRole(ctx, "u-Zed", "ignore")
	st.SaveCommand(ctx, store.Command{Name: "hi", Kind: "fun", Summary: "x", Response: "hallo {user}", Level: "everyone", Enabled: true}, true)
	b.post(t, "notification", "r6", chat("Zed", "!hi"))
	time.Sleep(60 * time.Millisecond)
	got := f.messages()
	if len(got) != 1 || got[0].Text != "psst" {
		t.Fatalf("overrides: %+v", got)
	}
}

func TestAchievementMoments(t *testing.T) {
	b, f, st := setup(t)
	ctx := context.Background()
	night := time.Date(2026, 12, 24, 3, 0, 0, 0, berlin)
	b.now = func() time.Time { return night }
	b.post(t, "notification", "a1", chat("Ida", "Danke HidekoBot <3"))
	b.post(t, "notification", "a2", chat("Max", "Danke HidekoBot <3"))
	b.post(t, "notification", "a3", chat("Ida", "Reliefpfeiler"))
	wait(t, func() bool { return !st.Unlocks(ctx, "u-Ida")["palindrome"].IsZero() })
	u := st.Unlocks(ctx, "u-Ida")
	for _, a := range []string{"night", "xmas", "botfriend", "palindrome", "msg1"} {
		if u[a].IsZero() {
			t.Errorf("Ida misses %s: %v", a, u)
		}
	}
	if m := st.Unlocks(ctx, "u-Max"); m["echo"].IsZero() {
		t.Errorf("Max wrote what Ida wrote: %v", m)
	}
	// ten in a row
	for i := 0; i < 10; i++ {
		b.post(t, "notification", "mono"+string(rune('a'+i)), chat("Ida", "nachricht "+string(rune('a'+i))))
	}
	wait(t, func() bool { return !st.Unlocks(ctx, "u-Ida")["monologue"].IsZero() })
	// a mythic one is said in chat, the others are not
	st.SetSetting(ctx, "txt_mythic", "{user}: {achievement} ({count})")
	st.AddTokens(ctx, "u-Ida", "ida", "Ida", 0)
	st.Incr(ctx, "u-Ida", "bits", 10000)
	// the queue may still be on Ida's last message and unlock it first; either way it is said once
	b.achieve(ctx, "u-Ida", "Ida", false)
	settle(t, b, "s-mythic")
	found := 0
	for _, m := range f.all() {
		if m.Text == "Ida: Bit-Regen (1)" {
			found++
		}
		if strings.Contains(m.Text, "Nachtschicht") {
			t.Fatal("a non-mythic achievement was announced")
		}
	}
	if found != 1 {
		t.Fatalf("mythic not announced: %+v", f.all())
	}
	// the backfill says nothing
	before := len(f.all())
	st.Incr(ctx, "u-Max", "gifted", 100)
	b.backfill(ctx)
	if !st.Unlocks(ctx, "u-Max")["gift100"].IsZero() && len(f.all()) != before {
		t.Fatal("the backfill spoke in chat")
	}
	if st.Unlocks(ctx, "u-Max")["gift100"].IsZero() {
		t.Fatal("backfill did not unlock")
	}
}

func TestRepdigitAndPalindrome(t *testing.T) {
	for n, want := range map[int64]bool{1111: true, 22222: true, 111: false, 1112: false, 0: false} {
		if repdigit(n) != want {
			t.Errorf("%d", n)
		}
	}
	for s, want := range map[string]bool{"Reliefpfeiler": true, "Anna": false, "aaaaaaa": false, "Ein Esel lese nie": true} {
		if palindrome(s) != want {
			t.Errorf("%q", s)
		}
	}
}
