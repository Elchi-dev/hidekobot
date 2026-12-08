package store

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"
)

// ErrNotEnough means a debit would take a balance below zero.
var ErrNotEnough = errors.New("not enough tokens")

// Viewer is everything the bot and the profile page know about one chatter.
type Viewer struct {
	ID          string `json:"id"`
	Login       string `json:"login"`
	Display     string `json:"name"`
	Avatar      string `json:"avatar"`
	Tokens      int64  `json:"tokens"`
	WatchMin    int64  `json:"watchMin"`
	ImportedMin int64  `json:"importedMin"`
	Messages    int64  `json:"messages"`
	FirstSeen   int64  `json:"firstSeen"`
	LastSeen    int64  `json:"lastSeen"`
	LastChat    int64  `json:"-"`
	Streak      int    `json:"streak"`
	BestStreak  int    `json:"bestStreak"`
	LastStream  string `json:"-"`
	Firsts      int    `json:"firsts"`
	Roles       string `json:"-"`
	Excluded    bool   `json:"-"`
	Hidden      bool   `json:"-"`
	Rank        int    `json:"rank"`
}

// Minutes is all the watch time, counted here and imported from the bot before.
func (v Viewer) Minutes() int64 { return v.WatchMin + v.ImportedMin }

const viewerCols = `user_id, login, display, avatar, tokens, watch_min, imported_min, messages, first_seen, last_seen, last_chat, streak, best_streak, last_stream, firsts, roles, excluded, hidden`

func scanViewer(row interface{ Scan(...any) error }) (Viewer, error) {
	var v Viewer
	err := row.Scan(&v.ID, &v.Login, &v.Display, &v.Avatar, &v.Tokens, &v.WatchMin, &v.ImportedMin, &v.Messages, &v.FirstSeen, &v.LastSeen, &v.LastChat, &v.Streak, &v.BestStreak, &v.LastStream, &v.Firsts, &v.Roles, &v.Excluded, &v.Hidden)
	if errors.Is(err, sql.ErrNoRows) {
		return v, ErrNotFound
	}
	return v, err
}

func (s *Store) rank(ctx context.Context, v *Viewer) {
	if v.Tokens > 0 && !v.Hidden && !v.Excluded {
		s.db.QueryRowContext(ctx, `SELECT count(*) + 1 FROM viewers WHERE hidden = 0 AND excluded = 0 AND tokens > ?`, v.Tokens).Scan(&v.Rank)
	}
}

// ViewerByID returns a viewer with their place in the leaderboard.
func (s *Store) ViewerByID(ctx context.Context, id string) (Viewer, error) {
	v, err := scanViewer(s.db.QueryRowContext(ctx, `SELECT `+viewerCols+` FROM viewers WHERE user_id = ?`, id))
	if err == nil {
		s.rank(ctx, &v)
	}
	return v, err
}

// ViewerByLogin finds a viewer by their current Twitch login (case does not matter).
func (s *Store) ViewerByLogin(ctx context.Context, login string) (Viewer, error) {
	v, err := scanViewer(s.db.QueryRowContext(ctx, `SELECT `+viewerCols+` FROM viewers WHERE login = ? ORDER BY last_seen DESC LIMIT 1`, strings.ToLower(strings.TrimPrefix(login, "@"))))
	if err == nil {
		s.rank(ctx, &v)
	}
	return v, err
}

// Who names a viewer for a booking; it creates the row if the viewer is new.
type Who struct{ ID, Login, Display string }

// Entry is one booking. With a Ref the booking happens once; Add makes a second booking
// with the same Ref add to the first instead (one line per stream on the profile).
type Entry struct {
	Who    Who
	Amount int64
	Reason string
	Ref    string
	Note   string
	Add    bool
}

