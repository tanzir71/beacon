package bundle

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"fiatjaf.com/nostr"
)

func TestControlProofMetadataVersionPrivacyAndFullVerification(t *testing.T) {
	id, _ := fixture(t)
	private := []byte("private exact terminal-consumption references")
	if err := Export(t.Context(), filepath.Join(t.TempDir(), "refused.beacon"), id, Content{ControlProofs: private}); err == nil {
		t.Fatal("private terminal references escaped through raw export")
	}
	for _, attack := range []string{"valid", "v1", "v2", "domain", "missing", "empty", "late-corruption"} {
		t.Run(attack, func(t *testing.T) {
			proofData := bytes.Clone(private)
			book := []byte("opaque owner-produced private book")
			m := manifest{Version: controlProofVersion, Entries: []entry{{addressBookName, int64(len(book)), digest(book)}, {controlProofName, int64(len(proofData)), digest(proofData)}}}
			domain := controlProofDomain
			switch attack {
			case "v1":
				m.Version, domain = Version, manifestDomain
			case "v2":
				m.Version, domain = addressBookVersion, addressBookDomain
			case "domain":
				domain = addressBookDomain
			case "missing":
				m.Entries = m.Entries[:1]
			case "empty":
				proofData = nil
				m.Entries[1].Size, m.Entries[1].SHA256 = 0, digest(proofData)
			case "late-corruption":
				proofData = append(proofData, 'x')
			}
			content, err := json.Marshal(m)
			if err != nil {
				t.Fatal(err)
			}
			proof := nostr.Event{Kind: 30078, CreatedAt: nostr.Now(), Tags: nostr.Tags{{"d", domain}}, Content: string(content)}
			if err := id.Signer().SignEvent(t.Context(), &proof); err != nil {
				t.Fatal(err)
			}
			items := []zipItem{{manifestName, []byte(proof.String()), 0600}, {addressBookName, book, 0600}}
			if attack != "missing" {
				items = append(items, zipItem{controlProofName, proofData, 0600})
			}
			archive := writeArchive(t, items)
			zr, err := zip.OpenReader(archive)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = zr.Close() }()
			cache := filepath.Join(t.TempDir(), "cache")
			// Shared post-encryption verifier. The real four-file handover test
			// exercises the public age boundary with actual SDK proofs.
			result, err := importArchive(t.Context(), &zr.Reader, cache, true)
			if attack != "valid" {
				if err == nil || result.ControlProofs != nil || result.AddressBook != nil {
					t.Fatal("invalid v3 data returned a transient private prefix", err)
				}
				if _, err := os.Lstat(cache); !os.IsNotExist(err) {
					t.Fatal("invalid v3 metadata published a cache", err)
				}
				return
			}
			if err != nil || !bytes.Equal(result.ControlProofs, private) || !bytes.Equal(result.AddressBook, book) {
				t.Fatal("private metadata lost", err)
			}
			for _, name := range []string{controlProofName, addressBookName} {
				if _, err := os.Lstat(filepath.Join(result.Directory, name)); !os.IsNotExist(err) {
					t.Fatal("transient metadata persisted", name, err)
				}
			}
			again, err := importArchive(t.Context(), &zr.Reader, cache, true)
			if err != nil || !again.AlreadyImported || !bytes.Equal(again.ControlProofs, private) {
				t.Fatal("cache hit suppressed unapplied proof metadata", err)
			}
			rawCache := filepath.Join(t.TempDir(), "raw-refused")
			if _, err := Import(t.Context(), archive, rawCache); err == nil {
				t.Fatal("raw import accepted private confirmation metadata")
			}
			if _, err := os.Lstat(rawCache); !os.IsNotExist(err) {
				t.Fatal("raw refusal wrote a cache", err)
			}
		})
	}
}
