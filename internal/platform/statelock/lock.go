// Package statelock gives one process exclusive ownership of managed state.
package statelock

import (
	"os"
	"path/filepath"
	"sync"

	"github.com/tanzir71/beacon/internal/i18n"
	"github.com/tanzir71/beacon/internal/platform/statepaths"
)

const fileName = ".beacon-owner.lock"

var ErrBusy = i18n.Errorf("safety.errorAlreadyRunning")
var ErrPath = i18n.Errorf("safety.errorLockPath")

type Lock struct {
	file *os.File
	once sync.Once
	err  error
}

// Acquire creates no identity or configuration. Writable outputs cannot use the
// reserved lock path. The inert lock file remains after release: deleting or
// replacing it would let another owner lock a different inode.
func Acquire(directory string, writablePaths ...string) (*Lock, error) {
	path, err := statepaths.Resolve(directory)
	if err != nil {
		return nil, err
	}
	reserved := filepath.Join(path, fileName)
	for _, output := range writablePaths {
		if output == "" {
			continue
		}
		resolved, err := statepaths.Resolve(output)
		if err != nil {
			return nil, err
		}
		if statepaths.Contains(reserved, resolved) && statepaths.Contains(resolved, reserved) {
			return nil, ErrPath
		}
	}
	if err := os.MkdirAll(path, 0700); err != nil {
		return nil, err
	}
	before, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !before.IsDir() || before.Mode()&os.ModeSymlink != 0 {
		return nil, ErrBusy
	}
	root, err := os.OpenRoot(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = root.Close() }()
	opened, err := root.Stat(".")
	if err != nil || !os.SameFile(before, opened) {
		return nil, ErrBusy
	}
	if info, err := root.Lstat(fileName); err == nil {
		if !info.Mode().IsRegular() {
			return nil, ErrBusy
		}
	} else if !os.IsNotExist(err) {
		return nil, err
	}
	file, err := root.OpenFile(fileName, os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	ok := false
	defer func() {
		if !ok {
			_ = file.Close()
		}
	}()
	if err := lockFile(file); err != nil {
		return nil, err
	}
	info, err := root.Lstat(fileName)
	if err != nil || !info.Mode().IsRegular() {
		return nil, ErrBusy
	}
	locked, err := file.Stat()
	if err != nil || !os.SameFile(info, locked) {
		return nil, ErrBusy
	}
	ok = true
	return &Lock{file: file}, nil
}

// Closing the descriptor releases the kernel lock, including after a crash.
func (l *Lock) Close() error {
	if l == nil {
		return nil
	}
	l.once.Do(func() { l.err = l.file.Close() })
	return l.err
}
