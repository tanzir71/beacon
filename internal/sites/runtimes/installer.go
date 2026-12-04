// Package runtimes downloads, verifies, unpacks, and removes optional runtime packs.
package runtimes

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/tanzir71/beacon/internal/i18n"
)

// Format names the supported runtime archive container.
type Format string

const (
	// FormatZIP is used by official Windows runtime packs.
	FormatZIP Format = "zip"
	// FormatTarGZ is used by official Unix runtime packs.
	FormatTarGZ Format = "tar.gz"
	// FormatFile registers one verified standalone executable or asset.
	FormatFile Format = "file"
)

// Pack is one immutable, platform-specific runtime artifact.
type Pack struct {
	Name       string
	Version    string
	OS         string
	Arch       string
	URL        string
	SHA256     string
	Format     Format
	Executable string
}

type HTTPClient interface {
	Do(*http.Request) (*http.Response, error)
}

// DownloadSource owns the reviewed source through verification and registration,
// including after its HTTP body closes. Check revalidates at commit boundaries.
type DownloadSource struct {
	URL     string
	Client  HTTPClient
	Context context.Context
	Check   func(context.Context) error
	Close   func()
}

type SourceResolver func(context.Context, Pack) (DownloadSource, error)

// Progress describes verified download progress without making the HTTP body public.
type Progress struct {
	Downloaded int64
	Total      int64
}

// Installation identifies one atomically registered pack.
type Installation struct {
	Pack Pack
	Path string
}

// Installer owns runtime files below Root. It never writes inside an app root.
type Installer struct {
	Root     string
	Client   HTTPClient
	Source   SourceResolver
	Progress func(Progress)
}

