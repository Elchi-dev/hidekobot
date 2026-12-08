// Package store keeps HidekoBot's data in one SQLite file.
package store

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"embed"
	"errors"
	"fmt"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	_ "modernc.org/sqlite"
)

//go:embed migrations/*.sql
var migrations embed.FS

type Store struct{ db *sql.DB }

var ErrNotFound = errors.New("not found")

// Open opens (and creates) the database in dir and applies pending migrations.
func Open(ctx context.Context, dir string) (*Store, error) {
	dsn := "file:" + filepath.Join(dir, "hidekobot.db") + "?_pragma=foreign_keys(1)&_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)&_pragma=synchronous(NORMAL)"
	return open(ctx, dsn)
}

// OpenMemory opens a private in-memory database, for tests.
func OpenMemory(ctx context.Context) (*Store, error) {
	return open(ctx, "file::memory:?_pragma=foreign_keys(1)")
}

func open(ctx context.Context, dsn string) (*Store, error) {
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1) // one writer; SQLite serialises anyway and this keeps memory databases whole
	s := &Store{db: db}
	if err := s.migrate(ctx); err != nil {
		db.Close()
		return nil, err
	}
	return s, nil
}

func (s *Store) Close() error { return s.db.Close() }

func (s *Store) Ping(ctx context.Context) error { return s.db.PingContext(ctx) }

func (s *Store) migrate(ctx context.Context) error {
	if _, err := s.db.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS schema_migrations (version INTEGER PRIMARY KEY, applied_at INTEGER NOT NULL)`); err != nil {
		return err
	}
	entries, err := migrations.ReadDir("migrations")
	if err != nil {
		return err
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].Name() < entries[j].Name() })
	for _, e := range entries {
		v, err := strconv.Atoi(strings.SplitN(e.Name(), "_", 2)[0])
		if err != nil {
			return fmt.Errorf("migration %s: name must start with a number", e.Name())
		}
		var n int
		if err := s.db.QueryRowContext(ctx, `SELECT count(*) FROM schema_migrations WHERE version = ?`, v).Scan(&n); err != nil {
			return err
		}
		if n > 0 {
			continue
		}
		body, err := migrations.ReadFile("migrations/" + e.Name())
		if err != nil {
			return err
		}
		tx, err := s.db.BeginTx(ctx, nil)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, string(body)); err != nil {
			tx.Rollback()
			return fmt.Errorf("migration %s: %w", e.Name(), err)
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO schema_migrations (version, applied_at) VALUES (?, ?)`, v, time.Now().Unix()); err != nil {
			tx.Rollback()
			return err
		}
		if err := tx.Commit(); err != nil {
			return err
		}
	}
	return nil
}

/* ---------- users and sessions ---------- */

type User struct {
	ID, Login, Display, Avatar string
}

func (s *Store) UpsertUser(ctx context.Context, u User) error {
	now := time.Now().Unix()
	_, err := s.db.ExecContext(ctx, `INSERT INTO users (id, login, display, avatar, created_at, seen_at) VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT (id) DO UPDATE SET login = excluded.login, display = excluded.display, avatar = excluded.avatar, seen_at = excluded.seen_at`,
		u.ID, strings.ToLower(u.Login), u.Display, u.Avatar, now, now)
	return err
}

func (s *Store) User(ctx context.Context, id string) (User, error) {
	var u User
	err := s.db.QueryRowContext(ctx, `SELECT id, login, display, avatar FROM users WHERE id = ?`, id).Scan(&u.ID, &u.Login, &u.Display, &u.Avatar)
	if errors.Is(err, sql.ErrNoRows) {
		return u, ErrNotFound
	}
	return u, err
}

func digest(token string) []byte { h := sha256.Sum256([]byte(token)); return h[:] }

