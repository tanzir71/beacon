package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

type publishFixture struct {
	root, remote, temp, metadata, plan, original string
	record                                       map[string]any
	mode                                         string
	promoted, pushed, pages                      int
	operations                                   []string
	t                                            *testing.T
}

func gitFixture(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.CommandContext(context.Background(), "git", args...) // #nosec G204 -- fixture-owned argv, no shell or network remote.
	cmd.Dir = dir
	data, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("fixture git %v: %s %v", args, data, err)
	}
	return strings.TrimSpace(string(data))
}

func buildPublishTools(t *testing.T) (string, string) {
	t.Helper()
	dir := t.TempDir()
	paths := []string{filepath.Join(dir, "metadata"), filepath.Join(dir, "plan")}
	if runtime.GOOS == "windows" {
		for i := range paths {
			paths[i] += ".exe"
		}
	}
	for i, pkg := range []string{"../releases", "../releaseplan"} {
		cmd := exec.CommandContext(context.Background(), "go", "build", "-o", paths[i], pkg) // #nosec G204 -- fixed local packages and test-owned output paths.
		if data, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("build fixture tool: %s %v", data, err)
		}
	}
	return paths[0], paths[1]
}

func newPublishFixture(t *testing.T, metadata, plan, mode string) *publishFixture {
	t.Helper()
	f := &publishFixture{t: t, root: t.TempDir(), remote: t.TempDir(), temp: t.TempDir(), metadata: metadata, plan: plan, mode: mode}
	gitFixture(t, f.remote, "init", "--bare", "--initial-branch=main")
	gitFixture(t, f.root, "init", "--initial-branch=main")
	gitFixture(t, f.root, "config", "user.name", "Fixture")
	gitFixture(t, f.root, "config", "user.email", "fixture@example.test")
	if err := os.Mkdir(filepath.Join(f.root, "docs"), 0700); err != nil {
		t.Fatal(err)
	}
	initialMetadata := "null\n"
	if mode == "older published release retry" {
		initialMetadata = "{\"version\":\"9.0.0\"}\n"
	}
	if mode == "replaces older metadata" {
		initialMetadata = "{\"version\":\"0.0.9\"}\n"
	}
	if err := os.WriteFile(filepath.Join(f.root, "docs", "releases.json"), []byte(initialMetadata), 0600); err != nil {
		t.Fatal(err)
	}
	gitFixture(t, f.root, "add", ".")
	gitFixture(t, f.root, "commit", "-m", "fixture baseline")
	gitFixture(t, f.root, "tag", "v0.1.0")
	gitFixture(t, f.root, "remote", "add", "origin", f.remote)
	gitFixture(t, f.root, "push", "origin", "main")
	f.original = gitFixture(t, f.root, "rev-parse", "HEAD")
	hash := sha256.Sum256([]byte("fixture artifact"))
	name := "beacon_0.1.0_linux_amd64.tar.gz"
	f.record = map[string]any{"tag_name": "v0.1.0", "draft": true, "prerelease": true, "published_at": nil, "html_url": "https://example.test/owner/beacon/releases/tag/v0.1.0", "assets": []map[string]any{{"name": name, "state": "uploaded", "size": len("fixture artifact"), "digest": "sha256:" + hex.EncodeToString(hash[:]), "browser_download_url": "https://example.test/owner/beacon/releases/download/v0.1.0/" + name}}}
	if mode == "older published release retry" {
		f.record["draft"], f.record["published_at"] = false, "2026-11-25T12:00:00Z"
	}
	return f
}

