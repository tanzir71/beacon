package statelock

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestStateOwnerSmoke(t *testing.T) {
	directory := filepath.Join(t.TempDir(), "state")
	if owner, err := Acquire(directory, filepath.Join(directory, fileName)); !errors.Is(err, ErrPath) {
		_ = owner.Close()
		t.Fatal("writable output could replace the lock", err)
	}
	first, err := Acquire(directory)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = first.Close() })
	if other, err := Acquire(directory); !errors.Is(err, ErrBusy) {
		_ = other.Close()
		t.Fatal("second owner was not refused", err)
	}
	if err := first.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(directory, fileName)); err != nil {
		t.Fatal("release removed the shared lock inode", err)
	}
	next, err := Acquire(directory)
	if err != nil {
		t.Fatal("released owner stayed locked", err)
	}
	if err := next.Close(); err != nil {
		t.Fatal(err)
	}
}