// CreateSession stores a session for token (the cookie value) valid for ttl.
func (s *Store) CreateSession(ctx context.Context, token, userID, agent string, ttl time.Duration) error {
	now := time.Now()
	if len(agent) > 200 {
		agent = agent[:200]
	}
	_, err := s.db.ExecContext(ctx, `INSERT INTO sessions (hash, user_id, created_at, expires_at, agent) VALUES (?, ?, ?, ?, ?)`,
		digest(token), userID, now.Unix(), now.Add(ttl).Unix(), agent)
	return err
}

// Session returns the user of a live session and slides its expiry forward when it is older than a day.
func (s *Store) Session(ctx context.Context, token string, ttl time.Duration) (User, error) {
	var u User
	var exp int64
	err := s.db.QueryRowContext(ctx, `SELECT u.id, u.login, u.display, u.avatar, s.expires_at FROM sessions s JOIN users u ON u.id = s.user_id WHERE s.hash = ?`, digest(token)).
		Scan(&u.ID, &u.Login, &u.Display, &u.Avatar, &exp)
	if errors.Is(err, sql.ErrNoRows) {
		return u, ErrNotFound
	}
	if err != nil {
		return u, err
	}
	now := time.Now()
	if exp <= now.Unix() {
		s.DeleteSession(ctx, token)
		return User{}, ErrNotFound
	}
	if want := now.Add(ttl).Unix(); want-exp > 86400 {
		s.db.ExecContext(ctx, `UPDATE sessions SET expires_at = ? WHERE hash = ?`, want, digest(token))
	}
	return u, nil
}

func (s *Store) DeleteSession(ctx context.Context, token string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM sessions WHERE hash = ?`, digest(token))
	return err
}

func (s *Store) DeleteUserSessions(ctx context.Context, userID string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM sessions WHERE user_id = ?`, userID)
	return err
}

func (s *Store) PurgeSessions(ctx context.Context) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM sessions WHERE expires_at <= ?`, time.Now().Unix())
	return err
}

/* ---------- access ---------- */

// BindOwner records the user id for a configured owner login on first sign-in.
// It reports whether userID is that owner (bound now or before).
func (s *Store) BindOwner(ctx context.Context, login, userID string) (bool, error) {
	login = strings.ToLower(login)
	if _, err := s.db.ExecContext(ctx, `INSERT INTO owners (login, user_id) VALUES (?, ?) ON CONFLICT (login) DO UPDATE SET user_id = coalesce(owners.user_id, excluded.user_id)`, login, userID); err != nil {
		return false, err
	}
	var bound string
	if err := s.db.QueryRowContext(ctx, `SELECT user_id FROM owners WHERE login = ?`, login).Scan(&bound); err != nil {
		return false, err
	}
	return bound == userID, nil
}

// IsOwnerID reports whether userID is bound to an owner login that is still configured.
func (s *Store) IsOwnerID(ctx context.Context, userID string, configured []string) (bool, error) {
	if len(configured) == 0 {
		return false, nil
	}
	q := `SELECT count(*) FROM owners WHERE user_id = ? AND login IN (?` + strings.Repeat(",?", len(configured)-1) + `)`
	args := []any{userID}
	for _, c := range configured {
		args = append(args, c)
	}
	var n int
	err := s.db.QueryRowContext(ctx, q, args...).Scan(&n)
	return n > 0, err
}

type Owner struct{ Login, UserID string }

func (s *Store) Owners(ctx context.Context) ([]Owner, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT login, coalesce(user_id, '') FROM owners ORDER BY login`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Owner
	for rows.Next() {
		var o Owner
		if err := rows.Scan(&o.Login, &o.UserID); err != nil {
			return nil, err
		}
		out = append(out, o)
	}
	return out, rows.Err()
}

type Moderator struct{ UserID, Login, Display string }

func (s *Store) IsModerator(ctx context.Context, userID string) (bool, error) {
	var n int
	err := s.db.QueryRowContext(ctx, `SELECT count(*) FROM moderators WHERE user_id = ?`, userID).Scan(&n)
	return n > 0, err
}