func (f *publishFixture) command(ctx context.Context, dir, name string, args ...string) ([]byte, error) {
	f.operations = append(f.operations, name+" "+strings.Join(args, " "))
	if name != "gh" {
		if name == "git" && len(args) == 3 && args[0] == "remote" && args[1] == "get-url" {
			return []byte("https://example.test/owner/beacon.git\n"), nil
		}
		if name == "git" && len(args) > 0 && args[0] == "push" {
			if f.mode == "push conflict" {
				other := f.t.TempDir()
				gitFixture(f.t, other, "clone", f.remote, ".")
				gitFixture(f.t, other, "config", "user.name", "Concurrent fixture")
				gitFixture(f.t, other, "config", "user.email", "fixture@example.test")
				if err := os.WriteFile(filepath.Join(other, "other.txt"), []byte("concurrent update\n"), 0600); err != nil {
					f.t.Fatal(err)
				}
				gitFixture(f.t, other, "add", "other.txt")
				gitFixture(f.t, other, "commit", "-m", "concurrent fixture update")
				gitFixture(f.t, other, "push", "origin", "main")
				return execute(ctx, dir, name, args...)
			}
			f.pushed++
		}
		return execute(ctx, dir, name, args...)
	}
	marshal := func(v any) ([]byte, error) { return json.Marshal(v) }
	if len(args) >= 2 && args[0] == "api" {
		switch args[1] {
		case "repos/owner/beacon":
			return marshal(map[string]any{"full_name": "owner/beacon", "private": f.mode == "private repository"})
		case "repos/owner/beacon/pages":
			branch := "main"
			path := "/docs"
			if f.mode == "wrong Pages source" {
				branch = "other"
			}
			if f.mode == "root Pages source" {
				path = "/"
			}
			return marshal(map[string]any{"public": true, "html_url": "https://pages.example.test/beacon/", "source": map[string]string{"branch": branch, "path": path}})
		case "repos/owner/beacon/releases/123":
			return marshal(f.record)
		case "repos/owner/beacon/releases/tags/v9.0.0":
			return marshal(map[string]any{"tag_name": "v9.0.0", "draft": false, "published_at": "2026-11-26T12:00:00Z"})
		case "repos/owner/beacon/releases/tags/v0.0.9":
			return marshal(map[string]any{"tag_name": "v0.0.9", "draft": false, "published_at": "2026-11-24T12:00:00Z"})
		case "repos/owner/beacon/pages/builds":
			f.pages++
			return marshal(map[string]string{"status": "queued"})
		case "repos/owner/beacon/pages/builds/latest":
			commit := gitFixture(f.t, f.remote, "rev-parse", "main")
			status := "built"
			if f.mode == "Pages error" {
				status = "errored"
			}
			if f.mode == "Pages never builds" {
				status = "queued"
			}
			if f.mode == "wrong Pages commit" {
				commit = f.original
			}
			return marshal(map[string]any{"status": status, "commit": commit, "error": map[string]string{"message": ""}})
		}
	}
	if len(args) >= 3 && args[0] == "release" {
		switch args[1] {
		case "view":
			return []byte("https://api.example.test/repos/owner/beacon/releases/123\n"), nil
		case "download":
			for i, arg := range args {
				if arg == "--dir" && i+1 < len(args) {
					body := "fixture artifact"
					if f.mode == "bad draft bytes" {
						body = "corrupt artifact"
					}
					err := os.WriteFile(filepath.Join(args[i+1], "beacon_0.1.0_linux_amd64.tar.gz"), []byte(body), 0600)
					return nil, err
				}
			}
		case "edit":
			f.promoted++
			if f.mode != "promotion stayed draft" {
				f.record["draft"], f.record["published_at"] = false, "2026-11-25T12:00:00Z"
			}
			return nil, nil
		}
	}
	return nil, fmt.Errorf("unexpected fixture command %s %v", name, args)
}

func (f *publishFixture) download(_ context.Context, raw, output string, maximum int64) error {
	f.operations = append(f.operations, "anonymous "+raw)
	data := []byte("fixture artifact")
	if raw == "https://pages.example.test/beacon/releases.json" {
		data = []byte(gitFixture(f.t, f.remote, "show", "main:docs/releases.json") + "\n")
		if f.mode == "stale public metadata" {
			data = []byte("null\n")
		}
	} else if f.mode == "bad anonymous bytes" {
		data = []byte("corrupt artifact")
	}
	if f.mode == "asset replaced during proof" {
		f.record["assets"].([]map[string]any)[0]["digest"] = "sha256:" + strings.Repeat("0", 64)
	}
	if int64(len(data)) > maximum {
		return errors.New("fixture exceeds bound")
	}
	return os.WriteFile(output, data, 0600)
}

func (f *publishFixture) publish() error {
	p := publisher{source: f.root, temporary: f.temp, repository: "owner/beacon", server: "https://example.test", tag: "v0.1.0", sha: f.original, metadataTool: f.metadata, planTool: f.plan, command: f.command, download: f.download, pause: func(context.Context) error { return nil }}
	return p.publish(context.Background())
}

