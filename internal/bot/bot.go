// Package bot is HidekoBot in the chat: it receives chat messages from Twitch EventSub (webhooks),
// answers commands, and writes with the app token so it carries the Chat Bot badge.
//
// Where it sits: Kazu's channel once she has connected it; until then its own channel
// (test mode), so it can be tried out without touching her chat.
package bot

import (
	"context"
	"crypto/hkdf"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/Elchi-dev/hidekobot/internal/store"
	"github.com/Elchi-dev/hidekobot/internal/twitch"
)

// AccessFunc returns a user access token for "bot" or "channel", refreshed when needed.
type AccessFunc func(ctx context.Context, kind string) (string, store.Token, error)

type Bot struct {
	st       *store.Store
	tw       *twitch.Client
	log      *slog.Logger
	access   AccessFunc
	callback string // https://hideko.cvhmc.net/eventsub
	secret   string // shared with Twitch to sign webhook calls
	changed  func() // tells open panels that the status or the chat log changed
	now      func() time.Time

	mu       sync.Mutex
	status   Status
	seen     map[string]time.Time // EventSub message ids, against duplicates
	cooldown map[string]time.Time // command and command+user keys
	log50    []Line
	wake     chan struct{}
	queue    chan func()

	onModerators func(context.Context)
	onLine       func()
	onTokens     func()
	lineSeq      uint64

	site   string    // hideko.cvhmc.net, for profile links in chat
	stream liveState // the stream that earns right now
	hype   bool      // a Hype Train is running
	hypers map[string]string
	sent   []time.Time

	lastText, lastBy string // the chat's last message, for Echo
	run              int    // messages in a row by lastBy
	filled           sync.Once
	talkMsgs         []string // recent message ids from the test channel, the only ones a reply may point at in a test run
}

// Status is what the panel shows about the bot.
type Status struct {
	Ready      bool      `json:"ready"`      // both accounts known and the chat subscription enabled
	TestMode   bool      `json:"testMode"`   // sitting in its own channel
	Channel    string    `json:"channel"`    // login of the channel it listens to and earns in
	ChannelID  string    `json:"-"`          //
	Quiet      bool      `json:"quiet"`      // test run: earns in Kazu's channel, talks only in its own
	Talk       string    `json:"talk"`       // login of the channel it answers and writes in
	TalkID     string    `json:"-"`          //
	BotID      string    `json:"-"`          //
	BotLogin   string    `json:"bot"`        //
	SubStatus  string    `json:"subStatus"`  // enabled, pending, missing, failed
	Problem    string    `json:"problem"`    // the last thing that went wrong, in German
	LastEvent  time.Time `json:"lastEvent"`  //
	CheckedAt  time.Time `json:"checkedAt"`  //
	Subscribed []string  `json:"subscribed"` // event types
}

// Line is one chat line the panel can show.
type Line struct {
	At     time.Time `json:"at"`
	User   string    `json:"user"`
	Text   string    `json:"text"`
	Bot    bool      `json:"bot"`
	Note   string    `json:"note,omitempty"` // why the bot ignored or answered it
	Shared bool      `json:"shared,omitempty"`
	seq    uint64
}

func New(st *store.Store, tw *twitch.Client, log *slog.Logger, access AccessFunc, publicURL string, master []byte, changed func()) (*Bot, error) {
	key, err := hkdf.Key(sha256.New, master, nil, "hidekobot eventsub v1", 32)
	if err != nil {
		return nil, err
	}
	if changed == nil {
		changed = func() {}
	}
	b := &Bot{
		st: st, tw: tw, log: log, access: access, changed: changed, now: time.Now,
		callback: strings.TrimRight(publicURL, "/") + "/eventsub",
		site:     strings.TrimPrefix(strings.TrimPrefix(strings.TrimRight(publicURL, "/"), "https://"), "http://"),
		secret:   hex.EncodeToString(key),
		seen:     map[string]time.Time{}, cooldown: map[string]time.Time{},
		wake:   make(chan struct{}, 1),
		queue:  make(chan func(), 256),
		hypers: map[string]string{},
	}
	go b.work()
	return b, nil
}

// Status returns a copy of the current status.
func (b *Bot) Status() Status {
	b.mu.Lock()
	defer b.mu.Unlock()
	s := b.status
	s.Subscribed = append([]string(nil), s.Subscribed...)
	return s
}

