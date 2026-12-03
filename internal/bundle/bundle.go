// Package bundle exchanges signed, bounded offline snapshots. It never opens
// source site folders, decrypts messages, executes content, or installs sites.
package bundle

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"fiatjaf.com/nostr"
	"github.com/tanzir71/beacon/internal/i18n"
	"github.com/tanzir71/beacon/internal/identity"
)

// Version is the original signed-archive format. Address books select version 2;
// private control proofs select version 3; hosted phone bindings select version 4;
// recipient-encrypted attachment bytes select version 5.
// Original resource bounds apply to all.
const (
	Version         = 1
	MaxFileBytes    = 32 << 20
	MaxTotalBytes   = 128 << 20
	MaxArchiveBytes = 160 << 20
	// Browser upload data plus base64/JSON fits the strict 40 KiB mutation bound.
	MaxUploadChunkBytes = 24 << 10
	MaxFiles            = 4096 // Includes manifest.json.
	MaxEventBytes       = 1 << 20
	maxManifestBytes    = 2 << 20
	manifestName        = "manifest.json"
	manifestDomain      = "beacon/offline-bundle/v1"
	addressBookVersion  = 2
	addressBookName     = "address-book.json"
	addressBookDomain   = "beacon/offline-bundle/v2"
	controlProofVersion = 3
	controlProofName    = "delivery-proofs.json"
	controlProofDomain  = "beacon/offline-bundle/v3"
	hostedVersion       = 4
	hostedName          = "hosted-identities.json"
	hostedDomain        = "beacon/offline-bundle/v4"
	attachmentVersion   = 5
	attachmentDomain    = "beacon/offline-bundle/v5"
	maxAttachmentFiles  = 64
	maxAttachmentBytes  = 24 << 20
)

// Site contains explicitly selected static bytes, not filesystem references.
// Files must use portable relative slash-separated names. Callers must not
// mutate the input maps/slices during Export or include secrets in site bytes.
type Site struct {
	Slug  string
	Files map[string][]byte
}

// Content explicitly selects ciphertext envelopes, static site bytes and an
// optional private owner-produced metadata. Callers must not mutate
// the maps/slices during export.
type Content struct {
	CiphertextEvents [][]byte
	// AttachmentFiles are opaque recipient-encrypted owner payloads. They require
	// encrypted export; their semantics and recipient grants belong to Events.
	AttachmentFiles [][]byte
	Sites           []Site
	// AddressBook is a private, owner-produced transfer payload. Only encrypted
	// export supports it; its owner validates record semantics during merge.
	AddressBook []byte
	// ControlProofs is private owner-produced terminal-consumption metadata.
	// It requires encrypted export and is never written to the saved-copy cache.
	ControlProofs []byte
	// HostedIdentities contains public signed phone/host bindings endorsed by
	// this archive signer. Private metadata: encrypted export only, never cache.
	HostedIdentities []byte
	// CreatedAt is the snapshot's as-of time. Zero selects the current time.
	// Set it explicitly to reproduce a stable bundle ID across exports.
	CreatedAt time.Time
}

// CachedSite locates one verified, inert saved copy inside the private cache.
type CachedSite struct {
	Slug      string
	Directory string
	Files     []string
}

// Result describes a cryptographically verified saved copy, not a trusted
// publisher, live site, delivery acknowledgement, or executable application.
type Result struct {
	BundleID         string // Signed manifest event ID, lowercase hex.
	Signer           string // Manifest Nostr public key, lowercase hex; not a trust grant.
	CreatedAt        time.Time
	Directory        string   // cacheRoot/bundles/<BundleID> only.
	CiphertextEvents [][]byte // Original verified kind-1059 event JSON.
	AttachmentFiles  [][]byte // Opaque encrypted file copies; cacheable, not authority.
	Sites            []CachedSite
	AlreadyImported  bool
	// AddressBook is authenticated transient data, returned even for a cached
	// archive. It is never written to the saved-copy cache or applied here.
	AddressBook      []byte
	ControlProofs    []byte // Authenticated transient owner data, even on cache hits.
	HostedIdentities []byte // No keys/sessions; owner verifies phone/host signatures.
}