// Install downloads a pinned pack, rejects and deletes any checksum mismatch,
// unpacks into a private staging directory, and atomically registers it.
func (installer Installer) Install(ctx context.Context, pack Pack) (Installation, error) {
	if err := validatePackMetadata(pack); err != nil {
		return Installation{}, err
	}
	check := func(ctx context.Context) error { return ctx.Err() }
	if installer.Source != nil {
		source, err := installer.Source(ctx, pack)
		if err != nil {
			return Installation{}, err
		}
		if source.Close != nil {
			defer source.Close()
		}
		if source.Client == nil || source.Context == nil || source.Check == nil || source.Close == nil || source.URL == "" {
			return Installation{}, i18n.Errorf("runtime.errorApprovedSourceRequired")
		}
		operation, cancel := context.WithCancel(ctx)
		stop := context.AfterFunc(source.Context, cancel)
		defer func() { stop(); cancel() }()
		ctx = operation
		check = func(ctx context.Context) error {
			if err := ctx.Err(); err != nil {
				return err
			}
			if err := source.Context.Err(); err != nil {
				return err
			}
			return source.Check(ctx)
		}
		pack.URL, installer.Client = source.URL, source.Client
	}
	if err := validatePack(pack); err != nil {
		return Installation{}, err
	}
	if installer.Client == nil {
		return Installation{}, i18n.Errorf("runtime.errorApprovedSourceRequired")
	}
	if err := check(ctx); err != nil {
		return Installation{}, err
	}
	expected, err := hex.DecodeString(pack.SHA256)
	if err != nil || len(expected) != sha256.Size {
		return Installation{}, i18n.Errorf("runtime.errorRuntimePackHasAnInvalidPinnedSHA256", pack.Name)
	}
	if err := os.MkdirAll(installer.Root, 0o700); err != nil {
		return Installation{}, i18n.Errorf("runtime.errorCreateRuntimeDirectory", err)
	}
	staging, err := os.MkdirTemp(installer.Root, "."+pack.Name+"-install-")
	if err != nil {
		return Installation{}, i18n.Errorf("runtime.errorCreateStagingDirectory", pack.Name, err)
	}
	defer func() { _ = os.RemoveAll(staging) }()
	payloadPath := filepath.Join(staging, "download")
	actual, err := installer.download(ctx, pack, payloadPath)
	if err != nil {
		return Installation{}, err
	}
	if !bytes.Equal(actual, expected) {
		return Installation{}, i18n.Errorf("runtime.errorRuntimePackFailedSHA256VerificationExpectedDownloadedTheTamperedDownloadWasDeleted",
			pack.Name,
			hex.EncodeToString(expected),
			hex.EncodeToString(actual),
		)
	}
	if err := check(ctx); err != nil {
		return Installation{}, err
	}
	contentPath := filepath.Join(staging, "content")
	if err := os.Mkdir(contentPath, 0o700); err != nil {
		return Installation{}, i18n.Errorf("runtime.errorCreateUnpackDirectory", pack.Name, err)
	}
	if err := unpack(ctx, pack.Format, payloadPath, contentPath, pack.Executable); err != nil {
		return Installation{}, i18n.Errorf("runtime.errorUnpackRuntimePack", pack.Name, err)
	}
	if pack.Executable != "" {
		executable := filepath.Join(contentPath, filepath.FromSlash(pack.Executable))
		info, inspectErr := os.Stat(executable)
		if inspectErr != nil {
			return Installation{}, i18n.Errorf("runtime.errorRuntimePackDoesNotContainDeclaredExecutable", pack.Name, pack.Executable, inspectErr)
		}
		if !info.Mode().IsRegular() {
			return Installation{}, i18n.Errorf("runtime.errorRuntimePackExecutableIsNotARegularFile", pack.Name, pack.Executable)
		}
	}
	if err := check(ctx); err != nil {
		return Installation{}, err
	}
	destination := filepath.Join(installer.Root, pack.Name, pack.Version, pack.OS+"-"+pack.Arch)
	if _, err := os.Stat(destination); err == nil {
		return Installation{Pack: pack, Path: destination}, nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return Installation{}, i18n.Errorf("runtime.errorInspectRuntimeDestination", err)
	}
	if err := os.MkdirAll(filepath.Dir(destination), 0o700); err != nil {
		return Installation{}, i18n.Errorf("runtime.errorCreateRuntimeRegistrationDirectory", err)
	}
	registered := false
	defer func() {
		if !registered {
			// Remove only empty registration parents; other versions stay intact.
			_ = os.Remove(filepath.Dir(destination))
			_ = os.Remove(filepath.Dir(filepath.Dir(destination)))
		}
	}()
	if err := check(ctx); err != nil {
		return Installation{}, err
	}
	if err := os.Rename(contentPath, destination); err != nil {
		return Installation{}, i18n.Errorf("runtime.errorRegisterRuntimePack", pack.Name, err)
	}
	registered = true
	return Installation{Pack: pack, Path: destination}, nil
}

// Remove deletes only one registered runtime artifact. App files are outside
// this boundary and are never accepted as a removal target.
func (installer Installer) Remove(pack Pack) error {
	if err := validatePackIdentity(pack); err != nil {
		return err
	}
	root, err := filepath.Abs(installer.Root)
	if err != nil {
		return i18n.Errorf("runtime.errorResolveRuntimeDirectory", err)
	}
	target, err := filepath.Abs(filepath.Join(root, pack.Name, pack.Version, pack.OS+"-"+pack.Arch))
	if err != nil {
		return i18n.Errorf("runtime.errorResolveRuntimePack", pack.Name, err)
	}
	relative, err := filepath.Rel(root, target)
	if err != nil || relative == "." || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
		return i18n.Errorf("runtime.errorRefuseToRemoveRuntimePackOutsideTheRuntimeDirectory", pack.Name)
	}
	if err := os.RemoveAll(target); err != nil {
		return i18n.Errorf("runtime.errorRemoveRuntimePack", pack.Name, err)
	}
	// Prune only empty registration parents; other versions and platforms remain.
	_ = os.Remove(filepath.Dir(target))
	_ = os.Remove(filepath.Dir(filepath.Dir(target)))
	return nil
}

