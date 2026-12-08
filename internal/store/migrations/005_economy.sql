-- The economy. viewers.tokens stays the balance everything reads; every change to it is
-- also a row in ledger, so a profile can show where tokens came from and nothing is
-- booked twice (ref is unique: an EventSub message, a stream and viewer, a month).

ALTER TABLE viewers ADD COLUMN avatar TEXT NOT NULL DEFAULT '';
ALTER TABLE viewers ADD COLUMN watch_min INTEGER NOT NULL DEFAULT 0 CHECK (watch_min >= 0);
ALTER TABLE viewers ADD COLUMN imported_min INTEGER NOT NULL DEFAULT 0 CHECK (imported_min >= 0);
ALTER TABLE viewers ADD COLUMN messages INTEGER NOT NULL DEFAULT 0 CHECK (messages >= 0);
ALTER TABLE viewers ADD COLUMN first_seen INTEGER NOT NULL DEFAULT 0;
ALTER TABLE viewers ADD COLUMN last_seen INTEGER NOT NULL DEFAULT 0;
ALTER TABLE viewers ADD COLUMN last_chat INTEGER NOT NULL DEFAULT 0;
ALTER TABLE viewers ADD COLUMN streak INTEGER NOT NULL DEFAULT 0 CHECK (streak >= 0);
ALTER TABLE viewers ADD COLUMN best_streak INTEGER NOT NULL DEFAULT 0 CHECK (best_streak >= 0);
ALTER TABLE viewers ADD COLUMN last_stream TEXT NOT NULL DEFAULT '';
ALTER TABLE viewers ADD COLUMN firsts INTEGER NOT NULL DEFAULT 0 CHECK (firsts >= 0);
ALTER TABLE viewers ADD COLUMN roles TEXT NOT NULL DEFAULT '';
ALTER TABLE viewers ADD COLUMN excluded INTEGER NOT NULL DEFAULT 0 CHECK (excluded IN (0, 1));
CREATE INDEX viewers_login ON viewers(login);

CREATE TABLE ledger (
  id         INTEGER PRIMARY KEY,
  user_id    TEXT NOT NULL,
  amount     INTEGER NOT NULL,
  reason     TEXT NOT NULL CHECK (length(reason) BETWEEN 1 AND 24),
  ref        TEXT UNIQUE,
  note       TEXT NOT NULL DEFAULT '',
  at         INTEGER NOT NULL,
  updated_at INTEGER NOT NULL
);
CREATE INDEX ledger_user ON ledger(user_id, updated_at DESC);

-- Streams HidekoBot saw: id is Twitch's stream id.
CREATE TABLE streams (
  id            TEXT PRIMARY KEY,
  started_at    INTEGER NOT NULL,
  ended_at      INTEGER NOT NULL DEFAULT 0,
  first_chatter TEXT NOT NULL DEFAULT ''
);

CREATE TABLE badges (
  id      TEXT PRIMARY KEY CHECK (id NOT GLOB '*[^a-z0-9_]*' AND length(id) BETWEEN 1 AND 32),
  name    TEXT NOT NULL CHECK (length(name) BETWEEN 1 AND 40),
  about   TEXT NOT NULL DEFAULT '' CHECK (length(about) <= 140),
  icon    TEXT NOT NULL DEFAULT 'star',
  tone    TEXT NOT NULL DEFAULT 'violet',
  kind    TEXT NOT NULL DEFAULT 'manual' CHECK (kind IN ('auto', 'manual', 'fixed')),
  sort    INTEGER NOT NULL DEFAULT 100
);

CREATE TABLE viewer_badges (
  user_id  TEXT NOT NULL,
  badge_id TEXT NOT NULL REFERENCES badges(id) ON DELETE CASCADE,
  at       INTEGER NOT NULL,
  by       TEXT NOT NULL DEFAULT '',
  PRIMARY KEY (user_id, badge_id)
);

INSERT INTO badges (id, name, about, icon, tone, kind, sort) VALUES
  ('developer', 'Developer', 'Hat HidekoBot gebaut', 'code', 'violet', 'fixed', 0),
  ('broadcaster', 'Broadcaster', 'Der Kanal gehört ihr oder ihm', 'crown', 'lemon', 'auto', 1),
  ('mod', 'Mod', 'Moderiert den Chat', 'shield', 'mint', 'auto', 2),
  ('vip', 'VIP', 'VIP im Chat', 'gem', 'sakura', 'auto', 3),
  ('sub', 'Sub', 'Unterstützt den Kanal mit einem Abo', 'heart', 'coral', 'auto', 4),
  ('first', 'Zuerst da', 'War schon mal als Erstes im Chat', 'flag', 'orange', 'auto', 10),
  ('streak10', '10 Streams am Stück', 'Zehn Streams hintereinander dabei', 'flame', 'orange', 'auto', 11),
  ('h10', '10 Stunden', 'Zehn Stunden zugeschaut', 'clock', 'sky', 'auto', 20),
  ('h50', '50 Stunden', 'Fünfzig Stunden zugeschaut', 'clock', 'sky', 'auto', 21),
  ('h100', '100 Stunden', 'Hundert Stunden zugeschaut', 'clock', 'violet', 'auto', 22),
  ('h250', '250 Stunden', 'Zweihundertfünfzig Stunden zugeschaut', 'clock', 'lemon', 'auto', 23),
  ('early', 'Von Anfang an', 'War schon vor HidekoBot im Chat', 'seed', 'mint', 'auto', 30);

-- New built-ins: !give and !watchtime; !tokens links to the profile.
INSERT INTO commands (name, kind, summary, response, example, level, cooldown_s, builtin, sort, updated_at, grp, user_cooldown_s, reply) VALUES
  ('give', 'tokens', 'Tokens an jemanden verschenken', '{user} schenkt {target} {amount} {currency}.', 'nachtfalter_ schenkt mirai_moon 200 Tokens.', 'everyone', 0, 1, 13, 0, 'Kontostand', 10, 'say'),
  ('watchtime', 'tokens', 'Wie lange du schon zuschaust', '@{user} du schaust Kazu schon {watchtime} zu.', '@mirai_moon du schaust Kazu schon 41 Stunden zu.', 'everyone', 5, 1, 14, 0, 'Kontostand', 30, 'say');
UPDATE commands SET response = '@{user} du hast {tokens} {currency}, Platz {rank}. {profile}',
  example = '@mirai_moon du hast 3.975 Tokens, Platz 3. hideko.cvhmc.net/p/mirai_moon'
WHERE name = 'tokens' AND builtin = 1 AND response = '@{user} du hast {tokens} {currency}, Platz {rank}.';
-- Plain words in the default texts; Kazu writes her own in the panel.
UPDATE commands SET response = '{user} schaut jetzt leise zu. Bis später!', example = 'nachtfalter_ schaut jetzt leise zu. Bis später!'
WHERE name = 'lurk' AND builtin = 1 AND response = '{user} macht es sich im Fuchsbau gemütlich. Bis später!';
UPDATE commands SET example = 'nachtfalter_ hat die letzten 60 Sekunden geclippt: clips.twitch.tv/...' WHERE name = 'clip' AND builtin = 1;
