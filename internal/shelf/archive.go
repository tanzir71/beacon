package shelf

import (
	"archive/tar"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/tanzir71/beacon/internal/identity"
)

// inspectFile bounds a regular file and never follows a named symlink. Sources
// are explicit local operator inputs; archives can never select source paths.
func openFile(root *os.Root, name string, size int64) (*os.File, error) {
	info, err := root.Lstat(name)
	if err != nil || !info.Mode().IsRegular() || size >= 0 && info.Size() != size || info.Size() > MaxFileBytes {
		return nil, ErrInvalid
	}
	file, err := root.Open(name)
	if err != nil {
		return nil, err
	}
	opened, err := file.Stat()
	if err != nil || !os.SameFile(info, opened) || !opened.Mode().IsRegular() || opened.Size() != info.Size() {
		_ = file.Close()
		return nil, ErrInvalid
	}
	return file, nil
}

func copyVerified(ctx context.Context, source io.Reader, destination io.Writer, file File) error {
	whole := sha256.New()
	for index, expected := range file.Chunks {
		if err := ctx.Err(); err != nil {
			return err
		}
		data := make([]byte, int(min(int64(ChunkBytes), file.Size-int64(index)*ChunkBytes)))
		if _, err := io.ReadFull(source, data); err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			return ErrInvalid
		}
		if hash(data) != expected {
			return ErrInvalid
		}
		_, _ = whole.Write(data)
		if destination != nil {
			if _, err := destination.Write(data); err != nil {
				return err
			}
		}
	}
	if hex.EncodeToString(whole.Sum(nil)) != file.SHA256 {
		return ErrInvalid
	}
	return nil
}

// Pack signs verified release checksum bytes and streams a portable inert tar.
// The destination must be caller-owned staging: failures never publish output.
func Pack(ctx context.Context, source, checksumName, release string, id *identity.Identity, destination io.Writer) (Verified, error) {
	if !versionPattern.MatchString(release) || filepath.Base(checksumName) != checksumName || checksumName == "" || strings.ContainsAny(checksumName, "/\\\x00") || destination == nil {
		return Verified{}, ErrInvalid
	}
	root, err := os.OpenRoot(source)
	if err != nil {
		return Verified{}, err
	}
	defer func() { _ = root.Close() }()
	checks, err := openFile(root, checksumName, -1)
	if err != nil {
		return Verified{}, err
	}
	data, readErr := io.ReadAll(io.LimitReader(checks, 64<<10+1))
	err = errors.Join(readErr, checks.Close())
	if err != nil {
		return Verified{}, err
	}
	checksums, err := Checksums(string(data))
	if err != nil {
		return Verified{}, err
	}
	manifest := Manifest{Version: 1, Release: release, Checksums: string(data)}
	var total int64
	for name, expected := range checksums {
		osName, arch, ok := artifact(name, release)
		if !ok {
			continue
		}
		file, err := openFile(root, name, -1)
		if err != nil {
			return Verified{}, err
		}
		info, err := file.Stat()
		if err != nil {
			_ = file.Close()
			return Verified{}, err
		}
		row := File{Name: name, OS: osName, Arch: arch, Size: info.Size(), SHA256: expected, Chunks: []string{}}
		if row.Size <= 0 || total+row.Size > MaxTotalBytes || len(manifest.Files) >= MaxFiles {
			_ = file.Close()
			return Verified{}, ErrInvalid
		}
		whole := sha256.New()
		for offset := int64(0); offset < row.Size; offset += ChunkBytes {
			if err := ctx.Err(); err != nil {
				_ = file.Close()
				return Verified{}, err
			}
			part := make([]byte, int(min(int64(ChunkBytes), row.Size-offset)))
			if _, err := io.ReadFull(file, part); err != nil {
				_ = file.Close()
				return Verified{}, err
			}
			_, _ = whole.Write(part)
			row.Chunks = append(row.Chunks, hash(part))
		}
		if err := file.Close(); err != nil {
			return Verified{}, err
		}
		if hex.EncodeToString(whole.Sum(nil)) != expected {
			return Verified{}, ErrInvalid
		}
		total += row.Size
		manifest.Files = append(manifest.Files, row)
	}
	slices.SortFunc(manifest.Files, func(a, b File) int { return strings.Compare(a.Name, b.Name) })
	proof, err := sign(ctx, id, manifest)
	if err != nil {
		return Verified{}, err
	}
	writer := tar.NewWriter(destination)
	header := func(name string, size int64) error {
		return writer.WriteHeader(&tar.Header{Name: name, Size: size, Mode: 0600, Typeflag: tar.TypeReg, Format: tar.FormatUSTAR})
	}
	if err := header("manifest.json", int64(len(proof.Wire))); err != nil {
		return Verified{}, err
	}
	if _, err := writer.Write(proof.Wire); err != nil {
		return Verified{}, err
	}
	for _, row := range manifest.Files {
		if err := header(row.Name, row.Size); err != nil {
			return Verified{}, err
		}
		file, err := openFile(root, row.Name, row.Size)
		if err != nil {
			return Verified{}, err
		}
		err = errors.Join(copyVerified(ctx, file, writer, row), file.Close())
		if err != nil {
			return Verified{}, err
		}
	}
	if err := writer.Close(); err != nil {
		return Verified{}, err
	}
	return proof, nil
}

