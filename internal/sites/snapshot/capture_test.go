package snapshot

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/tanzir71/beacon/internal/identity"
	"github.com/tanzir71/beacon/internal/sites/app"
)

func TestSavedSiteManifestSmoke(t *testing.T) {
	source := t.TempDir()
	private := filepath.Join(t.TempDir(), "private")
	id, err := identity.Open(filepath.Join(t.TempDir(), "identity.key"))
	if err != nil {
		t.Fatal(err)
	}
	files := map[string][]byte{"index.html": []byte("<h1>unchanged saved site</h1>"), "asset.bin": bytes.Repeat([]byte{42}, ChunkBytes+17), ".env": []byte("not saved"), "beacon.json": []byte("not saved")}
	for name, data := range files {
		if err := os.WriteFile(filepath.Join(source, name), data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	capture, err := Build(t.Context(), private, id, app.App{Path: source, Kind: app.KindStatic, Slug: "demo", Name: "Demo", Index: "index.html"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := capture.Close(); err != nil {
			t.Error(err)
		}
	})
	proof, err := Verify(capture.Proof.Wire, id.NostrPublicKey().Hex(), "demo")
	if err != nil || len(proof.Manifest.Files) != 2 {
		t.Fatal("signed source manifest", proof, err)
	}
	for _, file := range proof.Manifest.Files {
		var combined []byte
		for _, hash := range file.Chunks {
			chunk, err := capture.Chunk(t.Context(), hash)
			if err != nil {
				t.Fatal(err)
			}
			combined = append(combined, chunk...)
		}
		if !bytes.Equal(combined, files[file.Path]) || Hash(combined) != file.BLAKE3 {
			t.Fatal("file/chunk BLAKE3 mismatch", file.Path)
		}
	}
	if _, err := Verify(proof.Wire, id.NostrPublicKey().Hex(), "another-site"); err == nil {
		t.Fatal("signature substituted across sites")
	}
	tampered := bytes.Replace(proof.Wire, []byte("Demo"), []byte("Evil"), 1)
	if _, err := Verify(tampered, id.NostrPublicKey().Hex(), "demo"); err == nil {
		t.Fatal("tampered manifest accepted")
	}
	duplicate := append([]byte(`{"kind":30078,`), proof.Wire[1:]...)
	if _, err := Verify(duplicate, id.NostrPublicKey().Hex(), "demo"); err == nil {
		t.Fatal("duplicate field accepted")
	}
	for hash := range proof.Chunks {
		if err := capture.root.WriteFile("chunks/"+hash, []byte("tampered"), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := capture.Chunk(t.Context(), hash); err == nil {
			t.Fatal("tampered stored chunk accepted")
		}
		break
	}
	if err := capture.Close(); err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(private)
	if err != nil || len(entries) != 0 {
		t.Fatal("capture workspace escaped cleanup", entries, err)
	}
	for name, data := range files {
		after, err := os.ReadFile(filepath.Join(source, name))
		if err != nil || !bytes.Equal(after, data) {
			t.Fatal("capture changed source", name, err)
		}
	}
}
