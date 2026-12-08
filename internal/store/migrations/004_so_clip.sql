-- !permit is gone: nobody used it. !so and !clip now really work, so their texts say what they do.
DELETE FROM commands WHERE name = 'permit' AND builtin = 1;
UPDATE commands SET
  summary = 'Shoutout für andere Streamer, mit dem, was zuletzt lief',
  response = 'Schaut unbedingt bei {target} vorbei! Zuletzt gestreamt: {game} · twitch.tv/{login}',
  example = 'Schaut unbedingt bei anga vorbei! Zuletzt gestreamt: League of Legends · twitch.tv/anga'
WHERE name = 'so' AND builtin = 1 AND response = 'Schaut bei {target} vorbei, zuletzt in {game}!';
UPDATE commands SET
  summary = 'Clippt die letzten 60 Sekunden',
  response = '{user} hat die letzten 60 Sekunden geclippt: {clip}',
  example = 'nachtfalter_ hat die letzten 60 Sekunden geclippt: clips.twitch.tv/SchuechternerFuchs'
WHERE name = 'clip' AND builtin = 1 AND response = 'Clip ist gemacht: {clip}';
