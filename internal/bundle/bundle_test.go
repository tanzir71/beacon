package bundle

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"fiatjaf.com/nostr"
	"fiatjaf.com/nostr/nip17"
	"github.com/tanzir71/beacon/internal/identity"
)

const knownDMText = "PRIVATE DM: the lighthouse opens at midnight"

func fixture(t *testing.T) (*identity.Identity, Content) {
	t.Helper()
	id, err := identity.Open(filepath.Join(t.TempDir(), "identity.key"))
	if err != nil {
		t.Fatal(err)
	}
	_, wrapped, err := nip17.PrepareMessage(context.Background(), knownDMText, nil, id.Signer(), nostr.Generate().Public(), nil)
	if err != nil {
		t.Fatal(err)
	}
	return id, Content{CreatedAt: time.Unix(1700000000, 0).UTC(), CiphertextEvents: [][]byte{[]byte(wrapped.String())}, Sites: []Site{{Slug: "guide", Files: map[string][]byte{"index.html": []byte("<h1>Offline guide</h1>"), "assets/style.css": []byte("body{color:navy}")}}}}
}

func exported(t *testing.T) (string, *identity.Identity, Content) {
	t.Helper()
	id, content := fixture(t)
	p := filepath.Join(t.TempDir(), "transfer.beacon")
	if err := Export(context.Background(), p, id, content); err != nil {
		t.Fatal(err)
	}
	return p, id, content
}

func TestRoundTripStableProofAndCiphertextOnly(t *testing.T) {
	p, id, content := exported(t)
	second := filepath.Join(t.TempDir(), "second.beacon")
	if err := Export(context.Background(), second, id, content); err != nil {
		t.Fatal(err)
	}
	root := filepath.Join(t.TempDir(), "cache")
	a, err := Import(context.Background(), p, root)
	if err != nil {
		t.Fatal(err)
	}
	b, err := Import(context.Background(), second, filepath.Join(t.TempDir(), "cache"))
	if err != nil {
		t.Fatal(err)
	}
	if a.BundleID != b.BundleID || a.Signer != id.NostrPublicKey().Hex() || !a.CreatedAt.Equal(content.CreatedAt) || a.AlreadyImported {
		t.Fatalf("bad provenance: %+v", a)
	}
	if a.Directory != filepath.Join(root, "bundles", a.BundleID) || len(a.Sites) != 1 || a.Sites[0].Slug != "guide" {
		t.Fatalf("bad cache result: %+v", a)
	}
	if !bytes.Equal(a.CiphertextEvents[0], content.CiphertextEvents[0]) {
		t.Fatal("event bytes changed")
	}
	for name, want := range content.Sites[0].Files {
		got, err := os.ReadFile(filepath.Join(a.Sites[0].Directory, filepath.FromSlash(name)))
		if err != nil || !bytes.Equal(got, want) {
			t.Fatalf("site %s: %s %v", name, got, err)
		}
	}
	proof, err := os.ReadFile(filepath.Join(a.Directory, "manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	var event nostr.Event
	if err := json.Unmarshal(proof, &event); err != nil || event.Kind != 30078 || !event.CheckID() || !event.VerifySignature() || event.ID.Hex() != a.BundleID {
		t.Fatal("bad SDK proof", err)
	}
	for _, file := range []string{p, second} {
		r, err := zip.OpenReader(file)
		if err != nil {
			t.Fatal(err)
		}
		for _, f := range r.File {
			stream, err := f.Open()
			if err != nil {
				t.Fatal(err)
			}
			data, err := io.ReadAll(stream)
			if closeErr := stream.Close(); closeErr != nil {
				t.Fatal(closeErr)
			}
			if err != nil || bytes.Contains(data, []byte(knownDMText)) || bytes.Contains(data, []byte("nsec")) {
				t.Fatal("plaintext/secret leakage", f.Name, err)
			}
		}
		if err := r.Close(); err != nil {
			t.Fatal(err)
		}
	}
}

func TestDuplicateImportOnceConcurrentAndNoOverwrite(t *testing.T) {
	p, id, content := exported(t)
	root := filepath.Join(t.TempDir(), "cache")
	// Initialize the caller-owned root before racing independent imports.
	first, err := Import(context.Background(), p, root)
	if err != nil {
		t.Fatal(err)
	}
	info, _ := os.Stat(filepath.Join(first.Sites[0].Directory, "index.html"))
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			got, err := Import(context.Background(), p, root)
			if err != nil || !got.AlreadyImported || got.BundleID != first.BundleID {
				t.Errorf("duplicate: %+v %v", got, err)
			}
		})
	}
	wg.Wait()
	after, _ := os.Stat(filepath.Join(first.Sites[0].Directory, "index.html"))
	if !os.SameFile(info, after) || !info.ModTime().Equal(after.ModTime()) {
		t.Fatal("duplicate overwrote cached file")
	}
	entries, _ := os.ReadDir(filepath.Join(root, "bundles"))
	if len(entries) != 1 {
		t.Fatalf("temporary/cache entries leaked: %v", entries)
	}
	before, err := os.ReadFile(p) // #nosec G304 -- Archive from exported's explicit t.TempDir fixture.
	if err != nil {
		t.Fatal(err)
	}
	if err := Export(context.Background(), p, id, content); err == nil {
		t.Fatal("export overwrote existing archive")
	}
	afterBytes, err := os.ReadFile(p) // #nosec G304 -- Same fixture; assert valid export cannot replace destination.
	if err != nil || !bytes.Equal(before, afterBytes) {
		t.Fatal("existing export changed", err)
	}
}

