package app

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"time"

	"github.com/tanzir71/beacon/internal/bundle"
	"github.com/tanzir71/beacon/internal/i18n"
)

// Base64 plus metadata fits the unchanged 40 KiB strict mutation boundary.
const MaxBundleUploadChunkBytes = bundle.MaxUploadChunkBytes
const bundleUploadIdle = 5 * time.Minute

type bundleUpload struct {
	total  int64
	chunks chan bundleUploadChunk
	gate   chan struct{}
	done   chan struct{}
}

type bundleUploadChunk struct {
	ctx    context.Context
	offset int64
	data   []byte
	ack    chan bundleUploadAck
}

type bundleUploadAck struct {
	offset int64
	err    error
}

// UploadBundle admits the same single import owner as CLI imports. The browser
// supplies bytes, never an input/output filesystem path or a temporary filename.
func (r *Runtime) UploadBundle(ctx context.Context, total int64, passphrase string) (BundleJobStatus, error) {
	if err := bundle.ValidatePassphrase(passphrase); err != nil {
		return BundleJobStatus{}, err
	}
	if total < 1 || total > bundle.MaxArchiveBytes {
		return BundleJobStatus{}, bundle.ErrJobChunkRange
	}
	upload := &bundleUpload{total: total, chunks: make(chan bundleUploadChunk), gate: make(chan struct{}, 1), done: make(chan struct{})}
	return r.bundles.admitWithUpload(ctx, "import", "", upload, func(ctx context.Context, _, _ string) error {
		defer close(upload.done)
		return r.bundles.receiveUpload(ctx, upload, passphrase)
	})
}

// AppendBundleUpload acknowledges only an owned write at the exact next offset.
// Admission is nonblocking per upload; all file work stays in the root job worker.
func (r *Runtime) AppendBundleUpload(ctx context.Context, id string, offset int64, data []byte) (int64, error) {
	if offset < 0 || len(data) < 1 || len(data) > MaxBundleUploadChunkBytes {
		return 0, bundle.ErrJobChunkRange
	}
	j := r.bundles
	if j == nil {
		return 0, ErrBundleUnavailable
	}
	j.mu.Lock()
	if j.closing || j.ctx == nil || j.ctx.Err() != nil {
		j.mu.Unlock()
		return 0, ErrBundleUnavailable
	}
	upload := j.upload
	if upload == nil || j.last.ID != id || j.last.State != "running" {
		j.mu.Unlock()
		return 0, ErrBundleNotFound
	}
	select {
	case upload.gate <- struct{}{}:
	default:
		j.mu.Unlock()
		return 0, ErrBundleBusy
	}
	j.requests.Add(1)
	rootCtx := j.ctx
	j.mu.Unlock()
	defer func() { <-upload.gate; j.requests.Done() }()
	if offset > upload.total-int64(len(data)) {
		return 0, bundle.ErrJobChunkRange
	}
	chunk := bundleUploadChunk{ctx: ctx, offset: offset, data: bytes.Clone(data), ack: make(chan bundleUploadAck, 1)}
	select {
	case <-ctx.Done():
		return 0, ctx.Err()
	case <-rootCtx.Done():
		return 0, rootCtx.Err()
	case <-upload.done:
		return 0, ErrBundleNotFound
	case upload.chunks <- chunk:
	}
	select {
	case ack := <-chunk.ack:
		return ack.offset, ack.err
	case <-ctx.Done():
		return 0, ctx.Err()
	case <-rootCtx.Done():
		return 0, rootCtx.Err()
	case <-upload.done:
		// The last write may finish immediately before the worker starts import.
		select {
		case ack := <-chunk.ack:
			return ack.offset, ack.err
		default:
			return 0, ErrBundleNotFound
		}
	}
}

func (j *bundleJobs) receiveUpload(ctx context.Context, upload *bundleUpload, passphrase string) error {
	w, err := j.prepare(ctx)
	if err != nil {
		return err
	}
	root, err := w.OpenRoot()
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()
	file, err := root.OpenFile("incoming.age", os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	defer func() { _ = file.Close() }()
	var received int64
	progress := func() {
		j.update("uploading", BundleTransferResult{Bytes: received, UploadBytes: upload.total, UploadedBytes: received})
	}
	progress()
	idle := time.NewTimer(bundleUploadIdle)
	defer idle.Stop()
	for received < upload.total {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-idle.C:
			return i18n.Errorf("bundle.jobUploadExpired")
		case chunk := <-upload.chunks:
			if chunk.offset != received || chunk.ctx.Err() != nil || ctx.Err() != nil {
				chunk.ack <- bundleUploadAck{received, bundle.ErrJobChunkRange}
				continue
			}
			n, writeErr := file.Write(chunk.data)
			received += int64(n)
			progress()
			chunk.ack <- bundleUploadAck{received, writeErr}
			if writeErr != nil {
				return writeErr
			}
			idle.Reset(bundleUploadIdle)
		}
	}
	if err := file.Sync(); err != nil {
		return err
	}
	if err := file.Close(); err != nil {
		return err
	}
	// Upload completion alone applies nothing. The existing importer authenticates
	// age and the signed archive before Events/Contacts consume any content.
	return j.applyImportFile(ctx, BundleImportRequest{ArchivePath: filepath.Join(w.Directory, "incoming.age"), Passphrase: passphrase})
}
