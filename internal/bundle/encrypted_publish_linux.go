package bundle

import (
	"context"
	"errors"
	"os"

	"golang.org/x/sys/unix"
)

func moveEncryptedFile(ctx context.Context, source, destination string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	err := unix.Renameat2(unix.AT_FDCWD, source, unix.AT_FDCWD, destination, unix.RENAME_NOREPLACE)
	if errors.Is(err, unix.ENOSYS) || errors.Is(err, unix.EINVAL) || errors.Is(err, unix.EOPNOTSUPP) {
		// Old kernels/filesystems may still support the original exclusive link
		// publication. Never fall back to a replacing rename.
		return os.Link(source, destination)
	}
	return err
}
