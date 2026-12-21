package bot

import (
	"context"
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/Elchi-dev/hidekobot/internal/store"
)

// ChatMessage is the part of channel.chat.message the bot uses.
type ChatMessage struct {
	BroadcasterID     string                `json:"broadcaster_user_id"`
	BroadcasterName   string                `json:"broadcaster_user_name"`
	ChatterID         string                `json:"chatter_user_id"`
	ChatterLogin      string                `json:"chatter_user_login"`
	ChatterName       string                `json:"chatter_user_name"`
	MessageID         string                `json:"message_id"`
	Message           struct{ Text string } `json:"message"`
	Badges            []Badge               `json:"badges"`
	Color             string                `json:"color"`
	SourceBroadcaster *string               `json:"source_broadcaster_user_id"`
}

type Badge struct {
	SetID string `json:"set_id"`
	ID    string `json:"id"`
	Info  string `json:"info"`
}

// SetModeratorHook is called when Twitch says a moderator was added or removed.
func (b *Bot) SetModeratorHook(f func(context.Context)) { b.onModerators = f }

func (m ChatMessage) has(set ...string) bool {
	for _, b := range m.Badges {
		for _, s := range set {
			if b.SetID == s {
				return true
			}
		}
	}
	return false
}

// rank is what the bot treats the chatter as: Twitch's badges, unless the panel set a role.
// The broadcaster is always the broadcaster.
func (m ChatMessage) rank(override string) int {
	if m.has("broadcaster") {
		return 4
	}
	if r, ok := map[string]int{"everyone": 0, "sub": 1, "vip": 2, "mod": 3}[override]; ok {
		return r
	}
	switch {
	case m.has("moderator"):
		return 3
	case m.has("vip"):
		return 2
	case m.has("subscriber", "founder"):
		return 1
	}
	return 0
}

// level reports whether a chatter of a rank may use a command of the given level.
func level(rank int, l string) bool {
	return rank >= map[string]int{"everyone": 0, "sub": 1, "vip": 2, "mod": 3}[l]
}

func (b *Bot) onChat(ctx context.Context, m ChatMessage) {
	st := b.Status()
	// Shared Chat: messages from the partner channel are never for us
	if m.SourceBroadcaster != nil && *m.SourceBroadcaster != "" && *m.SourceBroadcaster != m.BroadcasterID {
		b.addLine(Line{At: b.now(), User: m.ChatterName, Text: m.Message.Text, Shared: true, Note: "Aus dem geteilten Chat, ignoriert"})
		return
	}
	if m.ChatterID == st.BotID {
		return // our own messages come back through EventSub too
	}
	inTalk := st.Quiet && m.BroadcasterID == st.TalkID
	if st.ChannelID != "" && m.BroadcasterID != st.ChannelID && !inTalk {
		return
	}
	var who store.Viewer
	if inTalk {
		// the test channel earns nothing; it only borrows the viewer for roles and overrides
		who, _ = b.st.ViewerByID(ctx, m.ChatterID)
		b.rememberTalk(m.MessageID)
	} else {
		who = b.econChat(ctx, st, m)
		if !knownBots[m.ChatterLogin] && !who.Excluded {
			b.moments(ctx, m, who)
		}
	}
	line := Line{At: b.now(), User: m.ChatterName, Text: m.Message.Text}
	if inTalk {
		line.Note = "Im Testkanal " + st.Talk
	}
	if st.Quiet && !inTalk {
		// Kazu's chat in a test run: Tokens yes, answers no
		if strings.HasPrefix(strings.TrimSpace(m.Message.Text), "!") {
			line.Note = "Testbetrieb: Befehle nur in twitch.tv/" + st.Talk
		}
		b.addLine(line)
		return
	}
	rank := m.rank(who.Role)
	text := strings.TrimSpace(m.Message.Text)
	if !strings.HasPrefix(text, "!") {
		b.addLine(line)
		return
	}
	fields := strings.Fields(text[1:])
	if len(fields) == 0 {
		b.addLine(line)
		return
	}
	name, args := strings.ToLower(fields[0]), fields[1:]
	cmd, ok := b.find(ctx, name)
	if !ok {
		b.addLine(line)
		return
	}
	if who.Role == "ignore" && rank < 4 {
		line.Note = "HidekoBot ignoriert " + m.ChatterName + " (Panel)"
		b.addLine(line)
		return
	}
	if !level(rank, cmd.Level) {
		line.Note = "!" + cmd.Name + " ist nur für " + map[string]string{"sub": "Subs", "vip": "VIPs", "mod": "Mods"}[cmd.Level]
		b.addLine(line)
		return
	}
	if wait := b.onCooldown(cmd, m, rank); wait > 0 {
		line.Note = fmt.Sprintf("!%s hat noch %d s Cooldown", cmd.Name, int(math.Ceil(wait.Seconds())))
		b.addLine(line)
		return
	}
	if !who.Excluded {
		defer b.usedCommand(ctx, m, cmd)
	}
	switch {
	case cmd.Builtin && cmd.Name == "so":
		seq := b.addLine(line)
		b.note(seq, b.shoutout(ctx, st, cmd, m, args))
		return
	case cmd.Builtin && cmd.Name == "clip":
		seq := b.addLine(line)
		b.note(seq, b.clip(ctx, st, cmd, m, args))
		return
	case cmd.Builtin && cmd.Name == "give":
		seq := b.addLine(line)
		b.note(seq, b.give(ctx, st, cmd, m, args))
		return
	}
	out := b.render(ctx, cmd, m, args)
	if out == "" {
		line.Note = "!" + cmd.Name + " gibt es noch nicht im Bot"
		b.addLine(line)
		return
	}
	b.addLine(line)
	b.answer(ctx, st, cmd, m, out, false)
}

