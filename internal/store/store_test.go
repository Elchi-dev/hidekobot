package store

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

func mem(t *testing.T) *Store {
	t.Helper()
	s, err := OpenMemory(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func TestMigrateTwice(t *testing.T) {
	s := mem(t)
	if err := s.migrate(context.Background()); err != nil {
		t.Fatal(err)
	}
	cmds, err := s.Commands(context.Background(), true)
	if err != nil || len(cmds) != 6 {
		t.Fatalf("seeded commands: %d %v", len(cmds), err)
	}
}

func TestSessions(t *testing.T) {
	ctx, s := context.Background(), mem(t)
	if err := s.UpsertUser(ctx, User{ID: "123", Login: "Elchi_Dev", Display: "Elchi_Dev"}); err != nil {
		t.Fatal(err)
	}
	if err := s.CreateSession(ctx, "cookie", "123", "test", time.Hour); err != nil {
		t.Fatal(err)
	}
	u, err := s.Session(ctx, "cookie", time.Hour)
	if err != nil || u.Login != "elchi_dev" {
		t.Fatalf("session: %+v %v", u, err)
	}
	if _, err := s.Session(ctx, "other", time.Hour); !errors.Is(err, ErrNotFound) {
		t.Fatalf("unknown cookie: %v", err)
	}
	s.DeleteUserSessions(ctx, "123")
	if _, err := s.Session(ctx, "cookie", time.Hour); !errors.Is(err, ErrNotFound) {
		t.Fatal("session survived")
	}
}

func TestSessionSlides(t *testing.T) {
	ctx, s := context.Background(), mem(t)
	s.UpsertUser(ctx, User{ID: "1", Login: "a", Display: "a"})
	s.CreateSession(ctx, "c", "1", "", 2*time.Hour)
	if _, err := s.Session(ctx, "c", 30*24*time.Hour); err != nil {
		t.Fatal(err)
	}
	var exp int64
	s.db.QueryRow(`SELECT expires_at FROM sessions`).Scan(&exp)
	if exp < time.Now().Add(29*24*time.Hour).Unix() {
		t.Fatal("expiry did not slide")
	}
}

func TestBindOwner(t *testing.T) {
	ctx, s := context.Background(), mem(t)
	ok, err := s.BindOwner(ctx, "Elchi_Dev", "100")
	if err != nil || !ok {
		t.Fatalf("first bind: %v %v", ok, err)
	}
	if ok, _ := s.BindOwner(ctx, "elchi_dev", "999"); ok {
		t.Fatal("a second account took the owner login")
	}
	if ok, _ := s.IsOwnerID(ctx, "100", []string{"elchi_dev"}); !ok {
		t.Fatal("bound id not recognised")
	}
	if ok, _ := s.IsOwnerID(ctx, "100", []string{"someone_else"}); ok {
		t.Fatal("owner kept access after leaving the configuration")
	}
}

func TestModerators(t *testing.T) {
	ctx, s := context.Background(), mem(t)
	s.ReplaceModerators(ctx, []Moderator{{"1", "a", "A"}, {"2", "b", "B"}})
	gone, err := s.ReplaceModerators(ctx, []Moderator{{"2", "b", "B"}})
	if err != nil || len(gone) != 1 || gone[0] != "1" {
		t.Fatalf("gone: %v %v", gone, err)
	}
	if ok, _ := s.IsModerator(ctx, "1"); ok {
		t.Fatal("removed moderator still listed")
	}
}

func TestTokensNeverNegative(t *testing.T) {
	ctx, s := context.Background(), mem(t)
	if b, _ := s.AddTokens(ctx, "1", "a", "A", 50); b != 50 {
		t.Fatalf("balance %d", b)
	}
	if b, _ := s.AddTokens(ctx, "1", "a", "A", -80); b != 0 {
		t.Fatalf("balance %d", b)
	}
	s.AddTokens(ctx, "2", "b", "B", 10)
	s.db.Exec(`UPDATE viewers SET hidden = 1 WHERE user_id = '2'`)
	lb, _ := s.Leaderboard(ctx, 10)
	if len(lb) != 0 {
		t.Fatalf("leaderboard shows zero balances or hidden viewers: %+v", lb)
	}
}

func TestTokenRoundTrip(t *testing.T) {
	ctx, s := context.Background(), mem(t)
	exp := time.Now().Add(time.Hour).Truncate(time.Second)
	if err := s.SaveToken(ctx, Token{Kind: "bot", UserID: "9", Login: "HidekoBot", Scopes: "user:bot", Access: []byte{1}, Refresh: []byte{2}, ExpiresAt: exp}); err != nil {
		t.Fatal(err)
	}
	tk, err := s.Token(ctx, "bot")
	if err != nil || tk.Login != "hidekobot" || !tk.ExpiresAt.Equal(exp) {
		t.Fatalf("%+v %v", tk, err)
	}
	if err := s.SaveToken(ctx, Token{Kind: "other", ExpiresAt: exp}); err == nil {
		t.Fatal("unknown kind accepted")
	}
}

func TestCommandsCRUD(t *testing.T) {
	ctx := context.Background()
	s, err := OpenMemory(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	c := Command{Name: "!DC", Kind: "info", Group: "Links", Summary: "Kazus Discord", Response: "discord.gg/abc", Level: "everyone", Cooldown: 10, Enabled: true}
	if err := s.SaveCommand(ctx, c, true); err != nil {
		t.Fatal(err)
	}
	got, err := s.Command(ctx, "dc")
	if err != nil || got.Response != "discord.gg/abc" || got.Builtin {
		t.Fatalf("saved: %+v %v", got, err)
	}
	if err := s.SaveCommand(ctx, c, true); err == nil || err.Error() != "Diesen Befehl gibt es schon." {
		t.Fatalf("duplicate: %v", err)
	}
	c.Aliases = []string{"!Discord", "server", "discord"}
	c.UserCooldown, c.Reply = 30, "reply"
	if err := s.SaveCommand(ctx, c, false); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.Command(ctx, "dc"); len(got.Aliases) != 2 || got.Aliases[0] != "discord" || got.Reply != "reply" || got.UserCooldown != 30 {
		t.Fatalf("aliases: %+v", got)
	}
	taken := Command{Name: "server2", Kind: "info", Summary: "x", Response: "y", Level: "everyone", Aliases: []string{"discord"}}
	if err := s.SaveCommand(ctx, taken, true); err == nil || !strings.Contains(err.Error(), "gehört schon zu !dc") {
		t.Fatalf("alias conflict: %v", err)
	}
	bad := Command{Name: "a b", Kind: "info", Summary: "x", Response: "y", Level: "everyone"}
	if err := s.SaveCommand(ctx, bad, true); err == nil {
		t.Fatal("bad name accepted")
	}
	// a built-in command keeps its kind but takes a new text
	lurk, _ := s.Command(ctx, "lurk")
	lurk.Kind, lurk.Response = "info", "{user} ist im Fuchsbau."
	if err := s.SaveCommand(ctx, lurk, false); err != nil {
		t.Fatal(err)
	}
	lurk, _ = s.Command(ctx, "lurk")
	if lurk.Kind != "fun" || lurk.Response != "{user} ist im Fuchsbau." {
		t.Fatalf("builtin update: %+v", lurk)
	}
	if err := s.DeleteCommand(ctx, "lurk"); err != ErrNotFound {
		t.Fatalf("deleted a builtin: %v", err)
	}
	if err := s.SetCommandEnabled(ctx, "dc", false); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.Command(ctx, "dc"); got.Enabled || got.Group != "Links" {
		t.Fatalf("switched off: %+v", got)
	}
	if err := s.SaveProfiles(ctx, []Profile{{Login: "Anga", UserID: "9", Display: "Anga", Avatar: "https://static-cdn.jtvnw.net/x.png"}}); err != nil {
		t.Fatal(err)
	}
	if ps, _ := s.Profiles(ctx); ps["anga"].Avatar == "" {
		t.Fatalf("profiles: %+v", ps)
	}
	if err := s.DeleteCommand(ctx, "dc"); err != nil {
		t.Fatal(err)
	}
}
