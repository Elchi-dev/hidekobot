package bot

import (
	"context"
	"encoding/json"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/Elchi-dev/hidekobot/internal/achieve"
	"github.com/Elchi-dev/hidekobot/internal/store"
)

// Achievements: the bot counts what happens, unlocks what is reached, and says a word in
// chat only for the mythic ones.

// achieve unlocks everything a viewer's numbers reach. silent skips the chat line (the
// backfill after an update must not flood the chat).
func (b *Bot) achieve(ctx context.Context, id, name string, silent bool) []achieve.Def {
	if id == "" {
		return nil
	}
	var got []achieve.Def
	for round := 0; round < 3; round++ { // a second round for the ones that count achievements
		facts := b.st.Facts(ctx, id, b.now())
		have := b.st.Unlocks(ctx, id)
		has := make(map[string]bool, len(have))
		for a := range have {
			has[a] = true
		}
		reached := achieve.Reached(facts, has)
		if bal := facts["balance"]; !has["repdigit"] && repdigit(bal) {
			if d, ok := achieve.Get("repdigit"); ok {
				reached = append(reached, d)
			}
		}
		if len(reached) == 0 {
			break
		}
		for _, d := range reached {
			if b.st.Unlock(ctx, id, d.ID, b.now()) {
				got = append(got, d)
			}
		}
	}
	if !silent {
		b.announce1(ctx, name, got)
	}
	if len(got) > 0 {
		b.tokensChanged()
	}
	return got
}

// unlock gives one achievement for a moment, then whatever follows from it.
func (b *Bot) unlock(ctx context.Context, id, name, ach string) {
	d, ok := achieve.Get(ach)
	if !ok || id == "" || !b.st.Unlock(ctx, id, ach, b.now()) {
		return
	}
	b.announce1(ctx, name, []achieve.Def{d})
	b.achieve(ctx, id, name, false)
}

// announce1 says the mythic ones in chat, one line for all of them.
func (b *Bot) announce1(ctx context.Context, name string, got []achieve.Def) {
	if name == "" || !b.on(ctx, "econ_say_mythic") {
		return
	}
	for _, d := range got {
		if d.Rarity != achieve.Mythic {
			continue
		}
		counts, _ := b.st.UnlockCounts(ctx)
		st := b.Status()
		n := counts[d.ID]
		people := strconv.Itoa(n) + " Leute"
		if n == 1 {
			people = "1 Person"
		}
		b.say(ctx, st, b.text(ctx, "txt_mythic", map[string]string{"user": name, "achievement": d.Name, "count": strconv.Itoa(n), "people": people}), "")
	}
}

func repdigit(n int64) bool {
	s := strconv.FormatInt(n, 10)
	return n >= 1111 && strings.Count(s, s[:1]) == len(s)
}

