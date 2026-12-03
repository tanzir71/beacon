package snapshot

import (
	"bytes"
	"context"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/tanzir71/beacon/internal/bundle"
	"github.com/tanzir71/beacon/internal/identity"
	"github.com/tanzir71/beacon/internal/sites/app"
	"lukechampine.com/blake3"
)

// Capture is one immutable publication. Its caller owns Close after all serving
// has stopped. Readers join before its private temporary tree is removed.
type Capture struct {
	Proof     Verified
	workspace *bundle.Workspace
	root      *os.Root
	mu        sync.Mutex
	closed    bool
	readers   sync.WaitGroup
	once      sync.Once
	closeErr  error
}

func Build(ctx context.Context, parent string, id *identity.Identity, application app.App) (_ *Capture, err error) {
	if application.Kind != app.KindStatic || ctx.Err() != nil {
		return nil, ErrInvalid
	}
	w, err := bundle.CreateWorkspace(ctx, parent)
	if err != nil {
		return nil, err
	}
	capture := &Capture{workspace: w}
	defer func() {
		if err != nil {
			err = errors.Join(err, capture.Close())
		}
	}()
	capture.root, err = w.OpenRoot()
	if err != nil {
		return nil, err
	}
	if err = capture.root.Mkdir("chunks", 0700); err != nil {
		return nil, err
	}
	sourcePath := application.Path
	if application.LooseFile {
		sourcePath = filepath.Dir(sourcePath)
	}
	source, err := os.OpenRoot(sourcePath)
	if err != nil {
		return nil, err
	}
	defer func() { _ = source.Close() }()
	name := []rune(application.Name)
	if len(name) > 120 {
		name = name[:120]
	}
	manifest := Manifest{Version: Version, Slug: application.Slug, Name: string(name), Index: application.Index, SPA: application.SPA, DirectoryListing: application.DirectoryListing, Files: []File{}}
	var total int64
	add := func(relative, target string) error {
		if len(manifest.Files) >= MaxFiles || !bundle.PortableSitePath(target) {
			return ErrInvalid
		}
		file, err := capture.captureFile(ctx, source, relative, target, MaxTotalBytes-total)
		if err != nil {
			return err
		}
		total += file.Size
		if total > MaxTotalBytes {
			return ErrInvalid
		}
		manifest.Files = append(manifest.Files, file)
		return nil
	}
	if application.LooseFile {
		manifest.Index = "index.html"
		manifest.SPA = false
		manifest.DirectoryListing = false
		err = add(filepath.Base(application.Path), manifest.Index)
	} else {
		visited := 0
		var walk func(string) error
		walk = func(directory string) error {
			if err := ctx.Err(); err != nil {
				return err
			}
			folder, err := source.Open(directory)
			if err != nil {
				return err
			}
			defer func() { _ = folder.Close() }()
			for {
				entries, readErr := folder.ReadDir(64)
				for _, entry := range entries {
					visited++
					if visited > 2*MaxFiles {
						return ErrInvalid
					}
					if strings.HasPrefix(entry.Name(), ".") || strings.EqualFold(entry.Name(), "beacon.json") || strings.EqualFold(entry.Name(), "dropserve.json") {
						continue
					}
					relative := entry.Name()
					if directory != "." {
						relative = directory + "/" + relative
					}
					if !bundle.PortableSitePath(relative) {
						return ErrInvalid
					}
					if entry.Type()&os.ModeSymlink != 0 {
						return ErrInvalid
					}
					if entry.IsDir() {
						if err := walk(relative); err != nil {
							return err
						}
					} else if err := add(relative, relative); err != nil {
						return err
					}
				}
				if errors.Is(readErr, io.EOF) {
					return nil
				}
				if readErr != nil {
					return readErr
				}
			}
		}
		err = walk(".")
	}
	if err != nil {
		return nil, err
	}
	slices.SortFunc(manifest.Files, func(a, b File) int { return strings.Compare(a.Path, b.Path) })
	capture.Proof, err = Sign(ctx, id, manifest)
	if err != nil {
		return nil, err
	}
	return capture, nil
}

