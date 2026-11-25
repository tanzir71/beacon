package indexer

import (
	"bytes"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"testing"

	"github.com/tanzir71/beacon/internal/sites/app"
)

func TestRootManifestFilesAreControlMetadataNotSearchContent(t *testing.T) {
	for _, nestedAsset := range []bool{false, true} {
		t.Run(map[bool]string{false: "root manifests", true: "nested asset survives"}[nestedAsset], func(t *testing.T) {
			root := t.TempDir()
			original := []byte(`{"type":"static"}`)
			for _, file := range []string{"beacon.json", "dropserve.json"} {
				if err := os.WriteFile(filepath.Join(root, file), original, 0600); err != nil {
					t.Fatal(err)
				}
			}
			if err := os.WriteFile(filepath.Join(root, "index.html"), []byte("site content"), 0600); err != nil {
				t.Fatal(err)
			}
			want := []string{"index.html"}
			if nestedAsset {
				if err := os.Mkdir(filepath.Join(root, "assets"), 0700); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(root, "assets", "beacon.json"), []byte("user content"), 0600); err != nil {
					t.Fatal(err)
				}
				want = []string{"beacon.json", "index.html"}
			}
			entries := Build([]app.App{{Slug: "notes", Path: root, Kind: app.KindStatic, Index: "index.html"}})
			if len(entries) != 1 {
				t.Fatalf("site disappeared: %+v", entries)
			}
			actual := append([]string{}, entries[0].fileNames...)
			sort.Strings(actual)
			if !reflect.DeepEqual(actual, want) {
				t.Fatalf("control files entered searchable content or assets disappeared: got %v want %v", actual, want)
			}
			if results := Search(entries, "dropserve.json"); len(results) != 0 {
				t.Fatal("legacy control filename is still advertised through search")
			}
			for _, file := range []string{"beacon.json", "dropserve.json"} {
				data, err := os.ReadFile(filepath.Join(root, file)) // #nosec G304 -- root control-file fixtures must remain untouched.
				if err != nil || !bytes.Equal(data, original) {
					t.Fatal("indexer edited source configuration", err)
				}
			}
		})
	}
}
