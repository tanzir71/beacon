//go:build !windows

package bundle

import (
	"context"
	"os"
)

func publishDirectory(ctx context.Context, source, destination string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	return os.Rename(source, destination)
}

func openPublishedRoot(ctx context.Context, directory string) (*os.Root, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return os.OpenRoot(directory)
}