// ReplaceModerators sets the moderator list and returns the user ids that lost the role.
func (s *Store) ReplaceModerators(ctx context.Context, mods []Moderator) ([]string, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	keep := map[string]bool{}
	for _, m := range mods {
		keep[m.UserID] = true
	}
	rows, err := tx.QueryContext(ctx, `SELECT user_id FROM moderators`)
	if err != nil {
		return nil, err
	}
	var gone []string
	for rows.Next() {
		var id string
		rows.Scan(&id)
		if !keep[id] {
			gone = append(gone, id)
		}
	}
	rows.Close()
	if _, err := tx.ExecContext(ctx, `DELETE FROM moderators`); err != nil {
		return nil, err
	}
	now := time.Now().Unix()
	for _, m := range mods {
		if _, err := tx.ExecContext(ctx, `INSERT INTO moderators (user_id, login, display, synced_at) VALUES (?, ?, ?, ?)`, m.UserID, strings.ToLower(m.Login), m.Display, now); err != nil {
			return nil, err
		}
	}
	return gone, tx.Commit()
}

func (s *Store) Moderators(ctx context.Context) ([]Moderator, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT user_id, login, display FROM moderators ORDER BY lower(display)`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Moderator
	for rows.Next() {
		var m Moderator
		if err := rows.Scan(&m.UserID, &m.Login, &m.Display); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

/* ---------- Twitch tokens (sealed by the caller) ---------- */

type Token struct {
	Kind, UserID, Login, Scopes string
	Access, Refresh             []byte
	ExpiresAt, UpdatedAt        time.Time
}

func (s *Store) SaveToken(ctx context.Context, t Token) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO twitch_tokens (kind, user_id, login, scopes, access, refresh, expires_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (kind) DO UPDATE SET user_id = excluded.user_id, login = excluded.login, scopes = excluded.scopes, access = excluded.access, refresh = excluded.refresh, expires_at = excluded.expires_at, updated_at = excluded.updated_at`,
		t.Kind, t.UserID, strings.ToLower(t.Login), t.Scopes, t.Access, t.Refresh, t.ExpiresAt.Unix(), time.Now().Unix())
	return err
}

func (s *Store) Token(ctx context.Context, kind string) (Token, error) {
	var t Token
	var exp, upd int64
	err := s.db.QueryRowContext(ctx, `SELECT kind, user_id, login, scopes, access, refresh, expires_at, updated_at FROM twitch_tokens WHERE kind = ?`, kind).
		Scan(&t.Kind, &t.UserID, &t.Login, &t.Scopes, &t.Access, &t.Refresh, &exp, &upd)
	if errors.Is(err, sql.ErrNoRows) {
		return t, ErrNotFound
	}
	t.ExpiresAt, t.UpdatedAt = time.Unix(exp, 0), time.Unix(upd, 0)
	return t, err
}