func TestPublicationOrdersRealMetadataCommitAndPublicProof(t *testing.T) {
	metadata, plan := buildPublishTools(t)
	f := newPublishFixture(t, metadata, plan, "")
	if err := f.publish(); err != nil {
		t.Fatal(err)
	}
	if f.promoted != 1 || f.pushed != 1 || f.pages != 1 {
		t.Fatalf("publication counts: %d %d %d", f.promoted, f.pushed, f.pages)
	}
	committed := gitFixture(t, f.remote, "show", "main:docs/releases.json")
	if !strings.Contains(committed, `"sha256":`) || !strings.Contains(committed, `"version": "0.1.0"`) {
		t.Fatalf("unverified metadata commit: %s", committed)
	}
	files := gitFixture(t, f.remote, "diff-tree", "--no-commit-id", "--name-only", "-r", "main")
	if files != "docs/releases.json" {
		t.Fatalf("unexpected committed files: %s", files)
	}
	if got := gitFixture(t, f.root, "rev-parse", "HEAD"); got != f.original {
		t.Fatal("publication changed the source checkout")
	}
	joined := strings.Join(f.operations, "\n")
	for _, pair := range [][2]string{{"--preflight", "gh release edit"}, {"anonymous https://example.test/", "git push"}, {"git push", "repos/owner/beacon/pages/builds --method POST"}, {"pages/builds/latest", "anonymous https://pages.example.test/"}} {
		if a, b := strings.Index(joined, pair[0]), strings.Index(joined, pair[1]); a < 0 || b < 0 || a >= b {
			t.Fatalf("incorrect publication order %v:\n%s", pair, joined)
		}
	}
	if err := f.publish(); err != nil {
		t.Fatalf("verified rerun: %v", err)
	}
	if f.promoted != 1 || f.pushed != 1 || f.pages != 2 {
		t.Fatal("rerun churned release or metadata commit")
	}
	entries, err := os.ReadDir(f.temp)
	if err != nil || len(entries) != 0 {
		t.Fatalf("temporary worktree leaked: %v %v", entries, err)
	}
}

func TestPublicationReplacesOlderMetadata(t *testing.T) {
	metadata, plan := buildPublishTools(t)
	f := newPublishFixture(t, metadata, plan, "replaces older metadata")
	if err := f.publish(); err != nil {
		t.Fatal(err)
	}
	if f.pushed != 1 || !strings.Contains(gitFixture(t, f.remote, "show", "main:docs/releases.json"), `"version": "0.1.0"`) {
		t.Fatal("newer verified release did not update metadata")
	}
}

func TestPublicationFailuresDoNotAdvertiseUnverifiedRelease(t *testing.T) {
	metadata, plan := buildPublishTools(t)
	for _, tc := range []struct {
		mode             string
		promoted, pushed int
	}{
		{"private repository", 0, 0}, {"wrong Pages source", 0, 0}, {"root Pages source", 0, 0}, {"bad draft bytes", 0, 0},
		{"promotion stayed draft", 1, 0}, {"bad anonymous bytes", 1, 0}, {"push conflict", 1, 0},
		{"asset replaced during proof", 1, 0},
		{"older published release retry", 0, 0},
		{"Pages error", 1, 1}, {"Pages never builds", 1, 1}, {"wrong Pages commit", 1, 1}, {"stale public metadata", 1, 1},
	} {
		t.Run(tc.mode, func(t *testing.T) {
			f := newPublishFixture(t, metadata, plan, tc.mode)
			if err := f.publish(); err == nil {
				t.Fatal("unproven publication reported success")
			}
			if f.promoted != tc.promoted || f.pushed != tc.pushed {
				t.Fatalf("side effects: promotion %d push %d", f.promoted, f.pushed)
			}
			if tc.pushed == 0 && gitFixture(t, f.remote, "show", "main:docs/releases.json") != gitFixture(t, f.remote, "show", f.original+":docs/releases.json") {
				t.Fatal("failure changed remote metadata")
			}
			if gitFixture(t, f.root, "status", "--porcelain") != "" {
				t.Fatal("failure changed source checkout")
			}
			entries, err := os.ReadDir(f.temp)
			if err != nil || len(entries) != 0 {
				t.Fatalf("failure leaked temporary worktree: %v %v", entries, err)
			}
		})
	}
}

