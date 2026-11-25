package sqlitebrowser

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tanzir71/beacon/internal/i18n"
)

func TestReadOnlyFailureKeepsLanguageCauseAndLiteralPath(t *testing.T) {
	directory := t.TempDir()
	missing := filepath.Join(directory, "raw %v {0} বাংলা.sqlite")
	_, err := Browse(t.Context(), missing)
	if !errors.Is(err, os.ErrNotExist) || !strings.Contains(i18n.ErrorText("bn", err), "SQLite database dekha jayni") || !strings.Contains(i18n.ErrorText("bn", err), "raw %v {0} বাংলা.sqlite") {
		t.Fatalf("database diagnostic lost copy/cause/data: %v", err)
	}
	entries, err := os.ReadDir(directory)
	if err != nil || len(entries) != 0 {
		t.Fatal("read-only failure created a database")
	}
}
