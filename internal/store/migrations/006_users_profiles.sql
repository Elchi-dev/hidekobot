-- What the panel's user page sets per viewer, and what the public profile shows from Twitch.
-- role: '' follows Twitch; 'ignore' makes the bot ignore the viewer's commands; 'everyone',
-- 'sub', 'vip', 'mod' replace what the viewer's Twitch badges say, in both directions.
ALTER TABLE viewers ADD COLUMN role TEXT NOT NULL DEFAULT '' CHECK (role IN ('', 'ignore', 'everyone', 'sub', 'vip', 'mod'));
ALTER TABLE viewers ADD COLUMN color TEXT NOT NULL DEFAULT '' CHECK (color = '' OR color GLOB '#[0-9A-Fa-f][0-9A-Fa-f][0-9A-Fa-f][0-9A-Fa-f][0-9A-Fa-f][0-9A-Fa-f]');
ALTER TABLE viewers ADD COLUMN tw_badges TEXT NOT NULL DEFAULT '';
ALTER TABLE viewers ADD COLUMN followed_at INTEGER NOT NULL DEFAULT 0;
ALTER TABLE viewers ADD COLUMN follow_checked INTEGER NOT NULL DEFAULT 0;
ALTER TABLE viewers ADD COLUMN tw_created INTEGER NOT NULL DEFAULT 0;
ALTER TABLE viewers ADD COLUMN bio TEXT NOT NULL DEFAULT '';
ALTER TABLE viewers ADD COLUMN profile_at INTEGER NOT NULL DEFAULT 0;
CREATE INDEX viewers_seen ON viewers(last_seen DESC);