type zipItem struct {
	name string
	data []byte
	mode os.FileMode
}

func archiveItems(t *testing.T, p string) []zipItem {
	t.Helper()
	r, err := zip.OpenReader(p)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = r.Close() }()
	var items []zipItem
	for _, f := range r.File {
		rd, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		data, err := io.ReadAll(rd)
		if err := rd.Close(); err != nil {
			t.Fatal(err)
		}
		if err != nil {
			t.Fatal(err)
		}
		items = append(items, zipItem{f.Name, data, f.Mode()})
	}
	return items
}

func writeArchive(t *testing.T, items []zipItem) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "hostile.beacon")
	f, err := os.Create(p) // #nosec G304 -- Test-only archive path in fresh t.TempDir.
	if err != nil {
		t.Fatal(err)
	}
	w := zip.NewWriter(f)
	for _, item := range items {
		h := &zip.FileHeader{Name: item.name, Method: zip.Deflate}
		h.SetMode(item.mode)
		out, err := w.CreateHeader(h)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := out.Write(item.data); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestRejectHostileArchivesBeforePublication(t *testing.T) {
	p, _, _ := exported(t)
	for _, attack := range []string{"manifest-content", "manifest-id", "file", "missing", "unexpected", "traversal", "absolute", "backslash", "drive", "symlink", "duplicate", "casefold", "zipbomb", "file-count"} {
		t.Run(attack, func(t *testing.T) {
			items := archiveItems(t, p)
			switch attack {
			case "manifest-content":
				items[0].data = bytes.Replace(items[0].data, []byte("guide"), []byte("other"), 1)
			case "manifest-id":
				var e nostr.Event
				if err := json.Unmarshal(items[0].data, &e); err != nil {
					t.Fatal(err)
				}
				e.ID[0] ^= 1
				items[0].data = []byte(e.String())
			case "file":
				items[1].data = append(items[1].data, 'x')
			case "missing":
				items = items[:len(items)-1]
			case "unexpected":
				items = append(items, zipItem{"identity.key", []byte("private key"), 0600})
			case "traversal":
				items[1].name = "../outside"
			case "absolute":
				items[1].name = "/outside"
			case "backslash":
				items[1].name = `sites\guide\outside`
			case "drive":
				items[1].name = "C:/outside"
			case "symlink":
				items[1].mode = os.ModeSymlink | 0777
			case "duplicate":
				items = append(items, items[1])
			case "casefold":
				extra := items[1]
				extra.name = strings.ToUpper(extra.name)
				items = append(items, extra)
			case "zipbomb":
				items[1].data = bytes.Repeat([]byte{'x'}, MaxFileBytes+1)
			case "file-count":
				for range MaxFiles {
					items = append(items, zipItem{"extra", nil, 0600})
				}
			}
			root := filepath.Join(t.TempDir(), "cache")
			if _, err := Import(context.Background(), writeArchive(t, items), root); err == nil {
				t.Fatal("accepted attack")
			}
			if _, err := os.Stat(root); !errors.Is(err, os.ErrNotExist) {
				t.Fatal("invalid input wrote cache", err)
			}
		})
	}
}

func TestBadEventsRejected(t *testing.T) {
	id, content := fixture(t)
	for _, attack := range []string{"json", "kind", "signature", "id", "plaintext", "unknown", "duplicate-key", "recipient"} {
		t.Run(attack, func(t *testing.T) {
			var e nostr.Event
			if err := json.Unmarshal(content.CiphertextEvents[0], &e); err != nil {
				t.Fatal(err)
			}
			var data []byte
			switch attack {
			case "json":
				data = []byte("not json")
			case "kind":
				e.Kind = 14
				if err := id.Signer().SignEvent(context.Background(), &e); err != nil {
					t.Fatal(err)
				}
			case "signature":
				e.Sig[0] ^= 1
			case "id":
				e.ID[0] ^= 1
			case "plaintext":
				e.Content = knownDMText
				if err := id.Signer().SignEvent(context.Background(), &e); err != nil {
					t.Fatal(err)
				}
			case "unknown":
				data = []byte(strings.TrimSuffix(e.String(), "}") + `,"plaintext":"` + knownDMText + `"}`)
			case "duplicate-key":
				data = []byte(strings.TrimSuffix(e.String(), "}") + `,"content":"` + e.Content + `"}`)
			case "recipient":
				e.Tags = nil
				if err := id.Signer().SignEvent(context.Background(), &e); err != nil {
					t.Fatal(err)
				}
			}
			if data == nil {
				data = []byte(e.String())
			}
			bad := content
			bad.CiphertextEvents = [][]byte{data}
			p := filepath.Join(t.TempDir(), "bad.beacon")
			if err := Export(context.Background(), p, id, bad); err == nil {
				t.Fatal("accepted bad event")
			}
			if _, err := os.Stat(p); !errors.Is(err, os.ErrNotExist) {
				t.Fatal("failed export published archive")
			}
		})
	}
}

func TestSourceFoldersUnchangedAndCanceledCleanup(t *testing.T) {
	id, content := fixture(t)
	source := t.TempDir()
	sourceFile := filepath.Join(source, "index.html")
	if err := os.WriteFile(sourceFile, content.Sites[0].Files["index.html"], 0600); err != nil {
		t.Fatal(err)
	}
	before, _ := os.Stat(sourceFile)
	dirBefore, _ := os.Stat(source)
	data, _ := os.ReadFile(sourceFile) // #nosec G304 -- Test-only static fixture in t.TempDir, never derived from archive entries.
	content.Sites[0].Files["index.html"] = data
	p := filepath.Join(t.TempDir(), "ok.beacon")
	if err := Export(context.Background(), p, id, content); err != nil {
		t.Fatal(err)
	}
	if _, err := Import(context.Background(), p, filepath.Join(t.TempDir(), "cache")); err != nil {
		t.Fatal(err)
	}
	after, _ := os.Stat(sourceFile)
	dirAfter, _ := os.Stat(source)
	unchanged, _ := os.ReadFile(sourceFile) // #nosec G304 -- Same explicit test fixture; verifies read-only source handling.
	if !before.ModTime().Equal(after.ModTime()) || !dirBefore.ModTime().Equal(dirAfter.ModTime()) || !bytes.Equal(data, unchanged) {
		t.Fatal("source folder changed")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	canceled := filepath.Join(t.TempDir(), "canceled.beacon")
	if err := Export(ctx, canceled, id, content); !errors.Is(err, context.Canceled) {
		t.Fatal("export cancellation", err)
	}
	root := filepath.Join(t.TempDir(), "cache")
	if _, err := Import(ctx, p, root); !errors.Is(err, context.Canceled) {
		t.Fatal("import cancellation", err)
	}
	if _, err := os.Stat(root); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("cancellation wrote cache")
	}
}

// Cancellation is triggered only after actual bytes reached private staging.
type stagingCancelContext struct {
	context.Context
	cancel  context.CancelFunc
	bundles string
}

func (c stagingCancelContext) Err() error {
	_ = filepath.WalkDir(c.bundles, func(name string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() && (strings.Contains(name, ".import-") || strings.Contains(name, ".beacon-export-")) {
			if info, err := d.Info(); err == nil && info.Size() > 0 {
				c.cancel()
			}
		}
		return nil
	})
	return c.Context.Err()
}

func TestCancellationDuringStagingCleansPayloads(t *testing.T) {
	p, _, _ := exported(t)
	root := filepath.Join(t.TempDir(), "cache")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	_, err := Import(stagingCancelContext{ctx, cancel, filepath.Join(root, "bundles")}, p, root)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected cancellation after staging: %v", err)
	}
	entries, err := os.ReadDir(filepath.Join(root, "bundles"))
	if err != nil || len(entries) != 0 {
		t.Fatalf("payload/temp leaked: %v %v", entries, err)
	}
}

