package internet

import (
	"crypto/rand"
	"crypto/x509"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"

	"github.com/tanzir71/beacon/internal/links/policy"
)

const tlsWorkspaceName = ".beacon-internet"

// Only the root's already locked, source-disjoint state directory may own this
// namespace. Construction does no filesystem work. All inputs are public DER;
// there are no keys here, and panic wipe removes the namespace after joining I/O.
type tlsWorkspace struct {
	directory string
	mu        sync.Mutex
	state     os.FileInfo
	bound     os.FileInfo
	active    map[string]bool
}

func boundedTLSCertificates(certificates []*x509.Certificate) error {
	limits := policy.Internet()
	if len(certificates) == 0 || len(certificates) > limits.TLSCertificates {
		return ErrAdmission
	}
	total := 0
	for _, cert := range certificates {
		if cert == nil || len(cert.Raw) == 0 || len(cert.Raw) > limits.TLSCertificateBytes || len(cert.UnhandledCriticalExtensions) != 0 {
			return ErrAdmission
		}
		total += len(cert.Raw)
		if total > limits.TLSCertificateBytes {
			return ErrAdmission
		}
	}
	return nil
}

func openTLSDirectory(parent *os.Root, name string) (*os.Root, os.FileInfo, error) {
	info, err := parent.Lstat(name)
	if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 || runtime.GOOS != "windows" && info.Mode().Perm()&0077 != 0 {
		return nil, nil, ErrAdmission
	}
	root, err := parent.OpenRoot(name)
	if err != nil {
		return nil, nil, err
	}
	actual, err := root.Stat(".")
	if err != nil || !os.SameFile(info, actual) {
		_ = root.Close()
		return nil, nil, ErrAdmission
	}
	return root, actual, nil
}

// open binds the managed child once and refuses replacements, even by a new
// regular directory. The outer state is never created by the transport.
func (w *tlsWorkspace) open() (*os.Root, error) {
	if !filepath.IsAbs(w.directory) || filepath.Clean(w.directory) != w.directory || filepath.Dir(w.directory) == w.directory {
		return nil, ErrAdmission
	}
	info, err := os.Lstat(w.directory)
	if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return nil, ErrAdmission
	}
	state, err := os.OpenRoot(w.directory)
	if err != nil {
		return nil, err
	}
	defer func() { _ = state.Close() }()
	actual, err := state.Stat(".")
	if err != nil || !os.SameFile(info, actual) {
		return nil, ErrAdmission
	}
	if w.state != nil && !os.SameFile(w.state, actual) {
		return nil, ErrAdmission
	}
	w.state = actual
	if w.bound == nil {
		if err := state.Mkdir(tlsWorkspaceName, 0700); err != nil && !errors.Is(err, os.ErrExist) {
			return nil, err
		}
	}
	root, child, err := openTLSDirectory(state, tlsWorkspaceName)
	if err != nil {
		return nil, err
	}
	if w.bound != nil && !os.SameFile(w.bound, child) {
		_ = root.Close()
		return nil, ErrAdmission
	}
	w.bound = child
	return root, nil
}

func ownedTLSAttempt(name string) bool {
	if !strings.HasPrefix(name, ".verify-") || len(name) != len(".verify-")+32 {
		return false
	}
	decoded, err := hex.DecodeString(strings.TrimPrefix(name, ".verify-"))
	return err == nil && hex.EncodeToString(decoded) == strings.TrimPrefix(name, ".verify-")
}

func removeTLSAttempt(root *os.Root, name string) error {
	if !ownedTLSAttempt(name) {
		return ErrAdmission
	}
	attempt, _, err := openTLSDirectory(root, name)
	if err != nil {
		return err
	}
	folder, err := attempt.Open(".")
	if err != nil {
		_ = attempt.Close()
		return err
	}
	entries, readErr := folder.ReadDir(policy.Internet().TLSCertificates + 1)
	_ = folder.Close()
	if readErr != nil && !errors.Is(readErr, io.EOF) || len(entries) > policy.Internet().TLSCertificates {
		_ = attempt.Close()
		return ErrAdmission
	}
	for _, entry := range entries {
		index, err := strconv.Atoi(strings.TrimSuffix(entry.Name(), ".der"))
		if err != nil || index < 0 || index >= policy.Internet().TLSCertificates || entry.Name() != strconv.Itoa(index)+".der" || !entry.Type().IsRegular() {
			_ = attempt.Close()
			return ErrAdmission
		}
	}
	for _, entry := range entries {
		if err := attempt.Remove(entry.Name()); err != nil {
			_ = attempt.Close()
			return err
		}
	}
	if err := attempt.Close(); err != nil {
		return err
	}
	return root.Remove(name)
}

func (w *tlsWorkspace) stage(certificates []*x509.Certificate) ([]string, func() error, error) {
	if w == nil || boundedTLSCertificates(certificates) != nil {
		return nil, nil, ErrAdmission
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	if len(w.active) >= policy.Internet().InternetConnections {
		return nil, nil, ErrAdmission
	}
	root, err := w.open()
	if err != nil {
		return nil, nil, err
	}
	defer func() { _ = root.Close() }()
	// Recover only our exact random-name attempts left by an interrupted process.
	// Unknown data is never deleted; enumeration and cleanup are bounded.
	folder, err := root.Open(".")
	if err != nil {
		return nil, nil, err
	}
	entries, readErr := folder.ReadDir(policy.Internet().DNSAdapters + 1)
	_ = folder.Close()
	if readErr != nil && !errors.Is(readErr, io.EOF) || len(entries) > policy.Internet().DNSAdapters {
		return nil, nil, ErrAdmission
	}
	for _, entry := range entries {
		if ownedTLSAttempt(entry.Name()) && !w.active[entry.Name()] {
			if !entry.IsDir() || entry.Type()&os.ModeSymlink != 0 {
				return nil, nil, ErrAdmission
			}
			if err := removeTLSAttempt(root, entry.Name()); err != nil {
				return nil, nil, err
			}
		}
	}
	var nonce [16]byte
	if _, err := rand.Read(nonce[:]); err != nil {
		return nil, nil, err
	}
	name := ".verify-" + hex.EncodeToString(nonce[:])
	if err := root.Mkdir(name, 0700); err != nil {
		return nil, nil, err
	}
	attempt, attemptInfo, err := openTLSDirectory(root, name)
	if err != nil {
		_ = removeTLSAttempt(root, name)
		return nil, nil, err
	}
	defer func() { _ = attempt.Close() }()
	var paths []string
	for index, cert := range certificates {
		fileName := strconv.Itoa(index) + ".der"
		file, err := attempt.OpenFile(fileName, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		if err != nil {
			_ = removeTLSAttempt(root, name)
			return nil, nil, err
		}
		_, writeErr := file.Write(cert.Raw)
		err = errors.Join(writeErr, file.Close())
		if err != nil {
			_ = removeTLSAttempt(root, name)
			return nil, nil, err
		}
		paths = append(paths, filepath.Join(w.directory, tlsWorkspaceName, name, fileName))
	}
	if w.active == nil {
		w.active = make(map[string]bool)
	}
	w.active[name] = true
	cleanup := func() error {
		w.mu.Lock()
		defer w.mu.Unlock()
		defer delete(w.active, name)
		root, err := w.open()
		if err != nil {
			return err
		}
		defer func() { _ = root.Close() }()
		info, err := root.Lstat(name)
		if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 || !os.SameFile(info, attemptInfo) {
			return ErrAdmission
		}
		return removeTLSAttempt(root, name)
	}
	return paths, cleanup, nil
}