func (installer Installer) download(ctx context.Context, pack Pack, path string) ([]byte, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, pack.URL, nil)
	if err != nil {
		return nil, i18n.Errorf("runtime.errorCreateDownloadRequest", pack.Name, err)
	}
	response, err := installer.Client.Do(request) // #nosec G107 -- explicit injected source owns the exact reviewed URL.
	if err != nil {
		return nil, i18n.Errorf("runtime.errorDownloadRuntimePack", pack.Name, err)
	}
	defer func() { _ = response.Body.Close() }()
	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		return nil, i18n.Errorf("runtime.errorDownloadRuntimePackServerReturned", pack.Name, response.Status)
	}
	file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600) // #nosec G304 -- path is the installer's private staging filename.
	if err != nil {
		return nil, i18n.Errorf("runtime.errorCreateDownload", pack.Name, err)
	}
	hash := sha256.New()
	reader := io.Reader(response.Body)
	if installer.Progress != nil {
		reader = &progressReader{reader: response.Body, total: response.ContentLength, report: installer.Progress}
	}
	_, copyErr := io.Copy(io.MultiWriter(file, hash), runtimeContextReader{ctx, reader})
	syncErr := file.Sync()
	closeErr := file.Close()
	if err := errors.Join(copyErr, syncErr, closeErr); err != nil {
		return nil, i18n.Errorf("runtime.errorSaveRuntimePack", pack.Name, err)
	}
	return hash.Sum(nil), nil
}

func validatePack(pack Pack) error {
	if err := validatePackMetadata(pack); err != nil {
		return err
	}
	if pack.URL == "" {
		return i18n.Errorf("runtime.errorRuntimePackHasNoDownloadURL", pack.Name)
	}
	return nil
}

