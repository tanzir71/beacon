package app

import (
	"errors"
	"os"
	"testing"

	"github.com/tanzir71/beacon/internal/bundle"
)

func TestBundleUploadCancellationSmoke(t *testing.T) {
	r := newBundleRuntimeFixture(t)
	const phrase = "public upload smoke passphrase"
	if _, err := r.UploadBundle(t.Context(), bundle.MaxArchiveBytes+1, phrase); !errors.Is(err, bundle.ErrJobChunkRange) {
		t.Fatal("oversized admission", err)
	}
	job, err := r.UploadBundle(t.Context(), 20, phrase)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := r.AppendBundleUpload(t.Context(), job.ID, 1, []byte("a")); !errors.Is(err, bundle.ErrJobChunkRange) {
		t.Fatal("out-of-order upload", err)
	}
	if next, err := r.AppendBundleUpload(t.Context(), job.ID, 0, []byte("age-encryption")); err != nil || next != 14 {
		t.Fatal("owned encrypted write", next, err)
	}
	status, err := r.BundleJob(t.Context(), job.ID)
	if err != nil || status.Phase != "uploading" || status.Result.UploadedBytes != 14 || status.Result.UploadBytes != 20 {
		t.Fatal("upload recovery facts", status, err)
	}
	if err := r.CancelBundle(t.Context(), job.ID); err != nil {
		t.Fatal(err)
	}
	if status := awaitBundleTerminal(t, r.Runtime, job.ID); status.State != "canceled" {
		t.Fatal("partial upload did not join cancellation", status)
	}
	if _, err := r.AppendBundleUpload(t.Context(), job.ID, 14, []byte("more")); !errors.Is(err, ErrBundleNotFound) {
		t.Fatal("canceled upload still accepted bytes", err)
	}
	files, err := os.ReadDir(r.directory)
	if err != nil || len(files) != 0 {
		t.Fatal("partial upload files escaped cleanup", files, err)
	}
}
