// hidekobot: the Twitch bot, panel and website for KazumiHideko.
package main

import (
	"context"
	"errors"
	"fmt"
	"github.com/Elchi-dev/hidekobot/internal/bot"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/Elchi-dev/hidekobot/internal/config"
	"github.com/Elchi-dev/hidekobot/internal/secret"
	"github.com/Elchi-dev/hidekobot/internal/store"
	"github.com/Elchi-dev/hidekobot/internal/twitch"
	"github.com/Elchi-dev/hidekobot/internal/update"
	"github.com/Elchi-dev/hidekobot/internal/web"
)

// commit is set at build time: -ldflags "-X main.commit=$(git rev-parse HEAD)".
var commit = "dev"

func main() {
	cmd := "serve"
	if len(os.Args) > 1 {
		cmd = os.Args[1]
	}
	var err error
	switch cmd {
	case "serve":
		err = serve()
	case "version":
		fmt.Println("hidekobot", commit)
	case "check":
		err = check()
	default:
		fmt.Fprintln(os.Stderr, "usage: hidekobot [serve|version|check]")
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "hidekobot:", err)
		os.Exit(1)
	}
}

// check reads the configuration and opens the database, then says what is set.
func check() error {
	cfg, err := config.Load(commit)
	if err != nil {
		return err
	}
	ctx := context.Background()
	st, err := store.Open(ctx, cfg.DataDir)
	if err != nil {
		return fmt.Errorf("database in %s: %w", cfg.DataDir, err)
	}
	defer st.Close()
	fmt.Println("ok: config and database")
	fmt.Println("public url:", cfg.PublicURL, "listen:", cfg.Addr)
	fmt.Println("owners:", cfg.Owners, "bot:", cfg.BotLogin, "channel:", cfg.ChannelLogin)
	if cfg.UpdateToken == "" || cfg.BinaryPath == "" {
		fmt.Println("updater: off (HIDEKO_UPDATE_TOKEN or HIDEKO_BINARY missing)")
	} else {
		fmt.Println("updater: on,", cfg.UpdateRepo, "every", cfg.UpdateInterval)
	}
	return nil
}

func serve() error {
	log := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelInfo}))
	cfg, err := config.Load(commit)
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	if err := os.MkdirAll(cfg.DataDir, 0o750); err != nil {
		return err
	}
	st, err := store.Open(ctx, cfg.DataDir)
	if err != nil {
		return err
	}
	defer st.Close()
	box, err := secret.New(cfg.SecretKey)
	if err != nil {
		return err
	}
	tw := twitch.New(cfg.ClientID, cfg.ClientSecret)
	if cfg.Dev && cfg.TwitchAuthBase != "" {
		tw.AuthBase, tw.APIBase = cfg.TwitchAuthBase, cfg.TwitchAPIBase
	}
	srv, err := web.New(cfg, st, tw, box, log)
	if err != nil {
		return err
	}
	chat, err := bot.New(st, tw, log, srv.Access, cfg.PublicURL, cfg.SecretKey, srv.NotifyPanel)
	if err != nil {
		return err
	}
	chat.SetModeratorHook(func(ctx context.Context) {
		if err := srv.SyncModerators(ctx); err != nil {
			log.Warn("moderator sync", "err", err)
		}
	})
	if d, err := time.ParseDuration(os.Getenv("HIDEKO_DEV_EARN")); cfg.Dev && err == nil && d > 0 {
		bot.EarnEvery = d
	}
	srv.SetBot(chat)
	go chat.Run(ctx)
	hs := &http.Server{Addr: cfg.Addr, Handler: srv.Handler(), ReadHeaderTimeout: 10 * time.Second, IdleTimeout: 120 * time.Second}
	errc := make(chan error, 1)
	go func() { errc <- hs.ListenAndServe() }()
	log.Info("listening", "addr", cfg.Addr, "commit", commit)

	// background: sessions, moderators, the good-start mark, updates
	go func() {
		t := time.NewTicker(10 * time.Minute)
		defer t.Stop()
		for {
			st.PurgeSessions(ctx)
			if err := srv.SyncModerators(ctx); err != nil {
				log.Warn("moderator sync", "err", err)
			}
			if err := srv.RefreshProfiles(ctx); err != nil {
				log.Warn("profile refresh", "err", err)
			}
			select {
			case <-ctx.Done():
				return
			case <-t.C:
			}
		}
	}()
	go func() {
		select {
		case <-time.After(20 * time.Second):
			update.Healthy(cfg.BinaryPath)
		case <-ctx.Done():
		}
	}()
	up := &update.Updater{Repo: cfg.UpdateRepo, Token: cfg.UpdateToken, Binary: cfg.BinaryPath, Commit: commit, Interval: cfg.UpdateInterval,
		API: "https://api.github.com", HTTP: &http.Client{Timeout: 2 * time.Minute}, Log: log, Exit: stop}
	go up.Run(ctx)

	select {
	case err := <-errc:
		if !errors.Is(err, http.ErrServerClosed) {
			return err
		}
	case <-ctx.Done():
	}
	sctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	log.Info("stopping")
	return hs.Shutdown(sctx)
}
