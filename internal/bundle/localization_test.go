package bundle

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tanzir71/beacon/internal/i18n"
)

func TestCacheFailureKeepsLanguageWithoutRepair(t *testing.T) {
	archive, _, _ := exported(t)
	directory := t.TempDir()
	root, err := os.OpenRoot(directory)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = root.Close() }()
	if err := root.WriteFile("cache", []byte("unchanged %v {0} বাংলা"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, failure := Import(t.Context(), archive, filepath.Join(directory, "cache"))
	got := i18n.ErrorText("bn", failure)
	if failure == nil || failure.Error() != "bundle: cache ancestor is not a real directory" || !strings.Contains(got, "Bundle-er cache path-e folder chara onno kichhu ache") {
		t.Fatalf("bundle lost its cache failure language/facts: %v / %q", failure, got)
	}
	content, err := root.ReadFile("cache")
	if err != nil || string(content) != "unchanged %v {0} বাংলা" {
		t.Fatal("failed import repaired the rejected cache")
	}
	entries, err := os.ReadDir(directory)
	if err != nil || len(entries) != 1 {
		t.Fatal("failed import created cache content")
	}
}
