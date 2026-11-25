package state

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/tanzir71/beacon/internal/i18n"
)

func TestStoredWarningsRenderWithoutRewritingState(t *testing.T) {
	t.Parallel()
	notice := i18n.NewNotice("notice.portFallback", "32123", "8000")
	directory := t.TempDir()
	fixtureRoot, err := os.OpenRoot(directory)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = fixtureRoot.Close() }()
	path := filepath.Join(directory, "state.json")
	if err := Save(path, State{HTTPPort: 8000, Warnings: []Warning{
		{Code: "port_fallback", Message: notice.Message, Copy: notice.Copy},
		{Code: "old_binary", Message: "legacy %v {0} বাংলা"},
		{Code: "future_binary", Message: "future fallback", Copy: i18n.Copy{Key: "notice.future"}},
	}}); err != nil {
		t.Fatal(err)
	}
	before, err := fixtureRoot.ReadFile("state.json")
	if err != nil {
		t.Fatal(err)
	}
	loaded, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	localized := LocalizedWarnings(loaded.Warnings, "bn-Latn")
	if localized[0].Message != "Port 32123 paoa jacche na, tai Beacon port 8000 babohar korche." || localized[0].Code != "port_fallback" || localized[1].Message != "legacy %v {0} বাংলা" || localized[2].Message != "future fallback" {
		t.Fatalf("warnings = %#v", localized)
	}
	localized[0].Copy.Arguments[0] = "changed"
	if loaded.Warnings[0].Copy.Arguments[0] != "32123" || loaded.Warnings[0].Message != notice.Message {
		t.Fatal("rendering mutated the stored warning")
	}
	after, err := fixtureRoot.ReadFile("state.json")
	if err != nil || !bytes.Equal(before, after) {
		t.Fatalf("rendering rewrote state: %v", err)
	}
	legacy, err := Load(filepath.Join(t.TempDir(), "absent.json"))
	if err != nil || len(legacy.Warnings) != 0 {
		t.Fatalf("absent state changed: %#v %v", legacy, err)
	}
}
