package bundle

import (
	"archive/zip"
	"bytes"
	"context"
	"io"
	"os"
	"strconv"
	"strings"
	"unicode/utf8"

	"filippo.io/age"
	"github.com/tanzir71/beacon/internal/i18n"
	"github.com/tanzir71/beacon/internal/identity"
)

// Passphrase bounds are shared with command/API callers. Accepted bytes are
// used exactly; whitespace is not trimmed from a valid passphrase.
const (
	MinPassphraseRunes = 12
	MaxPassphraseBytes = 1024
	passphraseWork     = 18 // age's standard default: 256 MiB scrypt work memory.
)

// One encrypted operation at a time bounds KDF and archive-verification memory.
// Waiting callers own no files or background workers and can cancel admission.
var encryptedWork = make(chan struct{}, 1)

// ValidatePassphrase checks input bounds without acquiring resources or doing I/O.
func ValidatePassphrase(passphrase string) error {
	if !utf8.ValidString(passphrase) || len(passphrase) > MaxPassphraseBytes || utf8.RuneCountInString(passphrase) < MinPassphraseRunes || strings.TrimSpace(passphrase) == "" {
		return i18n.Errorf("bundle.errorPassphrase", MinPassphraseRunes, MaxPassphraseBytes)
	}
	return nil
}

func acquireEncryptedWork(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	select {
	case <-ctx.Done():
		return ctx.Err()
	case encryptedWork <- struct{}{}:
		if err := ctx.Err(); err != nil {
			<-encryptedWork
			return err
		}
		return nil
	}
}

// ExportEncrypted streams a signed bundle directly into an age passphrase
// envelope. No plaintext ZIP is written to the destination filesystem. Final
// publication is exclusive and keeps the original archive/content ceilings.
// The destination parent must already exist, be caller-owned and be outside
// source site folders, as required by Export.
func ExportEncrypted(ctx context.Context, destination string, id *identity.Identity, content Content, passphrase string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := ValidatePassphrase(passphrase); err != nil {
		return err
	}
	if id == nil || id.Signer() == nil || destination == "" {
		return i18n.Errorf("bundle.errorBundleIdentityAndDestinationRequired")
	}
	if err := acquireEncryptedWork(ctx); err != nil {
		return err
	}
	defer func() { <-encryptedWork }()
	if _, err := os.Lstat(destination); err == nil {
		return os.ErrExist
	} else if !os.IsNotExist(err) {
		return err
	}
	return exportArchive(ctx, destination, id, content, func(output io.Writer) (io.WriteCloser, error) {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		recipient, err := age.NewScryptRecipient(passphrase)
		if err != nil {
			return nil, i18n.Errorf("bundle.errorEncrypt", err)
		}
		recipient.SetWorkFactor(passphraseWork)
		writer, err := age.Encrypt(output, recipient)
		if err != nil {
			return nil, i18n.Errorf("bundle.errorEncrypt", err)
		}
		return writer, nil
	})
}

// ImportEncrypted authenticates the entire age stream, including its final
// chunk, before the signed ZIP verifier may publish anything. It accepts only
// the bounded passphrase policy emitted by ExportEncrypted, never plugin/key
// lookups or an input-selected increase in KDF memory/work.
// cacheRoot has the same private ownership contract as Import.
func ImportEncrypted(ctx context.Context, archivePath, cacheRoot, passphrase string) (Result, error) {
	var zero Result
	if err := ctx.Err(); err != nil {
		return zero, err
	}
	if err := ValidatePassphrase(passphrase); err != nil {
		return zero, err
	}
	if archivePath == "" || cacheRoot == "" {
		return zero, i18n.Errorf("bundle.errorBundleArchiveAndPrivateCacheRootRequired")
	}
	if err := acquireEncryptedWork(ctx); err != nil {
		return zero, err
	}
	defer func() { <-encryptedWork }()
	f, opened, err := openArchive(archivePath)
	if err != nil {
		return zero, err
	}
	defer func() { _ = f.Close() }()
	identity, err := age.NewScryptIdentity(passphrase)
	if err != nil {
		return zero, i18n.Errorf("bundle.errorDecrypt", err)
	}
	identity.SetMaxWorkFactor(passphraseWork)
	ciphertext := &io.LimitedReader{R: &contextReader{ctx, f}, N: MaxArchiveBytes + 1}
	plaintext, err := age.Decrypt(ciphertext, passphraseIdentity{ctx: ctx, identity: identity})
	if err != nil {
		return zero, i18n.Errorf("bundle.errorDecrypt", err)
	}
	data, err := io.ReadAll(io.LimitReader(&contextReader{ctx, plaintext}, MaxArchiveBytes+1))
	if len(data) > MaxArchiveBytes || ciphertext.N == 0 {
		return zero, i18n.Errorf("bundle.errorBundleArchiveTooLarge")
	}
	if err != nil {
		return zero, i18n.Errorf("bundle.errorDecrypt", err)
	}
	if err := ctx.Err(); err != nil {
		return zero, err
	}
	after, err := f.Stat()
	if err != nil {
		return zero, err
	}
	if after.Size() != opened.Size() {
		return zero, i18n.Errorf("bundle.errorBundleArchiveChangedWhileOpening")
	}
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return zero, err
	}
	return importArchive(ctx, zr, cacheRoot, true)
}

type passphraseIdentity struct {
	ctx      context.Context
	identity *age.ScryptIdentity
}

func (i passphraseIdentity) Unwrap(stanzas []*age.Stanza) ([]byte, error) {
	if err := i.ctx.Err(); err != nil {
		return nil, err
	}
	if len(stanzas) != 1 || stanzas[0].Type != "scrypt" || len(stanzas[0].Args) != 2 || stanzas[0].Args[1] != strconv.Itoa(passphraseWork) {
		return nil, i18n.Errorf("bundle.errorEncryptionSettings")
	}
	key, err := i.identity.Unwrap(stanzas)
	if cancelled := i.ctx.Err(); cancelled != nil {
		return nil, cancelled
	}
	return key, err
}

type archiveWriter struct {
	ctx     context.Context
	output  io.Writer
	written int64
}

func (w *archiveWriter) Write(data []byte) (int, error) {
	if err := w.ctx.Err(); err != nil {
		return 0, err
	}
	if int64(len(data)) > MaxArchiveBytes-w.written {
		return 0, i18n.Errorf("bundle.errorBundleArchiveTooLarge")
	}
	n, err := w.output.Write(data)
	w.written += int64(n)
	return n, err
}

// The preflight also rejects source==destination. The platform operation must
// still exclude replacement atomically if another writer races this check.
func publishEncryptedFile(ctx context.Context, source, destination string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if _, err := os.Lstat(destination); err == nil {
		return os.ErrExist
	} else if !os.IsNotExist(err) {
		return err
	}
	return moveEncryptedFile(ctx, source, destination)
}

// PublishFile exclusively moves an already-written caller-owned staging file.
// Callers must protect the destination from source folders, sync/close the file
// first, and own cleanup on failure. The same platform move never replaces a file.
func PublishFile(ctx context.Context, source, destination string) error {
	return publishEncryptedFile(ctx, source, destination)
}
