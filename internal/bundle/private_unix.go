//go:build !windows

package bundle

import (
	"errors"
	"os"
	"syscall"
)

func createPrivateDir(name string) error { return os.Mkdir(name, 0700) }

func checkPrivateDir(_ string, info os.FileInfo) error {
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok || int64(stat.Uid) != int64(os.Geteuid()) || info.Mode().Perm()&0077 != 0 {
		return errors.New("cache directory must be private and owned by current user")
	}
	return nil
}
