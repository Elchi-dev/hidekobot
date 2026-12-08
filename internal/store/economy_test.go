package store

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestBookOnceAndAdd(t *testing.T) {
	s, ctx := mem(t), context.Background()
	a := Who{"1", "Anna", "Anna"}
	ok, bal, err := s.Book(ctx, Entry{Who: a, Amount: 100, Reason: "follow", Ref: "follow:1"})
	if !ok || bal != 100 || err != nil {
		t.Fatal(ok, bal, err)
	}
	if ok, bal, _ := s.Book(ctx, Entry{Who: a, Amount: 100, Reason: "follow", Ref: "follow:1"}); ok || bal != 100 {
		t.Fatalf("booked twice: %v %d", ok, bal)
	}
	for i := 0; i < 3; i++ {
		s.Book(ctx, Entry{Who: a, Amount: 8, Reason: "stream", Ref: "stream:s1:1", Add: true})
	}
	h, _ := s.History(ctx, "1", 10)
	if len(h) != 2 || h[0].Amount != 24 {
		t.Fatalf("history: %+v", h)
	}
	if _, _, err := s.Book(ctx, Entry{Who: a, Amount: -500, Reason: "store"}); !errors.Is(err, ErrNotEnough) {
		t.Fatalf("overdraft: %v", err)
	}
	if v, _ := s.ViewerByLogin(ctx, "@ANNA"); v.Tokens != 124 || v.Rank != 1 || v.Login != "anna" {
		t.Fatalf("viewer: %+v", v)
	}
}

func TestTransfer(t *testing.T) {
	s, ctx := mem(t), context.Background()
	a, b := Who{"1", "a", "A"}, Who{"2", "b", "B"}
	s.Book(ctx, Entry{Who: a, Amount: 100, Reason: "test"})
	if _, err := s.Transfer(ctx, a, b, 150, "give:m1"); !errors.Is(err, ErrNotEnough) {
		t.Fatalf("overdraft: %v", err)
	}
	if bal, err := s.Transfer(ctx, a, b, 60, "give:m2"); err != nil || bal != 40 {
		t.Fatal(bal, err)
	}
	if _, err := s.Transfer(ctx, a, b, 10, "give:m2"); err == nil {
		t.Fatal("the same give went through twice")
	}
	vb, _ := s.ViewerByID(ctx, "2")
	if vb.Tokens != 60 || s.GivenSince(ctx, "1", time.Now().Add(-time.Hour)) != 60 {
		t.Fatalf("after: %+v", vb)
	}
}

func TestStreaksAndFirst(t *testing.T) {
	s, ctx := mem(t), context.Background()
	a := Who{"1", "a", "A"}
	s.Chatted(ctx, a, Chat{}, time.Now())
	t0 := time.Now().Add(-72 * time.Hour)
	p1, _ := s.StartStream(ctx, "s1", t0)
	p2, _ := s.StartStream(ctx, "s2", t0.Add(24*time.Hour))
	p3, _ := s.StartStream(ctx, "s3", t0.Add(48*time.Hour))
	if p1 != "" || p2 != "s1" || p3 != "s2" {
		t.Fatalf("previous: %q %q %q", p1, p2, p3)
	}
	if n, fresh, _ := s.Present(ctx, "1", "s1", p1); n != 1 || !fresh {
		t.Fatal(n, fresh)
	}
	if n, fresh, _ := s.Present(ctx, "1", "s1", p1); n != 1 || fresh {
		t.Fatal("counted the same stream twice")
	}
	if n, _, _ := s.Present(ctx, "1", "s2", p2); n != 2 {
		t.Fatal(n)
	}
	s.StartStream(ctx, "s4", t0.Add(72*time.Hour))
	if n, _, _ := s.Present(ctx, "1", "s4", "s3"); n != 1 {
		t.Fatalf("missed s3 but streak is %d", n)
	}
	if !s.ClaimFirst(ctx, "s4", "1") || s.ClaimFirst(ctx, "s4", "2") {
		t.Fatal("first chatter")
	}
	v, _ := s.ViewerByID(ctx, "1")
	if v.BestStreak != 2 || v.Firsts != 1 || v.Messages != 1 {
		t.Fatalf("%+v", v)
	}
}

