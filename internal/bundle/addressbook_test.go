package bundle

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"testing"

	"fiatjaf.com/nostr"
	"filippo.io/age"
)

func TestAddressBookBundleRequiresEncryptionAndKeepsDecryptedClaimsOffDisk(t *testing.T) {
	id, content := fixture(t)
	content.AddressBook = []byte(`{"version":1,"records":[{"opaque":"sensitive-signed-contact-2137"}]}`)
	plain := filepath.Join(t.TempDir(), "plain.beacon")
	if err := Export(t.Context(), plain, id, content); err == nil {
		t.Fatal("contact claims exported without a passphrase")
	}
	if _, err := os.Lstat(plain); !os.IsNotExist(err) {
		t.Fatal("failed raw export left a file", err)
	}
	archive := filepath.Join(t.TempDir(), "contacts.beacon")
	const passphrase = "transfer these signed contacts"
	if err := ExportEncrypted(t.Context(), archive, id, content, passphrase); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(archive) // #nosec G304 -- Explicit archive in this test's TempDir.
	if err != nil || bytes.Contains(raw, content.AddressBook) {
		t.Fatal("encrypted archive exposed contacts", err)
	}
	cache := filepath.Join(t.TempDir(), "cache")
	first, err := ImportEncrypted(t.Context(), archive, cache, passphrase)
	if err != nil || first.AlreadyImported || !bytes.Equal(first.AddressBook, content.AddressBook) {
		t.Fatal("contact transfer lost data", err)
	}
	second, err := ImportEncrypted(t.Context(), archive, cache, passphrase)
	if err != nil || !second.AlreadyImported || second.BundleID != first.BundleID || !bytes.Equal(second.AddressBook, content.AddressBook) {
		t.Fatal("cached archive suppressed unapplied contact data", err)
	}
	root, err := os.OpenRoot(cache)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = root.Close() }()
	if err := filepath.WalkDir(cache, func(name string, entry os.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		relative, err := filepath.Rel(cache, name)
		if err != nil {
			return err
		}
		data, err := root.ReadFile(relative)
		if err != nil {
			return err
		}
		if bytes.Contains(data, []byte("sensitive-signed-contact-2137")) || filepath.Base(name) == addressBookName {
			t.Fatal("decrypted contact claims persisted in archive cache", name)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	// The standard SDK can expose the authenticated plaintext ZIP, but the
	// product's raw import must refuse contact transfers from it.
	identity, err := age.NewScryptIdentity(passphrase)
	if err != nil {
		t.Fatal(err)
	}
	reader, err := age.Decrypt(bytes.NewReader(raw), identity)
	if err != nil {
		t.Fatal(err)
	}
	decrypted, err := io.ReadAll(reader)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(plain, decrypted, 0600); err != nil { // #nosec G703 -- Explicit TempDir file, used only to test raw import refusal.
		t.Fatal(err)
	}
	rejectedCache := filepath.Join(t.TempDir(), "must-not-exist")
	if _, err := Import(t.Context(), plain, rejectedCache); err == nil {
		t.Fatal("raw import accepted contacts from a plaintext archive")
	}
	if _, err := os.Lstat(rejectedCache); !os.IsNotExist(err) {
		t.Fatal("rejected plaintext contacts created a cache", err)
	}
}

func TestAddressBookManifestVersionAndTransientCacheSemantics(t *testing.T) {
	id, _ := fixture(t)
	for _, attack := range []string{"valid", "unknown-version", "wrong-domain", "legacy-book", "missing-book", "empty-book", "book-case", "oversized-book", "late-site-corruption"} {
		t.Run(attack, func(t *testing.T) {
			book := []byte("private-contact-claims-7741")
			site := []byte("inert saved copy")
			m := manifest{Version: addressBookVersion, Entries: []entry{{addressBookName, int64(len(book)), digest(book)}, {"sites/guide/index.html", int64(len(site)), digest(site)}}}
			domain := addressBookDomain
			switch attack {
			case "unknown-version":
				m.Version = controlProofVersion + 1
			case "wrong-domain":
				domain = manifestDomain
			case "legacy-book":
				m.Version, domain = Version, manifestDomain
			case "missing-book":
				m.Entries = m.Entries[1:]
			case "empty-book":
				book = nil
				m.Entries[0].Size, m.Entries[0].SHA256 = 0, digest(book)
			case "book-case":
				m.Entries[0].Path = "Address-Book.json"
			case "oversized-book":
				m.Entries[0].Size = MaxFileBytes + 1
			case "late-site-corruption":
				site = append(site, 'x')
			}
			content, err := json.Marshal(m)
			if err != nil {
				t.Fatal(err)
			}
			proof := nostr.Event{Kind: 30078, CreatedAt: nostr.Now(), Tags: nostr.Tags{{"d", domain}}, Content: string(content)}
			if err := id.Signer().SignEvent(t.Context(), &proof); err != nil {
				t.Fatal(err)
			}
			items := []zipItem{{manifestName, []byte(proof.String()), 0600}}
			if attack != "missing-book" {
				items = append(items, zipItem{m.Entries[0].Path, book, 0600})
			}
			items = append(items, zipItem{"sites/guide/index.html", site, 0600})
			archive := writeArchive(t, items)
			zr, err := zip.OpenReader(archive)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = zr.Close() }()
			cache := filepath.Join(t.TempDir(), "cache")
			// Exercise the shared verifier after the encryption boundary. The
			// separate public test proves raw import cannot select this mode.
			result, err := importArchive(t.Context(), &zr.Reader, cache, true)
			if attack != "valid" {
				if err == nil || result.BundleID != "" || result.AddressBook != nil {
					t.Fatal("malicious v2 archive returned a contact prefix", result.BundleID, err)
				}
				if _, err := os.Lstat(cache); !os.IsNotExist(err) {
					t.Fatal("invalid v2 archive published a cache", err)
				}
				return
			}
			if err != nil || !bytes.Equal(result.AddressBook, book) || len(result.Sites) != 1 {
				t.Fatal("valid v2 verifier", err)
			}
			// A cache with an extra plaintext contact file is not a valid existing
			// cache; duplicate import must refuse it rather than normalize it away.
			if err := os.WriteFile(filepath.Join(result.Directory, addressBookName), book, 0600); err != nil { // #nosec G703 -- Verified directory under this test's fresh TempDir.
				t.Fatal(err)
			}
			if result, err := importArchive(t.Context(), &zr.Reader, cache, true); err == nil || result.AddressBook != nil {
				t.Fatal("unexpected plaintext cache file accepted", err)
			}
		})
	}
}