type entry struct {
	Path   string `json:"path"`
	Size   int64  `json:"size"`
	SHA256 string `json:"sha256"`
}

type manifest struct {
	Version int     `json:"version"`
	Entries []entry `json:"entries"`
}

// Export publishes a new archive without replacing an existing destination.
// The destination's parent must already exist and be caller-owned, never a
// source site folder. No encryption or key material is serialized here.
func Export(ctx context.Context, destination string, id *identity.Identity, content Content) error {
	return exportArchive(ctx, destination, id, content, nil)
}

func exportArchive(ctx context.Context, destination string, id *identity.Identity, content Content, encrypt func(io.Writer) (io.WriteCloser, error)) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if id == nil || id.Signer() == nil || destination == "" {
		return i18n.Errorf("bundle.errorBundleIdentityAndDestinationRequired")
	}
	payloads := make(map[string][]byte)
	folded := make(map[string]bool)
	total := int64(0)
	add := func(name string, data []byte) error {
		if !safePath(name) || folded[strings.ToLower(name)] || len(payloads) >= MaxFiles-1 || len(data) > MaxFileBytes {
			return i18n.Errorf("bundle.errorBundleInvalidDuplicateOrOversizedEntry")
		}
		total += int64(len(data))
		if total > MaxTotalBytes {
			return i18n.Errorf("bundle.errorBundleTotalContentTooLarge")
		}
		folded[strings.ToLower(name)] = true
		payloads[name] = data
		return nil
	}
	version, domain := Version, manifestDomain
	if len(content.AddressBook) > 0 {
		if encrypt == nil {
			return i18n.Errorf("bundle.errorAddressBookRequiresEncryption")
		}
		if err := add(addressBookName, content.AddressBook); err != nil {
			return err
		}
		version, domain = addressBookVersion, addressBookDomain
	}
	if len(content.ControlProofs) > 0 {
		if encrypt == nil {
			return i18n.Errorf("bundle.errorControlProofsRequireEncryption")
		}
		if err := add(controlProofName, content.ControlProofs); err != nil {
			return err
		}
		version, domain = controlProofVersion, controlProofDomain
	}
	if len(content.HostedIdentities) > 0 {
		if encrypt == nil {
			return i18n.Errorf("bundle.errorHostedIdentitiesRequireEncryption")
		}
		if err := add(hostedName, content.HostedIdentities); err != nil {
			return err
		}
		version, domain = hostedVersion, hostedDomain
	}
	if len(content.AttachmentFiles) > 0 {
		if encrypt == nil {
			return i18n.Errorf("bundle.errorAttachmentBytesRequireEncryption")
		}
		if len(content.AttachmentFiles) > maxAttachmentFiles {
			return i18n.Errorf("bundle.errorBundleInvalidManifestEntry")
		}
		for _, data := range content.AttachmentFiles {
			if len(data) == 0 || len(data) > maxAttachmentBytes {
				return i18n.Errorf("bundle.errorBundleInvalidManifestEntry")
			}
			if err := add("attachments/"+digest(data)+".json", data); err != nil {
				return err
			}
		}
		version, domain = attachmentVersion, attachmentDomain
	}
	for _, data := range content.CiphertextEvents {
		if err := ctx.Err(); err != nil {
			return err
		}
		e, err := ciphertextEvent(data)
		if err != nil {
			return err
		}
		if err := add("events/"+e.ID.Hex()+".json", data); err != nil {
			return err
		}
	}
	slugs := make(map[string]bool)
	for _, site := range content.Sites {
		if !safeSlug(site.Slug) || slugs[site.Slug] || len(site.Files) == 0 {
			return i18n.Errorf("bundle.errorBundleInvalidOrDuplicateSiteSlugOrEmptySite")
		}
		slugs[site.Slug] = true
		for name, data := range site.Files {
			if err := ctx.Err(); err != nil {
				return err
			}
			if !safePath(name) {
				return i18n.Errorf("bundle.errorBundleInvalidSitePath")
			}
			if err := add("sites/"+site.Slug+"/"+name, data); err != nil {
				return err
			}
		}
	}
	if len(payloads) == 0 {
		return i18n.Errorf("bundle.errorBundleEmptyContent")
	}
	names := make([]string, 0, len(payloads))
	for name := range payloads {
		names = append(names, name)
	}
	sort.Strings(names)
	m := manifest{Version: version, Entries: make([]entry, 0, len(names))}
	for _, name := range names {
		m.Entries = append(m.Entries, entry{name, int64(len(payloads[name])), digest(payloads[name])})
	}
	encoded, err := json.Marshal(m)
	if err != nil {
		return err
	}
	created := content.CreatedAt
	if created.IsZero() {
		created = time.Now()
	}
	if created.Unix() < 0 {
		return i18n.Errorf("bundle.errorBundleInvalidSnapshotTime")
	}
	proof := nostr.Event{Kind: 30078, CreatedAt: nostr.Timestamp(created.Unix()), Tags: nostr.Tags{{"d", domain}}, Content: string(encoded)}
	if err := id.Signer().SignEvent(ctx, &proof); err != nil {
		return err
	}
	proofBytes := []byte(proof.String())
	if len(proofBytes) > maxManifestBytes || total+int64(len(proofBytes)) > MaxTotalBytes {
		return i18n.Errorf("bundle.errorBundleManifestOrTotalTooLarge")
	}
	// Validate our own layout too, including file/directory prefix collisions.
	if _, err := validateManifest(proofBytes); err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(destination), ".beacon-export-*")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(f.Name()) }()
	defer func() { _ = f.Close() }()
	var output io.Writer = &archiveWriter{ctx: ctx, output: f}
	var encrypted io.WriteCloser
	if encrypt != nil {
		encrypted, err = encrypt(output)
		if err != nil {
			return err
		}
		defer func() {
			if encrypted != nil {
				_ = encrypted.Close()
			}
		}()
		output = encrypted
	}
	w := zip.NewWriter(output)
	write := func(name string, data []byte) error {
		h := &zip.FileHeader{Name: name, Method: zip.Deflate}
		h.SetMode(0600)
		out, err := w.CreateHeader(h)
		if err != nil {
			return err
		}
		_, err = io.Copy(out, &contextReader{ctx, bytes.NewReader(data)})
		return err
	}
	if err := write(manifestName, proofBytes); err != nil {
		return err
	}
	for _, name := range names {
		if err := write(name, payloads[name]); err != nil {
			return err
		}
	}
	if err := w.Close(); err != nil {
		return err
	}
	if encrypted != nil {
		if err := encrypted.Close(); err != nil {
			return err
		}
		encrypted = nil
	}
	if err := f.Sync(); err != nil {
		return err
	}
	info, err := f.Stat()
	if err != nil {
		return err
	}
	if info.Size() > MaxArchiveBytes {
		return i18n.Errorf("bundle.errorBundleArchiveTooLarge")
	}
	if err := f.Close(); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if encrypt != nil {
		return publishEncryptedFile(ctx, f.Name(), destination)
	}
	// Hard-link publication is atomic and cannot replace a competing export.
	return os.Link(f.Name(), destination)
}

