# HidekoBot

The Twitch bot, panel and website of [KazumiHideko](https://www.twitch.tv/kazumihideko),
at [hideko.cvhmc.net](https://hideko.cvhmc.net). Built for one channel only:
commands, timers, tokens and leaderboards, moderation, and a Shared Chat that
only ever answers Kazu's own chat.

Design: [docs/DESIGN.md](docs/DESIGN.md).

## How it runs

One Go binary (`cmd/hidekobot`) serves the site, the panel and the API, keeps
its data in SQLite and will run the bot. Pages are rendered on the server;
the scene is WebGL in `internal/web/assets/static/js/world.js`.

- Sign in only with Twitch. Kazu and Elchi are owners, Kazu's moderators get
  the panel too, everybody else is turned away. A moderator who loses the
  role loses the session at once.
- Twitch tokens of the bot and the channel are sealed with AES-256-GCM
  (`HIDEKO_SECRET_KEY`).
- Every push to `main` runs CI. When it is green, the server notices within
  seconds (`internal/update`), verifies the checksum, swaps the binary and
  restarts. If the new binary fails to start three times, `deploy/guard.sh`
  restores the previous one.

## Develop

Run the site locally against a fake Twitch, signed in as any test user:

```sh
go run ./tools/devtwitch &        # fake OAuth and Helix on :13181
HIDEKO_DEV=1 TWITCH_AUTH_BASE=http://127.0.0.1:13181 TWITCH_API_BASE=http://127.0.0.1:13181/helix \
  TWITCH_CLIENT_ID=x TWITCH_CLIENT_SECRET=y HIDEKO_SECRET_KEY=$(openssl rand -hex 32) \
  HIDEKO_DATA=/tmp/hideko HIDEKO_PUBLIC_URL=http://127.0.0.1:13080 go run ./cmd/hidekobot serve
```

- `/dev/login?als=elchi|kazu|mod` signs in as a test user.
- `/dev/stil` shows every component in the current theme.
- `/rangliste?beispiel` shows the leaderboard with example data.
- `http://127.0.0.1:13181/mod?login=hidekobot` makes the bot a moderator (for the setup wizard).
- Connect the bot account through `/verbinden` (pick HidekoBot on the fake sign-in page). It
  then sits in its own channel in test mode, where chatting earns Tokens as if live.
- Once Kazu's channel is connected, the owners' switch "Testbetrieb" on the panel overview keeps
  the economy running in her channel (watching, chat, follows, subs, bits, hype trains) while
  HidekoBot writes nothing there: commands and everything it says go to its own channel. The
  Tokens are real; there is no reset when the test run ends.
- `http://127.0.0.1:13181/chat?als=someone&text=!tokens` writes in chat as anyone
  (`&badges=moderator`, `&quelle=999` for a Shared Chat message, `&kanal=hidekobot` to write in
  one channel only, for the test run); `/chat` shows the chat, with the channel bot messages went to.
- `http://127.0.0.1:13181/event?typ=channel.cheer&als=someone&bits=100` sends other events:
  `channel.follow`, `channel.subscribe&tier=1000`, `channel.subscription.gift&total=5`,
  `channel.hype_train.begin`, `stream.online`. `/live?an=1` fakes a live stream, `/lurk?als=x`
  puts someone in the chat list.
- `HIDEKO_DEV_EARN=8s` pays the chat list every 8 seconds instead of every 5 minutes.

Before every change goes out:

1. `tools/check.sh` runs what CI runs (gofmt, vet, tests). The tests also check the design rules (`internal/web/design_test.go`): colours, sizes,
   radii, spacing and durations only from `tokens.css`, buttons only from the component, no side
   bars on cards, nothing rotating on hover, no inline styles, no dashes, no Japanese. CI runs it too.
2. `python3 tools/look/look.py` screenshots every page in both themes on desktop and phone and
   fails on console errors. Look at the sheets in `/tmp/look`. Animations get checked frame by
   frame, then once more on the live site in a real browser.

Server files are in `deploy/`.

Made by Elchi.
