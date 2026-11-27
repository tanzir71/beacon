package bundle

import "context"

func moveEncryptedFile(ctx context.Context, source, destination string) error {
	// The existing native no-replace MoveFileEx path works for files as well as
	// directories, including filesystems that do not provide hard links.
	return publishDirectory(ctx, source, destination)
}