func TestAnonymousDownloadClearsHeadersAndBoundsResponse(t *testing.T) {
	t.Setenv("GH_TOKEN", "fixture-private-token")
	t.Setenv("GITHUB_TOKEN", "fixture-private-token")
	requests := 0
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		for _, header := range []string{"Authorization", "Cookie", "Referer"} {
			if r.Header.Get(header) != "" {
				t.Errorf("anonymous request sent %s", header)
			}
		}
		if r.URL.Path == "/redirect" {
			http.Redirect(w, r, "/body", http.StatusFound)
			return
		}
		if r.URL.Path == "/missing" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		if r.URL.Path == "/stream" {
			w.(http.Flusher).Flush()
		}
		if r.URL.Path == "/loop" {
			http.Redirect(w, r, "/loop", http.StatusFound)
			return
		}
		if r.URL.Path == "/insecure" {
			http.Redirect(w, r, "http://example.test/body", http.StatusFound)
			return
		}
		_, _ = w.Write([]byte("fixture"))
	}))
	defer server.Close()
	client := anonymousClient()
	client.Transport = server.Client().Transport
	for _, tc := range []struct {
		path string
		size int64
		fail bool
	}{{"/redirect", 7, false}, {"/body", 6, true}, {"/stream", 6, true}, {"/missing", 7, true}, {"/loop", 7, true}, {"/insecure", 7, true}} {
		output := filepath.Join(t.TempDir(), "body")
		err := downloadAnonymous(context.Background(), client, server.URL+tc.path, output, tc.size)
		if (err != nil) != tc.fail {
			t.Fatalf("download %s: %v", tc.path, err)
		}
	}
	if requests != 10 {
		t.Fatalf("requests = %d", requests)
	}
	for _, target := range []string{"http://example.test/file", "https://user:pass@example.test/file"} {
		if err := downloadAnonymous(context.Background(), client, target, filepath.Join(t.TempDir(), "body"), 7); err == nil {
			t.Fatal("unsafe anonymous URL accepted")
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Nanosecond)
	defer cancel()
	if err := downloadAnonymous(ctx, client, server.URL+"/body", filepath.Join(t.TempDir(), "body"), 7); err == nil {
		t.Fatal("ignored cancellation")
	}
}

func TestCommandOutputCannotBypassBoundThroughReaderFrom(t *testing.T) {
	var output boundedOutput
	reader := struct{ io.Reader }{strings.NewReader(strings.Repeat("x", maximumJSON+1))}
	if _, err := io.Copy(&output, reader); err == nil {
		t.Fatal("oversized command output accepted")
	}
	if output.buffer.Len() > maximumJSON {
		t.Fatal("output bound was bypassed")
	}
}

func TestPublicationRejectsWrongSourceBeforeNetwork(t *testing.T) {
	metadata, plan := buildPublishTools(t)
	for _, mode := range []string{"dirty", "wrong SHA", "wrong origin", "invalid tag"} {
		t.Run(mode, func(t *testing.T) {
			f := newPublishFixture(t, metadata, plan, "")
			p := publisher{source: f.root, temporary: f.temp, repository: "owner/beacon", server: "https://example.test", tag: "v0.1.0", sha: f.original, metadataTool: metadata, planTool: plan, command: f.command, download: f.download, pause: func(context.Context) error { return nil }}
			switch mode {
			case "dirty":
				if err := os.WriteFile(filepath.Join(f.root, "unexpected"), []byte("dirty"), 0600); err != nil {
					t.Fatal(err)
				}
			case "wrong SHA":
				p.sha = strings.Repeat("0", 40)
			case "invalid tag":
				p.tag = "v01.2.3"
			case "wrong origin":
				p.command = func(ctx context.Context, dir, name string, args ...string) ([]byte, error) {
					if name == "git" && len(args) == 3 && args[0] == "remote" {
						return []byte("https://other.example.test/owner/beacon.git"), nil
					}
					return f.command(ctx, dir, name, args...)
				}
			}
			if err := p.publish(context.Background()); err == nil {
				t.Fatal("invalid source accepted")
			}
			for _, operation := range f.operations {
				if strings.HasPrefix(operation, "gh ") {
					t.Fatal("invalid source reached release API")
				}
			}
		})
	}
}
