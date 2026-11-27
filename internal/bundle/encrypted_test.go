package bundle

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"filippo.io/age"
	"github.com/tanzir71/beacon/internal/i18n"
)

const bundlePassphrase = "four quiet rivers carry this bundle"

func TestEncryptedBundleRoundTripKeepsProofAndCiphertext(t *testing.T) {
	id, content := fixture(t)
	directory := t.TempDir()
	archive := filepath.Join(directory, "transfer.beacon")
	if err := ExportEncrypted(t.Context(), archive, id, content, bundlePassphrase); err != nil {
		t.Fatal(err)
	}
	wire, err := os.ReadFile(archive) // #nosec G304 -- The explicit t.TempDir destination passed to ExportEncrypted above.
	if err != nil || !bytes.HasPrefix(wire, []byte("age-encryption.org/v1\n")) {
		t.Fatal("encrypted bundle did not use the standard age format", err)
	}
	for _, secret := range []string{bundlePassphrase, knownDMText, "Offline guide", "sites/guide", id.NostrPublicKey().Hex()} {
		if bytes.Contains(wire, []byte(secret)) {
			t.Fatal("encrypted transfer exposed content or metadata")
		}
	}
	sdkIdentity, err := age.NewScryptIdentity(bundlePassphrase)
	if err != nil {
		t.Fatal(err)
	}
	sdkIdentity.SetMaxWorkFactor(18)
	decoded, err := age.Decrypt(bytes.NewReader(wire), sdkIdentity)
	if err != nil {
		t.Fatal("standard age reader refused Beacon's envelope", err)
	}
	plain, err := io.ReadAll(decoded)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := zip.NewReader(bytes.NewReader(plain), int64(len(plain))); err != nil {
		t.Fatal("age envelope did not contain the signed ZIP", err)
	}
	root := filepath.Join(t.TempDir(), "cache")
	first, err := ImportEncrypted(t.Context(), archive, root, bundlePassphrase)
	if err != nil || first.AlreadyImported || first.Signer != id.NostrPublicKey().Hex() || !first.CreatedAt.Equal(content.CreatedAt) || len(first.Sites) != 1 || len(first.CiphertextEvents) != 1 || !bytes.Equal(first.CiphertextEvents[0], content.CiphertextEvents[0]) {
		t.Fatal("encrypted bundle lost verified provenance/content", err)
	}
	file := filepath.Join(first.Sites[0].Directory, "index.html")
	before, err := os.Stat(file)
	if err != nil {
		t.Fatal(err)
	}
	second, err := ImportEncrypted(t.Context(), archive, root, bundlePassphrase)
	if err != nil || !second.AlreadyImported || second.BundleID != first.BundleID {
		t.Fatal("encrypted duplicate import changed its identity", err)
	}
	after, err := os.Stat(file)
	if err != nil || !os.SameFile(before, after) || !before.ModTime().Equal(after.ModTime()) {
		t.Fatal("encrypted duplicate overwrote cached content", err)
	}
	if err := ExportEncrypted(t.Context(), archive, id, content, bundlePassphrase); err == nil {
		t.Fatal("encrypted export replaced an existing destination")
	}
	afterWire, err := os.ReadFile(archive) // #nosec G304 -- Same fixed t.TempDir archive; verify failed overwrite leaves it intact.
	if err != nil || !bytes.Equal(wire, afterWire) {
		t.Fatal("failed encrypted export changed the original", err)
	}
	files, err := os.ReadDir(directory)
	if err != nil || len(files) != 1 {
		t.Fatal("encrypted export retained temporary archives", files, err)
	}
}

func sdkEncryptedArchive(t *testing.T, plain []byte) []byte {
	t.Helper()
	recipient, err := age.NewScryptRecipient(bundlePassphrase)
	if err != nil {
		t.Fatal(err)
	}
	var output bytes.Buffer
	writer, err := age.Encrypt(&output, recipient)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := writer.Write(plain); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	return output.Bytes()
}

