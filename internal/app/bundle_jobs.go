package app

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/tanzir71/beacon/internal/bundle"
	"github.com/tanzir71/beacon/internal/events"
	"github.com/tanzir71/beacon/internal/i18n"
	"github.com/tanzir71/beacon/internal/identity"
	"github.com/tanzir71/beacon/internal/links/addressbook"
	"github.com/tanzir71/beacon/internal/sites/scanner"
)

// MaxBundleChunkBytes bounds one private encrypted result read.
const MaxBundleChunkBytes = 1 << 20

var (
	// ErrBundleUnavailable means offline work is disabled or its root is stopped.
	ErrBundleUnavailable = bundle.ErrJobUnavailable
	// ErrBundleBusy retains one operation until all of its work has joined.
	ErrBundleBusy = bundle.ErrJobBusy
	// ErrBundleNotFound refuses unknown, replaced or unavailable job results.
	ErrBundleNotFound = bundle.ErrJobNotFound
)

// BundleEvents and BundleContacts preserve each service's invocation boundary.
type BundleEvents interface {
	OfflineEvents(context.Context) ([][]byte, error)
	ImportOffline(context.Context, string, [][]byte) (events.OfflineImportResult, error)
	ExportOfflineProofs(context.Context) ([]byte, error)
	ApplyOfflineProofs(context.Context, []byte) (int, error)
	ExportOfflineHosted(context.Context) ([]byte, error)
	ImportOfflineHosted(context.Context, string, []byte) (int, error)
}

// BundleAttachmentEvents extends old embeddings without changing their text
// message contract. Production Events implements one consistent file snapshot.
type BundleAttachmentEvents interface {
	OfflineSnapshot(context.Context) (events.OfflineContent, error)
	ImportOfflineAttachments(context.Context, [][]byte) (events.OfflineAttachmentResult, error)
}

// BundleContacts keeps private address-book operations with the Links owner.
type BundleContacts interface {
	ExportOffline(context.Context) ([]byte, error)
	MergeOffline(context.Context, []byte, time.Time) (addressbook.OfflineMergeResult, error)
}

// BundleOptions configures application-owned work, not another service. Directory
// is a dedicated absolute application-state directory with an existing parent.
// SiteFolders must give every configured source tree, even when Sites is stopped;
// the callback must be bounded and return immutable paths. Constructors do no I/O.
// Configuration changes must keep Directory disjoint from source trees for the
// runtime lifetime; operator/configuration adapters must preserve that contract.
type BundleOptions struct {
	Identity    *identity.Identity
	Directory   string
	SiteFolders func() ([]string, error)
	Events      BundleEvents
	Contacts    BundleContacts
	// Sources enables operator-selected output files using an owned initial
	// configuration snapshot. Runtime configuration updates replace this snapshot.
	Sources *scanner.Options
}

// BundleExportRequest selects the owners whose private snapshots will transfer.
type BundleExportRequest struct {
	Messages, AddressBook bool
	Passphrase            string
	Destination           string
}

// BundleImportRequest selects one encrypted local archive without changing it.
type BundleImportRequest struct {
	ArchivePath string
	Passphrase  string
}

// BundleTransferResult records committed owner work, including a failed prefix.
// AlreadyImported describes archive caching only, not whether owners applied it.
type BundleTransferResult struct {
	BundleID           string                         `json:"bundle_id,omitempty"`
	Signer             string                         `json:"signer,omitempty"`
	CreatedAt          time.Time                      `json:"created_at,omitzero"`
	AlreadyImported    bool                           `json:"already_imported"`
	Events             events.OfflineImportResult     `json:"events"`
	Contacts           addressbook.OfflineMergeResult `json:"contacts"`
	Proofs             int                            `json:"proofs"`
	PhoneBindings      int                            `json:"phone_bindings,omitempty"`
	Attachments        events.OfflineAttachmentResult `json:"attachments"`
	AttachmentFiles    int                            `json:"attachment_files,omitempty"`
	MissingAttachments int                            `json:"missing_attachments,omitempty"`
	Packets            int                            `json:"packets"`
	Sites              int                            `json:"sites"`
	Bytes              int64                          `json:"bytes"`
	Saved              bool                           `json:"saved,omitempty"`
	UploadBytes        int64                          `json:"upload_bytes,omitempty"`
	UploadedBytes      int64                          `json:"uploaded_bytes,omitempty"`
	Installers         int                            `json:"installers,omitempty"`
}

