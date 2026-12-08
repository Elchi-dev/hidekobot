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
	for i := 0; i < 200 && !cond(); i++ {
		time.Sleep(5 * time.Millisecond)
	}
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
	if bs, _ := st.BadgesOf(ctx, "u-Anna"); len(bs) != 1 || bs[0].ID != "first" {
		t.Fatalf("badges: %+v", bs)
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
	time.Sleep(50 * time.Millisecond)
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
	if bs, _ := st.BadgesOf(ctx, "u-Anna"); len(bs) != 0 {
		t.Fatalf("test badges survived: %+v", bs)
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
