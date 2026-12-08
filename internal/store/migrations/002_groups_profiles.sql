-- Commands get a group inside their category, so a long list stays sorted.
ALTER TABLE commands ADD COLUMN grp TEXT NOT NULL DEFAULT '' CHECK (length(grp) <= 32);
UPDATE commands SET grp = 'Kontostand' WHERE name IN ('tokens', 'top');
UPDATE commands SET grp = 'Spiele' WHERE name = 'gamble';
UPDATE commands SET grp = 'Chat' WHERE name = 'lurk';
UPDATE commands SET grp = 'Clips' WHERE name = 'clip';
UPDATE commands SET grp = 'Moderation' WHERE name IN ('so', 'permit');

-- Twitch profiles (display name and picture) of everyone the panel shows.
CREATE TABLE profiles (
  login      TEXT PRIMARY KEY,
  user_id    TEXT NOT NULL,
  display    TEXT NOT NULL,
  avatar     TEXT NOT NULL DEFAULT '',
  updated_at INTEGER NOT NULL
);