// Book applies an entry. It reports false when the Ref was booked before (and Add is not set).
// A debit that would go below zero fails with ErrNotEnough.
func (s *Store) Book(ctx context.Context, e Entry) (bool, int64, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return false, 0, err
	}
	defer tx.Rollback()
	ok, bal, err := book(ctx, tx, e, time.Now().Unix())
	if err != nil || !ok {
		return ok, bal, err
	}
	return true, bal, tx.Commit()
}

func book(ctx context.Context, tx *sql.Tx, e Entry, now int64) (bool, int64, error) {
	if err := ensureViewer(ctx, tx, e.Who, now); err != nil {
		return false, 0, err
	}
	var bal int64
	if err := tx.QueryRowContext(ctx, `SELECT tokens FROM viewers WHERE user_id = ?`, e.Who.ID).Scan(&bal); err != nil {
		return false, 0, err
	}
	if bal+e.Amount < 0 {
		return false, bal, ErrNotEnough
	}
	var ref any
	if e.Ref != "" {
		ref = e.Ref
	}
	q := `INSERT INTO ledger (user_id, amount, reason, ref, note, at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?) ON CONFLICT (ref) DO NOTHING`
	if e.Add {
		q = `INSERT INTO ledger (user_id, amount, reason, ref, note, at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT (ref) DO UPDATE SET amount = amount + excluded.amount, updated_at = excluded.updated_at`
	}
	res, err := tx.ExecContext(ctx, q, e.Who.ID, e.Amount, e.Reason, ref, e.Note, now, now)
	if err != nil {
		return false, bal, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return false, bal, nil
	}
	if err := tx.QueryRowContext(ctx, `UPDATE viewers SET tokens = tokens + ?, updated_at = ? WHERE user_id = ? RETURNING tokens`, e.Amount, now, e.Who.ID).Scan(&bal); err != nil {
		return false, bal, err
	}
	return true, bal, nil
}

func ensureViewer(ctx context.Context, tx *sql.Tx, w Who, now int64) error {
	if w.ID == "" {
		return errors.New("store: booking without a user id")
	}
	login, display := strings.ToLower(w.Login), w.Display
	if display == "" {
		display = w.Login
	}
	_, err := tx.ExecContext(ctx, `INSERT INTO viewers (user_id, login, display, updated_at, first_seen) VALUES (?, ?, ?, ?, ?)
		ON CONFLICT (user_id) DO UPDATE SET
			login = CASE WHEN excluded.login = '' THEN viewers.login ELSE excluded.login END,
			display = CASE WHEN excluded.display = '' THEN viewers.display ELSE excluded.display END`,
		w.ID, login, display, now, now)
	return err
}

