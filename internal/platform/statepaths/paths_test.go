package statepaths

import (
	"errors"
	"path/filepath"
	"testing"
)

func TestManagedStateSourceSmoke(t *testing.T) {
	root := t.TempDir()
	state := filepath.Join(root, "state")
	if err := ValidateSources(state, nil, []string{root}); !errors.Is(err, ErrSource) {
		t.Fatal("ancestor reference allowed", err)
	}
	if err := ValidateSources(state, []string{root}, nil); !errors.Is(err, ErrSource) {
		t.Fatal("collection could expose state", err)
	}
	if err := ValidateSources(state, nil, []string{filepath.Join(state, "ca")}); !errors.Is(err, ErrSource) {
		t.Fatal("state child reference allowed", err)
	}
	if err := ValidateSources(state, nil, []string{filepath.Join(root, "site")}); err != nil {
		t.Fatal("disjoint source refused", err)
	}
	if err := ValidateSources(filepath.Join(root, ".hidden", "state"), []string{root}, nil); err != nil {
		t.Fatal("scanner-excluded collection child refused", err)
	}
}
