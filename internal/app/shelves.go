package app

import (
	"context"
	"crypto/rand"
	"errors"
	"net/http"
	"os"
	"path/filepath"

	"github.com/tanzir71/beacon/internal/bundle"
	"github.com/tanzir71/beacon/internal/shelf"
)

type ShelfPackRequest struct{ Source, Checksums, Version, Destination string }

func (r *Runtime) InstallerShelf() shelf.Summary { return r.shelves.Snapshot() }
func (r *Runtime) ServeInstaller(w http.ResponseWriter, request *http.Request) {
	r.shelves.ServeHTTP(w, request)
}

func (r *Runtime) PackShelf(ctx context.Context, request ShelfPackRequest) (BundleJobStatus, error) {
	if !filepath.IsAbs(request.Source) || !filepath.IsAbs(request.Destination) || len(request.Source) > 4096 || len(request.Destination) > 4096 || request.Checksums == "" || len(request.Checksums) > 255 || len(request.Version) > 64 {
		return BundleJobStatus{}, shelf.ErrInvalid
	}
	return r.bundles.admit(ctx, "shelf-pack", request.Destination, func(ctx context.Context, _, destination string) error {
		j := r.bundles
		if j.options.Identity == nil {
			return ErrBundleUnavailable
		}
		if err := j.checkDirectory(); err != nil {
			return err
		}
		source, err := resolvedBundlePath(request.Source)
		if err != nil {
			return err
		}
		if bundlePathContains(source, destination) {
			return bundle.ErrJobDestination
		}
		// Stage beside the destination so exclusive publication also works on a
		// removable drive. The source/destination gate protects this hidden file.
		root, err := os.OpenRoot(filepath.Dir(destination))
		if err != nil {
			return err
		}
		defer func() { _ = root.Close() }()
		name := ".beacon-shelf-" + rand.Text()
		defer func() { _ = root.Remove(name) }()
		file, err := root.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		if err != nil {
			return err
		}
		j.update("verifying", BundleTransferResult{})
		proof, err := shelf.Pack(ctx, request.Source, request.Checksums, request.Version, j.options.Identity, file)
		if err == nil {
			err = file.Sync()
		}
		err = errors.Join(err, file.Close())
		if err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			return err
		}
		info, err := root.Stat(name)
		if err != nil {
			return err
		}
		if err := bundle.PublishFile(ctx, filepath.Join(filepath.Dir(destination), name), destination); err != nil {
			return err
		}
		j.update("ready", BundleTransferResult{BundleID: proof.ID, Signer: proof.Signer, CreatedAt: proof.AsOf, Bytes: info.Size(), Saved: true, Installers: len(proof.Manifest.Files)})
		return nil
	})
}
func (r *Runtime) ImportShelf(ctx context.Context, path, signer string) (BundleJobStatus, error) {
	if !filepath.IsAbs(path) || len(path) > 4096 || !shelf.ValidHash(signer) || r.shelves == nil {
		return BundleJobStatus{}, shelf.ErrInvalid
	}
	return r.bundles.admit(ctx, "shelf-import", "", func(ctx context.Context, _, _ string) error {
		j := r.bundles
		if _, err := j.prepare(ctx); err != nil {
			return err
		}
		j.update("verifying", BundleTransferResult{})
		proof, err := r.shelves.Import(ctx, path, signer)
		if proof.ID == "" && ctx.Err() != nil {
			return ctx.Err()
		}
		if proof.ID != "" {
			j.update("ready", BundleTransferResult{BundleID: proof.ID, Signer: proof.Signer, CreatedAt: proof.AsOf, Bytes: proof.Total, Saved: true, Installers: len(proof.Manifest.Files)})
		}
		return err
	})
}

func (r *Runtime) ClearShelf(ctx context.Context) (BundleJobStatus, error) {
	if r.shelves == nil {
		return BundleJobStatus{}, shelf.ErrUnavailable
	}
	return r.bundles.admit(ctx, "shelf-clear", "", func(ctx context.Context, _, _ string) error {
		if err := r.shelves.Clear(ctx); err != nil {
			return err
		}
		r.bundles.update("ready", BundleTransferResult{})
		return nil
	})
}
