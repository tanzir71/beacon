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

func TestHostedMetadataEncryptionAndCacheSmoke(t *testing.T) {
	id, _ := fixture(t)
	private := []byte("private phone-host associations, owner verified separately")
	if err := Export(t.Context(), filepath.Join(t.TempDir(), "raw-refused.beacon"), id, Content{HostedIdentities: private}); err == nil {
		t.Fatal("raw export accepted private phone metadata")
	}
	m := manifest{Version: hostedVersion, Entries: []entry{{Path: hostedName, Size: int64(len(private)), SHA256: digest(private)}}}
	content, _ := json.Marshal(m)
	proof := nostr.Event{Kind: 30078, CreatedAt: nostr.Now(), Tags: nostr.Tags{{"d", hostedDomain}}, Content: string(content)}
	if err := id.Signer().SignEvent(t.Context(), &proof); err != nil {
		t.Fatal(err)
	}
	archive := writeArchive(t, []zipItem{{manifestName, []byte(proof.String()), 0600}, {hostedName, private, 0600}})
	if _, err := Import(t.Context(), archive, filepath.Join(t.TempDir(), "raw-cache")); err == nil {
		t.Fatal("raw import accepted private phone metadata")
	}
	zr, err := zip.OpenReader(archive)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = zr.Close() }()
	cache := filepath.Join(t.TempDir(), "private-cache")
	for index := 0; index < 2; index++ {
		result, err := importArchive(t.Context(), &zr.Reader, cache, true)
		if err != nil || !bytes.Equal(result.HostedIdentities, private) || result.AlreadyImported != (index == 1) {
			t.Fatal("transient metadata/cache hit", result.AlreadyImported, err)
		}
		if _, err := os.Stat(filepath.Join(result.Directory, hostedName)); !os.IsNotExist(err) {
			t.Fatal("decrypted identity associations cached", err)
		}
	}
}