// Transfer moves tokens between two viewers in one step (for !give).
func (s *Store) Transfer(ctx context.Context, from, to Who, amount int64, ref string) (int64, error) {
	if amount <= 0 {
		return 0, errors.New("store: transfer must be positive")
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	now := time.Now().Unix()
	ok, bal, err := book(ctx, tx, Entry{Who: from, Amount: -amount, Reason: "give_out", Ref: ref + ":out", Note: "An " + to.Display}, now)
	if err != nil {
		return bal, err
	}
	if !ok {
		return bal, errors.New("store: transfer booked twice")
	}
	if _, _, err := book(ctx, tx, Entry{Who: to, Amount: amount, Reason: "give_in", Ref: ref + ":in", Note: "Von " + from.Display}, now); err != nil {
		return bal, err
	}
	return bal, tx.Commit()
}

// GivenSince sums what a viewer gave away since a time.
func (s *Store) GivenSince(ctx context.Context, id string, since time.Time) int64 {
	var n sql.NullInt64
	s.db.QueryRowContext(ctx, `SELECT -sum(amount) FROM ledger WHERE user_id = ? AND reason = 'give_out' AND at >= ?`, id, since.Unix()).Scan(&n)
	return n.Int64
}

// Chatted records a chat message: names, roles, counts. It returns the viewer as they were before.
func (s *Store) Chatted(ctx context.Context, w Who, roles string, at time.Time) (Viewer, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Viewer{}, err
	}
	defer tx.Rollback()
	now := at.Unix()
	if err := ensureViewer(ctx, tx, w, now); err != nil {
		return Viewer{}, err
	}
	before, err := scanViewer(tx.QueryRowContext(ctx, `SELECT `+viewerCols+` FROM viewers WHERE user_id = ?`, w.ID))
	if err != nil {
		return before, err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE viewers SET messages = messages + 1, last_chat = ?, last_seen = ?, roles = ?,
		first_seen = CASE WHEN first_seen = 0 THEN ? ELSE first_seen END WHERE user_id = ?`, now, now, roles, now, w.ID); err != nil {
		return before, err
	}
	return before, tx.Commit()
}

// Watched adds watch time for everyone in the chat right now.
func (s *Store) Watched(ctx context.Context, ws []Who, minutes int64, at time.Time) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	now := at.Unix()
	for _, w := range ws {
		if err := ensureViewer(ctx, tx, w, now); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE viewers SET watch_min = watch_min + ?, last_seen = ?,
			first_seen = CASE WHEN first_seen = 0 THEN ? ELSE first_seen END WHERE user_id = ?`, minutes, now, now, w.ID); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// Present marks a viewer as part of a stream and counts their streak: one more if they
// were there last stream, otherwise it starts again at one. fresh is false when this
// stream was already counted.
func (s *Store) Present(ctx context.Context, id, stream, previous string) (streak int, fresh bool, err error) {
	var last string
	if err := s.db.QueryRowContext(ctx, `SELECT last_stream, streak FROM viewers WHERE user_id = ?`, id).Scan(&last, &streak); err != nil {
		return 0, false, err
	}
	if last == stream {
		return streak, false, nil
	}
	if previous != "" && last == previous {
		streak++
	} else {
		streak = 1
	}
	_, err = s.db.ExecContext(ctx, `UPDATE viewers SET last_stream = ?, streak = ?, best_streak = max(best_streak, ?) WHERE user_id = ?`, stream, streak, streak, id)
	return streak, true, err
}

// StartStream records a stream (once) and returns the stream before it.
func (s *Store) StartStream(ctx context.Context, id string, at time.Time) (previous string, err error) {
	if _, err := s.db.ExecContext(ctx, `INSERT INTO streams (id, started_at) VALUES (?, ?) ON CONFLICT (id) DO NOTHING`, id, at.Unix()); err != nil {
		return "", err
	}
	s.db.QueryRowContext(ctx, `SELECT id FROM streams WHERE started_at < (SELECT started_at FROM streams WHERE id = ?) ORDER BY started_at DESC LIMIT 1`, id).Scan(&previous)
	return previous, nil
}

func (s *Store) EndStream(ctx context.Context, id string, at time.Time) error {
	_, err := s.db.ExecContext(ctx, `UPDATE streams SET ended_at = ? WHERE id = ? AND ended_at = 0`, at.Unix(), id)
	return err
}

// ClaimFirst makes a viewer the first chatter of a stream, if nobody was yet.
func (s *Store) ClaimFirst(ctx context.Context, stream, id string) bool {
	res, err := s.db.ExecContext(ctx, `UPDATE streams SET first_chatter = ? WHERE id = ? AND first_chatter = ''`, id, stream)
	if err != nil {
		return false
	}
	if n, _ := res.RowsAffected(); n == 1 {
		s.db.ExecContext(ctx, `UPDATE viewers SET firsts = firsts + 1 WHERE user_id = ?`, id)
		return true
	}
	return false
}

// Exclude keeps a viewer out of earning and the leaderboard (bots, the broadcaster).
func (s *Store) Exclude(ctx context.Context, w Who, on bool) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := ensureViewer(ctx, tx, w, time.Now().Unix()); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE viewers SET excluded = ? WHERE user_id = ?`, on, w.ID); err != nil {
		return err
	}
	return tx.Commit()
}

// SetAvatars stores profile pictures by user id.
func (s *Store) SetAvatars(ctx context.Context, avatars map[string]string) error {
	for id, a := range avatars {
		if _, err := s.db.ExecContext(ctx, `UPDATE viewers SET avatar = ? WHERE user_id = ?`, a, id); err != nil {
			return err
		}
	}
	return nil
}

// WithoutAvatar lists viewers whose picture is not known yet.
func (s *Store) WithoutAvatar(ctx context.Context, n int) ([]string, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT login FROM viewers WHERE avatar = '' AND excluded = 0 ORDER BY last_seen DESC LIMIT ?`, n)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var l string
		rows.Scan(&l)
		out = append(out, l)
	}
	return out, rows.Err()
}

