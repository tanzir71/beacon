// Command releasepublish promotes an already checked release and proves its
// landing metadata as the final job after all builders/signers succeed.
// Do not run it during a publication hold.
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const maximumJSON = 1 << 20

type commandFunc func(context.Context, string, string, ...string) ([]byte, error)
type downloadFunc func(context.Context, string, string, int64) error

type publisher struct {
	source, temporary, repository, server, tag, sha string
	metadataTool, planTool                          string
	command                                         commandFunc
	download                                        downloadFunc
	pause                                           func(context.Context) error
}

type publicRelease struct {
	Draft       *bool      `json:"draft"`
	Prerelease  *bool      `json:"prerelease"`
	PublishedAt *time.Time `json:"published_at"`
}

func main() {
	if err := run(os.Args[1:]); err != nil && !errors.Is(err, flag.ErrHelp) {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(args []string) error {
	flags := flag.NewFlagSet("releasepublish", flag.ContinueOnError)
	metadata := flags.String("metadata-tool", "", "compiled scripts/releases executable")
	plan := flags.String("plan-tool", "", "compiled scripts/releaseplan executable")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() != 0 || *metadata == "" || *plan == "" {
		return errors.New("require --metadata-tool and --plan-tool")
	}
	metadataPath, err := filepath.Abs(*metadata)
	if err != nil {
		return err
	}
	planPath, err := filepath.Abs(*plan)
	if err != nil {
		return err
	}
	source, err := os.Getwd()
	if err != nil {
		return err
	}
	p := publisher{source: source, temporary: os.Getenv("RUNNER_TEMP"), repository: os.Getenv("GITHUB_REPOSITORY"), server: os.Getenv("GITHUB_SERVER_URL"), tag: os.Getenv("GITHUB_REF_NAME"), sha: os.Getenv("GITHUB_SHA"), metadataTool: metadataPath, planTool: planPath, command: execute, download: func(ctx context.Context, raw, output string, maximum int64) error {
		return downloadAnonymous(ctx, anonymousClient(), raw, output, maximum)
	}, pause: pause}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
	defer cancel()
	return p.publish(ctx)
}

func (p publisher) publish(ctx context.Context) (result error) {
	server, err := url.Parse(p.server)
	if err != nil || !httpsURL(server) || (server.Path != "" && server.Path != "/") || server.RawQuery != "" || server.Fragment != "" || !regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]*/[A-Za-z0-9][A-Za-z0-9_.-]*$`).MatchString(p.repository) || !regexp.MustCompile(`^[a-fA-F0-9]{40}(?:[a-fA-F0-9]{24})?$`).MatchString(p.sha) || p.temporary == "" {
		return errors.New("require a valid release repository, HTTPS server, source SHA and RUNNER_TEMP")
	}
	plan, err := p.command(ctx, p.source, p.planTool, "--tag", p.tag)
	if err != nil {
		return fmt.Errorf("release plan: %w", err)
	}
	var build struct {
		Prerelease *bool `json:"prerelease"`
	}
	if err := json.Unmarshal(plan, &build); err != nil || build.Prerelease == nil {
		return errors.New("release plan did not prove prerelease state")
	}
	for _, args := range [][]string{{"status", "--porcelain"}, {"rev-parse", "HEAD"}, {"rev-parse", "refs/tags/" + p.tag + "^{commit}"}} {
		data, err := p.command(ctx, p.source, "git", args...)
		if err != nil {
			return fmt.Errorf("verify source checkout: %w", err)
		}
		want := p.sha
		if args[0] == "status" {
			want = ""
		}
		if strings.TrimSpace(string(data)) != want {
			return errors.New("source must be clean and match both the release tag and GITHUB_SHA")
		}
	}
	origin, err := p.command(ctx, p.source, "git", "remote", "get-url", "origin")
	if err != nil || strings.TrimSuffix(strings.TrimSpace(string(origin)), ".git") != strings.TrimSuffix(p.server, "/")+"/"+p.repository {
		return errors.New("origin must identify the same release repository over HTTPS")
	}
	var repository struct {
		Private  *bool  `json:"private"`
		FullName string `json:"full_name"`
	}
	if err := p.api(ctx, "repos/"+p.repository, &repository); err != nil {
		return err
	}
	if repository.Private == nil || *repository.Private || repository.FullName != p.repository {
		return errors.New("release repository must be public")
	}
	var pages struct {
		Public  *bool                         `json:"public"`
		HTMLURL string                        `json:"html_url"`
		Source  struct{ Branch, Path string } `json:"source"`
	}
	if err := p.api(ctx, "repos/"+p.repository+"/pages", &pages); err != nil {
		return err
	}
	site, err := url.Parse(pages.HTMLURL)
	if err != nil || !httpsURL(site) || site.RawQuery != "" || site.Fragment != "" || pages.Public == nil || !*pages.Public || pages.Source.Branch != "main" || pages.Source.Path != "/docs" {
		return errors.New("require existing public Pages source main /docs and its HTTPS URL")
	}
	temporaryRoot, err := filepath.EvalSymlinks(p.temporary)
	if err != nil {
		return err
	}
	temporaryRoot, err = filepath.Abs(temporaryRoot)
	if err != nil {
		return err
	}
	temporary, err := os.MkdirTemp(temporaryRoot, "beacon-publish-")
	if err != nil {
		return err
	}
	if filepath.Dir(temporary) != temporaryRoot || !strings.HasPrefix(filepath.Base(temporary), "beacon-publish-") {
		return errors.New("temporary publication directory escaped RUNNER_TEMP")
	}
	// MkdirTemp returns the sole directory this invocation owns. Worktrees are
	// removed before their parent; no path comes from release records or Git.
	defer func() { result = errors.Join(result, os.RemoveAll(temporary)) }()
	worktree := filepath.Join(temporary, "main")
	if _, err := p.command(ctx, p.source, "git", "fetch", "--no-tags", "origin", "main"); err != nil {
		return fmt.Errorf("fetch metadata branch: %w", err)
	}
	if _, err := p.command(ctx, p.source, "git", "worktree", "add", "--detach", worktree, "origin/main"); err != nil {
		return fmt.Errorf("prepare metadata worktree: %w", err)
	}
	defer func() {
		// Cleanup must still run when the publication context has expired.
		cleanup, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		_, err := p.command(cleanup, p.source, "git", "worktree", "remove", "--force", worktree)
		result = errors.Join(result, err)
	}()
	if err := metadataDestination(worktree); err != nil {
		return err
	}
	authenticated := filepath.Join(temporary, "authenticated")
	anonymous := filepath.Join(temporary, "anonymous")
	for _, directory := range []string{authenticated, anonymous} {
		if err := os.Mkdir(directory, 0700); err != nil {
			return err
		}
	}
	record := filepath.Join(temporary, "release.json")
	state, err := p.release(ctx, record)
	if err != nil {
		return err
	}
	if _, err := p.command(ctx, p.source, "gh", "release", "download", p.tag, "--repo", p.repository, "--dir", authenticated); err != nil {
		return fmt.Errorf("download draft artifacts: %w", err)
	}
	metadataArgs := []string{"--release", record, "--artifacts", authenticated, "--repository", strings.TrimSuffix(p.server, "/") + "/" + p.repository, "--tag", p.tag}
	if _, err := p.command(ctx, p.source, p.metadataTool, append(append([]string{}, metadataArgs...), "--preflight")...); err != nil {
		return fmt.Errorf("draft artifact preflight: %w", err)
	}
	if state.Draft == nil {
		return errors.New("release has unknown draft state")
	}
	if *state.Draft {
		args := []string{"release", "edit", p.tag, "--repo", p.repository, "--draft=false", "--prerelease=" + strconv.FormatBool(*build.Prerelease), "--latest=" + strconv.FormatBool(!*build.Prerelease), "--verify-tag"}
		if _, err := p.command(ctx, p.source, "gh", args...); err != nil {
			return fmt.Errorf("promote checked release: %w", err)
		}
		state, err = p.release(ctx, record)
		if err != nil {
			return err
		}
	}
	if state.Draft == nil || *state.Draft || state.Prerelease == nil || *state.Prerelease != *build.Prerelease {
		return errors.New("release promotion did not prove the planned public release state")
	}
	if err := p.requireNewerMetadata(ctx, filepath.Join(worktree, "docs", "releases.json"), state.PublishedAt); err != nil {
		return err
	}
	candidate := filepath.Join(temporary, "candidate.json")
	if _, err := p.command(ctx, p.source, p.metadataTool, append(append([]string{}, metadataArgs...), "--output", candidate)...); err != nil {
		return fmt.Errorf("published metadata: %w", err)
	}
	data, err := os.ReadFile(candidate) // #nosec G304 -- output inside this invocation's temporary directory.
	if err != nil {
		return err
	}
	var document struct {
		Assets []struct {
			URL  string `json:"url"`
			Size int64  `json:"size"`
		} `json:"assets"`
	}
	if err := json.Unmarshal(data, &document); err != nil || len(document.Assets) == 0 {
		return errors.New("producer returned invalid metadata")
	}
	for _, asset := range document.Assets {
		parsed, err := url.Parse(asset.URL)
		if err != nil || !httpsURL(parsed) || asset.Size <= 0 {
			return errors.New("producer returned invalid artifact URL or size")
		}
		if err := p.download(ctx, asset.URL, filepath.Join(anonymous, filepath.Base(parsed.Path)), asset.Size); err != nil {
			return fmt.Errorf("prove anonymous artifact: %w", err)
		}
	}
	// Re-read the record so an intervening asset replacement cannot be committed
	// using the old digest, state or publication date.
	if _, err := p.release(ctx, record); err != nil {
		return err
	}
	metadataArgs[3] = anonymous
	verified := filepath.Join(temporary, "verified.json")
	if _, err := p.command(ctx, p.source, p.metadataTool, append(append([]string{}, metadataArgs...), "--output", verified)...); err != nil {
		return fmt.Errorf("verify anonymous artifact bytes: %w", err)
	}
	if err := sameFile(verified, data); err != nil {
		return fmt.Errorf("release changed during verification: %w", err)
	}
	destination := filepath.Join(worktree, "docs", "releases.json")
	if _, err := p.command(ctx, p.source, p.metadataTool, append(metadataArgs, "--output", destination)...); err != nil {
		return fmt.Errorf("write verified metadata: %w", err)
	}
	if err := sameFile(destination, data); err != nil {
		return err
	}
	diff, err := p.command(ctx, worktree, "git", "status", "--porcelain")
	if err != nil {
		return err
	}
	needsCommit := false
	if strings.TrimSpace(string(diff)) != "" {
		if strings.TrimSpace(string(diff)) != "M docs/releases.json" {
			return errors.New("metadata worktree contains unrelated changes")
		}
		if _, err := p.command(ctx, worktree, "git", "add", "--", "docs/releases.json"); err != nil {
			return err
		}
		staged, err := p.command(ctx, worktree, "git", "diff", "--cached", "--name-only")
		if err != nil {
			return err
		}
		// A CRLF checkout may report a worktree change that disappears when Git
		// stages the canonical LF JSON. Reruns compare the actual committed blob.
		needsCommit = strings.TrimSpace(string(staged)) != ""
		if needsCommit {
			if strings.TrimSpace(string(staged)) != "docs/releases.json" {
				return errors.New("metadata index contains unrelated changes")
			}
			if _, err := p.command(ctx, worktree, "git", "-c", "user.name=Beacon release", "-c", "user.email=release@"+server.Hostname(), "commit", "-m", "Update verified release metadata for "+p.tag, "--", "docs/releases.json"); err != nil {
				return fmt.Errorf("commit metadata: %w", err)
			}
		}
	}
	blob, err := p.command(ctx, worktree, "git", "show", "HEAD:docs/releases.json")
	if err != nil || !bytes.Equal(blob, data) {
		return errors.New("metadata commit does not contain the exact verified JSON")
	}
	commit, err := p.command(ctx, worktree, "git", "rev-parse", "HEAD")
	if err != nil {
		return err
	}
	if needsCommit {
		if _, err := p.command(ctx, worktree, "git", "push", "origin", "HEAD:main"); err != nil {
			return fmt.Errorf("push metadata without force: %w", err)
		}
	}
	if _, err := p.command(ctx, p.source, "gh", "api", "repos/"+p.repository+"/pages/builds", "--method", "POST"); err != nil {
		return fmt.Errorf("request explicit Pages build: %w", err)
	}
	if err := p.waitForPages(ctx, strings.TrimSpace(string(commit))); err != nil {
		return err
	}
	live := filepath.Join(temporary, "live.json")
	if err := p.download(ctx, strings.TrimSuffix(pages.HTMLURL, "/")+"/releases.json", live, 128*1024); err != nil {
		return fmt.Errorf("read public metadata: %w", err)
	}
	if err := sameFile(live, data); err != nil {
		return fmt.Errorf("public metadata does not match its verified commit: %w", err)
	}
	return nil
}

func (p publisher) api(ctx context.Context, endpoint string, value any) error {
	data, err := p.command(ctx, p.source, "gh", "api", endpoint)
	if err != nil {
		return fmt.Errorf("read release API: %w", err)
	}
	if len(data) > maximumJSON {
		return errors.New("API record exceeds 1 MiB")
	}
	if err := json.Unmarshal(data, value); err != nil {
		return fmt.Errorf("parse release API record: %w", err)
	}
	return nil
}

func (p publisher) requireNewerMetadata(ctx context.Context, path string, published *time.Time) error {
	if published == nil || published.IsZero() {
		return errors.New("published release has no date")
	}
	data, err := os.ReadFile(path) // #nosec G304 -- verified regular file in the owned main worktree.
	if err != nil {
		return err
	}
	if string(bytes.TrimSpace(data)) == "null" {
		return nil
	}
	var current struct {
		Version string `json:"version"`
	}
	if len(data) > 128*1024 || json.Unmarshal(data, &current) != nil || current.Version == "" {
		return errors.New("existing metadata is invalid; refusing to overwrite it")
	}
	if current.Version == strings.TrimPrefix(p.tag, "v") {
		return nil
	}
	tag := current.Version
	if tag != "u1-complete" && !regexp.MustCompile(`^b[0-9]-complete$`).MatchString(tag) {
		tag = "v" + tag
	}
	if _, err := p.command(ctx, p.source, p.planTool, "--tag", tag); err != nil {
		return fmt.Errorf("existing metadata tag: %w", err)
	}
	var previous struct {
		Tag         string     `json:"tag_name"`
		Draft       *bool      `json:"draft"`
		PublishedAt *time.Time `json:"published_at"`
	}
	if err := p.api(ctx, "repos/"+p.repository+"/releases/tags/"+tag, &previous); err != nil {
		return err
	}
	if previous.Tag != tag || previous.Draft == nil || *previous.Draft || previous.PublishedAt == nil || previous.PublishedAt.IsZero() {
		return errors.New("cannot prove the existing metadata release date")
	}
	if !published.After(*previous.PublishedAt) {
		return errors.New("refusing to replace newer release metadata with an older or equal-date release")
	}
	return nil
}

func (p publisher) release(ctx context.Context, output string) (publicRelease, error) {
	// The tag REST endpoint can return 404 for a draft. Resolve its ID through
	// gh's draft-aware lookup, then fetch the REST record within this repository.
	address, err := p.command(ctx, p.source, "gh", "release", "view", p.tag, "--repo", p.repository, "--json", "apiUrl", "--jq", ".apiUrl")
	if err != nil {
		return publicRelease{}, fmt.Errorf("resolve release ID: %w", err)
	}
	parsed, err := url.Parse(strings.TrimSpace(string(address)))
	if err != nil || len(address) > 4096 || !httpsURL(parsed) || parsed.RawQuery != "" || parsed.Fragment != "" {
		return publicRelease{}, errors.New("release lookup did not return a valid API identity")
	}
	match := regexp.MustCompile(`/repos/` + regexp.QuoteMeta(p.repository) + `/releases/([1-9][0-9]*)$`).FindStringSubmatch(parsed.Path)
	if match == nil {
		return publicRelease{}, errors.New("release API identity does not belong to this repository")
	}
	data, err := p.command(ctx, p.source, "gh", "api", "repos/"+p.repository+"/releases/"+match[1])
	if err != nil {
		return publicRelease{}, fmt.Errorf("read release: %w", err)
	}
	var state publicRelease
	if len(data) > maximumJSON {
		return state, errors.New("release record exceeds 1 MiB")
	}
	if err := json.Unmarshal(data, &state); err != nil {
		return state, err
	}
	return state, os.WriteFile(output, data, 0600) // #nosec G306 -- private release record in owned temporary directory.
}

func (p publisher) waitForPages(ctx context.Context, commit string) error {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	for attempt := 0; attempt < 60; attempt++ {
		var build struct {
			Commit, Status string
			Error          struct{ Message string }
		}
		if err := p.api(ctx, "repos/"+p.repository+"/pages/builds/latest", &build); err != nil {
			return err
		}
		if build.Commit == commit {
			if build.Status == "built" && build.Error.Message == "" {
				return nil
			}
			if build.Status != "queued" && build.Status != "building" {
				return errors.New("pages build failed for the metadata commit")
			}
		}
		if attempt < 59 {
			if err := p.pause(ctx); err != nil {
				return err
			}
		}
	}
	return errors.New("pages did not build the exact metadata commit within five minutes")
}

func metadataDestination(worktree string) error {
	for _, entry := range []struct {
		name      string
		directory bool
	}{{"docs", true}, {filepath.Join("docs", "releases.json"), false}} {
		info, err := os.Lstat(filepath.Join(worktree, entry.name))
		if err != nil {
			return err
		}
		if (entry.directory && !info.IsDir()) || (!entry.directory && !info.Mode().IsRegular()) || info.Mode()&os.ModeSymlink != 0 {
			return errors.New("metadata destination must be an existing regular file inside docs, without symlinks")
		}
	}
	return nil
}

func sameFile(path string, expected []byte) error {
	actual, err := os.ReadFile(path) // #nosec G304 -- caller supplies only owned temporary paths.
	if err != nil {
		return err
	}
	if !bytes.Equal(actual, expected) {
		return errors.New("metadata bytes differ")
	}
	return nil
}

func pause(ctx context.Context) error {
	timer := time.NewTimer(5 * time.Second)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

// Command errors omit output and arguments: runner authentication must never be
// copied into diagnostics. API stdout is separately bounded before parsing.
func execute(ctx context.Context, dir, name string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, name, args...) // #nosec G204 -- fixed tools or explicit compiled helper path; argv never uses a shell.
	cmd.Dir = dir
	var output boundedOutput
	cmd.Stdout = &output
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("release command failed: %w", err)
	}
	return output.buffer.Bytes(), nil
}

type boundedOutput struct{ buffer bytes.Buffer }

func (b *boundedOutput) Write(data []byte) (int, error) {
	if len(data) > maximumJSON-b.buffer.Len() {
		return 0, errors.New("command output exceeds 1 MiB")
	}
	return b.buffer.Write(data)
}

func httpsURL(parsed *url.URL) bool {
	return parsed != nil && parsed.Scheme == "https" && parsed.Host != "" && parsed.User == nil
}

func anonymousClient() *http.Client {
	return &http.Client{Timeout: 2 * time.Minute, CheckRedirect: func(request *http.Request, via []*http.Request) error {
		if len(via) > 3 || !httpsURL(request.URL) {
			return errors.New("anonymous download redirect is unsafe or exceeds three redirects")
		}
		for _, header := range []string{"Authorization", "Cookie", "Referer"} {
			request.Header.Del(header)
		}
		return nil
	}}
}

func downloadAnonymous(ctx context.Context, client *http.Client, raw, output string, maximum int64) error {
	parsed, err := url.Parse(raw)
	if err != nil || !httpsURL(parsed) || maximum <= 0 || maximum > 1<<53-1 {
		return errors.New("invalid anonymous URL or size limit")
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, raw, nil)
	if err != nil {
		return err
	}
	response, err := client.Do(request) // #nosec G704 -- release URLs validated by the offline producer; Pages URL comes from the verified repository API.
	if err != nil {
		return errors.New("anonymous HTTPS download failed")
	}
	defer func() { _ = response.Body.Close() }()
	if response.StatusCode != http.StatusOK || response.ContentLength > maximum {
		return errors.New("anonymous download was not HTTP 200 within its size bound")
	}
	file, err := os.OpenFile(output, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600) // #nosec G304 -- new file inside invocation-owned temporary directory.
	if err != nil {
		return err
	}
	count, copyErr := io.Copy(file, io.LimitReader(response.Body, maximum+1))
	if err := errors.Join(copyErr, file.Close()); err != nil {
		return err
	}
	if count > maximum {
		return errors.New("anonymous download exceeds its size bound")
	}
	return nil
}
