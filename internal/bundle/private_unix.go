//go:build !windows

package bundle

import (
	"os"
	"syscall"

	"github.com/tanzir71/beacon/internal/i18n"
)

func createPrivateDir(name string) error { return os.Mkdir(name, 0700) }

func checkPrivateDir(_ string, info os.FileInfo) error {
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok || int64(stat.Uid) != int64(os.Geteuid()) || info.Mode().Perm()&0077 != 0 {
		return i18n.Errorf("bundle.errorCacheDirectoryMustBePrivateAndOwnedByCurrentUser")
	}
	return nil
}