func TestActualDecompressedBytesBoundedEvenWithForgedHeaders(t *testing.T) {
	p, _, _ := exported(t)
	items := archiveItems(t, p)
	items[1].data = bytes.Repeat([]byte{'x'}, 2<<20)
	bomb := writeArchive(t, items)
	data, err := os.ReadFile(bomb) // #nosec G304 -- Test archive created in writeArchive's private t.TempDir.
	if err != nil {
		t.Fatal(err)
	}
	// Lie in the central directory; the compressed stream still expands to 2MiB.
	for off := 0; off+46 <= len(data); off++ {
		if bytes.Equal(data[off:off+4], []byte{'P', 'K', 1, 2}) {
			n := int(binary.LittleEndian.Uint16(data[off+28 : off+30]))
			if off+46+n <= len(data) && string(data[off+46:off+46+n]) == items[1].name {
				binary.LittleEndian.PutUint32(data[off+24:off+28], 1)
			}
		}
	}
	if err := os.WriteFile(bomb, data, 0600); err != nil { // #nosec G703 -- Test path from writeArchive's t.TempDir, not ZIP metadata.
		t.Fatal(err)
	}
	root := filepath.Join(t.TempDir(), "cache")
	if _, err := Import(context.Background(), bomb, root); err == nil {
		t.Fatal("accepted forged decompression size")
	}
	if _, err := os.Stat(root); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("forged ZIP wrote cache")
	}
	// The actual-byte guard is independent of ZIP metadata and signatures.
	r, err := zip.OpenReader(writeArchive(t, items))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = r.Close() }()
	if _, err := readEntry(context.Background(), r.File[1], 1024); err == nil {
		t.Fatal("readEntry trusted header instead of actual bytes")
	}
}