func TestEncryptedBundleAuthenticatesFinalChunkBeforePublication(t *testing.T) {
	id, content := fixture(t)
	noise := make([]byte, 60000)
	if _, err := rand.Read(noise); err != nil {
		t.Fatal(err)
	}
	content.Sites[0].Files["noise.bin"] = noise
	plainFile := filepath.Join(t.TempDir(), "plain.beacon")
	if err := Export(t.Context(), plainFile, id, content); err != nil {
		t.Fatal(err)
	}
	plain, err := os.ReadFile(plainFile) // #nosec G304 -- Fixed signed-ZIP fixture just exported into t.TempDir.
	if err != nil {
		t.Fatal(err)
	}
	if len(plain) >= 64<<10 {
		t.Fatal("late-auth fixture's complete ZIP must fit in the first age chunk", len(plain))
	}
	plain = append(plain, make([]byte, (64<<10)-len(plain)+8192)...)
	if _, err := zip.NewReader(bytes.NewReader(plain[:64<<10]), 64<<10); err != nil {
		t.Fatal("late-auth fixture lacks a complete valid ZIP prefix", err)
	}
	wire := sdkEncryptedArchive(t, plain)
	archive := filepath.Join(t.TempDir(), "external.beacon")
	if err := os.WriteFile(archive, wire, 0600); err != nil {
		t.Fatal(err)
	}
	if result, err := ImportEncrypted(t.Context(), archive, filepath.Join(t.TempDir(), "valid"), bundlePassphrase); err != nil || result.Signer != id.NostrPublicKey().Hex() {
		t.Fatal("standard SDK-produced envelope did not import", err)
	}
	damaged := append([]byte(nil), wire...)
	damaged[len(damaged)-1] ^= 1
	tooMuchWork := bytes.Replace(wire, []byte(" 18\n"), []byte(" 19\n"), 1)
	if bytes.Equal(wire, tooMuchWork) {
		t.Fatal("scrypt work-factor fixture was not modified")
	}
	for _, tc := range []struct {
		name, passphrase string
		wire             []byte
		settings         bool
	}{
		{name: "wrong passphrase", passphrase: "a different long passphrase", wire: wire},
		{name: "damaged final tag", passphrase: bundlePassphrase, wire: damaged},
		{name: "truncated final tag", passphrase: bundlePassphrase, wire: wire[:len(wire)-1]},
		{name: "excessive KDF work", passphrase: bundlePassphrase, wire: tooMuchWork, settings: true},
		{name: "unencrypted ZIP", passphrase: bundlePassphrase, wire: plain},
	} {
		t.Run(tc.name, func(t *testing.T) {
			archive := filepath.Join(t.TempDir(), "rejected.beacon")
			if err := os.WriteFile(archive, tc.wire, 0600); err != nil {
				t.Fatal(err)
			}
			root := filepath.Join(t.TempDir(), "must-not-exist")
			if result, err := ImportEncrypted(t.Context(), archive, root, tc.passphrase); err == nil || result.Directory != "" {
				t.Fatal("unverified encrypted input was published", err)
			} else if tc.settings && !strings.Contains(i18n.ErrorText("bn", err), "passphrase poddhoti ekhane chole na") {
				t.Fatal("owned passphrase-policy failure lost its selected language", i18n.ErrorText("bn", err))
			}
			if _, err := os.Lstat(root); !errors.Is(err, os.ErrNotExist) {
				t.Fatal("encrypted failure touched the cache before authentication", err)
			}
		})
	}
}

func TestEncryptedBundleStillRequiresSignedInnerContent(t *testing.T) {
	archive, _, _ := exported(t)
	items := archiveItems(t, archive)
	for index := range items {
		if items[index].name == "sites/guide/index.html" {
			items[index].data = []byte("changed by someone who knows the passphrase")
		}
	}
	changed := writeArchive(t, items)
	plain, err := os.ReadFile(changed) // #nosec G304 -- Archive returned by writeArchive's private t.TempDir fixture.
	if err != nil {
		t.Fatal(err)
	}
	encrypted := filepath.Join(t.TempDir(), "changed.beacon")
	if err := os.WriteFile(encrypted, sdkEncryptedArchive(t, plain), 0600); err != nil {
		t.Fatal(err)
	}
	root := filepath.Join(t.TempDir(), "cache")
	if result, err := ImportEncrypted(t.Context(), encrypted, root, bundlePassphrase); err == nil || result.Directory != "" {
		t.Fatal("passphrase knowledge replaced the signed content proof", err)
	}
	if _, err := os.Lstat(root); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("signed-content failure created a cache", err)
	}
}

func TestEncryptedBundlePassphraseBoundsAndLanguage(t *testing.T) {
	for _, passphrase := range []string{"", "            ", "elevenchars", strings.Repeat("x", MaxPassphraseBytes+1), string([]byte{0xff}) + "twelve other letters"} {
		err := ValidatePassphrase(passphrase)
		if err == nil || !strings.Contains(i18n.ErrorText("bn", err), "kom pokkhe 12-ti okkhor") {
			t.Fatal("invalid passphrase bypassed shared bounds/copy", err)
		}
	}
	for _, passphrase := range []string{"বারোঅক্ষরেরগোপনকথা", strings.Repeat("x", MaxPassphraseBytes), "  preserve these exact spaces  "} {
		if err := ValidatePassphrase(passphrase); err != nil {
			t.Fatal("valid Unicode/boundary passphrase was changed or refused", err)
		}
	}
}