// BundleJobStatus contains no request, passphrase, message body or private book.
// Failure is rendered on demand so a later language change does not rewrite it.
type BundleJobStatus struct {
	ID         string               `json:"id"`
	Operation  string               `json:"operation"`
	State      string               `json:"state"`
	Phase      string               `json:"phase"`
	Result     BundleTransferResult `json:"result"`
	diagnostic error
}

// Failure renders a retained diagnostic without exposing request or panic data.
func (s BundleJobStatus) Failure(language string) string {
	if s.diagnostic == nil {
		return ""
	}
	if errors.Is(s.diagnostic, context.Canceled) {
		return i18n.Text(language, "bundle.jobCanceled")
	}
	return i18n.ErrorText(language, s.diagnostic)
}

// BundleChunk is an independent bounded copy, never a caller-owned file handle.
type BundleChunk struct {
	Data  []byte
	Total int64
}

type bundleJobs struct {
	options     BundleOptions
	mu          sync.Mutex
	ctx         context.Context
	closing     bool
	busy        bool
	last        BundleJobStatus
	cancel      context.CancelFunc
	workspace   *bundle.Workspace
	requests    sync.WaitGroup
	closeOnce   sync.Once
	closeErr    error
	sourceGate  chan struct{}
	sources     *scanner.Options // protected by sourceGate
	destination string           // active output protection, retained until worker join
	upload      *bundleUpload
}

func newBundleJobs(options *BundleOptions) (*bundleJobs, error) {
	if options == nil {
		return nil, nil
	}
	if !filepath.IsAbs(options.Directory) || filepath.Clean(options.Directory) != options.Directory || options.SiteFolders == nil {
		return nil, i18n.Errorf("bundle.jobPrivateDirectory")
	}
	j := &bundleJobs{options: *options, sourceGate: make(chan struct{}, 1)}
	if options.Sources != nil {
		sources := cloneBundleSources(*options.Sources)
		j.sources = &sources
		j.options.Sources = &sources
	}
	return j, nil
}

func (j *bundleJobs) start(ctx context.Context) {
	if j != nil {
		j.mu.Lock()
		j.ctx = ctx
		j.mu.Unlock()
	}
}

// ExportBundle admits one job without retaining the admitting request's lifetime.
// The encrypted result stays in its private workspace for bounded chunk reads.
func (r *Runtime) ExportBundle(ctx context.Context, request BundleExportRequest) (BundleJobStatus, error) {
	if err := bundle.ValidatePassphrase(request.Passphrase); err != nil {
		return BundleJobStatus{}, err
	}
	if !request.Messages && !request.AddressBook {
		return BundleJobStatus{}, i18n.Errorf("bundle.jobSelection")
	}
	if request.Destination != "" && (!filepath.IsAbs(request.Destination) || len(request.Destination) > 4096) {
		return BundleJobStatus{}, bundle.ErrJobDestination
	}
	return r.bundles.admit(ctx, "export", request.Destination, func(ctx context.Context, id, destination string) error {
		request.Destination = destination
		return r.bundles.export(ctx, id, request)
	})
}

// ImportBundle always verifies the file and invokes selected owners, even when
// the archive cache exists. Errors retain truthful committed-prefix counts.
func (r *Runtime) ImportBundle(ctx context.Context, request BundleImportRequest) (BundleJobStatus, error) {
	if err := bundle.ValidatePassphrase(request.Passphrase); err != nil {
		return BundleJobStatus{}, err
	}
	if !filepath.IsAbs(request.ArchivePath) || len(request.ArchivePath) > 4096 {
		return BundleJobStatus{}, i18n.Errorf("bundle.jobArchivePath")
	}
	return r.bundles.admit(ctx, "import", "", func(ctx context.Context, id, _ string) error {
		return r.bundles.importFile(ctx, id, request)
	})
}