func TestExistingCacheTamperRefusedWithoutOverwrite(t *testing.T) {
	p, _, _ := exported(t)
	root := filepath.Join(t.TempDir(), "cache")
	r, err := Import(context.Background(), p, root)
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(r.Sites[0].Directory, "index.html")
	if err := os.WriteFile(file, []byte("local change"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := Import(context.Background(), p, root); err == nil {
		t.Fatal("accepted modified existing cache")
	}
	data, _ := os.ReadFile(file) // #nosec G304 -- Explicit owned test-cache path; verifies no overwrite after tamper.
	if string(data) != "local change" {
		t.Fatal("overwrote existing cache")
	}
}

func TestPortablePathAndContentLimits(t *testing.T) {
	id, content := fixture(t)
	for _, name := range []string{"../outside", "/absolute", `a\b`, "a/./b", "NUL.txt", "a/b.", "a:b", "a//b", "a/../b"} {
		bad := content
		bad.Sites = []Site{{Slug: "guide", Files: map[string][]byte{name: []byte("x")}}}
		if err := Export(context.Background(), filepath.Join(t.TempDir(), "bad.beacon"), id, bad); err == nil {
			t.Errorf("accepted path %q", name)
		}
	}
	for _, files := range []map[string][]byte{
		{"A/x": []byte("x"), "a/y": []byte("y")},
		{"a": []byte("x"), "a/b": []byte("y")},
		{"a": make([]byte, MaxFileBytes+1)},
	} {
		bad := content
		bad.Sites = []Site{{Slug: "guide", Files: files}}
		if err := Export(context.Background(), filepath.Join(t.TempDir(), "bad.beacon"), id, bad); err == nil {
			t.Fatal("accepted collision or oversized file")
		}
	}
	large := make([]byte, MaxFileBytes)
	bad := content
	bad.Sites = []Site{{Slug: "guide", Files: map[string][]byte{"a": large, "b": large, "c": large, "d": large, "e": large}}}
	if err := Export(context.Background(), filepath.Join(t.TempDir(), "bad.beacon"), id, bad); err == nil {
		t.Fatal("accepted oversized total")
	}
	archive := filepath.Join(t.TempDir(), "huge.beacon")
	f, err := os.Create(archive) // #nosec G304 -- Fresh test-only t.TempDir archive path.
	if err != nil {
		t.Fatal(err)
	}
	err = f.Truncate(MaxArchiveBytes + 1)
	if closeErr := f.Close(); closeErr != nil {
		t.Fatal(closeErr)
	}
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Import(context.Background(), archive, filepath.Join(t.TempDir(), "cache")); err == nil {
		t.Fatal("accepted oversized archive")
	}
}

func TestSignedManifestAndEventSemanticsRejectedOnImport(t *testing.T) {
	p, id, _ := exported(t)
	for _, attack := range []string{"version", "event-signature", "event-id", "event-kind", "event-plaintext", "event-path", "manifest-signature"} {
		t.Run(attack, func(t *testing.T) {
			items := archiveItems(t, p)
			var proof nostr.Event
			if err := json.Unmarshal(items[0].data, &proof); err != nil {
				t.Fatal(err)
			}
			var m manifest
			if err := json.Unmarshal([]byte(proof.Content), &m); err != nil {
				t.Fatal(err)
			}
			if attack == "version" {
				m.Version = controlProofVersion + 1
			} else if strings.HasPrefix(attack, "event-") {
				var e nostr.Event
				if err := json.Unmarshal(items[1].data, &e); err != nil {
					t.Fatal(err)
				}
				switch attack {
				case "event-signature":
					e.Sig[0] ^= 1
				case "event-id":
					e.ID[0] ^= 1
				case "event-kind":
					e.Kind = 14
					if err := id.Signer().SignEvent(context.Background(), &e); err != nil {
						t.Fatal(err)
					}
				case "event-plaintext":
					e.Content = knownDMText
					if err := id.Signer().SignEvent(context.Background(), &e); err != nil {
						t.Fatal(err)
					}
				case "event-path": // Valid envelope stored under a different signed path.
				}
				items[1].data = []byte(e.String())
				m.Entries[0].Size = int64(len(items[1].data))
				m.Entries[0].SHA256 = digest(items[1].data)
				if attack != "event-path" {
					items[1].name = "events/" + e.ID.Hex() + ".json"
					m.Entries[0].Path = items[1].name
				} else {
					items[1].name = "events/" + strings.Repeat("0", 64) + ".json"
					m.Entries[0].Path = items[1].name
				}
			}
			encoded, _ := json.Marshal(m)
			proof.Content = string(encoded)
			if err := id.Signer().SignEvent(context.Background(), &proof); err != nil {
				t.Fatal(err)
			}
			if attack == "manifest-signature" {
				proof.Sig[0] ^= 1
			}
			items[0].data = []byte(proof.String())
			root := filepath.Join(t.TempDir(), "cache")
			if _, err := Import(context.Background(), writeArchive(t, items), root); err == nil {
				t.Fatal("accepted signed malicious semantics")
			}
			if _, err := os.Stat(root); !errors.Is(err, os.ErrNotExist) {
				t.Fatal("invalid semantics wrote cache")
			}
		})
	}
}

func TestConcurrentFirstImportPublishesOnce(t *testing.T) {
	p, _, _ := exported(t)
	root := filepath.Join(t.TempDir(), "cache")
	if err := ensurePrivateDir(root); err != nil {
		t.Fatal(err)
	}
	results := make(chan Result, 8)
	start := make(chan struct{})
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			<-start
			r, err := Import(context.Background(), p, root)
			if err != nil {
				t.Error(err)
				return
			}
			results <- r
		})
	}
	close(start)
	wg.Wait()
	close(results)
	published, total := 0, 0
	for r := range results {
		total++
		if !r.AlreadyImported {
			published++
		}
	}
	if published != 1 || total != 8 {
		t.Fatalf("publications=%d successful imports=%d", published, total)
	}
	entries, err := os.ReadDir(filepath.Join(root, "bundles"))
	if err != nil || len(entries) != 1 {
		t.Fatalf("publication/temp mismatch: %v %v", entries, err)
	}
}