// Import verifies the entire archive before creating any cache directories.
// cacheRoot must be a dedicated caller-owned private directory (or absent with
// an existing trusted parent). Existing unsafe roots are rejected, not chmodded.
// Only bundles/<signed-event-ID> is published, atomically and without overwrite.
func Import(ctx context.Context, archivePath, cacheRoot string) (Result, error) {
	var zero Result
	if err := ctx.Err(); err != nil {
		return zero, err
	}
	if archivePath == "" || cacheRoot == "" {
		return zero, i18n.Errorf("bundle.errorBundleArchiveAndPrivateCacheRootRequired")
	}
	f, opened, err := openArchive(archivePath)
	if err != nil {
		return zero, err
	}
	defer func() { _ = f.Close() }()
	zr, err := zip.NewReader(f, opened.Size())
	if err != nil {
		return zero, err
	}
	return importArchive(ctx, zr, cacheRoot, false)
}

func openArchive(archivePath string) (*os.File, os.FileInfo, error) {
	info, err := os.Lstat(archivePath)
	if err != nil {
		return nil, nil, err
	}
	if !info.Mode().IsRegular() || info.Size() > MaxArchiveBytes {
		return nil, nil, i18n.Errorf("bundle.errorBundleArchiveMustBeBoundedRegularFile")
	}
	f, err := os.Open(archivePath) // #nosec G304 -- Explicit caller-selected archive, Lstat/handle identity checked and read-only.
	if err != nil {
		return nil, nil, err
	}
	opened, err := f.Stat()
	if err != nil {
		_ = f.Close()
		return nil, nil, err
	}
	if !os.SameFile(info, opened) || opened.Size() != info.Size() {
		_ = f.Close()
		return nil, nil, i18n.Errorf("bundle.errorBundleArchiveChangedWhileOpening")
	}
	return f, opened, nil
}

