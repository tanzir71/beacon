//go:build !windows && !linux && !darwin

package bundle

import (
	"context"
	"os"
)

func moveEncryptedFile(ctx context.Context, source, destination string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	return os.Link(source, destination)
}