func TestCacheSymlinkAndExistingEmptyBundleRejected(t *testing.T) {
	p, _, _ := exported(t)
	root := filepath.Join(t.TempDir(), "cache")
	r, err := Import(context.Background(), p, root)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(r.Directory); err != nil {
		t.Fatal(err)
	}
	if err := createPrivateDir(r.Directory); err != nil {
		t.Fatal(err)
	}
	if _, err := Import(context.Background(), p, root); err == nil {
		t.Fatal("replaced preexisting empty directory")
	}
	entries, _ := os.ReadDir(r.Directory)
	if len(entries) != 0 {
		t.Fatal("wrote preexisting empty directory")
	}
	outside := t.TempDir()
	linkedRoot := filepath.Join(t.TempDir(), "cache-link")
	if err := os.Symlink(outside, linkedRoot); err != nil {
		t.Skipf("symlink creation unavailable: %v", err)
	}
	if _, err := Import(context.Background(), p, linkedRoot); err == nil {
		t.Fatal("accepted cache-root symlink")
	}
	entries, _ = os.ReadDir(outside)
	if len(entries) != 0 {
		t.Fatal("wrote symlink target")
	}
}

func TestCancellationBeforeExportPublicationCleansTemporaryFile(t *testing.T) {
	id, content := fixture(t)
	parent := t.TempDir()
	destination := filepath.Join(parent, "canceled.beacon")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if err := Export(stagingCancelContext{ctx, cancel, parent}, destination, id, content); !errors.Is(err, context.Canceled) {
		t.Fatal("export staging cancellation", err)
	}
	entries, err := os.ReadDir(parent)
	if err != nil || len(entries) != 0 {
		t.Fatal("temporary export/publication leaked", entries, err)
	}
}
