-- What the big bots all have: a cooldown per person, aliases, how the answer is sent,
-- and whether the command shows on the public list.
ALTER TABLE commands ADD COLUMN user_cooldown_s INTEGER NOT NULL DEFAULT 15 CHECK (user_cooldown_s BETWEEN 0 AND 86400);
ALTER TABLE commands ADD COLUMN aliases TEXT NOT NULL DEFAULT '';
ALTER TABLE commands ADD COLUMN reply TEXT NOT NULL DEFAULT 'say' CHECK (reply IN ('say', 'reply', 'mention'));
ALTER TABLE commands ADD COLUMN hidden INTEGER NOT NULL DEFAULT 0 CHECK (hidden IN (0, 1));
UPDATE commands SET user_cooldown_s = 0 WHERE kind = 'mods';