// say writes in the channel and logs the result.
func (b *Bot) say(ctx context.Context, st Status, text, reply string) {
	if len([]rune(text)) > 500 {
		text = string([]rune(text)[:497]) + "..."
	}
	if !b.budget() {
		b.addLine(Line{At: b.now(), User: "HidekoBot", Text: text, Bot: true, Note: "Nicht gesendet: zu viele Bot-Nachrichten in kurzer Zeit"})
		return
	}
	if st.Quiet && reply != "" && !b.isTalk(reply) {
		reply = "" // a message in Kazu's chat cannot be answered from the test channel
	}
	res, err := b.tw.Send(ctx, st.TalkID, st.BotID, text, reply)
	switch {
	case err != nil:
		b.log.Warn("send", "err", err)
		b.addLine(Line{At: b.now(), User: st.BotLogin, Text: text, Bot: true, Note: "Nicht gesendet: " + err.Error()})
	case !res.Sent:
		b.addLine(Line{At: b.now(), User: st.BotLogin, Text: text, Bot: true, Note: "Von Twitch verworfen: " + res.Reason.Message})
	default:
		b.addLine(Line{At: b.now(), User: "HidekoBot", Text: text, Bot: true})
	}
}

// budget keeps the bot well under Twitch's limit (20 per 30 s) and out of the way of the
// people chatting: at most 12 messages in any 30 seconds.
func (b *Bot) budget() bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	now := b.now()
	keep := b.sent[:0]
	for _, t := range b.sent {
		if now.Sub(t) < 30*time.Second {
			keep = append(keep, t)
		}
	}
	b.sent = keep
	if len(b.sent) >= 12 {
		return false
	}
	b.sent = append(b.sent, now)
	return true
}

// find looks a command up by name or alias; only enabled commands count.
func (b *Bot) find(ctx context.Context, name string) (store.Command, bool) {
	cmds, err := b.st.Commands(ctx, false)
	if err != nil {
		return store.Command{}, false
	}
	for _, c := range cmds {
		if !c.Enabled {
			continue
		}
		if c.Name == name {
			return c, true
		}
		for _, a := range c.Aliases {
			if a == name {
				return c, true
			}
		}
	}
	return store.Command{}, false
}

