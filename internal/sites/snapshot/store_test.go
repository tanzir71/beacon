package snapshot

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/tanzir71/beacon/internal/identity"
	"github.com/tanzir71/beacon/internal/sites/app"
)

func TestSavedSiteStoreResumeSmoke(t *testing.T) {
	id, err := identity.Open(filepath.Join(t.TempDir(), "identity.key"))
	if err != nil {
		t.Fatal(err)
	}
	source := t.TempDir()
	content := bytes.Repeat([]byte("private saved-site bytes 123456789\x00\xff"), 800)
	if err := os.WriteFile(filepath.Join(source, "index.html"), content, 0600); err != nil {
		t.Fatal(err)
	}
	capture, err := Build(t.Context(), filepath.Join(t.TempDir(), "captures"), id, app.App{Path: source, Kind: app.KindStatic, Slug: "resume", Name: "Resumable site", Index: "index.html"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = capture.Close() })
	directory := filepath.Join(t.TempDir(), "saved")
	open := func() *Store {
		t.Helper()
		store, err := OpenStore(t.Context(), context.Background(), directory, id)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = store.Close() })
		return store
	}
	store := open()
	staged, err := store.StartIncoming(t.Context(), capture.Proof.Signer, "resume", capture.Proof.ID, len(capture.Proof.Wire))
	if err != nil {
		t.Fatal(err)
	}
	half := len(capture.Proof.Wire) / 2
	if _, err := store.AppendIncoming(t.Context(), staged.Peer, staged.Slug, staged.ID, 0, capture.Proof.Wire[:half]); err != nil {
		t.Fatal(err)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	store = open()
	staged, err = store.StartIncoming(t.Context(), staged.Peer, staged.Slug, staged.ID, staged.Total)
	if err != nil || !bytes.Equal(staged.Data, capture.Proof.Wire[:half]) {
		t.Fatal("manifest restart lost bytes", err)
	}
	if _, err := store.AppendIncoming(t.Context(), staged.Peer, staged.Slug, staged.ID, half, capture.Proof.Wire[half:]); err != nil {
		t.Fatal(err)
	}
	kept, err := store.PromoteIncoming(t.Context(), capture.Proof.Signer, "resume")
	if err != nil || kept.Complete {
		t.Fatal("resumable admission", kept, err)
	}
	missing, err := store.Missing(t.Context(), kept.ID)
	if err != nil || len(missing) < 2 {
		t.Fatal("fixture must span chunks", missing, err)
	}
	first := missing[0]
	data, err := capture.Chunk(t.Context(), first)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.PutChunk(t.Context(), kept.ID, first, data); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Copy(t.Context(), kept.ID); !errors.Is(err, ErrMissing) {
		t.Fatal("partial copy advertised complete", err)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	store = open()
	missing, err = store.Missing(t.Context(), kept.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, hash := range missing {
		if hash == first {
			t.Fatal("restart lost verified progress")
		}
		data, err := capture.Chunk(t.Context(), hash)
		if err != nil {
			t.Fatal(err)
		}
		if err := store.PutChunk(t.Context(), kept.ID, hash, data); err != nil {
			t.Fatal(err)
		}
	}
	kept, err = store.Finish(t.Context(), kept.ID)
	if err != nil || !kept.Complete {
		t.Fatal("publication before verification", kept, err)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	store = open()
	var read []byte
	if _, err := store.ReadChunk(t.Context(), kept.ID, Hash([]byte("not in this signed manifest"))); !errors.Is(err, ErrMissing) {
		t.Fatal("unrelated hash escaped copy scope", err)
	}
	chunk, err := store.ReadChunk(t.Context(), kept.ID, first)
	if err != nil || Hash(chunk) != first {
		t.Fatal("complete copy chunk failed verification", err)
	}
	for int64(len(read)) < int64(len(content)) {
		data, err := store.ReadFile(t.Context(), kept.ID, "index.html", int64(len(read)), ChunkBytes)
		if err != nil {
			t.Fatal(err)
		}
		read = append(read, data...)
	}
	if !bytes.Equal(read, content) {
		t.Fatal("reopened saved bytes changed")
	}
	rows, err := store.List(t.Context())
	if err != nil || len(rows) != 1 || !rows[0].Complete || rows[0].AsOf != capture.Proof.AsOf.Unix() {
		t.Fatal("reopened copy facts", rows, err)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"saved-sites.db", "saved-sites.db-wal"} {
		data, err := os.ReadFile(filepath.Join(directory, name))
		if err != nil && !os.IsNotExist(err) {
			t.Fatal(err)
		}
		if bytes.Contains(data, content[:80]) || bytes.Contains(data, capture.Proof.Wire) || bytes.Contains(data, []byte("Resumable site")) {
			t.Fatal("plaintext saved data in SQLite", name)
		}
	}
	wrong, err := identity.Open(filepath.Join(t.TempDir(), "wrong.key"))
	if err != nil {
		t.Fatal(err)
	}
	if other, err := OpenStore(t.Context(), context.Background(), directory, wrong); err == nil {
		_ = other.Close()
		t.Fatal("wrong key opened saved store")
	}
	store = open()
	otherManifest := capture.Proof.Manifest
	otherManifest.Slug = "another"
	otherProof, err := Sign(t.Context(), id, otherManifest)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.Begin(t.Context(), otherProof.Wire, otherProof.Signer, "another"); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Finish(t.Context(), otherProof.ID); err != nil {
		t.Fatal(err)
	}
	if err := store.Forget(t.Context(), otherProof.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Copy(t.Context(), kept.ID); err != nil {
		t.Fatal("forget removed shared chunks", err)
	}
	if _, err := store.db.ExecContext(t.Context(), "UPDATE chunks SET payload='tampered' WHERE hash=?", first); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Missing(t.Context(), kept.ID); err == nil {
		t.Fatal("tampered encrypted chunk accepted")
	}
	if err := store.PutChunk(t.Context(), kept.ID, first, data); err == nil {
		t.Fatal("tampered row silently repaired")
	}
	if _, err := store.Copy(t.Context(), kept.ID); err == nil {
		t.Fatal("corrupt saved copy was opened")
	}
	if err := store.Forget(t.Context(), kept.ID); err != nil {
		t.Fatal(err)
	}
	if rows, err := store.List(t.Context()); err != nil || len(rows) != 0 {
		t.Fatal("forget retained copy", rows, err)
	}
}
