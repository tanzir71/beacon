package snapshot

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/tanzir71/beacon/internal/identity"
	"github.com/tanzir71/beacon/internal/sites/app"
)

func TestInvalidManifestDoesNotPoisonAnotherKeeper(t *testing.T) {
	id, err := identity.Open(filepath.Join(t.TempDir(), "identity.key"))
	if err != nil {
		t.Fatal(err)
	}
	source := t.TempDir()
	content := []byte("signed fallback bytes")
	if err := os.WriteFile(filepath.Join(source, "index.html"), content, 0600); err != nil {
		t.Fatal(err)
	}
	capture, err := Build(t.Context(), filepath.Join(t.TempDir(), "capture"), id, app.App{Path: source, Kind: app.KindStatic, Slug: "fallback", Name: "Fallback", Index: "index.html"})
	if err != nil {
		t.Fatal(err)
	}
	defer capture.Close()
	store, err := OpenStore(t.Context(), t.Context(), filepath.Join(t.TempDir(), "saved"), id)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	offer := Offer{ID: capture.Proof.ID, Signer: capture.Proof.Signer, Slug: "fallback", Name: "Fallback", AsOf: capture.Proof.AsOf.Unix(), Bytes: capture.Proof.Total, Nonce: strings.Repeat("1", 32)}
	corrupt := true
	badKeeper, err := identity.Open(filepath.Join(t.TempDir(), "keeper.key"))
	if err != nil {
		t.Fatal(err)
	}
	roundTrip := func(ctx context.Context, provider string, r *http.Request) (*http.Response, error) {
		w := httptest.NewRecorder()
		switch {
		case r.Method == http.MethodPost:
			w.WriteHeader(http.StatusAccepted)
			_ = json.NewEncoder(w).Encode(Publication{Job: offer.Nonce, State: "ready", ID: offer.ID, ManifestBytes: len(capture.Proof.Wire), ContentBytes: offer.Bytes})
		case strings.HasSuffix(r.URL.Path, "/manifest"):
			offset, _ := strconv.Atoi(r.URL.Query().Get("offset"))
			size, _ := strconv.Atoi(r.URL.Query().Get("size"))
			wire := bytes.Clone(capture.Proof.Wire)
			if corrupt {
				wire[0] = '!'
			}
			w.Header().Set("X-Beacon-Snapshot-ID", offer.ID)
			w.Header().Set("X-Beacon-Snapshot-Bytes", strconv.Itoa(len(wire)))
			_, _ = w.Write(wire[offset:min(offset+size, len(wire))])
		case strings.HasSuffix(r.URL.Path, "/chunk"):
			data, err := capture.Chunk(ctx, r.URL.Query().Get("hash"))
			if err != nil {
				return nil, err
			}
			_, _ = w.Write(data)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
		return w.Result(), nil
	}
	if _, err := store.DownloadCopy(t.Context(), badKeeper.NostrPublicKey().Hex(), offer, roundTrip, nil); err == nil {
		t.Fatal("invalid manifest became a saved copy")
	}
	corrupt = false
	if copy, err := store.DownloadCopy(t.Context(), offer.Signer, offer, roundTrip, nil); err != nil || !copy.Complete || copy.ID != offer.ID {
		t.Fatal("a different keeper could not replace invalid unverified bytes", copy, err)
	}
	read, err := store.ReadFile(t.Context(), offer.ID, "index.html", 0, len(content))
	if err != nil || !bytes.Equal(read, content) {
		t.Fatal("fallback bytes changed", err)
	}
}