func TestExcludedStayOffTheBoard(t *testing.T) {
	s, ctx := mem(t), context.Background()
	s.Book(ctx, Entry{Who: Who{"9", "nightbot", "Nightbot"}, Amount: 999, Reason: "test"})
	s.Exclude(ctx, Who{"9", "nightbot", "Nightbot"}, true)
	s.Book(ctx, Entry{Who: Who{"1", "a", "A"}, Amount: 5, Reason: "test"})
	lb, _ := s.Leaderboard(ctx, 10)
	if len(lb) != 1 || lb[0].Login != "a" {
		t.Fatalf("%+v", lb)
	}
	if s.Grant(ctx, "1", "developer", "") != true || s.Grant(ctx, "1", "developer", "") {
		t.Fatal("grant twice")
	}
	if bs, _ := s.BadgesOf(ctx, "1"); len(bs) != 1 || bs[0].Name != "Developer" {
		t.Fatalf("%+v", bs)
	}
}

func TestImportSearchRoles(t *testing.T) {
	s, ctx := mem(t), context.Background()
	s.ImportWatch(ctx, []Imported{{Who{"1", "lotte_9", "Lotte_9"}, 10480}, {Who{"2", "lotteria", "Lotteria"}, 300}})
	v, _ := s.ViewerByID(ctx, "1")
	if v.ImportedMin != 10480 || v.Minutes() != 10480 {
		t.Fatalf("%+v", v)
	}
	bs, _ := s.BadgesOf(ctx, "1")
	ids := ""
	for _, b := range bs {
		ids += b.ID + " "
	}
	if ids != "early " {
		t.Fatalf("badges: %q", ids)
	}
	// _ is a literal underscore in the search, not a wildcard
	if vs, n, _ := s.Viewers(ctx, "lotte_", "", 10, 0); n != 1 || vs[0].ID != "1" {
		t.Fatalf("search: %d %+v", n, vs)
	}
	if vs, _, _ := s.Viewers(ctx, "", "watch", 10, 0); vs[0].ID != "1" {
		t.Fatal("sort by watch time")
	}
	if err := s.SetRole(ctx, "1", "admin"); err == nil {
		t.Fatal("unknown role accepted")
	}
	if err := s.SetRole(ctx, "9", "mod"); err != ErrNotFound {
		t.Fatalf("role for nobody: %v", err)
	}
	s.SetRole(ctx, "1", "ignore")
	// the reset for Kazu's channel keeps what came from before
	s.Book(ctx, Entry{Who: Who{"1", "lotte_9", "Lotte_9"}, Amount: 50, Reason: "test"})
	s.ResetEconomy(ctx)
	v, _ = s.ViewerByID(ctx, "1")
	bs, _ = s.BadgesOf(ctx, "1")
	if v.Tokens != 0 || v.ImportedMin != 10480 || v.Role != "ignore" || len(bs) != 1 {
		t.Fatalf("after reset: %+v %+v", v, bs)
	}
}

func TestStreamsFromBookings(t *testing.T) {
	s, ctx := mem(t), context.Background()
	a := Who{"1", "a", "A"}
	for _, ref := range []string{"hello:s1:1", "stream:s1:1", "stream:s2:1", "hello:test-2026-12-08:1"} {
		s.Book(ctx, Entry{Who: a, Amount: 1, Reason: "stream", Ref: ref})
	}
	if f := s.Facts(ctx, "1", time.Now()); f["streams"] != 3 {
		t.Fatalf("streams: %d", f["streams"])
	}
}

// A stream from before the watch table still shows in a viewer's list, with what it paid,
// so the list and the "Streams dabei" count agree.
func TestStreamsOfIncludesBookedStreams(t *testing.T) {
	s, ctx := mem(t), context.Background()
	a := Who{"1", "anna", "Anna"}
	s.StartStream(ctx, "old", time.Unix(1000, 0))
	s.Book(ctx, Entry{Who: a, Amount: 20, Reason: "hello", Ref: "hello:old:1"})
	s.Book(ctx, Entry{Who: a, Amount: 50, Reason: "first", Ref: "first:old"})
	s.Book(ctx, Entry{Who: a, Amount: 190, Reason: "stream", Ref: "stream:test-2026-12-08:1"})
	s.Book(ctx, Entry{Who: a, Amount: 30, Reason: "give_in", Ref: "give:x"})
	s.StartStream(ctx, "new", time.Unix(2000, 0))
	s.WatchedStream(ctx, "new", "1", 15)
	got := s.StreamsOf(ctx, "1", 10)
	if len(got) != 3 || got[0].ID != "new" || got[0].Minutes != 15 || got[1].ID != "old" || got[1].Tokens != 70 || got[2].ID != "test-2026-12-08" || got[2].Tokens != 190 {
		t.Fatalf("%+v", got)
	}
	if f := s.Facts(ctx, "1", time.Now()); f["streams"] != int64(len(got)) || f["received_tokens"] != 30 || f["received"] != 1 {
		t.Fatalf("facts %v", f)
	}
}
