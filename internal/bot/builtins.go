package bot

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/Elchi-dev/hidekobot/internal/store"
	"github.com/Elchi-dev/hidekobot/internal/twitch"
)

// Built-ins that do more than fill in a text. Each answers in the chat itself and
// returns a note for the panel log, or "" when there is nothing to explain.

// clipWait is how long Twitch gets to finish a clip before we call it failed (Twitch says 60 s).
var clipWait, clipPoll = 60 * time.Second, 3 * time.Second

func apiStatus(err error) int {
	var e *twitch.APIError
	if errors.As(err, &e) {
		return e.Status
	}
	return 0
}

func channelName(m ChatMessage) string {
	if m.BroadcasterName != "" {
		return m.BroadcasterName
	}
	return "Der Kanal"
}

// shoutout: "!so anga" sends Twitch's own Shoutout and says in chat what anga streamed last.
func (b *Bot) shoutout(ctx context.Context, st Status, c store.Command, m ChatMessage, args []string) string {
	if len(args) == 0 {
		b.answer(ctx, st, c, m, "@"+m.ChatterName+" Für wen? Zum Beispiel: !so anga", true)
		return "Kein Kanal angegeben"
	}
	login := strings.ToLower(strings.TrimPrefix(args[0], "@"))
	u, err := b.tw.UserByLogin(ctx, login)
	if err != nil {
		b.answer(ctx, st, c, m, "@"+m.ChatterName+" Einen Kanal namens "+login+" gibt es auf Twitch nicht.", true)
		return "Kanal " + login + " nicht gefunden"
	}
	if u.ID == m.BroadcasterID {
		b.answer(ctx, st, c, m, "@"+m.ChatterName+" Du bist doch schon hier :3", true)
		return "Shoutout an den eigenen Kanal"
	}
	game := "noch nichts"
	if s, err := b.tw.StreamInfo(ctx, u.ID); err == nil && s.Game != "" {
		game = s.Game
	}
	b.answer(ctx, st, c, m, b.fill(ctx, c.Response, m, u.Display, map[string]string{"game": game, "login": u.Login}), false)

	access, _, err := b.access(ctx, "bot")
	if err == nil {
		err = b.tw.Shoutout(ctx, access, m.BroadcasterID, u.ID, st.BotID)
	}
	switch apiStatus(err) {
	case 0:
		if err != nil {
			return "Twitch-Shoutout ging nicht: " + err.Error()
		}
		return "Twitch-Shoutout an " + u.Display + " gesendet"
	case 400:
		return "Nur der Chat-Shoutout: Twitch schickt den echten Shoutout nur, wenn " + channelName(m) + " live ist"
	case 403:
		return "Nur der Chat-Shoutout: HidekoBot ist kein Mod im Kanal"
	case 429:
		return "Nur der Chat-Shoutout: Twitch erlaubt einen Shoutout alle 2 Minuten und pro Kanal einen pro Stunde"
	}
	return "Twitch-Shoutout ging nicht: " + err.Error()
}

// clip: "!clip" clips the last 60 seconds and posts the link once Twitch has made it.
// Words after the command become the clip's title.
func (b *Bot) clip(ctx context.Context, st Status, c store.Command, m ChatMessage, args []string) string {
	access, _, err := b.access(ctx, "bot")
	if err != nil {
		return "Kein Bot-Token: " + err.Error()
	}
	title := strings.TrimSpace(strings.Join(args, " "))
	if len([]rune(title)) > 100 {
		title = string([]rune(title)[:100])
	}
	id, err := b.tw.CreateClip(ctx, access, m.BroadcasterID, title, 60)
	if apiStatus(err) == 400 && title != "" {
		id, err = b.tw.CreateClip(ctx, access, m.BroadcasterID, "", 60) // the title failed AutoMod
	}
	if err != nil {
		switch apiStatus(err) {
		case 404:
			b.answer(ctx, st, c, m, "@"+m.ChatterName+" "+channelName(m)+" ist gerade nicht live, da gibt es nichts zu clippen.", true)
			return channelName(m) + " ist nicht live"
		case 403:
			b.answer(ctx, st, c, m, "@"+m.ChatterName+" Clips sind in diesem Kanal gerade gesperrt.", true)
			return "Twitch lässt den Bot hier nicht clippen"
		case 400:
			b.answer(ctx, st, c, m, "@"+m.ChatterName+" Diese Kategorie lässt sich nicht clippen.", true)
			return "Kategorie nicht clipbar"
		}
		b.answer(ctx, st, c, m, "@"+m.ChatterName+" Der Clip hat nicht geklappt, Twitch hakt gerade.", true)
		return "Clip ging nicht: " + err.Error()
	}
	// Twitch needs a few seconds; the chat queue must not wait for that
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), clipWait+15*time.Second)
		defer cancel()
		deadline := time.Now().Add(clipWait)
		for time.Now().Before(deadline) {
			time.Sleep(clipPoll)
			link, err := b.tw.ClipURL(ctx, id)
			if err == nil && link != "" {
				b.answer(ctx, st, c, m, b.fill(ctx, c.Response, m, m.ChatterName, map[string]string{"clip": link}), false)
				b.st.Incr(ctx, m.ChatterID, "clips", 1)
				b.achieve(ctx, m.ChatterID, m.ChatterName, false)
				return
			}
		}
		b.answer(ctx, st, c, m, "@"+m.ChatterName+" Der Clip ist bei Twitch hängen geblieben, versuch es gleich nochmal.", true)
	}()
	return "Clip wird gemacht"
}

// answer sends a command's output the way the command is set to answer. A plain notice
// (say true) is never turned into a mention twice.
func (b *Bot) answer(ctx context.Context, st Status, c store.Command, m ChatMessage, out string, notice bool) {
	reply := ""
	switch c.Reply {
	case "reply":
		reply = m.MessageID
		if notice {
			out = strings.TrimPrefix(out, "@"+m.ChatterName+" ")
		}
	case "mention":
		if !notice {
			out = "@" + m.ChatterName + " " + out
		}
	}
	b.say(ctx, st, out, reply)
}