// Lines returns the last chat lines, newest last.
func (b *Bot) Lines() []Line {
	b.mu.Lock()
	defer b.mu.Unlock()
	return append([]Line(nil), b.log50...)
}

func (b *Bot) addLine(l Line) uint64 {
	b.mu.Lock()
	b.lineSeq++
	l.seq = b.lineSeq
	b.log50 = append(b.log50, l)
	if len(b.log50) > 50 {
		b.log50 = b.log50[len(b.log50)-50:]
	}
	f := b.onLine
	b.mu.Unlock()
	if f != nil {
		f()
	} else {
		b.changed()
	}
	return l.seq
}

// note sets the explanation of a line that is already in the log.
func (b *Bot) note(seq uint64, note string) {
	b.mu.Lock()
	for i := range b.log50 {
		if b.log50[i].seq == seq {
			b.log50[i].Note = note
		}
	}
	f := b.onLine
	b.mu.Unlock()
	if f != nil {
		f()
	} else {
		b.changed()
	}
}

// SetTokensHook is called after bookings, so the leaderboard and profiles update live.
func (b *Bot) SetTokensHook(f func()) {
	b.mu.Lock()
	b.onTokens = f
	b.mu.Unlock()
}

func (b *Bot) tokensChanged() {
	b.mu.Lock()
	f := b.onTokens
	b.mu.Unlock()
	if f != nil {
		f()
	}
}

// SetLineHook is called for every new chat line, so the panel can show it without
// refreshing everything else.
func (b *Bot) SetLineHook(f func()) {
	b.mu.Lock()
	b.onLine = f
	b.mu.Unlock()
}

// Wake makes the bot check its subscriptions now, e.g. after an account was connected.
func (b *Bot) Wake() {
	select {
	case b.wake <- struct{}{}:
	default:
	}
}

// Run keeps the subscriptions right until ctx ends.
func (b *Bot) Run(ctx context.Context) {
	t := time.NewTicker(5 * time.Minute)
	defer t.Stop()
	go b.earnLoop(ctx)
	for {
		if err := b.sync(ctx); err != nil {
			b.log.Warn("eventsub sync", "err", err)
		}
		b.filled.Do(func() { go b.backfill(ctx) })
		// while Twitch still checks the webhook, look again soon instead of in five minutes
		var soon <-chan time.Time
		if b.Status().SubStatus == "pending" {
			soon = time.After(10 * time.Second)
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		case <-soon:
		case <-b.wake:
		}
	}
}

// QuietSetting holds when the test run was switched on; empty means the bot talks in Kazu's channel.
const QuietSetting = "chat_quiet"

// target works out who the bot is and where it sits.
func (b *Bot) target(ctx context.Context) (Status, error) {
	s := Status{}
	bt, err := b.st.Token(ctx, "bot")
	if err != nil {
		return s, errors.New("Der Bot-Account ist nicht verbunden.")
	}
	s.BotID, s.BotLogin = bt.UserID, bt.Login
	if ct, err := b.st.Token(ctx, "channel"); err == nil {
		s.ChannelID, s.Channel = ct.UserID, ct.Login
	} else {
		s.ChannelID, s.Channel, s.TestMode = bt.UserID, bt.Login, true
	}
	s.TalkID, s.Talk = s.ChannelID, s.Channel
	if !s.TestMode && b.st.Setting(ctx, QuietSetting, "") != "" {
		// test run: Tokens keep coming from Kazu's channel, everything the bot says goes to its own
		s.Quiet, s.TalkID, s.Talk = true, bt.UserID, bt.Login
	}
	return s, nil
}

