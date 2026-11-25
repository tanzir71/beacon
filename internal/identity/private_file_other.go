//go:build !windows

package identity

import (
	"os"
	"syscall"

	"github.com/tanzir71/beacon/internal/i18n"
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
		return i18n.Errorf("platform.errorExpectedCurrentUserOwnershipAndMode0600")
	}
	return nil
}
