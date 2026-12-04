package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/tanzir71/beacon/internal/links/addressbook"
)

func TestDefaultSeedPublisherSmoke(t *testing.T) {
	now := time.Now().Truncate(time.Second)
	directory := t.TempDir()
	manifest, key, output := filepath.Join(directory, "manifest.json"), filepath.Join(directory, "curator.key"), filepath.Join(directory, "compiled.json")
	m := addressbook.SeedManifest{Version: 2, ID: "beacon-default-internet", Name: "Publisher smoke", IssuedAt: now.Unix(), ExpiresAt: now.Add(time.Hour).Unix(), Entries: []addressbook.SeedEntry{}, InternetEndpoints: []string{"wss://a.example", "wss://b.example", "wss://c.example"}}
	wire, _ := json.Marshal(m)
	if err := os.WriteFile(manifest, wire, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := publish(t.Context(), manifest, key, output, false, now); err == nil {
		t.Fatal("silently created a curator key")
	}
	if err := publish(t.Context(), manifest, key, output, true, now); err != nil {
		t.Fatal(err)
	}
	document, err := os.ReadFile(output)
	if err != nil {
		t.Fatal(err)
	}
	if _, review, err := addressbook.ReviewBundledInternetSeeds(document, now); err != nil || !review.Valid || len(review.InternetEndpoints) != 3 {
		t.Fatal(review, err)
	}
	if err := publish(t.Context(), manifest, key, output, false, now); err == nil {
		t.Fatal("overwrote an existing public document")
	}
	if err := publish(t.Context(), manifest, key, filepath.Join(directory, "other.json"), true, now); err == nil {
		t.Fatal("replaced an existing curator key")
	}
}
