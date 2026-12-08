package store

import (
	"context"
	"database/sql"
	"strings"
	"time"
)

// Incr adds to one of a viewer's counters and returns the new value.
func (s *Store) Incr(ctx context.Context, id, key string, n int64) int64 {
	var v int64
	s.db.QueryRowContext(ctx, `INSERT INTO viewer_stats (user_id, key, value) VALUES (?, ?, ?)
		ON CONFLICT (user_id, key) DO UPDATE SET value = value + excluded.value RETURNING value`, id, key, n).Scan(&v)
	return v
}

// Raise sets a counter to v if that is higher than what it was.
func (s *Store) Raise(ctx context.Context, id, key string, v int64) {
	s.db.ExecContext(ctx, `INSERT INTO viewer_stats (user_id, key, value) VALUES (?, ?, ?)
		ON CONFLICT (user_id, key) DO UPDATE SET value = max(value, excluded.value)`, id, key, v)
}

// Stats returns a viewer's counters.
func (s *Store) Stats(ctx context.Context, id string) map[string]int64 {
	out := map[string]int64{}
	rows, err := s.db.QueryContext(ctx, `SELECT key, value FROM viewer_stats WHERE user_id = ?`, id)
	if err != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var k string
		var v int64
		rows.Scan(&k, &v)
		out[k] = v
	}
	return out
}

// WatchedStream adds minutes to how long someone watched one stream and returns the total.
func (s *Store) WatchedStream(ctx context.Context, stream, id string, minutes int64) int64 {
	var total int64
	s.db.QueryRowContext(ctx, `INSERT INTO stream_watch (stream_id, user_id, minutes) VALUES (?, ?, ?)
		ON CONFLICT (stream_id, user_id) DO UPDATE SET minutes = minutes + excluded.minutes RETURNING minutes`, stream, id, minutes).Scan(&total)
	return total
}

// StreamRow is one stream as one viewer saw it.
type StreamRow struct {
	ID      string
	Started time.Time
	Minutes int64
	Tokens  int64
}

// streamIDs is every stream a viewer was part of: the watch table only knows streams since
// the achievements, the ledger knows every stream someone earned in. ?1 is the viewer.
const streamIDs = `WITH ids(sid) AS (
	SELECT stream_id FROM stream_watch WHERE user_id = ?1
	UNION SELECT substr(ref, instr(ref, ':') + 1, instr(substr(ref, instr(ref, ':') + 1), ':') - 1)
		FROM ledger WHERE user_id = ?1 AND (ref LIKE 'stream:%' OR ref LIKE 'hello:%' OR ref LIKE 'streak:%')
	UNION SELECT substr(ref, 7) FROM ledger WHERE user_id = ?1 AND ref LIKE 'first:%') `

// StreamsOf lists the streams a viewer watched, newest first, with minutes and Tokens.
func (s *Store) StreamsOf(ctx context.Context, id string, n int) []StreamRow {
	rows, err := s.db.QueryContext(ctx, streamIDs+`
		SELECT ids.sid, coalesce(st.started_at, 0), coalesce(w.minutes, 0),
			coalesce((SELECT sum(amount) FROM ledger l WHERE l.user_id = ?1 AND (
				l.ref IN ('stream:' || ids.sid || ':' || ?1, 'hello:' || ids.sid || ':' || ?1, 'streak:' || ids.sid || ':' || ?1)
				OR l.ref = 'first:' || ids.sid)), 0)
		FROM ids LEFT JOIN streams st ON st.id = ids.sid LEFT JOIN stream_watch w ON w.stream_id = ids.sid AND w.user_id = ?1
		WHERE ids.sid != '' ORDER BY coalesce(st.started_at, 0) DESC, ids.sid DESC LIMIT ?2`, id, n)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var out []StreamRow
	for rows.Next() {
		var r StreamRow
		var at int64
		rows.Scan(&r.ID, &at, &r.Minutes, &r.Tokens)
		r.Started = time.Unix(at, 0)
		out = append(out, r)
	}
	return out
}

// UsedCommand remembers that a viewer used a command at least once and returns their list.
func (s *Store) UsedCommand(ctx context.Context, id, name string) map[string]bool {
	s.db.ExecContext(ctx, `INSERT INTO used_commands (user_id, name) VALUES (?, ?) ON CONFLICT DO NOTHING`, id, name)
	out := map[string]bool{}
	rows, err := s.db.QueryContext(ctx, `SELECT name FROM used_commands WHERE user_id = ?`, id)
	if err != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var n string
		rows.Scan(&n)
		out[n] = true
	}
	return out
}

// Unlock records an achievement; it reports whether it is new.
func (s *Store) Unlock(ctx context.Context, id, ach string, at time.Time) bool {
	res, err := s.db.ExecContext(ctx, `INSERT INTO unlocks (user_id, ach_id, at) VALUES (?, ?, ?) ON CONFLICT DO NOTHING`, id, ach, at.Unix())
	if err != nil {
		return false
	}
	n, _ := res.RowsAffected()
	return n == 1
}