// onCooldown checks and, if free, starts the command's cooldowns. The broadcaster and mods have none.
func (b *Bot) onCooldown(c store.Command, m ChatMessage, rank int) time.Duration {
	if rank >= 3 {
		return 0
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	now := b.now()
	g, u := "g:"+c.Name, "u:"+c.Name+":"+m.ChatterID
	if t, ok := b.cooldown[g]; ok && now.Before(t) {
		return t.Sub(now)
	}
	if t, ok := b.cooldown[u]; ok && now.Before(t) {
		return t.Sub(now)
	}
	b.cooldown[g] = now.Add(time.Duration(c.Cooldown) * time.Second)
	b.cooldown[u] = now.Add(time.Duration(c.UserCooldown) * time.Second)
	if len(b.cooldown) > 5000 {
		for k, t := range b.cooldown {
			if now.After(t) {
				delete(b.cooldown, k)
			}
		}
	}
	return 0
}

var reVar = regexp.MustCompile(`\{([a-z0-9]+)\}`)

// builtinReady lists the built-in commands the bot can already run; the others stay quiet.
var builtinReady = map[string]bool{"tokens": true, "top": true, "lurk": true, "so": true, "clip": true, "give": true, "watchtime": true}

// render fills a command's response. Values that need Twitch are only fetched when used.
func (b *Bot) render(ctx context.Context, c store.Command, m ChatMessage, args []string) string {
	if c.Builtin && !builtinReady[c.Name] {
		return ""
	}
	target := m.ChatterName
	if len(args) > 0 {
		target = strings.TrimPrefix(args[0], "@")
	}
	resp := c.Response
	if c.Builtin && c.Name == "tokens" {
		if t, _ := b.st.Balance(ctx, m.ChatterID); t == 0 {
			resp = "@{user} du hast noch keine {currency}. Die gibt es fürs Zuschauen und Mitschreiben."
		}
	}
	if c.Builtin && c.Name == "watchtime" {
		if v, _ := b.st.ViewerByID(ctx, m.ChatterID); v.Minutes() < 1 {
			resp = "@{user} du bist gerade erst angekommen, ab jetzt zählt jede Minute mit."
		}
	}
	if strings.Contains(resp, "{uptime}") {
		// "ist seit nicht live live" reads badly, so an offline stream gets its own sentence
		if st, err := b.tw.StreamInfo(ctx, m.BroadcasterID); err == nil && !st.Live {
			return channelName(m) + " ist gerade nicht live."
		}
	}
	return b.fill(ctx, resp, m, target, nil)
}

// fill replaces the {variables} in a text; extra values win over the usual ones.
func (b *Bot) fill(ctx context.Context, resp string, m ChatMessage, target string, extra map[string]string) string {
	currency := b.st.Setting(ctx, "currency", "Tokens")
	cache := map[string]string{}
	for k, v := range extra {
		cache[k] = v
	}
	return strings.TrimSpace(reVar.ReplaceAllStringFunc(resp, func(v string) string {
		k := v[1 : len(v)-1]
		if s, ok := cache[k]; ok {
			return s
		}
		s := b.value(ctx, k, m, target, currency)
		cache[k] = s
		return s
	}))
}

func (b *Bot) value(ctx context.Context, k string, m ChatMessage, target, currency string) string {
	switch k {
	case "user":
		return m.ChatterName
	case "target":
		return target
	case "currency":
		return currency
	case "tokens":
		t, _ := b.st.Balance(ctx, m.ChatterID)
		return thousands(t)
	case "profile":
		return b.site + "/p/" + m.ChatterLogin
	case "watchtime":
		v, _ := b.st.ViewerByID(ctx, m.ChatterID)
		return watchtime(v.Minutes())
	case "rank":
		if _, r := b.st.Balance(ctx, m.ChatterID); r > 0 {
			return strconv.Itoa(r)
		}
		return "-"
	case "top3":
		ranks, _ := b.st.Leaderboard(ctx, 3)
		if len(ranks) == 0 {
			return "Noch hat niemand " + currency + "."
		}
		parts := make([]string, len(ranks))
		for i, r := range ranks {
			parts[i] = fmt.Sprintf("%d. %s %s", r.Pos, r.Display, thousands(r.Tokens))
		}
		return strings.Join(parts, " · ")
	case "uptime", "game":
		s, err := b.tw.StreamInfo(ctx, m.BroadcasterID)
		if err != nil {
			return "?"
		}
		if k == "game" {
			if s.Game == "" {
				return "nichts"
			}
			return s.Game
		}
		if !s.Live {
			return "nicht live"
		}
		return duration(b.now().Sub(s.StartedAt))
	case "followage":
		access, _, err := b.access(ctx, "bot")
		if err != nil {
			return "?"
		}
		at, err := b.tw.FollowedAt(ctx, access, m.BroadcasterID, m.ChatterID)
		if err != nil {
			return "?"
		}
		if at.IsZero() {
			return "gar nicht"
		}
		return duration(b.now().Sub(at))
	}
	return "{" + k + "}"
}

func thousands(n int64) string {
	s := strconv.FormatInt(n, 10)
	var out strings.Builder
	for i, c := range s {
		if i > 0 && (len(s)-i)%3 == 0 && c != '-' {
			out.WriteByte('.')
		}
		out.WriteRune(c)
	}
	return out.String()
}

// duration says a span the way a person would: "2 Stunden 14 Minuten", "1 Jahr 3 Monate".
func duration(d time.Duration) string {
	if d < time.Minute {
		return "gerade eben"
	}
	unit := func(n int, one, many string) string {
		if n == 1 {
			return "1 " + one
		}
		return strconv.Itoa(n) + " " + many
	}
	days := int(d.Hours() / 24)
	switch {
	case days >= 365:
		y, mo := days/365, (days%365)/30
		if mo == 0 {
			return unit(y, "Jahr", "Jahre")
		}
		return unit(y, "Jahr", "Jahre") + " " + unit(mo, "Monat", "Monate")
	case days >= 30:
		mo, dd := days/30, days%30
		if dd == 0 {
			return unit(mo, "Monat", "Monate")
		}
		return unit(mo, "Monat", "Monate") + " " + unit(dd, "Tag", "Tage")
	case days >= 1:
		return unit(days, "Tag", "Tage") + " " + unit(int(d.Hours())%24, "Stunde", "Stunden")
	case d >= time.Hour:
		return unit(int(d.Hours()), "Stunde", "Stunden") + " " + unit(int(d.Minutes())%60, "Minute", "Minuten")
	}
	return unit(int(d.Minutes()), "Minute", "Minuten")
}

func (b *Bot) rememberTalk(id string) {
	if id == "" {
		return
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	b.talkMsgs = append(b.talkMsgs, id)
	if len(b.talkMsgs) > 50 {
		b.talkMsgs = b.talkMsgs[len(b.talkMsgs)-50:]
	}
}

func (b *Bot) isTalk(id string) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	for _, t := range b.talkMsgs {
		if t == id {
			return true
		}
	}
	return false
}
