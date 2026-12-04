// Package updatecheck reads release metadata without downloading or executing updates.
package updatecheck

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strings"

	"golang.org/x/mod/semver"

	"github.com/tanzir71/beacon/internal/i18n"
)

const maximumResponseBytes = 64 << 10

// HTTPClient is the update checker's complete network boundary.
type HTTPClient interface {
	Do(*http.Request) (*http.Response, error)
}

// Options configures one metadata-only update check.
type Options struct {
	Client         HTTPClient
	CurrentVersion string
	Endpoint       string
	ReleasePrefix  string
}

// Notification is an optional link within the approved release-page prefix.
type Notification struct {
	Available bool
	Version   string
	URL       string
}

// Check performs one explicitly sourced metadata request and compares versions.
// It never requests an asset URL, writes a file, or starts a process.
func Check(ctx context.Context, options Options) (Notification, error) {
	current := normalizeVersion(options.CurrentVersion)
	if !semver.IsValid(current) {
		return Notification{}, i18n.Errorf("platform.errorCurrentBeaconVersionIsNotSemantic", options.CurrentVersion)
	}
	if options.Client == nil || !validSourceURL(options.Endpoint) || !validSourceURL(options.ReleasePrefix) || !strings.HasSuffix(options.ReleasePrefix, "/") {
		return Notification{}, i18n.Errorf("platform.errorApprovedUpdateSourceRequired")
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, options.Endpoint, nil)
	if err != nil {
		return Notification{}, i18n.Errorf("platform.errorCreateUpdateRequest", err)
	}
	request.Header.Set("Accept", "application/vnd.github+json")
	request.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	request.Header.Set("User-Agent", "beacon-update-check/"+strings.TrimPrefix(current, "v"))
	response, err := options.Client.Do(request)
	if err != nil {
		return Notification{}, i18n.Errorf("platform.errorCheckForABeaconRelease", err)
	}
	defer func() { _ = response.Body.Close() }()
	if response.StatusCode != http.StatusOK {
		_, _ = io.Copy(io.Discard, io.LimitReader(response.Body, 4<<10))
		return Notification{}, i18n.Errorf("platform.errorCheckForABeaconReleaseGitHubReturned", response.Status)
	}
	var latest struct {
		TagName string `json:"tag_name"`
		HTMLURL string `json:"html_url"`
	}
	wire, err := io.ReadAll(io.LimitReader(response.Body, maximumResponseBytes+1))
	if err != nil {
		return Notification{}, i18n.Errorf("platform.errorReadLatestBeaconRelease", err)
	}
	if len(wire) > maximumResponseBytes {
		return Notification{}, i18n.Errorf("platform.errorUpdateMetadataTooLarge")
	}
	if err := json.Unmarshal(wire, &latest); err != nil {
		return Notification{}, i18n.Errorf("platform.errorReadLatestBeaconRelease", err)
	}
	version := normalizeVersion(latest.TagName)
	if !semver.IsValid(version) {
		return Notification{}, i18n.Errorf("platform.errorLatestBeaconReleaseTagIsNotSemantic", latest.TagName)
	}
	if semver.Compare(version, current) <= 0 {
		return Notification{}, nil
	}
	releaseURL, err := safeReleaseURL(latest.HTMLURL, options.ReleasePrefix)
	if err != nil {
		return Notification{}, err
	}
	return Notification{Available: true, Version: strings.TrimPrefix(version, "v"), URL: releaseURL}, nil
}

func normalizeVersion(value string) string {
	value = strings.TrimSpace(value)
	if value != "" && !strings.HasPrefix(value, "v") {
		value = "v" + value
	}
	return value
}

func validSourceURL(value string) bool {
	parsed, err := url.Parse(value)
	return err == nil && len(value) <= 2048 && parsed.Scheme == "https" && parsed.Host != "" && parsed.Opaque == "" && parsed.User == nil && parsed.RawPath == "" && parsed.RawQuery == "" && !parsed.ForceQuery && !strings.ContainsAny(value, "#\\%")
}

func safeReleaseURL(value, prefix string) (string, error) {
	parsed, err := url.Parse(value)
	if err != nil {
		return "", i18n.Errorf("platform.errorParseLatestReleaseLink", err)
	}
	approved, err := url.Parse(prefix)
	if err != nil || !validSourceURL(prefix) {
		return "", i18n.Errorf("platform.errorApprovedUpdateSourceRequired")
	}
	releaseTag := strings.TrimPrefix(parsed.EscapedPath(), approved.EscapedPath())
	if !validSourceURL(value) || !strings.EqualFold(parsed.Host, approved.Host) ||
		releaseTag == parsed.EscapedPath() || releaseTag == "" || releaseTag == "." || releaseTag == ".." || strings.ContainsAny(releaseTag, "/\\%") {
		return "", i18n.Errorf("platform.errorLatestReleaseLinkIsNotABeaconGitHubReleasePage")
	}
	return parsed.String(), nil
}
