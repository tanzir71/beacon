// Package safety owns explicit local recovery and wipe decisions. File removal
// can run only after its caller has successfully quiesced all managed owners.
package safety

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"

	"github.com/tanzir71/beacon/internal/i18n"
	"github.com/tanzir71/beacon/internal/identity"
	"github.com/tanzir71/beacon/internal/platform/statepaths"
)

const Confirmation = "WIPE BEACON"

var ErrConfirmation = i18n.Errorf("safety.errorConfirmation")
var ErrUnavailable = i18n.Errorf("safety.errorUnavailable")
var ErrWipe = i18n.Errorf("safety.errorWipe")

type Snapshot struct {
	Available    bool   `json:"available"`
	PublicKey    string `json:"public_key,omitempty"`
	Confirmation string `json:"confirmation"`
	State        string `json:"state"`
	ID           string `json:"id,omitempty"`
	Removed      int    `json:"removed"`
	Error        string `json:"error,omitempty"`
}
type Controller struct {
	mu                     sync.Mutex
	directory, stateName   string
	identity               *identity.Identity
	state                  Snapshot
	failure                error
	requested              chan struct{}
	observed               chan struct{}
	startOnce, observeOnce sync.Once
	bound                  os.FileInfo
	performing             bool
}

// New performs no I/O. Paths come from local startup, never a wipe request.
func New(directory, statePath string, id *identity.Identity) *Controller {
	available := id != nil && filepath.IsAbs(directory) && filepath.Clean(directory) == directory && filepath.Dir(statePath) == directory && filepath.Base(statePath) != "identity.key" && filepath.Dir(directory) != directory
	c := &Controller{directory: directory, stateName: filepath.Base(statePath), identity: id, requested: make(chan struct{}), observed: make(chan struct{}), state: Snapshot{Available: available, Confirmation: Confirmation, State: "ready"}}
	if available {
		c.state.PublicKey = id.NostrPublicKey().Hex()
	}
	return c
}