func (c *Capture) captureFile(ctx context.Context, root *os.Root, source, target string, allowance int64) (File, error) {
	result := File{Path: target, Chunks: []string{}}
	before, err := root.Lstat(source)
	if err != nil || !before.Mode().IsRegular() || before.Size() < 0 || before.Size() > MaxFileBytes || before.Size() > allowance {
		return result, ErrInvalid
	}
	f, err := root.Open(source)
	if err != nil {
		return result, err
	}
	defer func() { _ = f.Close() }()
	opened, err := f.Stat()
	if err != nil || !os.SameFile(before, opened) || before.Size() != opened.Size() || !before.ModTime().Equal(opened.ModTime()) {
		return result, ErrInvalid
	}
	result.Size = opened.Size()
	hash := blake3.New(32, nil)
	remaining := result.Size
	buffer := make([]byte, ChunkBytes)
	for remaining > 0 {
		if err := ctx.Err(); err != nil {
			return result, err
		}
		size := int(min(int64(len(buffer)), remaining))
		n, err := io.ReadFull(f, buffer[:size])
		if err != nil || n != size {
			return result, ErrInvalid
		}
		data := buffer[:size]
		_, _ = hash.Write(data)
		digest := Hash(data)
		if err := c.writeChunk(digest, data); err != nil {
			return result, err
		}
		result.Chunks = append(result.Chunks, digest)
		remaining -= int64(size)
	}
	var extra [1]byte
	n, lastErr := f.Read(extra[:])
	after, statErr := f.Stat()
	if n != 0 || !errors.Is(lastErr, io.EOF) || statErr != nil || after.Size() != opened.Size() || !after.ModTime().Equal(opened.ModTime()) {
		return result, ErrInvalid
	}
	result.BLAKE3 = hex.EncodeToString(hash.Sum(nil))
	return result, nil
}

func (c *Capture) writeChunk(hash string, data []byte) error {
	f, err := c.root.OpenFile("chunks/"+hash, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if errors.Is(err, os.ErrExist) {
		old, readErr := c.readStoredChunk(hash, len(data))
		if readErr != nil || !bytes.Equal(old, data) {
			return ErrInvalid
		}
		return nil
	}
	if err != nil {
		return err
	}
	_, writeErr := f.Write(data)
	return errors.Join(writeErr, f.Close())
}

func (c *Capture) Chunk(ctx context.Context, hash string) ([]byte, error) {
	if c == nil || !ValidHash(hash) {
		return nil, ErrInvalid
	}
	c.mu.Lock()
	size, allowed := c.Proof.Chunks[hash]
	if c.closed || !allowed || ctx.Err() != nil {
		c.mu.Unlock()
		return nil, ErrInvalid
	}
	c.readers.Add(1)
	c.mu.Unlock()
	defer c.readers.Done()
	data, err := c.readStoredChunk(hash, size)
	if err != nil || ctx.Err() != nil {
		return nil, ErrInvalid
	}
	return data, nil
}

func (c *Capture) readStoredChunk(hash string, size int) ([]byte, error) {
	f, err := c.root.Open("chunks/" + hash)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() != int64(size) {
		return nil, ErrInvalid
	}
	data, err := io.ReadAll(io.LimitReader(f, int64(size)+1))
	if err != nil || len(data) != size || Hash(data) != hash {
		return nil, ErrInvalid
	}
	return data, nil
}

func (c *Capture) Close() error {
	if c == nil {
		return nil
	}
	c.once.Do(func() {
		c.mu.Lock()
		c.closed = true
		c.mu.Unlock()
		c.readers.Wait()
		if c.root != nil {
			c.closeErr = c.root.Close()
		}
		c.closeErr = errors.Join(c.closeErr, c.workspace.Remove(), c.workspace.Close())
	})
	return c.closeErr
}