func importArchive(ctx context.Context, zr *zip.Reader, cacheRoot string, encrypted bool) (Result, error) {
	var zero Result
	if len(zr.File) == 0 || len(zr.File) > MaxFiles {
		return zero, i18n.Errorf("bundle.errorBundleInvalidEntryCount")
	}
	files := make(map[string]*zip.File, len(zr.File))
	folded := make(map[string]bool)
	var claimed uint64
	for _, zf := range zr.File {
		if err := ctx.Err(); err != nil {
			return zero, err
		}
		if !safePath(zf.Name) || !zf.Mode().IsRegular() || zf.Flags&1 != 0 || folded[strings.ToLower(zf.Name)] || zf.UncompressedSize64 > MaxFileBytes {
			return zero, i18n.Errorf("bundle.errorBundleUnsafeDuplicateOrOversizedZIPEntry")
		}
		claimed += zf.UncompressedSize64
		if claimed > MaxTotalBytes {
			return zero, i18n.Errorf("bundle.errorBundleZIPContentTooLarge")
		}
		folded[strings.ToLower(zf.Name)] = true
		files[zf.Name] = zf
	}
	proofFile := files[manifestName]
	if proofFile == nil {
		return zero, i18n.Errorf("bundle.errorBundleMissingManifest")
	}
	proofBytes, err := readEntry(ctx, proofFile, maxManifestBytes)
	if err != nil {
		return zero, err
	}
	verified, err := validateManifest(proofBytes)
	if err != nil {
		return zero, err
	}
	if verified.Version == addressBookVersion && !encrypted {
		return zero, i18n.Errorf("bundle.errorAddressBookRequiresEncryption")
	}
	if verified.Version == controlProofVersion && !encrypted {
		return zero, i18n.Errorf("bundle.errorControlProofsRequireEncryption")
	}
	if verified.Version == hostedVersion && !encrypted {
		return zero, i18n.Errorf("bundle.errorHostedIdentitiesRequireEncryption")
	}
	if verified.Version == attachmentVersion && !encrypted {
		return zero, i18n.Errorf("bundle.errorAttachmentBytesRequireEncryption")
	}
	if len(files) != len(verified.Entries)+1 {
		return zero, i18n.Errorf("bundle.errorBundleUnexpectedOrMissingEntries")
	}
	var proof nostr.Event
	if err := json.Unmarshal(proofBytes, &proof); err != nil {
		return zero, err
	}
	payloads := make(map[string][]byte, len(files))
	payloads[manifestName] = proofBytes
	actual := int64(len(proofBytes))
	result := Result{BundleID: proof.ID.Hex(), Signer: proof.PubKey.Hex(), CreatedAt: time.Unix(int64(proof.CreatedAt), 0).UTC()}
	for _, e := range verified.Entries {
		zf := files[e.Path]
		if zf == nil {
			return zero, i18n.Errorf("bundle.errorBundleMissingSignedEntry")
		}
		data, err := readEntry(ctx, zf, e.Size)
		if err != nil {
			return zero, err
		}
		actual += int64(len(data))
		if actual > MaxTotalBytes || int64(len(data)) != e.Size || digest(data) != e.SHA256 {
			return zero, i18n.Errorf("bundle.errorBundleContentSizeOrSHA256Mismatch")
		}
		if e.Path == addressBookName {
			result.AddressBook = data
			continue // Keep decrypted private claims out of persistent archive cache.
		}
		if e.Path == controlProofName {
			result.ControlProofs = data
			continue
		}
		if e.Path == hostedName {
			result.HostedIdentities = data
			continue
		}
		if strings.HasPrefix(e.Path, "attachments/") {
			if e.Path != "attachments/"+digest(data)+".json" {
				return zero, i18n.Errorf("bundle.errorBundleInvalidManifestEntry")
			}
			result.AttachmentFiles = append(result.AttachmentFiles, data)
		}
		if strings.HasPrefix(e.Path, "events/") {
			event, err := ciphertextEvent(data)
			if err != nil {
				return zero, err
			}
			if e.Path != "events/"+event.ID.Hex()+".json" {
				return zero, i18n.Errorf("bundle.errorBundleCiphertextEventIDPathMismatch")
			}
			result.CiphertextEvents = append(result.CiphertextEvents, data)
		}
		payloads[e.Path] = data
	}
	if err := ctx.Err(); err != nil {
		return zero, err
	}
	root, err := filepath.Abs(cacheRoot)
	if err != nil {
		return zero, err
	}
	if err := noSymlinkParents(root); err != nil {
		return zero, err
	}
	if err := ensurePrivateDir(root); err != nil {
		return zero, i18n.Errorf("bundle.errorBundlePrivateCacheRoot", err)
	}
	bundles := filepath.Join(root, "bundles")
	if err := ensurePrivateDir(bundles); err != nil {
		return zero, err
	}
	result.Directory = filepath.Join(bundles, result.BundleID)
	siteFiles := make(map[string][]string)
	for _, e := range verified.Entries {
		if strings.HasPrefix(e.Path, "sites/") {
			parts := strings.SplitN(e.Path, "/", 3)
			siteFiles[parts[1]] = append(siteFiles[parts[1]], parts[2])
		}
	}
	for slug, names := range siteFiles {
		result.Sites = append(result.Sites, CachedSite{slug, filepath.Join(result.Directory, "sites", slug), names})
	}
	sort.Slice(result.Sites, func(i, j int) bool { return result.Sites[i].Slug < result.Sites[j].Slug })
	if _, err := os.Lstat(result.Directory); err == nil {
		if err := verifyExisting(ctx, result.Directory, payloads); err != nil {
			return zero, err
		}
		result.AlreadyImported = true
		return result, nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return zero, err
	}
	tmp, err := privateTempDir(bundles)
	if err != nil {
		return zero, err
	}
	defer func() { _ = os.RemoveAll(tmp) }()
	for name, data := range payloads {
		if err := ctx.Err(); err != nil {
			return zero, err
		}
		destination := filepath.Join(tmp, filepath.FromSlash(name))
		if err := privateSubdirs(tmp, path.Dir(name)); err != nil {
			return zero, err
		}
		out, err := os.OpenFile(destination, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600) // #nosec G304 -- Validated entry under new owner-only staging directory; exclusive creation.
		if err != nil {
			return zero, err
		}
		_, copyErr := io.Copy(out, &contextReader{ctx, bytes.NewReader(data)})
		if copyErr == nil {
			copyErr = out.Sync()
		}
		closeErr := out.Close()
		if copyErr != nil {
			return zero, copyErr
		}
		if closeErr != nil {
			return zero, closeErr
		}
	}
	if err := ctx.Err(); err != nil {
		return zero, err
	}
	// A completed bundle is nonempty, so directory rename cannot replace it,
	// even on Unix. Concurrent importers validate the winning complete copy.
	if err := publishDirectory(ctx, tmp, result.Directory); err != nil {
		if verifyErr := verifyExisting(ctx, result.Directory, payloads); verifyErr != nil {
			return zero, i18n.Errorf("bundle.errorBundlePublish", i18n.Join(err, i18n.Errorf("bundle.errorVerifyPublishedCopy", verifyErr)))
		}
		result.AlreadyImported = true
	}
	return result, nil
}