// Bind captures the actual installation directory before accepting wipe work.
func (c *Controller) Bind() error {
	if c == nil || !c.state.Available {
		return ErrUnavailable
	}
	info, err := os.Lstat(c.directory)
	if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return ErrWipe
	}
	current, err := identity.Load(filepath.Join(c.directory, "identity.key"))
	if err != nil || current.PeerID() != c.identity.PeerID() {
		return ErrWipe
	}
	c.mu.Lock()
	c.bound = info
	c.mu.Unlock()
	return nil
}
func (c *Controller) Snapshot(locale string) Snapshot {
	if c == nil {
		return Snapshot{Confirmation: Confirmation, State: "ready"}
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	result := c.state
	result.Available = result.Available && c.bound != nil
	if c.failure != nil {
		result.Error = i18n.ErrorText(locale, ErrWipe)
	}
	return result
}
func (c *Controller) Active() bool {
	if c == nil {
		return false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.state.State != "ready"
}
func (c *Controller) Requested() <-chan struct{} { return c.requested }
func (c *Controller) Observed() <-chan struct{}  { return c.observed }
func (c *Controller) Backup(ctx context.Context) (string, error) {
	if c == nil || ctx.Err() != nil {
		return "", ErrUnavailable
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.state.Available || c.bound == nil || c.state.State != "ready" {
		return "", ErrUnavailable
	}
	return c.identity.RecoveryCode()
}
func (c *Controller) Request(ctx context.Context, phrase string) (string, error) {
	if phrase != Confirmation {
		return "", ErrConfirmation
	}
	if c == nil || ctx.Err() != nil {
		return "", ErrUnavailable
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.state.Available || c.bound == nil || c.state.State != "ready" {
		return "", ErrUnavailable
	}
	var token [16]byte
	if _, err := rand.Read(token[:]); err != nil {
		return "", err
	}
	c.state.ID = hex.EncodeToString(token[:])
	c.state.State = "stopping"
	return c.state.ID, nil
}

// Start is called only after the admitting HTTP response has been flushed.
func (c *Controller) Start() {
	if c != nil && c.Active() {
		c.startOnce.Do(func() { close(c.requested) })
	}
}

// Perform calls quiesce before opening/deleting any state path. Failure to join
// an owner is a failed wipe, never permission to delete a live database.
func (c *Controller) Perform(ctx context.Context, quiesce func(context.Context) error) error {
	if c == nil || quiesce == nil {
		return ErrUnavailable
	}
	c.mu.Lock()
	if c.state.State != "stopping" || c.performing {
		c.mu.Unlock()
		return ErrUnavailable
	}
	c.performing = true
	c.mu.Unlock()
	err := quiesce(ctx)
	if err == nil {
		c.mu.Lock()
		c.state.State = "wiping"
		c.mu.Unlock()
		var removed int
		removed, err = c.erase(ctx)
		c.mu.Lock()
		c.state.Removed = removed
		c.mu.Unlock()
	}
	c.mu.Lock()
	c.failure = err
	c.state.State = "completed"
	if err != nil {
		c.state.State = "failed"
	}
	c.mu.Unlock()
	return err
}

func (c *Controller) erase(ctx context.Context) (int, error) {
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	resolved, err := statepaths.Resolve(c.directory)
	if err != nil || !samePath(resolved, c.directory) {
		return 0, ErrWipe
	}
	info, err := os.Lstat(c.directory)
	if err != nil || c.bound == nil || !os.SameFile(info, c.bound) {
		return 0, ErrWipe
	}
	// The running identity binds this registry to its installation. A changed
	// key is refused; an already-missing key does not prevent clearing its DBs.
	if current, err := identity.Load(filepath.Join(c.directory, "identity.key")); err == nil {
		if current.PeerID() != c.identity.PeerID() {
			return 0, ErrWipe
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return 0, err
	}
	root, err := os.OpenRoot(c.directory)
	if err != nil {
		return 0, err
	}
	defer func() { _ = root.Close() }()
	opened, err := root.Stat(".")
	if err != nil || !os.SameFile(opened, c.bound) {
		return 0, ErrWipe
	}
	files := []string{"identity.key", c.stateName, c.stateName + ".bak", "index.json", "index.json.bak", "network.json", "network.json.bak", "funnel.json", "funnel.json.bak", "ca/root-key.pem", "ca/leaf-key.pem", "ca/root.pem", "ca/leaf.pem"}
	for _, name := range []string{"contacts.db", "messages.db"} {
		for _, suffix := range []string{"", "-wal", "-shm", "-journal"} {
			files = append(files, name+suffix)
		}
	}
	removed := 0
	var failures []error
	var caRoot *os.Root
	if info, err := root.Lstat("ca"); err == nil {
		if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
			failures = append(failures, ErrWipe)
		} else {
			caRoot, err = root.OpenRoot("ca")
			if err != nil {
				failures = append(failures, err)
			} else {
				opened, err := caRoot.Stat(".")
				if err != nil || !os.SameFile(opened, info) {
					_ = caRoot.Close()
					caRoot = nil
					failures = append(failures, ErrWipe)
				}
			}
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		failures = append(failures, err)
	}
	if caRoot != nil {
		defer func() { _ = caRoot.Close() }()
	}
	for _, location := range []struct {
		root            *os.Root
		prefix, pattern string
	}{{root, "", `^\.identity-[A-Za-z0-9]{1,64}$`}, {caRoot, "ca/", `^certificate-[A-Za-z0-9]{1,64}\.tmp$`}} {
		if location.root == nil {
			continue
		}
		names, err := ownedTemps(location.root, location.pattern)
		if err != nil {
			failures = append(failures, err)
		} else {
			for _, name := range names {
				files = append(files, location.prefix+name)
			}
		}
	}
	for _, name := range files {
		fileRoot, fileName := root, name
		if strings.HasPrefix(name, "ca/") {
			if caRoot == nil {
				continue
			}
			fileRoot, fileName = caRoot, strings.TrimPrefix(name, "ca/")
		}
		if err := ctx.Err(); err != nil {
			return removed, errors.Join(append(failures, err)...)
		}
		info, err := fileRoot.Lstat(fileName)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			failures = append(failures, err)
			continue
		}
		if !info.Mode().IsRegular() {
			failures = append(failures, ErrWipe)
			continue
		}
		if err := fileRoot.Remove(fileName); err != nil {
			failures = append(failures, err)
		} else {
			removed++
		}
	}
	managedDirectories := []string{".beacon-offline", ".beacon-internet"}
	for _, name := range managedDirectories {
		if err := ctx.Err(); err != nil {
			return removed, errors.Join(append(failures, err)...)
		}
		if info, err := root.Lstat(name); err == nil {
			if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
				failures = append(failures, ErrWipe)
			} else if err := root.RemoveAll(name); err != nil {
				failures = append(failures, err)
			} else {
				removed++
			}
		} else if !errors.Is(err, os.ErrNotExist) {
			failures = append(failures, err)
		}
	}
	// Verify absence rather than assuming successful removal means completion.
	for _, name := range append(files, managedDirectories...) {
		fileRoot, fileName := root, name
		if strings.HasPrefix(name, "ca/") {
			if caRoot == nil {
				continue
			}
			fileRoot, fileName = caRoot, strings.TrimPrefix(name, "ca/")
		}
		if _, err := fileRoot.Lstat(fileName); !errors.Is(err, os.ErrNotExist) {
			failures = append(failures, ErrWipe)
		}
	}
	return removed, errors.Join(failures...)
}
func ownedTemps(root *os.Root, pattern string) ([]string, error) {
	folder, err := root.Open(".")
	if err != nil {
		return nil, err
	}
	defer func() { _ = folder.Close() }()
	entries, err := folder.ReadDir(4097)
	if err != nil && !errors.Is(err, io.EOF) {
		return nil, err
	}
	if len(entries) > 4096 {
		return nil, ErrWipe
	}
	match := regexp.MustCompile(pattern)
	var names []string
	for _, entry := range entries {
		if match.MatchString(entry.Name()) {
			names = append(names, entry.Name())
		}
	}
	return names, nil
}
func samePath(a, b string) bool {
	return filepath.Clean(a) == filepath.Clean(b) || strings.EqualFold(filepath.Clean(a), filepath.Clean(b)) && filepath.Separator == '\\'
}

// ReadStatus survives UI shutdown on the existing listener. Its caller retains
// the operator boundary. It reports only memory, never reopens removed state.
func (c *Controller) ReadStatus(w http.ResponseWriter, r *http.Request) {
	if r.URL.RawQuery != "" {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	status := c.Snapshot(i18n.Select(r))
	written := writeStatus(w, r, status)
	if written && r.Method == http.MethodGet && (status.State == "completed" || status.State == "failed") {
		c.observeOnce.Do(func() { close(c.observed) })
	}
}
func writeStatus(w http.ResponseWriter, r *http.Request, status Snapshot) bool {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Type", "application/json")
	if r.Method == http.MethodHead {
		return true
	}
	return json.NewEncoder(w).Encode(status) == nil
}
