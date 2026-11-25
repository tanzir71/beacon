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
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"fiatjaf.com/nostr"
	"github.com/tanzir71/beacon/internal/identity"
)

// Version and limits define the supported wire format and hard resource bounds.
const (
	Version          = 1
	MaxFileBytes     = 32 << 20
	MaxTotalBytes    = 128 << 20
	MaxArchiveBytes  = 160 << 20
	MaxFiles         = 4096 // Includes manifest.json.
	MaxEventBytes    = 1 << 20
	maxManifestBytes = 2 << 20
	manifestName     = "manifest.json"
	manifestDomain   = "beacon/offline-bundle/v1"
)

// Site contains explicitly selected static bytes, not filesystem references.
// Files must use portable relative slash-separated names. Callers must not
// mutate the input maps/slices during Export or include secrets in site bytes.
type Site struct {
	Slug  string
	Files map[string][]byte
}

// Content selects only ciphertext envelopes and static site bytes for export.
type Content struct {
	CiphertextEvents [][]byte
	Sites            []Site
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
	Sites            []CachedSite
	AlreadyImported  bool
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
	if err := ctx.Err(); err != nil {
		return err
	}
	if id == nil || id.Signer() == nil || destination == "" {
		return errors.New("bundle: identity and destination required")
	}
	payloads := make(map[string][]byte)
	folded := make(map[string]bool)
	total := int64(0)
	add := func(name string, data []byte) error {
		if !safePath(name) || folded[strings.ToLower(name)] || len(payloads) >= MaxFiles-1 || len(data) > MaxFileBytes {
			return errors.New("bundle: invalid, duplicate, or oversized entry")
		}
		total += int64(len(data))
		if total > MaxTotalBytes {
			return errors.New("bundle: total content too large")
		}
		folded[strings.ToLower(name)] = true
		payloads[name] = data
		return nil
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
			return errors.New("bundle: invalid or duplicate site slug or empty site")
		}
		slugs[site.Slug] = true
		for name, data := range site.Files {
			if err := ctx.Err(); err != nil {
				return err
			}
			if !safePath(name) {
				return errors.New("bundle: invalid site path")
			}
			if err := add("sites/"+site.Slug+"/"+name, data); err != nil {
				return err
			}
		}
	}
	if len(payloads) == 0 {
		return errors.New("bundle: empty content")
	}
	names := make([]string, 0, len(payloads))
	for name := range payloads {
		names = append(names, name)
	}
	sort.Strings(names)
	m := manifest{Version: Version, Entries: make([]entry, 0, len(names))}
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
		return errors.New("bundle: invalid snapshot time")
	}
	proof := nostr.Event{Kind: 30078, CreatedAt: nostr.Timestamp(created.Unix()), Tags: nostr.Tags{{"d", manifestDomain}}, Content: string(encoded)}
	if err := id.Signer().SignEvent(ctx, &proof); err != nil {
		return err
	}
	proofBytes := []byte(proof.String())
	if len(proofBytes) > maxManifestBytes || total+int64(len(proofBytes)) > MaxTotalBytes {
		return errors.New("bundle: manifest or total too large")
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
	w := zip.NewWriter(f)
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
	if err := f.Sync(); err != nil {
		return err
	}
	info, err := f.Stat()
	if err != nil {
		return err
	}
	if info.Size() > MaxArchiveBytes {
		return errors.New("bundle: archive too large")
	}
	if err := f.Close(); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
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
		return zero, errors.New("bundle: archive and private cache root required")
	}
	info, err := os.Lstat(archivePath)
	if err != nil {
		return zero, err
	}
	if !info.Mode().IsRegular() || info.Size() > MaxArchiveBytes {
		return zero, errors.New("bundle: archive must be bounded regular file")
	}
	f, err := os.Open(archivePath) // #nosec G304 -- Explicit caller-selected archive, Lstat/handle identity checked and read-only.
	if err != nil {
		return zero, err
	}
	defer func() { _ = f.Close() }()
	opened, err := f.Stat()
	if err != nil {
		return zero, err
	}
	if !os.SameFile(info, opened) || opened.Size() != info.Size() {
		return zero, errors.New("bundle: archive changed while opening")
	}
	zr, err := zip.NewReader(f, opened.Size())
	if err != nil {
		return zero, err
	}
	if len(zr.File) == 0 || len(zr.File) > MaxFiles {
		return zero, errors.New("bundle: invalid entry count")
	}
	files := make(map[string]*zip.File, len(zr.File))
	folded := make(map[string]bool)
	var claimed uint64
	for _, zf := range zr.File {
		if err := ctx.Err(); err != nil {
			return zero, err
		}
		if !safePath(zf.Name) || !zf.Mode().IsRegular() || zf.Flags&1 != 0 || folded[strings.ToLower(zf.Name)] || zf.UncompressedSize64 > MaxFileBytes {
			return zero, errors.New("bundle: unsafe, duplicate, or oversized ZIP entry")
		}
		claimed += zf.UncompressedSize64
		if claimed > MaxTotalBytes {
			return zero, errors.New("bundle: ZIP content too large")
		}
		folded[strings.ToLower(zf.Name)] = true
		files[zf.Name] = zf
	}
	proofFile := files[manifestName]
	if proofFile == nil {
		return zero, errors.New("bundle: missing manifest")
	}
	proofBytes, err := readEntry(ctx, proofFile, maxManifestBytes)
	if err != nil {
		return zero, err
	}
	verified, err := validateManifest(proofBytes)
	if err != nil {
		return zero, err
	}
	if len(files) != len(verified.Entries)+1 {
		return zero, errors.New("bundle: unexpected or missing entries")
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
			return zero, errors.New("bundle: missing signed entry")
		}
		data, err := readEntry(ctx, zf, e.Size)
		if err != nil {
			return zero, err
		}
		actual += int64(len(data))
		if actual > MaxTotalBytes || int64(len(data)) != e.Size || digest(data) != e.SHA256 {
			return zero, errors.New("bundle: content size or SHA-256 mismatch")
		}
		if strings.HasPrefix(e.Path, "events/") {
			event, err := ciphertextEvent(data)
			if err != nil {
				return zero, err
			}
			if e.Path != "events/"+event.ID.Hex()+".json" {
				return zero, errors.New("bundle: ciphertext event ID/path mismatch")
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
		return zero, fmt.Errorf("bundle: private cache root: %w", err)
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
			return zero, fmt.Errorf("bundle: publish: %w", errors.Join(err, fmt.Errorf("verify published copy: %w", verifyErr)))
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
	if proof.Kind != 30078 || proof.CreatedAt < 0 || len(proof.Tags) != 1 || len(proof.Tags[0]) != 2 || proof.Tags[0][0] != "d" || proof.Tags[0][1] != manifestDomain {
		return m, errors.New("bundle: incorrect manifest domain or kind")
	}
	if err := strictJSON([]byte(proof.Content), &m); err != nil {
		return m, err
	}
	if m.Version != Version || len(m.Entries) == 0 || len(m.Entries) >= MaxFiles {
		return m, errors.New("bundle: unsupported version or entry count")
	}
	seen := make(map[string]bool)
	spellings := make(map[string]string)
	total := int64(len(data))
	previous := ""
	for _, e := range m.Entries {
		parts := strings.SplitN(e.Path, "/", 3)
		valid := len(parts) == 2 && parts[0] == "events" && len(parts[1]) == 69 && strings.HasSuffix(parts[1], ".json") && lowerHex(strings.TrimSuffix(parts[1], ".json"))
		valid = valid || (len(parts) == 3 && parts[0] == "sites" && safeSlug(parts[1]) && safePath(parts[2]))
		if !valid || !safePath(e.Path) || e.Path <= previous || seen[strings.ToLower(e.Path)] || e.Size < 0 || e.Size > MaxFileBytes || !lowerHex(e.SHA256) || (strings.HasPrefix(e.Path, "events/") && e.Size > MaxEventBytes) {
			return m, errors.New("bundle: invalid manifest entry")
		}
		previous = e.Path
		seen[strings.ToLower(e.Path)] = true
		for prefix := e.Path; prefix != "."; prefix = path.Dir(prefix) {
			folded := strings.ToLower(prefix)
			if spelling, exists := spellings[folded]; exists && spelling != prefix {
				return m, errors.New("bundle: inconsistent path component casing")
			}
			spellings[folded] = prefix
		}
		total += e.Size
		if total > MaxTotalBytes {
			return m, errors.New("bundle: manifest total too large")
		}
	}
	for name := range seen {
		for parent := path.Dir(name); parent != "."; parent = path.Dir(parent) {
			if seen[parent] {
				return m, errors.New("bundle: file/directory collision")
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
		return e, errors.New("bundle: only recipient-tagged NIP-59 ciphertext allowed")
	}
	// Envelope validation only: deliberately no decryption or recipient keys.
	decoded, err := base64.StdEncoding.Strict().DecodeString(e.Content)
	if err != nil || len(decoded) < 99 || decoded[0] != 2 || base64.StdEncoding.EncodeToString(decoded) != e.Content {
		return e, errors.New("bundle: malformed NIP-44 v2 envelope")
	}
	return e, nil
}

func signedEvent(data []byte, limit int) (nostr.Event, error) {
	var e nostr.Event
	if len(data) == 0 || len(data) > limit {
		return e, errors.New("bundle: event size limit")
	}
	var fields map[string]json.RawMessage
	if err := strictJSON(data, &fields); err != nil {
		return e, err
	}
	if len(fields) != 7 {
		return e, errors.New("bundle: unexpected event fields")
	}
	for _, key := range []string{"id", "pubkey", "created_at", "kind", "tags", "content", "sig"} {
		if fields[key] == nil {
			return e, errors.New("bundle: missing event field")
		}
	}
	if err := json.Unmarshal(data, &e); err != nil {
		return e, err
	}
	if !e.CheckID() || !e.VerifySignature() {
		return e, errors.New("bundle: event ID or signature invalid")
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
					return errors.New("bundle: duplicate JSON key")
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
		return errors.New("bundle: trailing JSON")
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
		return nil, errors.New("bundle: invalid read bound")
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
		return nil, errors.New("bundle: actual decompressed size exceeds limit")
	}
	return data, nil
}

func noSymlinkParents(name string) error {
	for current := name; ; current = filepath.Dir(current) {
		info, err := os.Lstat(current)
		if err == nil {
			if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
				return errors.New("bundle: cache ancestor is not a real directory")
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
		return errors.New("bundle: cache directory is a link or non-directory")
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
			return errors.New("bundle: cached symlink")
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
			return errors.New("bundle: unexpected cached file")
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
			return errors.New("bundle: existing cache content differs; refusing overwrite")
		}
		count++
		return nil
	})
	if err == nil && count != len(expected) {
		return errors.New("bundle: incomplete existing cache")
	}
	return err
}

func ensureExistingPrivateDir(name string) error {
	info, err := os.Lstat(name)
	if err != nil {
		return err
	}
	if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return errors.New("bundle: existing bundle is not a private directory")
	}
	return checkPrivateDir(name, info)
}