func validateManifest(data []byte) (manifest, error) {
	var m manifest
	proof, err := signedEvent(data, maxManifestBytes)
	if err != nil {
		return m, err
	}
	if proof.Kind != 30078 || proof.CreatedAt < 0 || len(proof.Tags) != 1 || len(proof.Tags[0]) != 2 || proof.Tags[0][0] != "d" {
		return m, i18n.Errorf("bundle.errorBundleIncorrectManifestDomainOrKind")
	}
	if err := strictJSON([]byte(proof.Content), &m); err != nil {
		return m, err
	}
	if (m.Version != Version && m.Version != addressBookVersion && m.Version != controlProofVersion && m.Version != hostedVersion && m.Version != attachmentVersion) || len(m.Entries) == 0 || len(m.Entries) >= MaxFiles {
		return m, i18n.Errorf("bundle.errorBundleUnsupportedVersionOrEntryCount")
	}
	domain := manifestDomain
	if m.Version == addressBookVersion {
		domain = addressBookDomain
	}
	if m.Version == controlProofVersion {
		domain = controlProofDomain
	}
	if m.Version == hostedVersion {
		domain = hostedDomain
	}
	if m.Version == attachmentVersion {
		domain = attachmentDomain
	}
	if proof.Tags[0][1] != domain {
		return m, i18n.Errorf("bundle.errorBundleIncorrectManifestDomainOrKind")
	}
	seen := make(map[string]bool)
	spellings := make(map[string]string)
	total := int64(len(data))
	previous := ""
	hasAddressBook := false
	hasControlProofs := false
	hasHosted := false
	attachmentCount := 0
	for _, e := range m.Entries {
		parts := strings.SplitN(e.Path, "/", 3)
		valid := len(parts) == 2 && parts[0] == "events" && len(parts[1]) == 69 && strings.HasSuffix(parts[1], ".json") && lowerHex(strings.TrimSuffix(parts[1], ".json"))
		if m.Version == attachmentVersion && len(parts) == 2 && parts[0] == "attachments" && len(parts[1]) == 69 && strings.HasSuffix(parts[1], ".json") && lowerHex(strings.TrimSuffix(parts[1], ".json")) && e.Size > 0 && e.Size <= maxAttachmentBytes {
			valid = true
			attachmentCount++
		}
		valid = valid || (len(parts) == 3 && parts[0] == "sites" && safeSlug(parts[1]) && safePath(parts[2]))
		if m.Version >= addressBookVersion && e.Path == addressBookName && e.Size > 0 {
			valid, hasAddressBook = true, true
		}
		if m.Version >= controlProofVersion && e.Path == controlProofName && e.Size > 0 {
			valid, hasControlProofs = true, true
		}
		if m.Version >= hostedVersion && e.Path == hostedName && e.Size > 0 {
			valid, hasHosted = true, true
		}
		if !valid || !safePath(e.Path) || e.Path <= previous || seen[strings.ToLower(e.Path)] || e.Size < 0 || e.Size > MaxFileBytes || !lowerHex(e.SHA256) || (strings.HasPrefix(e.Path, "events/") && e.Size > MaxEventBytes) {
			return m, i18n.Errorf("bundle.errorBundleInvalidManifestEntry")
		}
		previous = e.Path
		seen[strings.ToLower(e.Path)] = true
		for prefix := e.Path; prefix != "."; prefix = path.Dir(prefix) {
			folded := strings.ToLower(prefix)
			if spelling, exists := spellings[folded]; exists && spelling != prefix {
				return m, i18n.Errorf("bundle.errorBundleInconsistentPathComponentCasing")
			}
			spellings[folded] = prefix
		}
		total += e.Size
		if total > MaxTotalBytes {
			return m, i18n.Errorf("bundle.errorBundleManifestTotalTooLarge")
		}
	}
	if m.Version == addressBookVersion && !hasAddressBook || m.Version == controlProofVersion && !hasControlProofs || m.Version == hostedVersion && !hasHosted || m.Version == attachmentVersion && attachmentCount == 0 || attachmentCount > maxAttachmentFiles {
		return m, i18n.Errorf("bundle.errorBundleInvalidManifestEntry")
	}
	for name := range seen {
		for parent := path.Dir(name); parent != "."; parent = path.Dir(parent) {
			if seen[parent] {
				return m, i18n.Errorf("bundle.errorBundleFileDirectoryCollision")
			}
		}
	}
	return m, nil
}

