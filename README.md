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

```sh
go test -race ./...
TWITCH_CLIENT_ID=x TWITCH_CLIENT_SECRET=y HIDEKO_SECRET_KEY=$(openssl rand -hex 32) \
  HIDEKO_DATA=/tmp/hideko HIDEKO_PUBLIC_URL=http://127.0.0.1:13080 go run ./cmd/hidekobot serve
```

`/rangliste?beispiel` shows the leaderboard with example data.

Server files are in `deploy/`.

Made by Elchi.