// Booking is one line of a viewer's history.
type Booking struct {
	Amount int64     `json:"amount"`
	Reason string    `json:"reason"`
	Note   string    `json:"note"`
	At     time.Time `json:"at"`
}

// History returns a viewer's latest bookings, newest first.
func (s *Store) History(ctx context.Context, id string, n int) ([]Booking, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT amount, reason, note, updated_at FROM ledger WHERE user_id = ? ORDER BY updated_at DESC, id DESC LIMIT ?`, id, n)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Booking{}
	for rows.Next() {
		var b Booking
		var at int64
		if err := rows.Scan(&b.Amount, &b.Reason, &b.Note, &at); err != nil {
			return nil, err
		}
		b.At = time.Unix(at, 0)
		out = append(out, b)
	}
	return out, rows.Err()
}

// Badge is a mark on a profile.
type Badge struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	About string `json:"about"`
	Icon  string `json:"icon"`
	Tone  string `json:"tone"`
	Kind  string `json:"kind"`
	At    int64  `json:"at,omitempty"`
}

// Grant gives a badge; it reports whether the viewer did not have it yet.
func (s *Store) Grant(ctx context.Context, id, badge, by string) bool {
	res, err := s.db.ExecContext(ctx, `INSERT INTO viewer_badges (user_id, badge_id, at, by) VALUES (?, ?, ?, ?) ON CONFLICT DO NOTHING`, id, badge, time.Now().Unix(), by)
	if err != nil {
		return false
	}
	n, _ := res.RowsAffected()
	return n == 1
}

func (s *Store) Revoke(ctx context.Context, id, badge string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM viewer_badges WHERE user_id = ? AND badge_id = ?`, id, badge)
	return err
}

// BadgesOf returns a viewer's badges in display order.
func (s *Store) BadgesOf(ctx context.Context, id string) ([]Badge, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT b.id, b.name, b.about, b.icon, b.tone, b.kind, vb.at FROM viewer_badges vb JOIN badges b ON b.id = vb.badge_id
		WHERE vb.user_id = ? ORDER BY b.sort, vb.at`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Badge{}
	for rows.Next() {
		var b Badge
		if err := rows.Scan(&b.ID, &b.Name, &b.About, &b.Icon, &b.Tone, &b.Kind, &b.At); err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

// ResetEconomy clears tokens, watch time, history and earned badges. Used once, when the
// bot leaves test mode, so test chatter does not count in Kazu's channel.
func (s *Store) ResetEconomy(ctx context.Context) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, q := range []string{
		`DELETE FROM ledger`,
		`DELETE FROM streams`,
		`DELETE FROM viewer_badges WHERE badge_id IN (SELECT id FROM badges WHERE kind = 'auto')`,
		`UPDATE viewers SET tokens = 0, watch_min = 0, messages = 0, streak = 0, best_streak = 0, last_stream = '', firsts = 0, first_seen = 0, last_seen = 0, last_chat = 0`,
	} {
		if _, err := tx.ExecContext(ctx, q); err != nil {
			return err
		}
	}
	return tx.Commit()
}