func ciphertextEvent(data []byte) (nostr.Event, error) {
	e, err := signedEvent(data, MaxEventBytes)
	if err != nil {
		return e, err
	}
	if e.Kind != 1059 || len(e.Tags) != 1 || len(e.Tags[0]) != 2 || e.Tags[0][0] != "p" || !lowerHex(e.Tags[0][1]) {
		return e, i18n.Errorf("bundle.errorBundleOnlyRecipientTaggedNIP59CiphertextAllowed")
	}
	// Envelope validation only: deliberately no decryption or recipient keys.
	decoded, err := base64.StdEncoding.Strict().DecodeString(e.Content)
	if err != nil || len(decoded) < 99 || decoded[0] != 2 || base64.StdEncoding.EncodeToString(decoded) != e.Content {
		return e, i18n.Errorf("bundle.errorBundleMalformedNIP44V2Envelope")
	}
	return e, nil
}

func signedEvent(data []byte, limit int) (nostr.Event, error) {
	var e nostr.Event
	if len(data) == 0 || len(data) > limit {
		return e, i18n.Errorf("bundle.errorBundleEventSizeLimit")
	}
	var fields map[string]json.RawMessage
	if err := strictJSON(data, &fields); err != nil {
		return e, err
	}
	if len(fields) != 7 {
		return e, i18n.Errorf("bundle.errorBundleUnexpectedEventFields")
	}
	for _, key := range []string{"id", "pubkey", "created_at", "kind", "tags", "content", "sig"} {
		if fields[key] == nil {
			return e, i18n.Errorf("bundle.errorBundleMissingEventField")
		}
	}
	if err := json.Unmarshal(data, &e); err != nil {
		return e, err
	}
	if !e.CheckID() || !e.VerifySignature() {
		return e, i18n.Errorf("bundle.errorBundleEventIDOrSignatureInvalid")
	}
	return e, nil
}

