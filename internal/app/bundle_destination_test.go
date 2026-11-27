package app

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/tanzir71/beacon/internal/sites/scanner"
)

func TestBundleExportDestinationStaysOutsideSourcesUntilItsWorkerJoins(t *testing.T) {
	node := newOfflineIntegrationNode(t)
	collection := t.TempDir()
	site := filepath.Join(collection, "site")
	if err := os.Mkdir(site, 0700); err != nil {
		t.Fatal(err)
	}
	blocked := &blockedBundleOwner{entered: make(chan struct{}), canceled: make(chan struct{}), release: make(chan struct{})}
	r, err := NewRuntime(RuntimeOptions{
		Sites: func(context.Context) (SitesResources, error) { return SitesResources{}, nil },
		Bundles: &BundleOptions{Identity: node.id, Directory: filepath.Join(filepath.Dir(node.path), "offline"), Events: blocked,
			Sources: &scanner.Options{Roots: []string{collection}}, SiteFolders: func() ([]string, error) { return []string{site}, nil }},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := r.Start(t.Context()); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := r.Close(); err != nil {
			t.Error(err)
		}
	}()
	released := false
	defer func() {
		if !released {
			close(blocked.release)
		}
	}()
	waitFor(t, r.Ready)
	request := BundleExportRequest{Messages: true, Passphrase: "public destination ownership fixture", Destination: filepath.Join(site, "refused.age")}
	if _, err := r.ExportBundle(t.Context(), request); err == nil {
		t.Fatal("export admitted a destination inside a site")
	}
	if entries, err := os.ReadDir(site); err != nil || len(entries) != 0 {
		t.Fatal("refused destination created site files", entries, err)
	}
	usb := t.TempDir()
	request.Destination = filepath.Join(usb, "transfer.age")
	job, err := r.ExportBundle(t.Context(), request)
	if err != nil {
		t.Fatal(err)
	}
	select {
	case <-blocked.entered:
	case <-time.After(5 * time.Second):
		t.Fatal("owner did not start")
	}
	if err := r.UpdateConfiguration(scanner.Options{Registered: []string{usb}}, "", "", "", 8200, 8210); err == nil {
		t.Fatal("configuration exposed an active output directory")
	}
	if err := r.CancelBundle(t.Context(), job.ID); err != nil {
		t.Fatal(err)
	}
	select {
	case <-blocked.canceled:
	case <-time.After(5 * time.Second):
		t.Fatal("owner did not receive cancellation")
	}
	if err := r.UpdateConfiguration(scanner.Options{Registered: []string{usb}}, "", "", "", 8200, 8210); err == nil {
		t.Fatal("canceling worker released output protection")
	}
	close(blocked.release)
	released = true
	if status := awaitBundleTerminal(t, r, job.ID); status.State != "canceled" {
		t.Fatal("worker did not cancel", status.State)
	}
	if err := r.UpdateConfiguration(scanner.Options{Registered: []string{usb}}, "", "", "", 8200, 8210); err != nil {
		t.Fatal("joined work retained output protection", err)
	}
	if _, err := r.ExportBundle(t.Context(), request); err == nil {
		t.Fatal("new export ignored the now-active source configuration")
	}
}

func TestBundleAdmissionDoesNotQueueBehindSourcePromotion(t *testing.T) {
	fixture := newBundleRuntimeFixture(t)
	entered, release, done := make(chan struct{}), make(chan struct{}), make(chan error, 1)
	go func() {
		done <- fixture.bundles.updateSources(scanner.Options{}, func() error { close(entered); <-release; return nil })
	}()
	released := false
	defer func() {
		if !released {
			close(release)
		}
		if err := <-done; err != nil {
			t.Error(err)
		}
	}()
	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		t.Fatal("source promotion did not start")
	}
	result := make(chan error, 1)
	go func() {
		_, err := fixture.ExportBundle(t.Context(), BundleExportRequest{AddressBook: true, Passphrase: "public source promotion fixture"})
		result <- err
	}()
	select {
	case err := <-result:
		if !errors.Is(err, ErrBundleBusy) {
			t.Fatal("source promotion did not retain immediate admission", err)
		}
	case <-time.After(5 * time.Second):
		close(release)
		released = true
		lateErr := <-result
		t.Fatalf("a new job queued behind configuration work: %v", lateErr)
	}
	close(release)
	released = true
}

func TestBundleDestinationPolicyKeepsCollectionFilesDistinctFromSiteChildren(t *testing.T) {
	root := t.TempDir()
	sources := scanner.Options{Roots: []string{root}}
	for _, path := range []string{filepath.Join(root, "usb.age"), filepath.Join(root, ".private", "usb.age")} {
		if err := validateBundleFileDestination(path, sources); err != nil {
			t.Fatal("non-site collection file refused", path, err)
		}
	}
	for _, path := range []string{filepath.Join(root, "index.html"), filepath.Join(root, "future-site", "usb.age")} {
		if err := validateBundleFileDestination(path, sources); err == nil {
			t.Fatal("potential site file accepted", path)
		}
	}
}
