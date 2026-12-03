package shelf

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/tanzir71/beacon/internal/bundle"
	"github.com/tanzir71/beacon/internal/identity"
)

const selectionDomain = Domain + ":local-selection:"

var workspaceName = regexp.MustCompile(`^\.job-[A-Za-z0-9]{16,64}$`)

type selection struct {
	Name   string `json:"name"`
	ID     string `json:"id"`
	Signer string `json:"signer"`
}
type installed struct {
	proof  Verified
	root   *os.Root
	name   string
	ctx    context.Context
	cancel context.CancelFunc
	users  sync.WaitGroup
	bad    bool
}
type Manager struct {
	directory string
	id        *identity.Identity
	check     func() error
	ctx       context.Context
	cancel    context.CancelFunc
	mu        sync.Mutex
	current   *installed
	warmErr   error
	closed    bool
	users     sync.WaitGroup
	ready     atomic.Bool
	mutations chan struct{}
	downloads chan struct{}
}

// New performs no I/O. Its caller supplies the same source-folder exclusion
// guard used for its private offline state and owns Start/Close.
func New(directory string, id *identity.Identity, check func() error) *Manager {
	return &Manager{directory: directory, id: id, check: check, mutations: make(chan struct{}, 1), downloads: make(chan struct{}, 4)}
}
func (m *Manager) Start(ctx context.Context) {
	if m == nil {
		return
	}
	m.mu.Lock()
	m.ctx, m.cancel = context.WithCancel(ctx)
	ctx = m.ctx
	m.users.Add(1)
	m.mu.Unlock()
	go func() {
		defer m.users.Done()
		defer m.ready.Store(true)
		err := m.warm(ctx)
		m.mu.Lock()
		m.warmErr = err
		m.mu.Unlock()
	}()
}
func (m *Manager) Ready() bool { return m == nil || m.ready.Load() }
func (m *Manager) enter(ctx context.Context) (context.Context, func(), error) {
	if m == nil {
		return nil, nil, ErrUnavailable
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed || m.ctx == nil || m.ctx.Err() != nil {
		return nil, nil, ErrUnavailable
	}
	m.users.Add(1)
	work, cancel := context.WithCancel(ctx)
	stop := context.AfterFunc(m.ctx, cancel)
	return work, func() { stop(); cancel(); m.users.Done() }, nil
}
func (m *Manager) root(ctx context.Context) (*os.Root, error) {
	if m.check == nil || m.id == nil || m.id.Signer() == nil {
		return nil, ErrUnavailable
	}
	if err := m.check(); err != nil {
		return nil, err
	}
	return bundle.OpenPrivateRoot(ctx, m.directory)
}
func (m *Manager) Snapshot() Summary {
	result := Summary{Files: []File{}}
	if m == nil {
		return result
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed || m.ctx == nil || m.ctx.Err() != nil || m.current == nil || m.current.bad {
		return result
	}
	proof := m.current.proof
	result.ID, result.Signer, result.Release = proof.ID, proof.Signer, proof.Manifest.Release
	result.Files = slices.Clone(proof.Manifest.Files)
	for i := range result.Files {
		result.Files[i].Chunks = nil
	}
	return result
}
func (m *Manager) warm(ctx context.Context) error {
	if _, err := os.Lstat(m.directory); errors.Is(err, os.ErrNotExist) {
		return nil
	}
	root, err := m.root(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()
	if _, inspectErr := root.Lstat("current.json"); errors.Is(inspectErr, os.ErrNotExist) {
		return m.clean(root, "")
	}
	file, err := openFile(root, "current.json", -1)
	if err != nil {
		return err
	}
	wire, readErr := io.ReadAll(io.LimitReader(file, 8193))
	err = errors.Join(readErr, file.Close())
	if err != nil || len(wire) > 8192 {
		return ErrInvalid
	}
	plain, err := m.id.Signer().Decrypt(ctx, string(wire), m.id.NostrPublicKey())
	if err != nil || !strings.HasPrefix(plain, selectionDomain) {
		return ErrInvalid
	}
	var selected selection
	if json.Unmarshal([]byte(strings.TrimPrefix(plain, selectionDomain)), &selected) != nil || !workspaceName.MatchString(selected.Name) || !ValidHash(selected.ID) || !ValidHash(selected.Signer) {
		return ErrInvalid
	}
	info, err := root.Lstat(selected.Name)
	if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return ErrInvalid
	}
	content, err := root.OpenRoot(selected.Name)
	if err != nil {
		return err
	}
	keep := false
	defer func() {
		if !keep {
			_ = content.Close()
		}
	}()
	manifest, err := openFile(content, "manifest.json", -1)
	if err != nil {
		return err
	}
	data, readErr := io.ReadAll(io.LimitReader(manifest, MaxManifestBytes+1))
	err = errors.Join(readErr, manifest.Close())
	if err != nil {
		return err
	}
	proof, err := Verify(data, selected.Signer)
	if err != nil || proof.ID != selected.ID {
		return ErrInvalid
	}
	for _, row := range proof.Manifest.Files {
		file, err := openFile(content, row.Name, row.Size)
		if err != nil {
			return err
		}
		err = errors.Join(copyVerified(ctx, file, nil, row), file.Close())
		if err != nil {
			return err
		}
	}
	if err := m.clean(root, selected.Name); err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed || ctx.Err() != nil {
		return ErrUnavailable
	}
	entryCtx, cancel := context.WithCancel(m.ctx)
	m.current = &installed{proof: proof, root: content, name: selected.Name, ctx: entryCtx, cancel: cancel}
	keep = true
	return nil
}

// clean removes only our own abandoned private staging directories. Unknown
// names are not touched; bounded enumeration refuses an unbounded local tree.
func (m *Manager) clean(root *os.Root, keep string) error {
	folder, err := root.Open(".")
	if err != nil {
		return err
	}
	defer func() { _ = folder.Close() }()
	entries, err := folder.ReadDir(257)
	if err != nil && err != io.EOF {
		return err
	}
	if len(entries) > 256 {
		return ErrInvalid
	}
	for _, entry := range entries {
		if entry.Name() != keep && workspaceName.MatchString(entry.Name()) {
			if err := root.RemoveAll(entry.Name()); err != nil {
				return err
			}
		}
	}
	return nil
}
func (m *Manager) save(ctx context.Context, root *os.Root, selected selection) error {
	data, err := json.Marshal(selected)
	if err != nil {
		return err
	}
	sealed, err := m.id.Signer().Encrypt(ctx, selectionDomain+string(data), m.id.NostrPublicKey())
	if err != nil {
		return err
	}
	name := ".selection-" + rand.Text()
	file, err := root.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	defer func() { _ = root.Remove(name) }()
	_, err = io.WriteString(file, sealed)
	if err == nil {
		err = file.Sync()
	}
	err = errors.Join(err, file.Close())
	if err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	return root.Rename(name, "current.json")
}
func retire(entry *installed) error {
	if entry == nil {
		return nil
	}
	entry.cancel()
	entry.users.Wait()
	return entry.root.Close()
}

// Import verifies all bytes into a protected staging tree before atomically
// selecting it. The signer is an explicit local approval, not inferred trust.
func (m *Manager) Import(ctx context.Context, path, signer string) (_ Verified, err error) {
	ctx, release, err := m.enter(ctx)
	if err != nil {
		return Verified{}, err
	}
	defer release()
	m.mu.Lock()
	warmErr := m.warmErr
	m.mu.Unlock()
	if warmErr != nil {
		return Verified{}, ErrInvalid
	}
	if !m.ready.Load() {
		return Verified{}, ErrUnavailable
	}
	if !ValidHash(signer) || !filepath.IsAbs(path) {
		return Verified{}, ErrInvalid
	}
	select {
	case m.mutations <- struct{}{}:
		defer func() { <-m.mutations }()
	default:
		return Verified{}, ErrUnavailable
	}
	root, err := m.root(ctx)
	if err != nil {
		return Verified{}, err
	}
	defer func() { _ = root.Close() }()
	m.mu.Lock()
	keepName := ""
	if m.current != nil {
		keepName = m.current.name
	}
	m.mu.Unlock()
	if err := m.clean(root, keepName); err != nil {
		return Verified{}, err
	}
	workspace, err := bundle.CreateWorkspace(ctx, m.directory)
	if err != nil {
		return Verified{}, err
	}
	defer func() { err = errors.Join(err, workspace.Close()) }()
	content, err := workspace.OpenRoot()
	if err != nil {
		return Verified{}, errors.Join(err, workspace.Remove())
	}
	keep := false
	defer func() {
		if !keep {
			err = errors.Join(err, content.Close(), workspace.Remove())
		}
	}()
	proof, err := unpack(ctx, path, signer, content)
	if err != nil {
		return Verified{}, err
	}
	name := filepath.Base(workspace.Directory)
	m.mu.Lock()
	if m.closed || ctx.Err() != nil {
		m.mu.Unlock()
		return Verified{}, ErrUnavailable
	}
	if err := m.save(ctx, root, selection{name, proof.ID, proof.Signer}); err != nil {
		m.mu.Unlock()
		return Verified{}, err
	}
	entryCtx, cancel := context.WithCancel(m.ctx)
	old := m.current
	m.current = &installed{proof: proof, root: content, name: name, ctx: entryCtx, cancel: cancel}
	keep = true
	m.mu.Unlock()
	if err := retire(old); err != nil {
		return proof, err
	}
	if old != nil {
		if err := root.RemoveAll(old.name); err != nil {
			return proof, err
		}
	}
	return proof, nil
}

// Clear is an explicit local cache removal. It revokes published metadata,
// cancels and joins downloads, then removes only this owner's shelf files.
func (m *Manager) Clear(ctx context.Context) error {
	ctx, release, err := m.enter(ctx)
	if err != nil {
		return err
	}
	defer release()
	if !m.ready.Load() {
		return ErrUnavailable
	}
	select {
	case m.mutations <- struct{}{}:
		defer func() { <-m.mutations }()
	default:
		return ErrUnavailable
	}
	if _, err := os.Lstat(m.directory); errors.Is(err, os.ErrNotExist) {
		return nil
	}
	root, err := m.root(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := root.Remove("current.json"); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	m.mu.Lock()
	old := m.current
	m.current = nil
	m.warmErr = nil
	m.mu.Unlock()
	return errors.Join(retire(old), m.clean(root, ""))
}
func (m *Manager) Close() error {
	if m == nil {
		return nil
	}
	m.mu.Lock()
	m.closed = true
	if m.cancel != nil {
		m.cancel()
	}
	old := m.current
	m.current = nil
	m.mu.Unlock()
	err := retire(old)
	m.users.Wait()
	return err
}

// ServeHTTP is routed only behind the phone's existing LAN/Host boundary.
// The path is ID/filename, never a disk path; at most four chunk buffers exist.
func (m *Manager) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	ctx, release, err := m.enter(r.Context())
	if err != nil {
		w.WriteHeader(http.StatusServiceUnavailable)
		return
	}
	defer release()
	select {
	case m.downloads <- struct{}{}:
		defer func() { <-m.downloads }()
	default:
		w.WriteHeader(http.StatusServiceUnavailable)
		return
	}
	parts := strings.Split(strings.TrimPrefix(r.URL.Path, "/_beacon/phone/installers/"), "/")
	if len(parts) != 2 || !ValidHash(parts[0]) || r.URL.RawQuery != "" {
		http.NotFound(w, r)
		return
	}
	m.mu.Lock()
	entry := m.current
	if entry == nil || entry.bad || entry.proof.ID != parts[0] {
		m.mu.Unlock()
		http.NotFound(w, r)
		return
	}
	entry.users.Add(1)
	m.mu.Unlock()
	defer entry.users.Done()
	ctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()
	stop := context.AfterFunc(entry.ctx, cancel)
	defer stop()
	controller := http.NewResponseController(w)
	finished := make(chan struct{})
	interrupt := context.AfterFunc(ctx, func() { defer close(finished); _ = controller.SetWriteDeadline(time.Now()) })
	defer func() {
		if !interrupt() {
			<-finished
		}
		if ctx.Err() == nil {
			_ = controller.SetWriteDeadline(time.Time{})
		}
	}()
	w.Header().Set("Content-Security-Policy", "default-src 'none'; sandbox")
	if parts[1] == "manifest.json" {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Content-Length", strconv.Itoa(len(entry.proof.Wire)))
		if r.Method != http.MethodHead {
			_, _ = w.Write(entry.proof.Wire)
		}
		return
	}
	index := slices.IndexFunc(entry.proof.Manifest.Files, func(file File) bool { return file.Name == parts[1] })
	if index < 0 {
		http.NotFound(w, r)
		return
	}
	row := entry.proof.Manifest.Files[index]
	if len(r.Header.Get("Range")) > 128 || strings.Contains(r.Header.Get("Range"), ",") {
		w.WriteHeader(http.StatusRequestedRangeNotSatisfiable)
		return
	}
	bad := func() { m.mu.Lock(); entry.bad = true; m.mu.Unlock(); entry.cancel() }
	file, err := openFile(entry.root, row.Name, row.Size)
	if err != nil {
		bad()
		w.WriteHeader(http.StatusServiceUnavailable)
		return
	}
	defer func() { _ = file.Close() }()
	w.Header().Set("Content-Disposition", `attachment; filename="`+row.Name+`"`)
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("ETag", `"`+row.SHA256+`"`)
	w.Header().Set("X-Beacon-SHA256", row.SHA256)
	reader := &verifiedReader{ctx: ctx, file: file, row: row, chunk: -1, controller: controller, bad: bad}
	http.ServeContent(w, r.WithContext(ctx), row.Name, entry.proof.AsOf, reader)
}

type verifiedReader struct {
	ctx        context.Context
	file       *os.File
	row        File
	offset     int64
	chunk      int
	data       []byte
	controller *http.ResponseController
	bad        func()
}

func (r *verifiedReader) Seek(offset int64, whence int) (int64, error) {
	switch whence {
	case io.SeekStart:
	case io.SeekCurrent:
		offset += r.offset
	case io.SeekEnd:
		offset += r.row.Size
	default:
		return 0, ErrInvalid
	}
	if offset < 0 || offset > r.row.Size {
		return 0, ErrInvalid
	}
	r.offset = offset
	return offset, nil
}
func (r *verifiedReader) Read(p []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	if r.offset >= r.row.Size {
		return 0, io.EOF
	}
	if len(p) == 0 {
		return 0, nil
	}
	chunk := int(r.offset / ChunkBytes)
	if chunk != r.chunk {
		size := int(min(int64(ChunkBytes), r.row.Size-int64(chunk)*ChunkBytes))
		if cap(r.data) < size {
			r.data = make([]byte, size)
		} else {
			r.data = r.data[:size]
		}
		if _, err := r.file.ReadAt(r.data, int64(chunk)*ChunkBytes); err != nil || hash(r.data) != r.row.Chunks[chunk] {
			r.bad()
			return 0, ErrInvalid
		}
		r.chunk = chunk
	}
	_ = r.controller.SetWriteDeadline(time.Now().Add(5 * time.Second))
	n := copy(p, r.data[int(r.offset%ChunkBytes):])
	r.offset += int64(n)
	return n, nil
}