func validatePackMetadata(pack Pack) error {
	if err := validatePackIdentity(pack); err != nil {
		return err
	}
	if pack.Executable != "" {
		portable := strings.ReplaceAll(pack.Executable, `\`, "/")
		clean := filepath.Clean(filepath.FromSlash(portable))
		if clean == "." || filepath.IsAbs(clean) || clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) || filepath.VolumeName(clean) != "" {
			return i18n.Errorf("runtime.errorRuntimePackHasUnsafeExecutablePath", pack.Name, pack.Executable)
		}
	}
	switch pack.Format {
	case FormatZIP, FormatTarGZ, FormatFile:
		return nil
	default:
		return i18n.Errorf("runtime.errorRuntimePackHasUnsupportedFormat", pack.Name, pack.Format)
	}
}

func validatePackIdentity(pack Pack) error {
	for label, value := range map[string]string{
		"name": pack.Name, "version": pack.Version, "OS": pack.OS, "architecture": pack.Arch,
	} {
		if value == "" || value == "." || value == ".." || strings.ContainsAny(value, `/\\:`) {
			return i18n.Errorf("runtime.errorRuntimePackHasAnInvalid", label, value)
		}
	}
	return nil
}

type progressReader struct {
	reader     io.Reader
	total      int64
	downloaded int64
	report     func(Progress)
}

func (reader *progressReader) Read(buffer []byte) (int, error) {
	count, err := reader.reader.Read(buffer)
	reader.downloaded += int64(count)
	reader.report(Progress{Downloaded: reader.downloaded, Total: reader.total})
	return count, err
}

func unpack(ctx context.Context, format Format, payloadPath, destination, executable string) error {
	switch format {
	case FormatZIP:
		return unpackZIP(ctx, payloadPath, destination)
	case FormatTarGZ:
		return unpackTarGZ(ctx, payloadPath, destination)
	case FormatFile:
		if executable == "" {
			executable = "runtime"
		}
		return copyRuntimeFile(ctx, payloadPath, filepath.Join(destination, filepath.Base(executable)), 0o700)
	default:
		return i18n.Errorf("runtime.errorUnsupportedArchiveFormat", format)
	}
}

func unpackZIP(ctx context.Context, path, destination string) error {
	archive, err := zip.OpenReader(path)
	if err != nil {
		return err
	}
	defer func() { _ = archive.Close() }()
	for _, entry := range archive.File {
		if err := ctx.Err(); err != nil {
			return err
		}
		target, err := archiveTarget(destination, entry.Name)
		if err != nil {
			return err
		}
		if entry.FileInfo().IsDir() {
			if err := os.MkdirAll(target, 0o700); err != nil {
				return err
			}
			continue
		}
		if !entry.Mode().IsRegular() {
			return i18n.Errorf("runtime.errorArchiveEntryIsNotARegularFile", entry.Name)
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o700); err != nil {
			return err
		}
		source, err := entry.Open()
		if err != nil {
			return err
		}
		err = copyRuntimeReader(ctx, source, target, entry.Mode().Perm())
		_ = source.Close()
		if err != nil {
			return err
		}
	}
	return nil
}

func unpackTarGZ(ctx context.Context, path, destination string) error {
	file, err := os.Open(path) // #nosec G304 -- path is the installer's private verified staging file.
	if err != nil {
		return err
	}
	defer func() { _ = file.Close() }()
	compressed, err := gzip.NewReader(file)
	if err != nil {
		return err
	}
	defer func() { _ = compressed.Close() }()
	archive := tar.NewReader(runtimeContextReader{ctx, compressed})
	for {
		header, err := archive.Next()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
		target, err := archiveTarget(destination, header.Name)
		if err != nil {
			return err
		}
		switch header.Typeflag {
		case tar.TypeDir:
			if err := os.MkdirAll(target, 0o700); err != nil {
				return err
			}
		case tar.TypeReg, 0:
			if err := os.MkdirAll(filepath.Dir(target), 0o700); err != nil {
				return err
			}
			if err := copyRuntimeReader(ctx, archive, target, os.FileMode(header.Mode&0o777)); err != nil {
				return err
			}
		default:
			return i18n.Errorf("runtime.errorArchiveEntryHasUnsupportedType", header.Name)
		}
	}
}

func archiveTarget(root, name string) (string, error) {
	portable := strings.ReplaceAll(name, `\`, "/")
	clean := filepath.Clean(filepath.FromSlash(portable))
	if clean == "." || filepath.IsAbs(clean) {
		return "", i18n.Errorf("runtime.errorArchiveEntryHasAnUnsafePath", name)
	}
	target := filepath.Join(root, clean)
	relative, err := filepath.Rel(root, target)
	if err != nil || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
		return "", i18n.Errorf("runtime.errorArchiveEntryEscapesTheRuntimeDirectory", name)
	}
	return target, nil
}

func copyRuntimeFile(ctx context.Context, source, destination string, mode os.FileMode) error {
	input, err := os.Open(source) // #nosec G304 -- source is the installer's private verified staging file.
	if err != nil {
		return err
	}
	defer func() { _ = input.Close() }()
	return copyRuntimeReader(ctx, input, destination, mode)
}

func copyRuntimeReader(ctx context.Context, source io.Reader, destination string, mode os.FileMode) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if mode == 0 {
		mode = 0o600
	}
	output, err := os.OpenFile(destination, os.O_CREATE|os.O_EXCL|os.O_WRONLY, mode) // #nosec G304 -- destination is confined below the installer's private staging directory.
	if err != nil {
		return err
	}
	_, copyErr := io.Copy(output, runtimeContextReader{ctx, source})
	syncErr := output.Sync()
	closeErr := output.Close()
	return errors.Join(copyErr, syncErr, closeErr)
}

type runtimeContextReader struct {
	ctx    context.Context
	reader io.Reader
}

func (reader runtimeContextReader) Read(buffer []byte) (int, error) {
	if err := reader.ctx.Err(); err != nil {
		return 0, err
	}
	n, err := reader.reader.Read(buffer)
	if failure := reader.ctx.Err(); failure != nil {
		return 0, failure
	}
	return n, err
}
