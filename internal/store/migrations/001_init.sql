-- People who signed in to the panel. id is the Twitch user id; logins can change, ids do not.
CREATE TABLE users (
  id         TEXT PRIMARY KEY CHECK (id GLOB '[0-9]*' AND length(id) BETWEEN 1 AND 20),
  login      TEXT NOT NULL CHECK (length(login) BETWEEN 1 AND 25),
  display    TEXT NOT NULL,
  avatar     TEXT NOT NULL DEFAULT '',
  created_at INTEGER NOT NULL,
  seen_at    INTEGER NOT NULL
);

-- Panel sessions. Only the SHA-256 of the cookie value is stored.
CREATE TABLE sessions (
  hash       BLOB PRIMARY KEY CHECK (length(hash) = 32),
  user_id    TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  created_at INTEGER NOT NULL,
  expires_at INTEGER NOT NULL CHECK (expires_at > created_at),
  agent      TEXT NOT NULL DEFAULT ''
);
CREATE INDEX sessions_user ON sessions(user_id);

-- Owners are configured by login; the first sign-in binds the login to its user id,
-- after that only the id counts (a renamed account keeps access, a new account with the old name gets none).
CREATE TABLE owners (
  login   TEXT PRIMARY KEY,
  user_id TEXT UNIQUE
);

-- Kazu's moderators as Twitch reports them.
CREATE TABLE moderators (
  user_id   TEXT PRIMARY KEY,
  login     TEXT NOT NULL,
  display   TEXT NOT NULL,
  synced_at INTEGER NOT NULL
);

-- The two connected Twitch accounts. Access and refresh tokens are sealed with HIDEKO_SECRET_KEY.
CREATE TABLE twitch_tokens (
  kind       TEXT PRIMARY KEY CHECK (kind IN ('bot', 'channel')),
  user_id    TEXT NOT NULL,
  login      TEXT NOT NULL,
  scopes     TEXT NOT NULL,
  access     BLOB NOT NULL,
  refresh    BLOB NOT NULL,
  expires_at INTEGER NOT NULL,
  updated_at INTEGER NOT NULL
);

CREATE TABLE commands (
  name       TEXT PRIMARY KEY CHECK (name NOT GLOB '*[^a-z0-9_]*' AND length(name) BETWEEN 1 AND 32),
  kind       TEXT NOT NULL CHECK (kind IN ('info', 'fun', 'tokens', 'mods')),
  summary    TEXT NOT NULL CHECK (length(summary) BETWEEN 1 AND 120),
  response   TEXT NOT NULL CHECK (length(response) BETWEEN 1 AND 450),
  example    TEXT NOT NULL DEFAULT '',
  level      TEXT NOT NULL DEFAULT 'everyone' CHECK (level IN ('everyone', 'sub', 'vip', 'mod')),
  cooldown_s INTEGER NOT NULL DEFAULT 5 CHECK (cooldown_s BETWEEN 0 AND 3600),
  builtin    INTEGER NOT NULL DEFAULT 0 CHECK (builtin IN (0, 1)),
  enabled    INTEGER NOT NULL DEFAULT 1 CHECK (enabled IN (0, 1)),
  sort       INTEGER NOT NULL DEFAULT 0,
  updated_at INTEGER NOT NULL
);

-- Viewers of Kazu's own chat and their tokens. hidden: the viewer asked to be left off the public leaderboard.
CREATE TABLE viewers (
  user_id    TEXT PRIMARY KEY,
  login      TEXT NOT NULL,
  display    TEXT NOT NULL,
  tokens     INTEGER NOT NULL DEFAULT 0 CHECK (tokens >= 0),
  hidden     INTEGER NOT NULL DEFAULT 0 CHECK (hidden IN (0, 1)),
  updated_at INTEGER NOT NULL
);
CREATE INDEX viewers_rank ON viewers(tokens DESC, display) WHERE hidden = 0;

CREATE TABLE settings (
  key   TEXT PRIMARY KEY,
  value TEXT NOT NULL
);

-- Every change made in the panel.
CREATE TABLE audit (
  id      INTEGER PRIMARY KEY,
  at      INTEGER NOT NULL,
  user_id TEXT NOT NULL,
  action  TEXT NOT NULL,
  detail  TEXT NOT NULL DEFAULT ''
);

INSERT INTO settings (key, value) VALUES ('currency', 'Tokens');

INSERT INTO commands (name, kind, summary, response, example, level, cooldown_s, builtin, sort, updated_at) VALUES
  ('tokens', 'tokens', 'Dein Kontostand', '@{user} du hast {tokens} {currency}, Platz {rank}.', '@mirai_moon du hast 3.975 Tokens, Platz 3.', 'everyone', 10, 1, 10, 0),
  ('top', 'tokens', 'Die ersten drei der Rangliste', '{top3}', '1. nachtfalter_ 4.820 · 2. Kekskruemel 4.310 · 3. mirai_moon 3.975', 'everyone', 30, 1, 11, 0),
  ('gamble', 'tokens', 'Setzen und auf Glück hoffen', '@{user} setzt {amount} und {result}', '@nachtfalter_ setzt 200 und gewinnt 400 Tokens :3', 'everyone', 30, 1, 12, 0),
  ('lurk', 'fun', 'Leise zuschauen, aber Bescheid sagen', '{user} macht es sich im Fuchsbau gemütlich. Bis später!', 'nachtfalter_ macht es sich im Fuchsbau gemütlich. Bis später!', 'everyone', 30, 1, 20, 0),
  ('clip', 'fun', 'Schneidet die letzten Sekunden mit', 'Clip ist gemacht: {clip}', 'Clip ist gemacht: clips.twitch.tv/...', 'everyone', 30, 1, 21, 0),
  ('so', 'mods', 'Shoutout für andere Streamer', 'Schaut bei {target} vorbei, zuletzt in {game}!', 'Schaut bei anga vorbei, zuletzt in League of Legends!', 'mod', 5, 1, 30, 0),
  ('permit', 'mods', 'Erlaubt einen Link für 60 Sekunden', '{target} darf 60 Sekunden lang einen Link posten.', 'laternenlicht darf 60 Sekunden lang einen Link posten.', 'mod', 0, 1, 31, 0);