func (s *Store) DeleteToken(ctx context.Context, kind string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM twitch_tokens WHERE kind = ?`, kind)
	return err
}

/* ---------- public data ---------- */

type Command struct {
	Name         string   `json:"name"`
	Kind         string   `json:"kind"`
	Group        string   `json:"group"`
	Summary      string   `json:"summary"`
	Response     string   `json:"response"`
	Example      string   `json:"-"`
	Level        string   `json:"level"`
	Cooldown     int      `json:"cooldown"`
	UserCooldown int      `json:"userCooldown"`
	Aliases      []string `json:"aliases"`
	Reply        string   `json:"reply"`
	Hidden       bool     `json:"hidden"`
	Builtin      bool     `json:"builtin"`
	Enabled      bool     `json:"enabled"`
}

const commandCols = `name, kind, grp, summary, response, example, level, cooldown_s, user_cooldown_s, aliases, reply, hidden, builtin, enabled`

type scanner interface{ Scan(...any) error }

func scanCommand(r scanner) (Command, error) {
	var c Command
	var aliases string
	err := r.Scan(&c.Name, &c.Kind, &c.Group, &c.Summary, &c.Response, &c.Example, &c.Level, &c.Cooldown, &c.UserCooldown, &aliases, &c.Reply, &c.Hidden, &c.Builtin, &c.Enabled)
	c.Aliases = []string{}
	for _, a := range strings.Split(aliases, ",") {
		if a != "" {
			c.Aliases = append(c.Aliases, a)
		}
	}
	return c, err
}

func (s *Store) Commands(ctx context.Context, onlyEnabled bool) ([]Command, error) {
	q := `SELECT ` + commandCols + ` FROM commands`
	if onlyEnabled {
		q += ` WHERE enabled = 1 AND hidden = 0`
	}
	q += ` ORDER BY CASE kind WHEN 'info' THEN 0 WHEN 'fun' THEN 1 WHEN 'tokens' THEN 2 ELSE 3 END, grp, name`
	rows, err := s.db.QueryContext(ctx, q)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Command
	for rows.Next() {
		c, err := scanCommand(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// Command returns one command by name.
func (s *Store) Command(ctx context.Context, name string) (Command, error) {
	c, err := scanCommand(s.db.QueryRowContext(ctx, `SELECT `+commandCols+` FROM commands WHERE name = ?`, name))
	if errors.Is(err, sql.ErrNoRows) {
		return c, ErrNotFound
	}
	return c, err
}

// ErrInvalid is returned for a command the database would refuse; the message says why, in German, for the panel.
type ErrInvalid struct{ Msg string }

func (e ErrInvalid) Error() string { return e.Msg }

var reCommandName = regexp.MustCompile(`^[a-z0-9_]{1,32}$`)

// ValidateCommand normalises a command and checks it before saving.
func ValidateCommand(c *Command) error {
	c.Name = strings.TrimPrefix(strings.ToLower(strings.TrimSpace(c.Name)), "!")
	c.Summary, c.Response, c.Group = strings.TrimSpace(c.Summary), strings.TrimSpace(c.Response), strings.TrimSpace(c.Group)
	switch {
	case !reCommandName.MatchString(c.Name):
		return ErrInvalid{"Der Name darf nur a bis z, 0 bis 9 und _ enthalten (höchstens 32 Zeichen)."}
	case c.Summary == "" || utf8.RuneCountInString(c.Summary) > 120:
		return ErrInvalid{"Die Beschreibung braucht 1 bis 120 Zeichen."}
	case c.Response == "" || utf8.RuneCountInString(c.Response) > 450:
		return ErrInvalid{"Die Antwort braucht 1 bis 450 Zeichen."}
	case utf8.RuneCountInString(c.Group) > 32:
		return ErrInvalid{"Die Gruppe darf höchstens 32 Zeichen haben."}
	case c.Cooldown < 0 || c.Cooldown > 3600:
		return ErrInvalid{"Der Cooldown liegt zwischen 0 und 3600 Sekunden."}
	case c.UserCooldown < 0 || c.UserCooldown > 86400:
		return ErrInvalid{"Der Cooldown pro Person liegt zwischen 0 und 86400 Sekunden."}
	}
	if c.Reply == "" {
		c.Reply = "say"
	}
	switch c.Reply {
	case "say", "reply", "mention":
	default:
		return ErrInvalid{"Unbekannte Antwortart."}
	}
	seen := map[string]bool{c.Name: true}
	clean := []string{}
	for _, a := range c.Aliases {
		a = strings.TrimPrefix(strings.ToLower(strings.TrimSpace(a)), "!")
		if a == "" || seen[a] {
			continue
		}
		if !reCommandName.MatchString(a) {
			return ErrInvalid{"Ein Alias darf nur a bis z, 0 bis 9 und _ enthalten."}
		}
		seen[a] = true
		clean = append(clean, a)
	}
	if len(clean) > 10 {
		return ErrInvalid{"Höchstens 10 Aliase."}
	}
	c.Aliases = clean
	switch c.Kind {
	case "info", "fun", "tokens", "mods":
	default:
		return ErrInvalid{"Unbekannte Kategorie."}
	}
	switch c.Level {
	case "everyone", "sub", "vip", "mod":
	default:
		return ErrInvalid{"Unbekannte Stufe."}
	}
	return nil
}

// SaveCommand creates or updates a command. Built-in commands keep their name and kind.
func (s *Store) SaveCommand(ctx context.Context, c Command, create bool) error {
	if err := ValidateCommand(&c); err != nil {
		return err
	}
	if err := s.checkTriggers(ctx, c); err != nil {
		return err
	}
	now := time.Now().Unix()
	aliases := strings.Join(c.Aliases, ",")
	if create {
		_, err := s.db.ExecContext(ctx, `INSERT INTO commands (name, kind, grp, summary, response, example, level, cooldown_s, user_cooldown_s, aliases, reply, hidden, builtin, enabled, sort, updated_at)
			VALUES (?, ?, ?, ?, ?, '', ?, ?, ?, ?, ?, ?, 0, ?, (SELECT coalesce(max(sort), 0) + 1 FROM commands), ?)`,
			c.Name, c.Kind, c.Group, c.Summary, c.Response, c.Level, c.Cooldown, c.UserCooldown, aliases, c.Reply, c.Hidden, c.Enabled, now)
		if err != nil && strings.Contains(err.Error(), "UNIQUE") {
			return ErrInvalid{"Diesen Befehl gibt es schon."}
		}
		return err
	}
	res, err := s.db.ExecContext(ctx, `UPDATE commands SET kind = CASE builtin WHEN 1 THEN kind ELSE ? END, grp = ?, summary = ?, response = ?, level = ?, cooldown_s = ?,
		user_cooldown_s = ?, aliases = ?, reply = ?, hidden = ?, enabled = ?, updated_at = ? WHERE name = ?`,
		c.Kind, c.Group, c.Summary, c.Response, c.Level, c.Cooldown, c.UserCooldown, aliases, c.Reply, c.Hidden, c.Enabled, now, c.Name)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// checkTriggers refuses a name or alias that another command already answers to.
func (s *Store) checkTriggers(ctx context.Context, c Command) error {
	all, err := s.Commands(ctx, false)
	if err != nil {
		return err
	}
	mine := append([]string{c.Name}, c.Aliases...)
	for _, o := range all {
		if o.Name == c.Name {
			continue
		}
		for _, t := range append([]string{o.Name}, o.Aliases...) {
			for _, m := range mine {
				if t == m {
					if m == c.Name && t == o.Name {
						return ErrInvalid{"Diesen Befehl gibt es schon."}
					}
					return ErrInvalid{"!" + m + " gehört schon zu !" + o.Name + "."}
				}
			}
		}
	}
	return nil
}

// SetCommandEnabled switches a command on or off.
func (s *Store) SetCommandEnabled(ctx context.Context, name string, on bool) error {
	res, err := s.db.ExecContext(ctx, `UPDATE commands SET enabled = ?, updated_at = ? WHERE name = ?`, on, time.Now().Unix(), name)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// Profile is a Twitch account as the panel shows it.
type Profile struct {
	Login, UserID, Display, Avatar string
}

// SaveProfiles stores or refreshes Twitch profiles.
func (s *Store) SaveProfiles(ctx context.Context, ps []Profile) error {
	now := time.Now().Unix()
	for _, p := range ps {
		if _, err := s.db.ExecContext(ctx, `INSERT INTO profiles (login, user_id, display, avatar, updated_at) VALUES (?, ?, ?, ?, ?)
			ON CONFLICT (login) DO UPDATE SET user_id = excluded.user_id, display = excluded.display, avatar = excluded.avatar, updated_at = excluded.updated_at`,
			strings.ToLower(p.Login), p.UserID, p.Display, p.Avatar, now); err != nil {
			return err
		}
	}
	return nil
}

// Profiles returns the stored profiles by login.
func (s *Store) Profiles(ctx context.Context) (map[string]Profile, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT login, user_id, display, avatar FROM profiles`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]Profile{}
	for rows.Next() {
		var p Profile
		if err := rows.Scan(&p.Login, &p.UserID, &p.Display, &p.Avatar); err != nil {
			return nil, err
		}
		out[p.Login] = p
	}
	return out, rows.Err()
}