func (j *bundleJobs) admit(ctx context.Context, operation, destination string, work func(context.Context, string, string) error) (BundleJobStatus, error) {
	return j.admitWithUpload(ctx, operation, destination, nil, work)
}

func (j *bundleJobs) admitWithUpload(ctx context.Context, operation, destination string, upload *bundleUpload, work func(context.Context, string, string) error) (BundleJobStatus, error) {
	if err := ctx.Err(); err != nil {
		return BundleJobStatus{}, err
	}
	if j == nil {
		return BundleJobStatus{}, ErrBundleUnavailable
	}
	select {
	case j.sourceGate <- struct{}{}:
	default:
		return BundleJobStatus{}, ErrBundleBusy
	}
	defer j.releaseSources()
	j.mu.Lock()
	err := j.admissionError(ctx)
	j.mu.Unlock()
	if err != nil {
		return BundleJobStatus{}, err
	}
	if destination != "" {
		var err error
		destination, err = j.checkDestination(destination)
		if err != nil {
			return BundleJobStatus{}, err
		}
	}
	j.mu.Lock()
	defer j.mu.Unlock()
	if err := j.admissionError(ctx); err != nil {
		return BundleJobStatus{}, err
	}
	var token [16]byte
	if _, err := rand.Read(token[:]); err != nil {
		return BundleJobStatus{}, err
	}
	job := BundleJobStatus{ID: hex.EncodeToString(token[:]), Operation: operation, State: "running", Phase: "preparing"}
	previous := j.workspace
	j.workspace, j.last, j.busy = nil, job, true
	j.upload = upload
	jobCtx, cancel := context.WithCancel(j.ctx)
	j.cancel = cancel
	j.destination = destination
	j.requests.Add(1)
	go j.run(jobCtx, cancel, job.ID, previous, func(ctx context.Context, id string) error { return work(ctx, id, destination) })
	return job, nil
}

func (j *bundleJobs) admissionError(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if j.ctx == nil || j.ctx.Err() != nil || j.closing {
		return ErrBundleUnavailable
	}
	if j.busy {
		return ErrBundleBusy
	}
	return nil
}

func (j *bundleJobs) run(ctx context.Context, cancel context.CancelFunc, id string, previous *bundle.Workspace, work func(context.Context, string) error) {
	defer j.requests.Done()
	defer cancel()
	err := func() (err error) {
		defer func() {
			if recover() != nil {
				err = i18n.Errorf("bundle.jobWorkerFailed")
			}
		}()
		return work(ctx, id)
	}()
	j.mu.Lock()
	workspace, operation := j.workspace, j.last.Operation
	j.mu.Unlock()
	if err != nil || operation != "export" {
		err = i18n.Join(err, j.discard(workspace))
		j.mu.Lock()
		j.workspace = nil
		j.mu.Unlock()
	}
	err = i18n.Join(err, j.discard(previous))
	// Finalization must join any source promotion even after job cancellation.
	j.sourceGate <- struct{}{}
	j.mu.Lock()
	defer j.mu.Unlock()
	// Release admission before a reader can observe the terminal status.
	defer j.releaseSources()
	j.last.State = "completed"
	if err != nil {
		j.last.State = "failed"
		if errors.Is(err, context.Canceled) {
			j.last.State = "canceled"
		}
	}
	j.last.diagnostic, j.cancel, j.busy = err, nil, false
	j.upload = nil
	j.destination = ""
}

func (j *bundleJobs) update(phase string, result BundleTransferResult) {
	j.mu.Lock()
	j.last.Phase, j.last.Result = phase, result
	j.mu.Unlock()
}