// Reject duplicate JSON object keys at every depth before SDK decoding.
func strictJSON(data []byte, target any) error {
	d := json.NewDecoder(bytes.NewReader(data))
	var scan func() error
	scan = func() error {
		token, err := d.Token()
		if err != nil {
			return err
		}
		switch token {
		case json.Delim('{'):
			keys := make(map[string]bool)
			for d.More() {
				key, err := d.Token()
				if err != nil {
					return err
				}
				s, ok := key.(string)
				if !ok || keys[s] {
					return i18n.Errorf("bundle.errorBundleDuplicateJSONKey")
				}
				keys[s] = true
				if err := scan(); err != nil {
					return err
				}
			}
			_, err = d.Token()
			return err
		case json.Delim('['):
			for d.More() {
				if err := scan(); err != nil {
					return err
				}
			}
			_, err = d.Token()
			return err
		}
		return nil
	}
	if err := scan(); err != nil {
		return err
	}
	if _, err := d.Token(); err != io.EOF {
		return i18n.Errorf("bundle.errorBundleTrailingJSON")
	}
	d = json.NewDecoder(bytes.NewReader(data))
	d.DisallowUnknownFields()
	return d.Decode(target)
}

func safeSlug(s string) bool {
	if len(s) == 0 || len(s) > 63 || s[0] == '-' || s[len(s)-1] == '-' {
		return false
	}
	for _, c := range s {
		if (c < 'a' || c > 'z') && (c < '0' || c > '9') && c != '-' {
			return false
		}
	}
	return safePath(s)
}

func safePath(name string) bool {
	if len(name) == 0 || len(name) > 1024 || path.IsAbs(name) || path.Clean(name) != name || strings.ContainsAny(name, "\\:") {
		return false
	}
	for _, component := range strings.Split(name, "/") {
		if component == "" || component == "." || component == ".." || len(component) > 240 || strings.HasSuffix(component, ".") || strings.HasSuffix(component, " ") {
			return false
		}
		for _, c := range component {
			if c < 32 || c > 126 || strings.ContainsRune(`<>"|?*`, c) {
				return false
			}
		}
		base := strings.ToUpper(strings.SplitN(component, ".", 2)[0])
		if base == "CON" || base == "PRN" || base == "AUX" || base == "NUL" || (len(base) == 4 && (strings.HasPrefix(base, "COM") || strings.HasPrefix(base, "LPT")) && base[3] >= '0' && base[3] <= '9') {
			return false
		}
	}
	return true
}

// PortableSitePath applies the same inert-file path policy to native saved sites
// as offline archives. It grants no filesystem access or publication authority.
func PortableSitePath(name string) bool { return safePath(name) }