type encryptedAdmissionContext struct {
	context.Context
	observed chan struct{}
	once     sync.Once
}

func (c *encryptedAdmissionContext) Done() <-chan struct{} {
	c.once.Do(func() { close(c.observed) })
	return c.Context.Done()
}

func TestEncryptedBundleWaitingAdmissionCancelsBeforeFileIO(t *testing.T) {
	id, content := fixture(t)
	encryptedWork <- struct{}{}
	defer func() { <-encryptedWork }()
	directory := t.TempDir()
	for _, operation := range []string{"export", "import"} {
		t.Run(operation, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			probe := &encryptedAdmissionContext{Context: ctx, observed: make(chan struct{})}
			done := make(chan error, 1)
			go func() {
				if operation == "export" {
					done <- ExportEncrypted(probe, filepath.Join(directory, "queued.beacon"), id, content, bundlePassphrase)
				} else {
					_, err := ImportEncrypted(probe, filepath.Join(directory, "absent.beacon"), filepath.Join(directory, "cache"), bundlePassphrase)
					done <- err
				}
			}()
			select {
			case <-probe.observed:
			case <-time.After(5 * time.Second):
				cancel()
				if err := <-done; err == nil {
					t.Error("queued operation unexpectedly completed")
				}
				t.Fatal("operation did not wait for encrypted-work admission")
			}
			cancel()
			if err := <-done; !errors.Is(err, context.Canceled) {
				t.Fatal("waiting operation did work instead of cancelling", err)
			}
			if entries, err := os.ReadDir(directory); err != nil || len(entries) != 0 {
				t.Fatal("waiting operation opened/created files", entries, err)
			}
		})
	}
}

func TestEncryptedBundleCancellationRemovesStagingAndReleasesAdmission(t *testing.T) {
	id, content := fixture(t)
	directory := t.TempDir()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	observed := make(chan bool, 1)
	go func() {
		defer close(observed)
		ticker := time.NewTicker(5 * time.Millisecond)
		defer ticker.Stop()
		for {
			entries, err := os.ReadDir(directory)
			if err != nil {
				cancel()
				return
			}
			for _, entry := range entries {
				if strings.HasPrefix(entry.Name(), ".beacon-export-") {
					observed <- true
					cancel()
					return
				}
			}
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
			}
		}
	}()
	started := time.Now()
	err := ExportEncrypted(ctx, filepath.Join(directory, "cancelled.beacon"), id, content, bundlePassphrase)
	cancel()
	sawStaging := <-observed
	for range observed {
	}
	if !sawStaging || !errors.Is(err, context.Canceled) {
		t.Fatal("active encrypted export did not cancel/join its owned work", sawStaging, err)
	}
	t.Logf("cancelled export joined any started SDK work in %s", time.Since(started))
	if entries, err := os.ReadDir(directory); err != nil || len(entries) != 0 {
		t.Fatal("cancelled encrypted export retained partial output", entries, err)
	}
	select {
	case encryptedWork <- struct{}{}:
		<-encryptedWork
	default:
		t.Fatal("cancelled encrypted work retained its admission slot after return")
	}
}

func TestEncryptedBundleRejectsOversizedInputBeforeKDF(t *testing.T) {
	directory := t.TempDir()
	archive := filepath.Join(directory, "oversized.beacon")
	file, err := os.Create(archive) // #nosec G304 -- Explicit new oversized-input fixture under t.TempDir, never a user path.
	if err != nil {
		t.Fatal(err)
	}
	if err := file.Truncate(MaxArchiveBytes + 1); err != nil {
		_ = file.Close()
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
	root := filepath.Join(directory, "cache")
	if _, err := ImportEncrypted(t.Context(), archive, root, bundlePassphrase); err == nil || !strings.Contains(err.Error(), "bounded regular file") {
		t.Fatal("oversized input reached decryption or publication", err)
	}
	if _, err := os.Lstat(root); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("oversized input created a cache", err)
	}
}

func TestEncryptedBundlePreCanceledWorkTouchesNoFiles(t *testing.T) {
	id, content := fixture(t)
	directory := t.TempDir()
	archive, root := filepath.Join(directory, "transfer.beacon"), filepath.Join(directory, "cache")
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := ExportEncrypted(ctx, archive, id, content, bundlePassphrase); !errors.Is(err, context.Canceled) {
		t.Fatal("cancelled encrypted export did work", err)
	}
	if _, err := ImportEncrypted(ctx, archive, root, bundlePassphrase); !errors.Is(err, context.Canceled) {
		t.Fatal("cancelled encrypted import opened its input", err)
	}
	files, err := os.ReadDir(directory)
	if err != nil || len(files) != 0 {
		t.Fatal("cancelled encrypted operation changed its directory", files, err)
	}
}