func (j *bundleJobs) prepare(ctx context.Context) (*bundle.Workspace, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if err := j.checkDirectory(); err != nil {
		return nil, err
	}
	w, err := bundle.CreateWorkspace(ctx, j.options.Directory)
	if err != nil {
		return nil, err
	}
	j.mu.Lock()
	j.workspace = w
	j.mu.Unlock()
	return w, nil
}

func (j *bundleJobs) export(ctx context.Context, _ string, request BundleExportRequest) error {
	var content bundle.Content
	var result BundleTransferResult
	if j.options.Identity == nil || request.Messages && j.options.Events == nil || request.AddressBook && j.options.Contacts == nil {
		return ErrBundleUnavailable
	}
	j.update("snapshot", result)
	var err error
	if request.Messages {
		if owner, ok := j.options.Events.(BundleAttachmentEvents); ok {
			var snapshot events.OfflineContent
			snapshot, err = owner.OfflineSnapshot(ctx)
			content.CiphertextEvents, content.AttachmentFiles = snapshot.CiphertextEvents, snapshot.AttachmentFiles
			result.AttachmentFiles, result.MissingAttachments = len(snapshot.AttachmentFiles), snapshot.MissingAttachments
		} else {
			content.CiphertextEvents, err = j.options.Events.OfflineEvents(ctx)
		}
		if err != nil {
			return err
		}
		content.ControlProofs, err = j.options.Events.ExportOfflineProofs(ctx)
		if err != nil {
			return err
		}
		result.Packets = len(content.CiphertextEvents)
		if len(content.CiphertextEvents) > 0 || len(content.ControlProofs) > 0 {
			content.HostedIdentities, err = j.options.Events.ExportOfflineHosted(ctx)
			if err != nil {
				return err
			}
		}
	}
	if request.AddressBook {
		content.AddressBook, err = j.options.Contacts.ExportOffline(ctx)
		if err != nil {
			return err
		}
	}
	destination := request.Destination
	var w *bundle.Workspace
	if destination == "" {
		w, err = j.prepare(ctx)
		if err != nil {
			return err
		}
		destination = filepath.Join(w.Directory, "transfer.age")
	} else if err := j.checkDirectory(); err != nil {
		return err
	}
	j.update("encrypting", result)
	if err := bundle.ExportEncrypted(ctx, destination, j.options.Identity, content, request.Passphrase); err != nil {
		return err
	}
	if w == nil {
		info, err := os.Stat(destination)
		if err != nil {
			return err
		}
		result.Bytes, result.Saved = info.Size(), true
		j.update("ready", result)
		return nil
	}
	f, err := w.OpenRoot()
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	info, err := f.Stat("transfer.age")
	if err != nil {
		return err
	}
	result.Bytes = info.Size()
	j.update("ready", result)
	return nil
}

func (j *bundleJobs) importFile(ctx context.Context, _ string, request BundleImportRequest) error {
	if _, err := j.prepare(ctx); err != nil {
		return err
	}
	return j.applyImportFile(ctx, request)
}