type contextReader struct {
	ctx    context.Context
	reader io.Reader
}

func (r contextReader) Read(p []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	return r.reader.Read(p)
}

func unpack(ctx context.Context, path, signer string, output *os.Root) (Verified, error) {
	root, err := os.OpenRoot(filepath.Dir(path))
	if err != nil {
		return Verified{}, err
	}
	defer func() { _ = root.Close() }()
	info, err := root.Lstat(filepath.Base(path))
	if err != nil || !info.Mode().IsRegular() || info.Size() <= 0 || info.Size() > MaxArchiveBytes {
		return Verified{}, ErrInvalid
	}
	input, err := root.Open(filepath.Base(path))
	if err != nil {
		return Verified{}, err
	}
	defer func() { _ = input.Close() }()
	opened, err := input.Stat()
	if err != nil || !os.SameFile(info, opened) || opened.Size() != info.Size() {
		return Verified{}, ErrInvalid
	}
	reader := tar.NewReader(contextReader{ctx, io.LimitReader(input, MaxArchiveBytes+1)})
	header, err := reader.Next()
	if err != nil || header.Name != "manifest.json" || header.Typeflag != tar.TypeReg || header.Size <= 0 || header.Size > MaxManifestBytes {
		return Verified{}, ErrInvalid
	}
	wire, err := io.ReadAll(io.LimitReader(reader, MaxManifestBytes+1))
	if err != nil {
		return Verified{}, err
	}
	proof, err := Verify(wire, signer)
	if err != nil {
		return Verified{}, err
	}
	for _, row := range proof.Manifest.Files {
		header, err := reader.Next()
		if err != nil || header.Name != row.Name || header.Typeflag != tar.TypeReg || header.Size != row.Size {
			return Verified{}, ErrInvalid
		}
		file, err := output.OpenFile(row.Name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		if err != nil {
			return Verified{}, err
		}
		err = copyVerified(ctx, reader, file, row)
		if err == nil {
			err = file.Sync()
		}
		err = errors.Join(err, file.Close())
		if err != nil {
			return Verified{}, err
		}
	}
	if _, err := reader.Next(); err != io.EOF {
		return Verified{}, ErrInvalid
	}
	// Go's tar reader stops at its terminator. Refuse hidden trailing content.
	tail, err := io.ReadAll(io.LimitReader(contextReader{ctx, input}, 10241))
	if err != nil || len(tail) > 10240 || !bytes.Equal(tail, make([]byte, len(tail))) {
		return Verified{}, ErrInvalid
	}
	manifest, err := output.OpenFile("manifest.json", os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return Verified{}, err
	}
	_, err = manifest.Write(proof.Wire)
	if err == nil {
		err = manifest.Sync()
	}
	err = errors.Join(err, manifest.Close())
	if err != nil {
		return Verified{}, err
	}
	return proof, nil
}