func lowerHex(s string) bool {
	if len(s) != 64 || s != strings.ToLower(s) {
		return false
	}
	_, err := hex.DecodeString(s)
	return err == nil
}
func digest(data []byte) string { sum := sha256.Sum256(data); return hex.EncodeToString(sum[:]) }

type contextReader struct {
	ctx    context.Context
	reader io.Reader
}

func (r *contextReader) Read(p []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	if len(p) > 32<<10 {
		p = p[:32<<10]
	}
	return r.reader.Read(p)
}

func readEntry(ctx context.Context, f *zip.File, limit int64) ([]byte, error) {
	if limit < 0 || limit > MaxFileBytes {
		return nil, i18n.Errorf("bundle.errorBundleInvalidReadBound")
	}
	r, err := f.Open()
	if err != nil {
		return nil, err
	}
	defer func() { _ = r.Close() }()
	data, err := io.ReadAll(io.LimitReader(&contextReader{ctx, r}, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > limit {
		return nil, i18n.Errorf("bundle.errorBundleActualDecompressedSizeExceedsLimit")
	}
	return data, nil
}

func noSymlinkParents(name string) error {
	for current := name; ; current = filepath.Dir(current) {
		info, err := os.Lstat(current)
		if err == nil {
			if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
				return i18n.Errorf("bundle.errorBundleCacheAncestorIsNotARealDirectory")
			}
		} else if !errors.Is(err, os.ErrNotExist) {
			return err
		}
		if filepath.Dir(current) == current {
			return nil
		}
	}
}

func ensurePrivateDir(name string) error {
	if err := createPrivateDir(name); err != nil && !errors.Is(err, os.ErrExist) {
		return err
	}
	info, err := os.Lstat(name)
	if err != nil {
		return err
	}
	if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return i18n.Errorf("bundle.errorBundleCacheDirectoryIsALinkOrNonDirectory")
	}
	return checkPrivateDir(name, info)
}

func privateTempDir(parent string) (string, error) {
	name := filepath.Join(parent, ".import-"+rand.Text())
	return name, createPrivateDir(name)
}

func privateSubdirs(root, relative string) error {
	if relative == "." {
		return nil
	}
	current := root
	for _, component := range strings.Split(relative, "/") {
		current = filepath.Join(current, component)
		if err := ensurePrivateDir(current); err != nil {
			return err
		}
	}
	return nil
}

func verifyExisting(ctx context.Context, directory string, expected map[string][]byte) error {
	if err := ensureExistingPrivateDir(directory); err != nil {
		return err
	}
	root, err := openPublishedRoot(ctx, directory)
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()
	count := 0
	err = filepath.WalkDir(directory, func(name string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if d.Type()&os.ModeSymlink != 0 {
			return i18n.Errorf("bundle.errorBundleCachedSymlink")
		}
		if d.IsDir() {
			return ensureExistingPrivateDir(name)
		}
		rel, err := filepath.Rel(directory, name)
		if err != nil {
			return err
		}
		want, ok := expected[filepath.ToSlash(rel)]
		if !ok || !d.Type().IsRegular() {
			return i18n.Errorf("bundle.errorBundleUnexpectedCachedFile")
		}
		f, err := root.Open(rel)
		if err != nil {
			return err
		}
		got, readErr := io.ReadAll(io.LimitReader(&contextReader{ctx, f}, int64(len(want))+1))
		closeErr := f.Close()
		if readErr != nil {
			return readErr
		}
		if closeErr != nil {
			return closeErr
		}
		if !bytes.Equal(got, want) {
			return i18n.Errorf("bundle.errorBundleExistingCacheContentDiffersRefusingOverwrite")
		}
		count++
		return nil
	})
	if err == nil && count != len(expected) {
		return i18n.Errorf("bundle.errorBundleIncompleteExistingCache")
	}
	return err
}

func ensureExistingPrivateDir(name string) error {
	info, err := os.Lstat(name)
	if err != nil {
		return err
	}
	if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return i18n.Errorf("bundle.errorBundleExistingBundleIsNotAPrivateDirectory")
	}
	return checkPrivateDir(name, info)
}
