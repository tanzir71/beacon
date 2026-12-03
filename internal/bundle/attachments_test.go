package bundle

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"path/filepath"
	"testing"

	"fiatjaf.com/nostr"
)

func TestAttachmentEncryptionAndCacheSmoke(t *testing.T) {
	id, _ := fixture(t)
	opaque := []byte("bounded opaque Events ciphertext, semantics owned by Events")
	content := Content{AttachmentFiles: [][]byte{opaque}}
	if err := Export(t.Context(), filepath.Join(t.TempDir(), "refused.beacon"), id, content); err == nil {
		t.Fatal("raw export accepted file metadata")
	}
	name := "attachments/" + digest(opaque) + ".json"
	m := manifest{Version: attachmentVersion, Entries: []entry{{Path: name, Size: int64(len(opaque)), SHA256: digest(opaque)}}}
	wire, _ := json.Marshal(m)
	proof := nostr.Event{Kind: 30078, CreatedAt: nostr.Now(), Tags: nostr.Tags{{"d", attachmentDomain}}, Content: string(wire)}
	if err := id.Signer().SignEvent(t.Context(), &proof); err != nil {
		t.Fatal(err)
	}
	archive := writeArchive(t, []zipItem{{manifestName, []byte(proof.String()), 0600}, {name, opaque, 0600}})
	if _, err := Import(t.Context(), archive, filepath.Join(t.TempDir(), "raw-cache")); err == nil {
		t.Fatal("raw import accepted file metadata")
	}
	zr, err := zip.OpenReader(archive)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = zr.Close() }()
	cache := filepath.Join(t.TempDir(), "cache")
	for index := 0; index < 2; index++ {
		result, err := importArchive(t.Context(), &zr.Reader, cache, true)
		if err != nil || len(result.AttachmentFiles) != 1 || !bytes.Equal(result.AttachmentFiles[0], opaque) || result.AlreadyImported != (index == 1) {
			t.Fatal("opaque file/cache hit", err)
		}
	}
}
