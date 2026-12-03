// Package snapshot captures and verifies inert signed saved sites. It never
// executes a site's code or grants permission to contact or publish a peer.
package snapshot

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"path"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"fiatjaf.com/nostr"
	"github.com/tanzir71/beacon/internal/bundle"
	"github.com/tanzir71/beacon/internal/i18n"
	"github.com/tanzir71/beacon/internal/identity"
	"github.com/tanzir71/beacon/internal/sites/scanner"
	"lukechampine.com/blake3"
)

const (
	Version          = 1
	ChunkBytes       = 128 << 10
	MaxManifestBytes = 2 << 20
	MaxFiles         = bundle.MaxFiles - 1
	MaxFileBytes     = bundle.MaxFileBytes
	MaxTotalBytes    = bundle.MaxTotalBytes
	Domain           = "beacon/saved-site/v1"
)

var ErrInvalid = i18n.Errorf("sites.savedInvalid")

type File struct {
	Path   string   `json:"path"`
	Size   int64    `json:"size"`
	BLAKE3 string   `json:"blake3"`
	Chunks []string `json:"chunks"`
}

type Manifest struct {
	Version          int    `json:"version"`
	Slug             string `json:"slug"`
	Name             string `json:"name"`
	Index            string `json:"index"`
	SPA              bool   `json:"spa"`
	DirectoryListing bool   `json:"directory_listing"`
	Files            []File `json:"files"`
}

type Verified struct {
	ID, Signer string
	AsOf       time.Time
	Manifest   Manifest
	Wire       []byte
	Total      int64
	Chunks     map[string]int // exact authenticated chunk lengths
}

func Hash(data []byte) string { hash := blake3.Sum256(data); return hex.EncodeToString(hash[:]) }
func ValidHash(value string) bool {
	data, err := hex.DecodeString(value)
	return err == nil && len(data) == 32 && hex.EncodeToString(data) == value
}

// Saved sites use canonical JSON, unlike general public event inputs. Reencoding
// rejects duplicate/unknown/case-alias fields without adding a recursive parser.
func Verify(wire []byte, signer, slug string) (Verified, error) {
	var zero Verified
	if len(wire) == 0 || len(wire) > MaxManifestBytes || !ValidHash(signer) || !json.Valid(wire) {
		return zero, ErrInvalid
	}
	var proof nostr.Event
	if json.Unmarshal(wire, &proof) != nil {
		return zero, ErrInvalid
	}
	canonical, err := json.Marshal(proof)
	if err != nil || !bytes.Equal(canonical, wire) || !proof.CheckID() || !proof.VerifySignature() || proof.PubKey.Hex() != signer || proof.Kind != 30078 || proof.CreatedAt <= 0 || len(proof.Tags) != 1 || len(proof.Tags[0]) != 2 || proof.Tags[0][0] != "d" || proof.Tags[0][1] != Domain {
		return zero, ErrInvalid
	}
	var manifest Manifest
	if json.Unmarshal([]byte(proof.Content), &manifest) != nil {
		return zero, ErrInvalid
	}
	content, err := json.Marshal(manifest)
	if err != nil || !bytes.Equal(content, []byte(proof.Content)) || manifest.Version != Version || manifest.Slug != slug || slug == "" || len(slug) > 512 || scanner.Slug(slug) != slug || !utf8.ValidString(manifest.Name) || utf8.RuneCountInString(manifest.Name) > 120 || len(manifest.Files) == 0 || len(manifest.Files) > MaxFiles {
		return zero, ErrInvalid
	}
	result := Verified{ID: proof.ID.Hex(), Signer: signer, AsOf: time.Unix(int64(proof.CreatedAt), 0).UTC(), Manifest: manifest, Wire: bytes.Clone(wire), Chunks: make(map[string]int)}
	previous := ""
	spellings := make(map[string]string)
	names := make(map[string]bool)
	for _, file := range manifest.Files {
		if !bundle.PortableSitePath(file.Path) || file.Path <= previous || names[strings.ToLower(file.Path)] || file.Size < 0 || file.Size > MaxFileBytes || !ValidHash(file.BLAKE3) || int64(len(file.Chunks)) != (file.Size+ChunkBytes-1)/ChunkBytes {
			return zero, ErrInvalid
		}
		previous = file.Path
		names[strings.ToLower(file.Path)] = true
		for prefix := file.Path; prefix != "."; prefix = path.Dir(prefix) {
			folded := strings.ToLower(prefix)
			if old, ok := spellings[folded]; ok && old != prefix {
				return zero, ErrInvalid
			}
			spellings[folded] = prefix
		}
		for n, hash := range file.Chunks {
			size := int(min(int64(ChunkBytes), file.Size-int64(n)*ChunkBytes))
			if !ValidHash(hash) {
				return zero, ErrInvalid
			}
			if old, known := result.Chunks[hash]; known && old != size {
				return zero, ErrInvalid
			}
			result.Chunks[hash] = size
		}
		if file.Size == 0 && file.BLAKE3 != Hash(nil) {
			return zero, ErrInvalid
		}
		result.Total += file.Size
		if result.Total+int64(len(wire)) > MaxTotalBytes {
			return zero, ErrInvalid
		}
	}
	for name := range names {
		for parent := path.Dir(name); parent != "."; parent = path.Dir(parent) {
			if names[parent] {
				return zero, ErrInvalid
			}
		}
	}
	if manifest.Index != "" && !slices.ContainsFunc(manifest.Files, func(file File) bool { return file.Path == manifest.Index }) {
		return zero, ErrInvalid
	}
	if manifest.SPA && manifest.Index == "" {
		return zero, ErrInvalid
	}
	return result, nil
}

func Sign(ctx context.Context, id *identity.Identity, manifest Manifest) (Verified, error) {
	if id == nil || id.Signer() == nil {
		return Verified{}, ErrInvalid
	}
	content, err := json.Marshal(manifest)
	if err != nil || len(content) > MaxManifestBytes {
		return Verified{}, ErrInvalid
	}
	proof := nostr.Event{Kind: 30078, CreatedAt: nostr.Timestamp(time.Now().Unix()), Tags: nostr.Tags{{"d", Domain}}, Content: string(content)}
	if err := id.Signer().SignEvent(ctx, &proof); err != nil {
		return Verified{}, err
	}
	wire, err := json.Marshal(proof)
	if err != nil {
		return Verified{}, err
	}
	return Verify(wire, id.NostrPublicKey().Hex(), manifest.Slug)
}
