// Package shelf exchanges inert signed installer archives. It never installs or
// executes an artifact, fetches a release, or grants trust to a signing key.
package shelf

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"regexp"
	"slices"
	"strings"
	"time"

	"fiatjaf.com/nostr"
	"github.com/tanzir71/beacon/internal/i18n"
	"github.com/tanzir71/beacon/internal/identity"
)

// Shelf storage is independent of message/site stores. These bounded release
// artifacts stream through one chunk; their ceilings change no existing limit.
const (
	ChunkBytes       = 256 << 10
	MaxFiles         = 32
	MaxFileBytes     = 128 << 20
	MaxTotalBytes    = 512 << 20
	MaxManifestBytes = 256 << 10
	MaxArchiveBytes  = MaxTotalBytes + MaxManifestBytes + 64<<10
	Domain           = "beacon/installer-shelf/v1"
)

var ErrInvalid = i18n.Errorf("shelf.errorInvalid")
var ErrUnavailable = i18n.Errorf("shelf.errorUnavailable")
var versionPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9.+-]{0,63}$`)
var artifactPattern = regexp.MustCompile(`^beacon_([A-Za-z0-9.+-]+)_(windows|linux|darwin)_(amd64|arm64)(?:_setup)?\.(tar\.gz|zip|exe|deb|rpm)$`)
var installerPattern = regexp.MustCompile(`^beacon-([A-Za-z0-9.+-]+)-windows-(amd64|arm64)-setup\.exe$`)

type File struct {
	Name   string   `json:"name"`
	OS     string   `json:"os"`
	Arch   string   `json:"arch"`
	Size   int64    `json:"size"`
	SHA256 string   `json:"sha256"`
	Chunks []string `json:"chunks"`
}
type Manifest struct {
	Version   int    `json:"version"`
	Release   string `json:"release"`
	Checksums string `json:"checksums"`
	Files     []File `json:"files"`
}
type Verified struct {
	ID, Signer string
	AsOf       time.Time
	Manifest   Manifest
	Wire       []byte
	Total      int64
}
type Summary struct {
	ID      string `json:"id,omitempty"`
	Signer  string `json:"signer,omitempty"`
	Release string `json:"release,omitempty"`
	Files   []File `json:"files"`
}

func hash(data []byte) string { h := sha256.Sum256(data); return hex.EncodeToString(h[:]) }
func ValidHash(value string) bool {
	b, err := hex.DecodeString(value)
	return err == nil && len(b) == 32 && hex.EncodeToString(b) == value
}

// Checksums accepts the release's ordinary SHA-256 checksum file. Every record
// is bounded and unambiguous; artifact selection is by exact portable filename.
func Checksums(data string) (map[string]string, error) {
	if len(data) == 0 || len(data) > 64<<10 {
		return nil, ErrInvalid
	}
	result := make(map[string]string)
	for _, line := range strings.Split(strings.TrimSuffix(data, "\n"), "\n") {
		line = strings.TrimSuffix(line, "\r")
		if len(line) < 67 || !ValidHash(line[:64]) || line[64] != ' ' || line[65] != ' ' && line[65] != '*' {
			return nil, ErrInvalid
		}
		name := line[66:]
		if len(name) == 0 || len(name) > 255 || strings.ContainsAny(name, "/\\\x00\r\n") || strings.TrimSpace(name) != name || result[name] != "" || len(result) >= 256 {
			return nil, ErrInvalid
		}
		result[name] = line[:64]
	}
	return result, nil
}

func artifact(name, release string) (string, string, bool) {
	if parts := installerPattern.FindStringSubmatch(name); parts != nil {
		return "windows", parts[2], parts[1] == release
	}
	parts := artifactPattern.FindStringSubmatch(name)
	if parts == nil || parts[1] != release {
		return "", "", false
	}
	os, arch, extension := parts[2], parts[3], parts[4]
	valid := os == "windows" && (extension == "zip" || extension == "exe") || os == "linux" && (extension == "tar.gz" || extension == "deb" || extension == "rpm") || os == "darwin" && extension == "tar.gz"
	return os, arch, valid
}

func Verify(wire []byte, signer string) (Verified, error) {
	var zero Verified
	if len(wire) == 0 || len(wire) > MaxManifestBytes || !ValidHash(signer) {
		return zero, ErrInvalid
	}
	var event nostr.Event
	if json.Unmarshal(wire, &event) != nil {
		return zero, ErrInvalid
	}
	canonical, err := json.Marshal(event)
	if err != nil || !bytes.Equal(canonical, wire) || !event.CheckID() || !event.VerifySignature() || event.PubKey.Hex() != signer || event.Kind != 30079 || event.CreatedAt <= 0 || len(event.Tags) != 1 || len(event.Tags[0]) != 2 || event.Tags[0][0] != "d" || event.Tags[0][1] != Domain {
		return zero, ErrInvalid
	}
	var manifest Manifest
	if json.Unmarshal([]byte(event.Content), &manifest) != nil {
		return zero, ErrInvalid
	}
	content, err := json.Marshal(manifest)
	if err != nil || !bytes.Equal(content, []byte(event.Content)) || manifest.Version != 1 || !versionPattern.MatchString(manifest.Release) || len(manifest.Files) == 0 || len(manifest.Files) > MaxFiles {
		return zero, ErrInvalid
	}
	checksums, err := Checksums(manifest.Checksums)
	if err != nil {
		return zero, err
	}
	result := Verified{ID: event.ID.Hex(), Signer: signer, AsOf: time.Unix(int64(event.CreatedAt), 0).UTC(), Manifest: manifest, Wire: bytes.Clone(wire)}
	previous := ""
	for _, file := range manifest.Files {
		os, arch, ok := artifact(file.Name, manifest.Release)
		if !ok || os != file.OS || arch != file.Arch || file.Name <= previous || file.Size <= 0 || file.Size > MaxFileBytes || !ValidHash(file.SHA256) || checksums[file.Name] != file.SHA256 || int64(len(file.Chunks)) != (file.Size+ChunkBytes-1)/ChunkBytes {
			return zero, ErrInvalid
		}
		for _, part := range file.Chunks {
			if !ValidHash(part) {
				return zero, ErrInvalid
			}
		}
		previous = file.Name
		result.Total += file.Size
		if result.Total > MaxTotalBytes {
			return zero, ErrInvalid
		}
	}
	// A shelf contains every supported installer named for this release in the
	// signed checksum file, rather than silently omitting another platform.
	for name := range checksums {
		if _, _, ok := artifact(name, manifest.Release); ok && !slices.ContainsFunc(manifest.Files, func(f File) bool { return f.Name == name }) {
			return zero, ErrInvalid
		}
	}
	return result, nil
}

func sign(ctx context.Context, id *identity.Identity, manifest Manifest) (Verified, error) {
	if id == nil || id.Signer() == nil {
		return Verified{}, ErrInvalid
	}
	content, err := json.Marshal(manifest)
	if err != nil {
		return Verified{}, err
	}
	event := nostr.Event{Kind: 30079, CreatedAt: nostr.Timestamp(time.Now().Unix()), Tags: nostr.Tags{{"d", Domain}}, Content: string(content)}
	if err := id.Signer().SignEvent(ctx, &event); err != nil {
		return Verified{}, err
	}
	wire, err := json.Marshal(event)
	if err != nil {
		return Verified{}, err
	}
	return Verify(wire, id.NostrPublicKey().Hex())
}
