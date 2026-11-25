// Command releasedraft proves an existing draft, or creates one only after a
// successful complete release listing proves the tag absent. It never publishes
// a release or uploads assets. Do not run it during a remote-change hold.
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"time"
)

const maximumListBytes = 8 << 20

type commandFunc func(context.Context, string, ...string) ([]byte, error)
type releaseState struct {
	Tag        string `json:"tag_name"`
	Draft      *bool  `json:"draft"`
	Prerelease *bool  `json:"prerelease"`
}

func main() {
	if err := run(os.Args[1:]); err != nil && !errors.Is(err, flag.ErrHelp) {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(args []string) error {
	flags := flag.NewFlagSet("releasedraft", flag.ContinueOnError)
	repository := flags.String("repository", "", "owner/repository")
	tag := flags.String("tag", "", "validated release tag")
	create := flags.Bool("create", false, "create a missing draft, never a public release")
	prerelease := flags.Bool("prerelease", false, "expected planned prerelease state")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() != 0 {
		return errors.New("unexpected draft guard arguments")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	return guard(ctx, *repository, *tag, *create, *prerelease, execute)
}

func guard(ctx context.Context, repository, tag string, create, prerelease bool, command commandFunc) error {
	if !regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]*/[A-Za-z0-9][A-Za-z0-9_.-]*$`).MatchString(repository) || !regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9.+_-]{0,63}$`).MatchString(tag) {
		return errors.New("require a valid repository and release tag")
	}
	found, err := check(ctx, repository, tag, prerelease, command)
	if err != nil {
		return err
	}
	if found {
		return nil
	}
	if !create {
		return errors.New("upload requires an existing draft release")
	}
	if _, err := command(ctx, "gh", "release", "create", tag, "--repo", repository, "--draft", "--prerelease="+strconv.FormatBool(prerelease), "--latest=false", "--verify-tag", "--generate-notes"); err != nil {
		return fmt.Errorf("create verified-tag draft: %w", err)
	}
	found, err = check(ctx, repository, tag, prerelease, command)
	if err != nil {
		return err
	}
	if !found {
		return errors.New("draft creation did not prove an existing draft")
	}
	return nil
}

func check(ctx context.Context, repository, tag string, prerelease bool, command commandFunc) (bool, error) {
	data, err := command(ctx, "gh", "api", "repos/"+repository+"/releases?per_page=100", "--paginate", "--slurp")
	if err != nil {
		return false, fmt.Errorf("cannot prove complete release list: %w", err)
	}
	if len(data) > maximumListBytes {
		return false, errors.New("release list exceeds 8 MiB")
	}
	var pages [][]releaseState
	if err := json.Unmarshal(data, &pages); err != nil {
		return false, fmt.Errorf("invalid paginated release list: %w", err)
	}
	if len(pages) == 0 || len(pages) > 256 {
		return false, errors.New("release listing has unknown or excessive page count")
	}
	found := false
	for _, page := range pages {
		if page == nil {
			return false, errors.New("release listing contains an unknown page")
		}
		for _, release := range page {
			if release.Tag == "" {
				return false, errors.New("release listing contains an unknown tag")
			}
			if release.Tag != tag {
				continue
			}
			if found || release.Draft == nil || !*release.Draft || release.Prerelease == nil || *release.Prerelease != prerelease {
				return false, errors.New("refusing artifact mutation: release is public, duplicated or has unproven planned draft state")
			}
			found = true
		}
	}
	return found, nil
}

type boundedOutput struct{ buffer bytes.Buffer }

func (b *boundedOutput) Write(data []byte) (int, error) {
	if len(data) > maximumListBytes-b.buffer.Len() {
		return 0, errors.New("release command output exceeds 8 MiB")
	}
	return b.buffer.Write(data)
}

func execute(ctx context.Context, name string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, name, args...) // #nosec G204 -- fixed gh executable, validated repository/tag and separate argv; no shell.
	var output boundedOutput
	cmd.Stdout = &output
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("release command failed: %w", err)
	}
	return output.buffer.Bytes(), nil
}
