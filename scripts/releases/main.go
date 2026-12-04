// Command releases builds landing metadata from a published release record and
// the actual downloaded artifacts. It performs no network or publishing action.
package main

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

const maximumRecordBytes = 1 << 20

var (
	tagPattern      = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9.+_-]{0,63}$`)
	repositoryPart  = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]*$`)
	artifactPattern = regexp.MustCompile(`^beacon[-_][A-Za-z0-9.+_-]+[-_](windows|linux|darwin)[-_](amd64|arm64)(?:[-_]setup)?\.(tar\.gz|zip|exe|deb|rpm)$`)
)

type releaseRecord struct {
	Tag         string        `json:"tag_name"`
	Draft       *bool         `json:"draft"`
	PublishedAt *time.Time    `json:"published_at"`
	HTMLURL     string        `json:"html_url"`
	Assets      []recordAsset `json:"assets"`
}

type recordAsset struct {
	Name   string `json:"name"`
	State  string `json:"state"`
	Size   int64  `json:"size"`
	Digest string `json:"digest"`
	URL    string `json:"browser_download_url"`
}

type document struct {
	Version string          `json:"version"`
	Date    string          `json:"date"`
	Assets  []documentAsset `json:"assets"`
}

type documentAsset struct {
	OS     string `json:"os"`
	Arch   string `json:"arch"`
	Kind   string `json:"kind"`
	URL    string `json:"url"`
	Size   int64  `json:"size"`
	SHA256 string `json:"sha256"`
}

