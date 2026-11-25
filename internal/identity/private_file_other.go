//go:build !windows

package identity

import (
	"errors"
	"os"
	"syscall"
)

func protectPrivateFile(f *os.File) error { return f.Chmod(0o600) }

func createPrivateTemp(dir string) (*os.File, error) { return os.CreateTemp(dir, ".identity-*") }

func checkPrivateFile(f *os.File) error {
	info, err := f.Stat()
	if err != nil {
		return err
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	if info.Mode().Perm() != 0o600 || !ok || int64(stat.Uid) != int64(os.Geteuid()) {
		return errors.New("expected current-user ownership and mode 0600")
	}
	return nil
}