// sync makes sure exactly the subscriptions the bot needs exist, pointing at our callback.
func (b *Bot) sync(ctx context.Context) error {
	s, err := b.target(ctx)
	if err != nil {
		b.setStatus(Status{SubStatus: "missing", Problem: err.Error(), CheckedAt: b.now()})
		return nil
	}
	want := []twitch.Subscription{
		{Type: "channel.chat.message", Version: "1", Condition: map[string]string{"broadcaster_user_id": s.ChannelID, "user_id": s.BotID}},
	}
	if s.Quiet {
		want = append(want, twitch.Subscription{Type: "channel.chat.message", Version: "1", Condition: map[string]string{"broadcaster_user_id": s.TalkID, "user_id": s.BotID}})
	}
	ch := map[string]string{"broadcaster_user_id": s.ChannelID}
	want = append(want,
		twitch.Subscription{Type: "stream.online", Version: "1", Condition: ch},
		twitch.Subscription{Type: "stream.offline", Version: "1", Condition: ch},
		twitch.Subscription{Type: "channel.follow", Version: "2", Condition: map[string]string{"broadcaster_user_id": s.ChannelID, "moderator_user_id": s.BotID}},
	)
	if !s.TestMode {
		// these need Kazu's channel token; in test mode the bot's own channel has none of it
		want = append(want,
			twitch.Subscription{Type: "channel.moderator.add", Version: "1", Condition: ch},
			twitch.Subscription{Type: "channel.moderator.remove", Version: "1", Condition: ch},
			twitch.Subscription{Type: "channel.cheer", Version: "1", Condition: ch},
			twitch.Subscription{Type: "channel.subscribe", Version: "1", Condition: ch},
			twitch.Subscription{Type: "channel.subscription.message", Version: "1", Condition: ch},
			twitch.Subscription{Type: "channel.subscription.gift", Version: "1", Condition: ch},
			twitch.Subscription{Type: "channel.hype_train.begin", Version: "2", Condition: ch},
			twitch.Subscription{Type: "channel.hype_train.end", Version: "2", Condition: ch},
			twitch.Subscription{Type: "channel.raid", Version: "1", Condition: map[string]string{"to_broadcaster_user_id": s.ChannelID}},
		)
	}
	have, err := b.tw.Subscriptions(ctx)
	if err != nil {
		s.SubStatus, s.Problem, s.CheckedAt = "failed", "Twitch EventSub antwortet nicht: "+err.Error(), b.now()
		b.setStatus(s)
		return err
	}
	same := func(a, w twitch.Subscription) bool {
		if a.Type != w.Type || a.Transport.Callback != b.callback {
			return false
		}
		for k, v := range w.Condition {
			if a.Condition[k] != v {
				return false
			}
		}
		return true
	}
	kept := map[int]twitch.Subscription{}
	for _, h := range have {
		if h.Transport.Callback != b.callback {
			continue // not ours (another environment)
		}
		match := -1
		for i, w := range want {
			if _, dup := kept[i]; !dup && same(h, w) && (h.Status == "enabled" || h.Status == "webhook_callback_verification_pending") {
				match = i
			}
		}
		if match < 0 {
			if err := b.tw.Unsubscribe(ctx, h.ID); err != nil {
				b.log.Warn("eventsub unsubscribe", "id", h.ID, "err", err)
			}
			continue
		}
		kept[match] = h
	}
	var problems []string
	for i, w := range want {
		if _, ok := kept[i]; ok {
			continue
		}
		w.Transport = twitch.Transport{Method: "webhook", Callback: b.callback, Secret: b.secret}
		got, err := b.tw.Subscribe(ctx, w)
		if err != nil {
			problems = append(problems, w.Type+": "+err.Error())
			continue
		}
		kept[i] = got
	}
	s.SubStatus, s.CheckedAt = "enabled", b.now()
	for i, w := range want {
		k, ok := kept[i]
		switch {
		case !ok:
			if w.Type == "channel.chat.message" {
				s.SubStatus = "failed"
			}
		case k.Status == "webhook_callback_verification_pending" && s.SubStatus == "enabled":
			s.SubStatus = "pending"
			s.Subscribed = append(s.Subscribed, k.Type)
		default:
			s.Subscribed = append(s.Subscribed, k.Type)
		}
	}
	if len(problems) > 0 {
		s.Problem = "Abo fehlgeschlagen: " + strings.Join(problems, "; ")
	}
	s.Ready = s.SubStatus == "enabled"
	b.checkStream(ctx, s)
	b.mu.Lock()
	s.LastEvent = b.status.LastEvent
	b.mu.Unlock()
	b.setStatus(s)
	return nil
}

func (b *Bot) setStatus(s Status) {
	b.mu.Lock()
	changed := b.status.Ready != s.Ready || b.status.SubStatus != s.SubStatus || b.status.Channel != s.Channel || b.status.Talk != s.Talk || b.status.Problem != s.Problem
	b.status = s
	b.mu.Unlock()
	if changed {
		b.changed()
	}
}