func main() {
	if err := run(os.Args[1:]); err != nil && !errors.Is(err, flag.ErrHelp) {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(arguments []string) error {
	flags := flag.NewFlagSet("releases", flag.ContinueOnError)
	recordPath := flags.String("release", "", "GitHub REST release JSON record")
	artifacts := flags.String("artifacts", "", "directory containing downloaded release artifacts")
	repository := flags.String("repository", "", "expected HTTPS repository URL")
	tag := flags.String("tag", "", "expected published release tag")
	output := flags.String("output", "", "output metadata file in an existing directory")
	preflight := flags.Bool("preflight", false, "verify draft artifact bytes without producing metadata")
	if err := flags.Parse(arguments); err != nil {
		return err
	}
	if flags.NArg() != 0 || *recordPath == "" || *artifacts == "" || *repository == "" || !tagPattern.MatchString(*tag) || strings.TrimPrefix(*tag, "v") == "" || (!*preflight && *output == "") || (*preflight && *output != "") {
		return errors.New("require --release, --artifacts, --repository, --tag and either --output or --preflight")
	}
	repo, err := url.Parse(*repository)
	if err != nil || repo.Scheme != "https" || repo.Host == "" || repo.User != nil || repo.RawQuery != "" || repo.Fragment != "" {
		return errors.New("repository must be an HTTPS repository URL without credentials, query or fragment")
	}
	repo.Path = strings.TrimSuffix(repo.Path, "/")
	parts := strings.Split(strings.TrimPrefix(repo.Path, "/"), "/")
	if len(parts) != 2 || !repositoryPart.MatchString(parts[0]) || !repositoryPart.MatchString(parts[1]) {
		return errors.New("repository URL must identify one owner and repository")
	}
	record, err := readRecord(*recordPath)
	if err != nil {
		return err
	}
	if record.Tag != *tag || record.Draft == nil {
		return errors.New("release record must prove this repository, tag and draft state")
	}
	urlTag := *tag
	// GitHub assigns an opaque URL alias to drafts. It is valid only for
	// output-free preflight; published metadata must retain the canonical tag.
	if *preflight && *record.Draft && !matchesURL(record.HTMLURL, repo, repo.Path+"/releases/tag/"+urlTag) {
		parsed, err := url.Parse(record.HTMLURL)
		if err != nil {
			return errors.New("invalid draft release URL")
		}
		urlTag = strings.TrimPrefix(parsed.Path, repo.Path+"/releases/tag/")
		if !regexp.MustCompile(`^untagged-[a-f0-9]{20,64}$`).MatchString(urlTag) {
			return errors.New("invalid draft release URL alias")
		}
	}
	if !matchesURL(record.HTMLURL, repo, repo.Path+"/releases/tag/"+urlTag) {
		return errors.New("release URL does not belong to this repository and tag")
	}
	if (*record.Draft && !*preflight) || (!*record.Draft && (record.PublishedAt == nil || record.PublishedAt.IsZero())) {
		return errors.New("metadata requires a published release and date; drafts permit only preflight")
	}
	if len(record.Assets) > 256 {
		return errors.New("too many release asset records")
	}
	if !*preflight {
		if err := separateOutput(*artifacts, *recordPath, *output); err != nil {
			return err
		}
	}
	root, err := os.OpenRoot(*artifacts)
	if err != nil {
		return fmt.Errorf("open artifacts: %w", err)
	}
	defer func() { _ = root.Close() }()
	result := document{Version: strings.TrimPrefix(*tag, "v")}
	if record.PublishedAt != nil {
		result.Date = record.PublishedAt.UTC().Format("2006-01-02")
	}
	seen := make(map[string]struct{})
	for _, asset := range record.Assets {
		if asset.Name == "" || strings.ContainsAny(asset.Name, `/\`) {
			return errors.New("invalid published asset name")
		}
		match := artifactPattern.FindStringSubmatch(asset.Name)
		if match == nil {
			if strings.HasPrefix(asset.Name, "beacon") && (strings.HasSuffix(asset.Name, ".zip") || strings.HasSuffix(asset.Name, ".exe") || strings.HasSuffix(asset.Name, ".tar.gz") || strings.HasSuffix(asset.Name, ".deb") || strings.HasSuffix(asset.Name, ".rpm")) {
				return fmt.Errorf("unsupported Beacon artifact %q", asset.Name)
			}
			continue
		}
		kind := "archive"
		switch match[3] {
		case "exe":
			kind = "installer"
			if match[1] != "windows" {
				return errors.New("installer must be a Windows artifact")
			}
		case "zip":
			if match[1] != "windows" {
				return errors.New("zip archive must be a Windows artifact")
			}
		case "tar.gz":
			if match[1] == "windows" {
				return errors.New("a Unix archive cannot be labeled Windows")
			}
		case "deb", "rpm":
			kind = match[3]
			if match[1] != "linux" {
				return errors.New("a Linux package has a mismatched platform")
			}
		}
		if _, duplicate := seen[asset.Name]; duplicate {
			return errors.New("duplicate published artifact")
		}
		seen[asset.Name] = struct{}{}
		if len(seen) > 32 || asset.State != "uploaded" || asset.Size <= 0 || asset.Size > 1<<53-1 || !matchesURL(asset.URL, repo, repo.Path+"/releases/download/"+urlTag+"/"+asset.Name) {
			return fmt.Errorf("unproven published artifact %q", asset.Name)
		}
		hash, err := hashArtifact(root, asset.Name, asset.Size)
		if err != nil {
			return err
		}
		if strings.ToLower(asset.Digest) != "sha256:"+hash {
			return fmt.Errorf("published digest does not match %q", asset.Name)
		}
		result.Assets = append(result.Assets, documentAsset{OS: match[1], Arch: match[2], Kind: kind, URL: asset.URL, Size: asset.Size, SHA256: hash})
	}
	if len(result.Assets) == 0 {
		return errors.New("release has no verified Beacon artifacts")
	}
	if *preflight {
		return nil
	}
	sort.Slice(result.Assets, func(a, b int) bool { return result.Assets[a].URL < result.Assets[b].URL })
	data, err := json.MarshalIndent(result, "", "  ")
	if err != nil {
		return err
	}
	if len(data)+1 > 128*1024 {
		return errors.New("generated metadata exceeds the browser's 128 KiB limit")
	}
	return replaceOutput(*output, append(data, '\n'))
}

func matchesURL(raw string, repository *url.URL, path string) bool {
	parsed, err := url.Parse(raw)
	return err == nil && parsed.Scheme == "https" && strings.EqualFold(parsed.Host, repository.Host) && parsed.User == nil && parsed.RawQuery == "" && parsed.Fragment == "" && parsed.Path == path
}

func readRecord(path string) (releaseRecord, error) {
	root, err := os.OpenRoot(filepath.Dir(path))
	if err != nil {
		return releaseRecord{}, err
	}
	defer func() { _ = root.Close() }()
	file, err := root.Open(filepath.Base(path))
	if err != nil {
		return releaseRecord{}, err
	}
	defer func() { _ = file.Close() }()
	data, err := io.ReadAll(io.LimitReader(file, maximumRecordBytes+1))
	if err != nil || len(data) > maximumRecordBytes {
		return releaseRecord{}, errors.New("release record is unreadable or exceeds 1 MiB")
	}
	var record releaseRecord
	if err := json.Unmarshal(data, &record); err != nil {
		return releaseRecord{}, fmt.Errorf("parse release record: %w", err)
	}
	return record, nil
}

func hashArtifact(root *os.Root, name string, expectedSize int64) (string, error) {
	info, err := root.Lstat(name)
	if err != nil || !info.Mode().IsRegular() || info.Size() != expectedSize {
		return "", fmt.Errorf("artifact %q is missing, not regular, or has the wrong size", name)
	}
	file, err := root.Open(name)
	if err != nil {
		return "", err
	}
	hash := sha256.New()
	count, copyErr := io.Copy(hash, io.LimitReader(file, expectedSize+1))
	if err := errors.Join(copyErr, file.Close()); err != nil {
		return "", err
	}
	if count != expectedSize {
		return "", fmt.Errorf("artifact %q changed while being read", name)
	}
	return hex.EncodeToString(hash.Sum(nil)), nil
}

func separateOutput(artifacts, record, output string) error {
	inputRoot, err := filepath.EvalSymlinks(artifacts)
	if err != nil {
		return err
	}
	parent, err := filepath.EvalSymlinks(filepath.Dir(output))
	if err != nil {
		return err
	}
	inputRoot, err = filepath.Abs(inputRoot)
	if err != nil {
		return err
	}
	outputPath, err := filepath.Abs(filepath.Join(parent, filepath.Base(output)))
	if err != nil {
		return err
	}
	if strings.EqualFold(filepath.VolumeName(inputRoot), filepath.VolumeName(outputPath)) {
		relative, err := filepath.Rel(inputRoot, outputPath)
		if err != nil {
			return err
		}
		if !filepath.IsAbs(relative) && relative != ".." && !strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
			return errors.New("output must be outside the artifact directory")
		}
	}
	recordPath, err := filepath.EvalSymlinks(record)
	if err != nil {
		return err
	}
	recordPath, err = filepath.Abs(recordPath)
	if err != nil {
		return err
	}
	if strings.EqualFold(recordPath, outputPath) {
		return errors.New("output must not replace the release record")
	}
	return nil
}

func replaceOutput(path string, data []byte) error {
	root, err := os.OpenRoot(filepath.Dir(path))
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()
	name := filepath.Base(path)
	if info, err := root.Lstat(name); err == nil && !info.Mode().IsRegular() {
		return errors.New("output must be a regular file, not a directory or symlink")
	} else if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	temporary := ".releases-" + rand.Text() + ".tmp"
	file, err := root.OpenFile(temporary, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	defer func() { _ = root.Remove(temporary) }()
	if _, err := file.Write(data); err != nil {
		return errors.Join(err, file.Close())
	}
	if err := errors.Join(file.Sync(), file.Close()); err != nil {
		return err
	}
	return root.Rename(temporary, name)
}
