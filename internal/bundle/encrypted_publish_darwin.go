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
	err := unix.RenamexNp(source, destination, unix.RENAME_EXCL)
	if errors.Is(err, unix.ENOSYS) || errors.Is(err, unix.EINVAL) || errors.Is(err, unix.ENOTSUP) {
		return os.Link(source, destination)
	}
	return err
}