// Unlocks returns a viewer's achievements and when they got them.
func (s *Store) Unlocks(ctx context.Context, id string) map[string]time.Time {
	out := map[string]time.Time{}
	rows, err := s.db.QueryContext(ctx, `SELECT ach_id, at FROM unlocks WHERE user_id = ?`, id)
	if err != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var a string
		var at int64
		rows.Scan(&a, &at)
		out[a] = time.Unix(at, 0)
	}
	return out
}

// UnlockCounts says how many viewers have each achievement, and how many viewers count
// at all (everyone who chatted or watched and is not a bot).
func (s *Store) UnlockCounts(ctx context.Context) (map[string]int, int) {
	out := map[string]int{}
	var total int
	s.db.QueryRowContext(ctx, `SELECT count(*) FROM viewers WHERE excluded = 0 AND (messages > 0 OR watch_min > 0 OR imported_min > 0)`).Scan(&total)
	rows, err := s.db.QueryContext(ctx, `SELECT u.ach_id, count(*) FROM unlocks u JOIN viewers v ON v.user_id = u.user_id AND v.excluded = 0 GROUP BY u.ach_id`)
	if err != nil {
		return out, total
	}
	defer rows.Close()
	for rows.Next() {
		var a string
		var n int
		rows.Scan(&a, &n)
		out[a] = n
	}
	return out, total
}

// Facts are the numbers the achievements look at, for one viewer.
func (s *Store) Facts(ctx context.Context, id string, now time.Time) map[string]int64 {
	f := s.Stats(ctx, id)
	v, err := s.ViewerByID(ctx, id)
	if err != nil {
		return f
	}
	f["messages"] = v.Messages
	f["watch_hours"] = v.Minutes() / 60
	f["best_streak"] = int64(v.BestStreak)
	f["firsts"] = int64(v.Firsts)
	f["balance"] = v.Tokens
	if v.FollowedAt > 0 {
		f["followed"] = 1
		f["follow_days"] = int64(now.Sub(time.Unix(v.FollowedAt, 0)).Hours() / 24)
	}
	var earned, given, gives, received, got sql.NullInt64
	s.db.QueryRowContext(ctx, `SELECT
		sum(CASE WHEN amount > 0 AND reason NOT IN ('give_in', 'correction') THEN amount END),
		-sum(CASE WHEN reason = 'give_out' THEN amount END),
		sum(CASE WHEN reason = 'give_out' THEN 1 END),
		sum(CASE WHEN reason = 'give_in' THEN 1 END),
		sum(CASE WHEN reason = 'give_in' THEN amount END)
		FROM ledger WHERE user_id = ?`, id).Scan(&earned, &given, &gives, &received, &got)
	f["earned"], f["given"], f["gives"], f["received"] = earned.Int64, given.Int64, gives.Int64, received.Int64
	f["received_tokens"] = got.Int64 // for the own page; achievements count gifts, not Tokens
	var unlocked int64
	s.db.QueryRowContext(ctx, `SELECT count(*) FROM unlocks WHERE user_id = ?`, id).Scan(&unlocked)
	f["unlocked"] = unlocked
	// streams from before the counter, the same set the stream list shows
	var booked int64
	s.db.QueryRowContext(ctx, streamIDs+`SELECT count(*) FROM ids WHERE sid != ''`, id).Scan(&booked)
	f["streams"] = max(f["streams"], booked)
	return f
}

// SetShowcase stores the achievements a viewer shows first on their profile.
func (s *Store) SetShowcase(ctx context.Context, id string, achs []string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE viewers SET showcase = ? WHERE user_id = ?`, strings.Join(achs, ","), id)
	return err
}

// ViewerIDs lists everyone who counts for achievements, for the backfill after an update.
func (s *Store) ViewerIDs(ctx context.Context) []string {
	rows, err := s.db.QueryContext(ctx, `SELECT user_id FROM viewers WHERE excluded = 0`)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var id string
		rows.Scan(&id)
		out = append(out, id)
	}
	return out
}

// FirstChatter returns who was first in a stream.
func (s *Store) FirstChatter(ctx context.Context, stream string) string {
	var id string
	s.db.QueryRowContext(ctx, `SELECT first_chatter FROM streams WHERE id = ?`, stream).Scan(&id)
	return id
}

// StillThere lists viewers last seen in a stream since a time (for staying until the end).
func (s *Store) StillThere(ctx context.Context, stream string, since time.Time) []string {
	rows, err := s.db.QueryContext(ctx, `SELECT user_id FROM viewers WHERE last_stream = ? AND last_seen >= ? AND excluded = 0`, stream, since.Unix())
	if err != nil {
		return nil
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var id string
		rows.Scan(&id)
		out = append(out, id)
	}
	return out
}

// SetStat sets a counter.
func (s *Store) SetStat(ctx context.Context, id, key string, v int64) {
	s.db.ExecContext(ctx, `INSERT INTO viewer_stats (user_id, key, value) VALUES (?, ?, ?)
		ON CONFLICT (user_id, key) DO UPDATE SET value = excluded.value`, id, key, v)
}

// Touch makes sure a viewer has a row (someone who raided, say, before they ever chatted).
func (s *Store) Touch(ctx context.Context, w Who) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := ensureViewer(ctx, tx, w, time.Now().Unix()); err != nil {
		return err
	}
	return tx.Commit()
}