func (j *bundleJobs) applyImportFile(ctx context.Context, request BundleImportRequest) error {
	var result BundleTransferResult
	j.update("verifying", result)
	verified, err := bundle.ImportEncrypted(ctx, request.ArchivePath, filepath.Join(j.options.Directory, "cache"), request.Passphrase)
	if err != nil {
		return err
	}
	result.BundleID, result.Signer, result.CreatedAt = verified.BundleID, verified.Signer, verified.CreatedAt
	result.AlreadyImported, result.Packets, result.Sites = verified.AlreadyImported, len(verified.CiphertextEvents), len(verified.Sites)
	result.AttachmentFiles = len(verified.AttachmentFiles)
	j.update("applying", result)
	if len(verified.HostedIdentities) > 0 {
		if j.options.Events == nil {
			return ErrBundleUnavailable
		}
		result.PhoneBindings, err = j.options.Events.ImportOfflineHosted(ctx, verified.Signer, verified.HostedIdentities)
		j.update("applying", result)
		if err != nil {
			return err
		}
	}
	applyProofs := func() error {
		if len(verified.ControlProofs) == 0 {
			return nil
		}
		if j.options.Events == nil {
			return ErrBundleUnavailable
		}
		count, err := j.options.Events.ApplyOfflineProofs(ctx, verified.ControlProofs)
		result.Proofs += count
		j.update("applying", result)
		return err
	}
	if err := applyProofs(); err != nil {
		return err
	}
	if len(verified.AddressBook) > 0 {
		if j.options.Contacts == nil {
			return ErrBundleUnavailable
		}
		result.Contacts, err = j.options.Contacts.MergeOffline(ctx, verified.AddressBook, time.Now())
		j.update("applying", result)
		if err != nil {
			return err
		}
	}
	if len(verified.CiphertextEvents) > 0 {
		if j.options.Events == nil {
			return ErrBundleUnavailable
		}
		result.Events, err = j.options.Events.ImportOffline(ctx, verified.BundleID, verified.CiphertextEvents)
		j.update("applying", result)
		if err != nil {
			return err
		}
	}
	if len(verified.AttachmentFiles) > 0 {
		owner, ok := j.options.Events.(BundleAttachmentEvents)
		if !ok {
			return ErrBundleUnavailable
		}
		result.Attachments, err = owner.ImportOfflineAttachments(ctx, verified.AttachmentFiles)
		j.update("applying", result)
		if err != nil {
			return err
		}
	}
	if err := applyProofs(); err != nil {
		return err
	}
	j.update("ready", result)
	return nil
}

// BundleJob returns only this root's current bounded status snapshot.
func (r *Runtime) BundleJob(ctx context.Context, id string) (BundleJobStatus, error) {
	return r.bundleStatus(ctx, id, false)
}

// CurrentBundleJob recovers the one current status after a command disconnects.
// It grants no work or file authority without the operator HTTP boundary.
func (r *Runtime) CurrentBundleJob(ctx context.Context) (BundleJobStatus, error) {
	return r.bundleStatus(ctx, "", true)
}

func (r *Runtime) bundleStatus(ctx context.Context, id string, current bool) (BundleJobStatus, error) {
	if err := ctx.Err(); err != nil {
		return BundleJobStatus{}, err
	}
	j := r.bundles
	if j == nil {
		return BundleJobStatus{}, ErrBundleUnavailable
	}
	j.mu.Lock()
	defer j.mu.Unlock()
	if j.ctx == nil || j.ctx.Err() != nil || j.closing {
		return BundleJobStatus{}, ErrBundleUnavailable
	}
	if j.last.ID == "" || !current && (id == "" || j.last.ID != id) {
		return BundleJobStatus{}, ErrBundleNotFound
	}
	return j.last, nil
}

// CancelBundle requests cancellation; the job stays active until its worker joins.
func (r *Runtime) CancelBundle(ctx context.Context, id string) error {
	if _, err := r.BundleJob(ctx, id); err != nil {
		return err
	}
	j := r.bundles
	j.mu.Lock()
	defer j.mu.Unlock()
	if j.last.ID != id {
		return ErrBundleNotFound
	}
	if j.cancel != nil {
		j.last.State = "canceling"
		j.cancel()
	}
	return nil
}

