// Package update installs the newest green CI build of main, within seconds of it finishing.
//
// The CI workflow uploads an artifact "hidekobot-linux-amd64" holding the binary and SHA256SUMS.
// The updater polls GitHub for the newest successful run on main; when its commit differs from the
// running one, it downloads the artifact, checks the sum, runs "<new> version" to make sure the binary
// starts, keeps the running binary as <path>.prev, swaps, and exits. systemd starts the new binary.
// deploy/guard.sh restores .prev if the new binary fails to start three times.
package update

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

const artifactName = "hidekobot-linux-amd64"

type Updater struct {
	Repo, Token, Binary, Commit string
	Interval                    time.Duration
	API                         string
	HTTP                        *http.Client
	Log                         *slog.Logger
	Exit                        func() // called after a successful swap
}

type run struct {
	ID      int64  `json:"id"`
	HeadSHA string `json:"head_sha"`
}

func (u *Updater) get(ctx context.Context, url string, into any) ([]byte, error) {
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	req.Header.Set("Authorization", "Bearer "+u.Token)
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	res, err := u.HTTP.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	body, err := io.ReadAll(io.LimitReader(res.Body, 200<<20))
	if err != nil {
		return nil, err
	}
	if res.StatusCode/100 != 2 {
		return nil, fmt.Errorf("github %s: %d", url, res.StatusCode)
	}
	if into != nil {
		return body, json.Unmarshal(body, into)
	}
	return body, nil
}

// skipped reports commits that already failed to start (written by deploy/guard.sh).
func (u *Updater) skipped(sha string) bool {
	b, err := os.ReadFile(u.Binary + ".skip")
	return err == nil && strings.Contains(string(b), sha)
}

// Check looks once for a newer build and installs it. It returns true when it swapped the binary.
func (u *Updater) Check(ctx context.Context) (bool, error) {
	var runs struct {
		WorkflowRuns []run `json:"workflow_runs"`
	}
	if _, err := u.get(ctx, fmt.Sprintf("%s/repos/%s/actions/workflows/ci.yml/runs?branch=main&status=success&event=push&per_page=1", u.API, u.Repo), &runs); err != nil {
		return false, err
	}
	if len(runs.WorkflowRuns) == 0 {
		return false, nil
	}
	r := runs.WorkflowRuns[0]
	if r.HeadSHA == u.Commit || u.skipped(r.HeadSHA) {
		return false, nil
	}
	var arts struct {
		Artifacts []struct {
			Name    string `json:"name"`
			URL     string `json:"archive_download_url"`
			Expired bool   `json:"expired"`
		} `json:"artifacts"`
	}
	if _, err := u.get(ctx, fmt.Sprintf("%s/repos/%s/actions/runs/%d/artifacts", u.API, u.Repo, r.ID), &arts); err != nil {
		return false, err
	}
	url := ""
	for _, a := range arts.Artifacts {
		if a.Name == artifactName && !a.Expired {
			url = a.URL
		}
	}
	if url == "" {
		return false, nil
	}
	raw, err := u.get(ctx, url, nil)
	if err != nil {
		return false, err
	}
	bin, err := verify(raw)
	if err != nil {
		return false, err
	}
	if err := u.install(ctx, bin, r.HeadSHA); err != nil {
		return false, err
	}
	u.Log.Info("update installed", "from", short(u.Commit), "to", short(r.HeadSHA))
	return true, nil
}

// verify unpacks the artifact and checks the binary against SHA256SUMS.
func verify(raw []byte) ([]byte, error) {
	zr, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		return nil, err
	}
	files := map[string][]byte{}
	for _, f := range zr.File {
		rc, err := f.Open()
		if err != nil {
			return nil, err
		}
		b, err := io.ReadAll(io.LimitReader(rc, 150<<20))
		rc.Close()
		if err != nil {
			return nil, err
		}
		files[f.Name] = b
	}
	bin, sums := files["hidekobot"], string(files["SHA256SUMS"])
	if bin == nil || sums == "" {
		return nil, errors.New("artifact without hidekobot or SHA256SUMS")
	}
	h := sha256.Sum256(bin)
	want := hex.EncodeToString(h[:]) + "  hidekobot"
	for _, line := range strings.Split(sums, "\n") {
		if strings.TrimSpace(line) == want {
			return bin, nil
		}
	}
	return nil, errors.New("checksum does not match SHA256SUMS")
}

func (u *Updater) install(ctx context.Context, bin []byte, sha string) error {
	dir := filepath.Dir(u.Binary)
	tmp := filepath.Join(dir, ".hidekobot.new")
	if err := os.WriteFile(tmp, bin, 0o755); err != nil {
		return err
	}
	cctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	out, err := exec.CommandContext(cctx, tmp, "version").Output()
	if err != nil || !strings.Contains(string(out), sha) {
		os.Remove(tmp)
		return fmt.Errorf("new binary does not answer with its commit: %q %v", strings.TrimSpace(string(out)), err)
	}
	if cur, err := os.ReadFile(u.Binary); err == nil {
		if err := os.WriteFile(u.Binary+".prev", cur, 0o755); err != nil {
			return err
		}
	}
	os.WriteFile(u.Binary+".pending", []byte(sha+"\n"), 0o644)
	return os.Rename(tmp, u.Binary)
}

// Run checks on the interval until ctx ends. After a swap it calls Exit.
func (u *Updater) Run(ctx context.Context) {
	if u.Token == "" || u.Binary == "" {
		u.Log.Info("updater off", "reason", "HIDEKO_UPDATE_TOKEN or HIDEKO_BINARY not set")
		return
	}
	t := time.NewTicker(u.Interval)
	defer t.Stop()
	fails := 0
	for {
		ok, err := u.Check(ctx)
		if err != nil {
			fails++
			if fails == 1 || fails%40 == 0 {
				u.Log.Warn("update check", "err", err)
			}
		} else {
			fails = 0
		}
		if ok {
			u.Exit()
			return
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// Healthy marks the running binary as good: the guard stops counting failed starts.
func Healthy(binary string) {
	if binary != "" {
		os.Remove(binary + ".pending")
		os.Remove(binary + ".starts")
	}
}

func short(s string) string {
	if len(s) > 7 {
		return s[:7]
	}
	return s
}