// moments looks at one chat message for the achievements that are about when and how
// someone wrote.
func (b *Bot) moments(ctx context.Context, m ChatMessage, before store.Viewer) {
	id, name, now := m.ChatterID, m.ChatterName, b.now().In(berlin)
	text := strings.TrimSpace(m.Message.Text)
	hit := func(ach string) { b.unlock(ctx, id, name, ach) }
	switch h := now.Hour(); {
	case h >= 2 && h < 5:
		hit("night")
	case h >= 5 && h < 8:
		hit("morning")
	}
	if now.Hour() == 13 && now.Minute() == 37 {
		hit("leet")
	}
	switch {
	case now.Month() == time.December && now.Day() == 24:
		hit("xmas")
	case now.Month() == time.October && now.Day() == 31:
		hit("halloween")
	}
	if (now.Month() == time.January && now.Day() == 1 && now.Hour() == 0 && now.Minute() < 10) || (now.Month() == time.December && now.Day() == 31 && now.Hour() == 23 && now.Minute() >= 55) {
		hit("newyear")
	}
	if ls, ok := b.earning(); ok && !ls.Test && !ls.Started.IsZero() {
		since := b.now().Sub(ls.Started)
		if since < 5*time.Minute {
			hit("punctual")
		}
		if since < time.Minute {
			hit("earlybird")
		}
	}
	if before.LastSeen > 0 && b.now().Sub(time.Unix(before.LastSeen, 0)) > 90*24*time.Hour {
		hit("comeback")
	}
	low := strings.ToLower(text)
	if strings.Contains(low, "hidekobot") && (strings.Contains(low, "danke") || strings.Contains(low, "thx") || strings.Contains(low, "thank")) {
		hit("botfriend")
	}
	if palindrome(text) {
		hit("palindrome")
	}
	b.mu.Lock()
	echo := b.lastText != "" && b.lastBy != id && strings.EqualFold(b.lastText, text) && len([]rune(text)) >= 2
	if b.lastBy == id {
		b.run++
	} else {
		b.run = 1
	}
	run := b.run
	b.lastText, b.lastBy = text, id
	if b.hype {
		b.hypers[id] = name
	}
	b.mu.Unlock()
	if echo {
		hit("echo")
	}
	if run >= 10 {
		hit("monologue")
	}
	if b.throttle("ach:" + id) {
		b.achieve(ctx, id, name, false)
	}
}

// throttle lets something through once every 15 seconds per key.
func (b *Bot) throttle(key string) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	if t, ok := b.cooldown[key]; ok && b.now().Before(t) {
		return false
	}
	b.cooldown[key] = b.now().Add(15 * time.Second)
	return true
}

func palindrome(s string) bool {
	var r []rune
	for _, c := range strings.ToLower(s) {
		if unicode.IsLetter(c) || unicode.IsDigit(c) {
			r = append(r, c)
		}
	}
	if len(r) < 7 {
		return false
	}
	for i, j := 0, len(r)-1; i < j; i, j = i+1, j-1 {
		if r[i] != r[j] {
			return false
		}
	}
	// "aaaaaaa" is not much of a palindrome
	return strings.Count(string(r), string(r[0])) != len(r)
}

// usedCommand counts a command for the achievements about commands.
func (b *Bot) usedCommand(ctx context.Context, m ChatMessage, c store.Command) {
	id := m.ChatterID
	b.st.Incr(ctx, id, "commands", 1)
	if c.Builtin && c.Name == "lurk" {
		b.st.Incr(ctx, id, "lurks", 1)
	}
	used := b.st.UsedCommand(ctx, id, c.Name)
	cmds, err := b.st.Commands(ctx, true)
	if err != nil {
		return
	}
	all := true
	for _, x := range cmds {
		if x.Enabled && !x.Hidden && x.Level == "everyone" && !used[x.Name] {
			all = false
			break
		}
	}
	if all {
		b.unlock(ctx, id, m.ChatterName, "cmdall")
	}
	b.achieve(ctx, id, m.ChatterName, false)
}

// backfill gives everyone what their numbers already reach, without a word in chat.
func (b *Bot) backfill(ctx context.Context) {
	ids := b.st.ViewerIDs(ctx)
	n := 0
	for _, id := range ids {
		if ctx.Err() != nil {
			return
		}
		n += len(b.achieve(ctx, id, "", true))
	}
	b.log.Info("achievements backfill", "viewers", len(ids), "unlocked", n)
}

type raidEvent struct {
	ID    string `json:"from_broadcaster_user_id"`
	Login string `json:"from_broadcaster_user_login"`
	Name  string `json:"from_broadcaster_user_name"`
}

func (b *Bot) onRaid(ctx context.Context, raw json.RawMessage) {
	var e raidEvent
	if json.Unmarshal(raw, &e) != nil || e.ID == "" {
		return
	}
	b.st.Touch(ctx, store.Who{ID: e.ID, Login: e.Login, Display: e.Name})
	b.unlock(ctx, e.ID, e.Name, "raider")
	b.addLine(Line{At: b.now(), User: "Twitch", Text: e.Name + " raidet den Kanal"})
}