// DeleteCommand removes a command of Kazu's; built-in ones can only be switched off.
func (s *Store) DeleteCommand(ctx context.Context, name string) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM commands WHERE name = ? AND builtin = 0`, name)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// Counts returns the numbers the overview shows.
func (s *Store) Counts(ctx context.Context) (commands, viewers int) {
	s.db.QueryRowContext(ctx, `SELECT count(*) FROM commands WHERE enabled = 1`).Scan(&commands)
	s.db.QueryRowContext(ctx, `SELECT count(*) FROM viewers WHERE tokens > 0 AND excluded = 0`).Scan(&viewers)
	return
}

type Rank struct {
	Pos     int    `json:"pos"`
	UserID  string `json:"id"`
	Login   string `json:"login"`
	Display string `json:"name"`
	Avatar  string `json:"avatar,omitempty"`
	Tokens  int64  `json:"tokens"`
}

// Leaderboard returns the top n visible viewers with tokens.
func (s *Store) Leaderboard(ctx context.Context, n int) ([]Rank, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT user_id, login, display, avatar, tokens FROM viewers WHERE hidden = 0 AND excluded = 0 AND tokens > 0 ORDER BY tokens DESC, lower(display) LIMIT ?`, n)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Rank{}
	for rows.Next() {
		r := Rank{Pos: len(out) + 1}
		if err := rows.Scan(&r.UserID, &r.Login, &r.Display, &r.Avatar, &r.Tokens); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// Balance returns a viewer's tokens and place in the leaderboard (0 if not ranked).
func (s *Store) Balance(ctx context.Context, userID string) (tokens int64, rank int) {
	if err := s.db.QueryRowContext(ctx, `SELECT tokens FROM viewers WHERE user_id = ?`, userID).Scan(&tokens); err != nil {
		return 0, 0
	}
	if tokens > 0 {
		s.db.QueryRowContext(ctx, `SELECT count(*) + 1 FROM viewers WHERE hidden = 0 AND excluded = 0 AND tokens > ?`, tokens).Scan(&rank)
	}
	return tokens, rank
}

// AddTokens credits (or with a negative amount debits, never below zero) a viewer, as a
// correction without a reference. The bot books through Book; this is for tests and tools.
func (s *Store) AddTokens(ctx context.Context, userID, login, display string, amount int64) (int64, error) {
	if amount < 0 {
		v, _ := s.ViewerByID(ctx, userID)
		amount = max(amount, -v.Tokens)
	}
	_, bal, err := s.Book(ctx, Entry{Who: Who{userID, login, display}, Amount: amount, Reason: "correction"})
	return bal, err
}

func (s *Store) Setting(ctx context.Context, key, def string) string {
	var v string
	if err := s.db.QueryRowContext(ctx, `SELECT value FROM settings WHERE key = ?`, key).Scan(&v); err != nil {
		return def
	}
	return v
}

func (s *Store) SetSetting(ctx context.Context, key, value string) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO settings (key, value) VALUES (?, ?) ON CONFLICT (key) DO UPDATE SET value = excluded.value`, key, value)
	return err
}

func (s *Store) Audit(ctx context.Context, userID, action, detail string) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO audit (at, user_id, action, detail) VALUES (?, ?, ?, ?)`, time.Now().Unix(), userID, action, detail)
	return err
}
