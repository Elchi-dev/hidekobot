package update

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func artifact(t *testing.T, bin []byte, sums string) []byte {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, b := range map[string][]byte{"hidekobot": bin, "SHA256SUMS": []byte(sums)} {
		w, _ := zw.Create(name)
		w.Write(b)
	}
	zw.Close()
	return buf.Bytes()
}

func sum(b []byte) string { h := sha256.Sum256(b); return hex.EncodeToString(h[:]) + "  hidekobot\n" }

func fakeGitHub(t *testing.T, sha string, zipped []byte) *httptest.Server {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /repos/o/r/actions/workflows/ci.yml/runs", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer tok" {
			w.WriteHeader(401)
			return
		}
		json.NewEncoder(w).Encode(map[string]any{"workflow_runs": []map[string]any{{"id": 7, "head_sha": sha}}})
	})
	var srv *httptest.Server
	mux.HandleFunc("GET /repos/o/r/actions/runs/7/artifacts", func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(map[string]any{"artifacts": []map[string]any{{"name": artifactName, "archive_download_url": srv.URL + "/zip", "expired": false}}})
	})
	mux.HandleFunc("GET /zip", func(w http.ResponseWriter, r *http.Request) { w.Write(zipped) })
	srv = httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

func TestCheckInstalls(t *testing.T) {
	dir := t.TempDir()
	cur := filepath.Join(dir, "hidekobot")
	os.WriteFile(cur, []byte("#!/bin/sh\necho hidekobot old\n"), 0o755)
	newBin := []byte("#!/bin/sh\necho hidekobot abc123\n")
	gh := fakeGitHub(t, "abc123", artifact(t, newBin, sum(newBin)))
	u := &Updater{Repo: "o/r", Token: "tok", Binary: cur, Commit: "old", API: gh.URL, HTTP: gh.Client(), Log: slog.New(slog.NewTextHandler(io.Discard, nil))}
	ok, err := u.Check(context.Background())
	if err != nil || !ok {
		t.Fatalf("check: %v %v", ok, err)
	}
	got, _ := os.ReadFile(cur)
	prev, _ := os.ReadFile(cur + ".prev")
	if !bytes.Equal(got, newBin) || !strings.Contains(string(prev), "old") {
		t.Fatal("binary not swapped or previous not kept")
	}
	// the same commit again: nothing to do
	u.Commit = "abc123"
	if ok, _ := u.Check(context.Background()); ok {
		t.Fatal("reinstalled the running commit")
	}
}

func TestCheckRefusesBadSum(t *testing.T) {
	dir := t.TempDir()
	cur := filepath.Join(dir, "hidekobot")
	os.WriteFile(cur, []byte("old"), 0o755)
	newBin := []byte("#!/bin/sh\necho hidekobot abc123\n")
	gh := fakeGitHub(t, "abc123", artifact(t, newBin, sum([]byte("something else"))))
	u := &Updater{Repo: "o/r", Token: "tok", Binary: cur, Commit: "old", API: gh.URL, HTTP: gh.Client(), Log: slog.New(slog.NewTextHandler(io.Discard, nil))}
	if ok, err := u.Check(context.Background()); ok || err == nil {
		t.Fatal("installed a binary with a wrong checksum")
	}
	if b, _ := os.ReadFile(cur); string(b) != "old" {
		t.Fatal("binary changed")
	}
}

func TestCheckSkipsFailedCommit(t *testing.T) {
	dir := t.TempDir()
	cur := filepath.Join(dir, "hidekobot")
	os.WriteFile(cur, []byte("old"), 0o755)
	os.WriteFile(cur+".skip", []byte("abc123\n"), 0o644)
	newBin := []byte("#!/bin/sh\necho hidekobot abc123\n")
	gh := fakeGitHub(t, "abc123", artifact(t, newBin, sum(newBin)))
	u := &Updater{Repo: "o/r", Token: "tok", Binary: cur, Commit: "old", API: gh.URL, HTTP: gh.Client(), Log: slog.New(slog.NewTextHandler(io.Discard, nil))}
	if ok, _ := u.Check(context.Background()); ok {
		t.Fatal("installed a commit the guard had skipped")
	}
}