// ReadBundle reads at most one bounded encrypted chunk. It owns no caller file
// handle and shares job admission, so replacing a result cannot race its reader.
func (r *Runtime) ReadBundle(ctx context.Context, id string, offset int64, size int) (BundleChunk, error) {
	var zero BundleChunk
	if offset < 0 || size < 1 || size > MaxBundleChunkBytes {
		return zero, i18n.Errorf("bundle.jobChunkRange")
	}
	j := r.bundles
	if j == nil {
		return zero, ErrBundleUnavailable
	}
	j.mu.Lock()
	if j.ctx == nil || j.ctx.Err() != nil || j.closing {
		j.mu.Unlock()
		return zero, ErrBundleUnavailable
	}
	if j.last.ID != id || j.last.Operation != "export" || j.last.State != "completed" || j.workspace == nil {
		j.mu.Unlock()
		return zero, ErrBundleNotFound
	}
	if j.busy {
		j.mu.Unlock()
		return zero, ErrBundleBusy
	}
	j.busy = true
	j.requests.Add(1)
	work, rootCtx, expectedSize := j.workspace, j.ctx, j.last.Result.Bytes
	j.mu.Unlock()
	defer func() {
		j.mu.Lock()
		j.busy = false
		j.mu.Unlock()
		j.requests.Done()
	}()
	ctx, cancel := context.WithCancel(ctx)
	stop := context.AfterFunc(rootCtx, cancel)
	defer stop()
	defer cancel()
	if err := ctx.Err(); err != nil {
		return zero, err
	}
	root, err := work.OpenRoot()
	if err != nil {
		return zero, err
	}
	defer func() { _ = root.Close() }()
	file, err := root.Open("transfer.age")
	if err != nil {
		return zero, err
	}
	defer func() { _ = file.Close() }()
	info, err := file.Stat()
	if err != nil {
		return zero, err
	}
	if !info.Mode().IsRegular() || info.Size() != expectedSize || info.Size() > bundle.MaxArchiveBytes || offset > info.Size() {
		return zero, i18n.Errorf("bundle.jobChunkRange")
	}
	data := make([]byte, int(min(int64(size), info.Size()-offset)))
	n, err := file.ReadAt(data, offset)
	if err != nil && !errors.Is(err, io.EOF) {
		return zero, err
	}
	if err := ctx.Err(); err != nil {
		return zero, err
	}
	return BundleChunk{Data: data[:n], Total: info.Size()}, nil
}

func (j *bundleJobs) close() error {
	if j == nil {
		return nil
	}
	j.closeOnce.Do(func() {
		j.mu.Lock()
		j.closing = true
		j.mu.Unlock()
		j.requests.Wait()
		j.mu.Lock()
		workspace := j.workspace
		j.workspace = nil
		j.mu.Unlock()
		j.closeErr = j.discard(workspace)
	})
	return j.closeErr
}

func (j *bundleJobs) discard(w *bundle.Workspace) (err error) {
	if w == nil {
		return nil
	}
	defer func() { err = i18n.Join(err, w.Close()) }()
	if err := j.checkDirectory(); err != nil {
		return err
	}
	return w.Remove()
}

func (j *bundleJobs) checkDirectory() (err error) {
	defer func() {
		if recover() != nil {
			err = i18n.Errorf("bundle.jobWorkerFailed")
		}
	}()
	folders, err := j.options.SiteFolders()
	if err != nil {
		return err
	}
	directory, err := resolvedBundlePath(j.options.Directory)
	if err != nil {
		return err
	}
	for _, folder := range folders {
		source, err := resolvedBundlePath(folder)
		if err != nil {
			return err
		}
		if bundlePathContains(source, directory) || bundlePathContains(directory, source) {
			return i18n.Errorf("bundle.jobPrivateDirectory")
		}
	}
	return nil
}

// Resolve existing ancestors too, so a not-yet-created workspace cannot hide
// inside a site behind a directory symlink. No missing path is created here.
func resolvedBundlePath(path string) (string, error) {
	if !filepath.IsAbs(path) {
		return "", i18n.Errorf("bundle.jobPrivateDirectory")
	}
	var tail []string
	for {
		resolved, err := filepath.EvalSymlinks(path)
		if err == nil {
			for index := len(tail) - 1; index >= 0; index-- {
				resolved = filepath.Join(resolved, tail[index])
			}
			return resolved, nil
		}
		if !errors.Is(err, os.ErrNotExist) || filepath.Dir(path) == path {
			return "", err
		}
		tail = append(tail, filepath.Base(path))
		path = filepath.Dir(path)
	}
}

func bundlePathContains(parent, path string) bool {
	relative, err := filepath.Rel(parent, path)
	return err == nil && filepath.IsLocal(relative)
}
