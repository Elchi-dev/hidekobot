-- Achievements. Counters the viewers table does not have live in viewer_stats; unlocks are
-- kept with their time. stream_watch knows how long someone watched each stream.
CREATE TABLE viewer_stats (
  user_id TEXT NOT NULL,
  key     TEXT NOT NULL,
  value   INTEGER NOT NULL DEFAULT 0,
  PRIMARY KEY (user_id, key)
);

CREATE TABLE stream_watch (
  stream_id TEXT NOT NULL,
  user_id   TEXT NOT NULL,
  minutes   INTEGER NOT NULL DEFAULT 0,
  PRIMARY KEY (stream_id, user_id)
);
CREATE INDEX stream_watch_user ON stream_watch(user_id);

CREATE TABLE unlocks (
  user_id TEXT NOT NULL,
  ach_id  TEXT NOT NULL,
  at      INTEGER NOT NULL,
  PRIMARY KEY (user_id, ach_id)
);
CREATE INDEX unlocks_ach ON unlocks(ach_id);

CREATE TABLE used_commands (
  user_id TEXT NOT NULL,
  name    TEXT NOT NULL,
  PRIMARY KEY (user_id, name)
);

-- the achievements a viewer picked for the showcase on their profile, comma separated
ALTER TABLE viewers ADD COLUMN showcase TEXT NOT NULL DEFAULT '';

-- watch hours, streaks and being first are achievements now; badges stay for roles and the special
DELETE FROM badges WHERE id IN ('h10', 'h50', 'h100', 'h250', 'streak10', 'first');
