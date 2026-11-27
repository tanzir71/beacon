package app

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/tanzir71/beacon/internal/events"
	"github.com/tanzir71/beacon/internal/identity"
	"github.com/tanzir71/beacon/internal/invite"
	"github.com/tanzir71/beacon/internal/links"
	"github.com/tanzir71/beacon/internal/links/addressbook"
	"github.com/tanzir71/beacon/internal/sites/scanner"
	beaconr "github.com/tanzir71/beacon/internal/sites/server"
)

type bundleRuntimeFixture struct {
	*Runtime
	node      offlineIntegrationNode
	contacts  *links.ContactsService
	directory string
}

func newBundleRuntimeFixture(t *testing.T) bundleRuntimeFixture {
	t.Helper()
	node := newOfflineIntegrationNode(t)
	contacts := links.NewContactsService(node.id, filepath.Join(filepath.Dir(node.path), "contacts.db"))
	directory := filepath.Join(filepath.Dir(node.path), "offline")
	r, err := NewRuntime(RuntimeOptions{
		Sites:  func(context.Context) (SitesResources, error) { return SitesResources{}, nil },
		Events: node.Service, Links: contacts,
		Bundles: &BundleOptions{Identity: node.id, Directory: directory, Events: node.Service, Contacts: contacts,
			SiteFolders: func() ([]string, error) { return nil, nil }},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(directory); !os.IsNotExist(err) {
		t.Fatal("constructor created the offline workspace", err)
	}
	if err := r.Start(t.Context()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := r.Close(); err != nil {
			t.Error(err)
		}
	})
	waitFor(t, func() bool { return r.Ready() && contacts.Ready() && node.Ready() })
	if _, err := os.Lstat(directory); !os.IsNotExist(err) {
		t.Fatal("starting the runtime created an unused workspace", err)
	}
	if len(r.Services().Snapshot()) != 4 {
		t.Fatal("an offline job became another supervised service")
	}
	return bundleRuntimeFixture{r, node, contacts, directory}
}

func awaitBundleJob(t *testing.T, r *Runtime, id string) BundleJobStatus {
	t.Helper()
	job := awaitBundleTerminal(t, r, id)
	if job.State != "completed" {
		t.Fatal(job.State, job.Failure("en"))
	}
	return job
}

func awaitBundleTerminal(t *testing.T, r *Runtime, id string) BundleJobStatus {
	t.Helper()
	deadline := time.Now().Add(time.Minute)
	for time.Now().Before(deadline) {
		job, err := r.BundleJob(t.Context(), id)
		if err != nil {
			t.Fatal(err)
		}
		switch job.State {
		case "completed", "failed", "canceled":
			return job
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatal("real encrypted offline job exceeded its test-owner deadline")
	return BundleJobStatus{}
}

func bundleJobFile(t *testing.T, r *Runtime, id string) string {
	t.Helper()
	var wire []byte
	for offset := int64(0); ; {
		chunk, err := r.ReadBundle(t.Context(), id, offset, MaxBundleChunkBytes)
		if err != nil || len(chunk.Data) == 0 {
			t.Fatal("could not read the completed encrypted file", err)
		}
		wire = append(wire, chunk.Data...)
		offset += int64(len(chunk.Data))
		if offset == chunk.Total {
			break
		}
		if offset > chunk.Total {
			t.Fatal("chunk exceeded its authenticated file size")
		}
	}
	path := filepath.Join(t.TempDir(), "usb.beacon")
	if err := os.WriteFile(path, wire, 0600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestRuntimeBundleJobsTransferOwnersAndReplayCachedFile(t *testing.T) {
	a, b := newBundleRuntimeFixture(t), newBundleRuntimeFixture(t)
	third, err := identity.Open(filepath.Join(t.TempDir(), "third.key"))
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	record, err := addressbook.Sign(t.Context(), third, addressbook.Record{
		PublicKey: third.NostrPublicKey().Hex(), PeerID: third.PeerID().String(),
		Addresses: []string{"/ip4/192.168.1.7/tcp/4001/p2p/" + third.PeerID().String()},
		Roles:     []string{}, IssuedAt: now.Unix(), ExpiresAt: now.Add(time.Hour).Unix(),
	}, now)
	if err != nil {
		t.Fatal(err)
	}
	qr, err := invite.EncodeQR(record, now)
	if err != nil {
		t.Fatal(err)
	}
	const privateName = "private local contact name 88402"
	if err := a.contacts.Accept(t.Context(), qr, privateName); err != nil {
		t.Fatal(err)
	}
	contacts, err := a.contacts.List(t.Context())
	if err != nil || len(contacts) != 1 {
		t.Fatal(err)
	}
	if err := a.contacts.Confirm(t.Context(), contacts[0].PublicKey, contacts[0].SafetyNumber); err != nil {
		t.Fatal(err)
	}
	const body = "a real runtime job carries this isolated message 88402"
	if _, err := a.node.Send(t.Context(), b.node.id.NostrPublicKey().Hex(), body); err != nil {
		t.Fatal(err)
	}
	const passphrase = "public runtime offline fixture passphrase" // #nosec G101 -- Public deterministic fixture, never installation key material.
	exportCtx, cancelExportRequest := context.WithCancel(t.Context())
	job, err := a.ExportBundle(exportCtx, BundleExportRequest{Messages: true, AddressBook: true, Passphrase: passphrase})
	if err != nil {
		t.Fatal(err)
	}
	cancelExportRequest() // Ending the admitting request cannot abandon root-owned work.
	job = awaitBundleJob(t, a.Runtime, job.ID)
	encoded, err := json.Marshal(job)
	if err != nil || bytes.Contains(encoded, []byte(passphrase)) || bytes.Contains(encoded, []byte(body)) || bytes.Contains(encoded, []byte(privateName)) {
		t.Fatal("job status exposed private input", err)
	}
	file := bundleJobFile(t, a.Runtime, job.ID)
	senderMessages, err := a.node.Messages(t.Context(), b.node.id.NostrPublicKey().Hex())
	if err != nil || len(senderMessages) != 1 || senderMessages[0].Status != "queued" {
		t.Fatal("writing a file invented recipient delivery", senderMessages, err)
	}
	if err := b.Services().Stop("events"); err != nil {
		t.Fatal(err)
	}
	waitFor(t, func() bool { return !b.node.Ready() })
	first, err := b.ImportBundle(t.Context(), BundleImportRequest{ArchivePath: file, Passphrase: passphrase})
	if err != nil {
		t.Fatal(err)
	}
	first = awaitBundleTerminal(t, b.Runtime, first.ID)
	if first.State != "failed" || first.Result.AlreadyImported || first.Result.Events.Processed != 0 || first.Result.Contacts.Contacts != 1 {
		t.Fatal("unavailable Events lost truthful committed contact progress", first.State, first.Result)
	}
	if err := b.Services().Start("events"); err != nil {
		t.Fatal(err)
	}
	waitFor(t, b.node.Ready)
	recovered, err := b.ImportBundle(t.Context(), BundleImportRequest{ArchivePath: file, Passphrase: passphrase})
	if err != nil {
		t.Fatal(err)
	}
	recovered = awaitBundleJob(t, b.Runtime, recovered.ID)
	if !recovered.Result.AlreadyImported || recovered.Result.Events.Processed != 1 || !recovered.Result.Events.Completed || recovered.Result.Contacts != (addressbook.OfflineMergeResult{}) {
		t.Fatal("cached file skipped unapplied message work or repeated contact changes", recovered.Result)
	}
	received, err := b.node.Messages(t.Context(), a.node.id.NostrPublicKey().Hex())
	if err != nil || len(received) != 1 || received[0].Body != body || received[0].Path != string(events.PathBundle) {
		t.Fatal("runtime job did not preserve actual recipient content/arrival", received, err)
	}
	saved, err := b.contacts.List(t.Context())
	if err != nil || len(saved) != 1 || saved[0].Name != "" || saved[0].VerifiedAt != 0 {
		t.Fatal("source-local human trust/name crossed the file boundary", saved, err)
	}
	before, err := b.node.OfflineEvents(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	replay, err := b.ImportBundle(t.Context(), BundleImportRequest{ArchivePath: file, Passphrase: passphrase})
	if err != nil {
		t.Fatal(err)
	}
	replay = awaitBundleJob(t, b.Runtime, replay.ID)
	after, err := b.node.OfflineEvents(t.Context())
	if err != nil || !replay.Result.AlreadyImported || !replay.Result.Events.AlreadyApplied || replay.Result.Events.Processed != 0 || replay.Result.Contacts != (addressbook.OfflineMergeResult{}) || !reflect.DeepEqual(before, after) {
		t.Fatal("cached archive skipped owners or changed replay state", replay.Result, err)
	}
	for _, pair := range [][2]bundleRuntimeFixture{{b, a}, {a, b}, {b, a}} {
		out, err := pair[0].ExportBundle(t.Context(), BundleExportRequest{Messages: true, Passphrase: passphrase})
		if err != nil {
			t.Fatal(err)
		}
		out = awaitBundleJob(t, pair[0].Runtime, out.ID)
		incoming, err := pair[1].ImportBundle(t.Context(), BundleImportRequest{ArchivePath: bundleJobFile(t, pair[0].Runtime, out.ID), Passphrase: passphrase})
		if err != nil {
			t.Fatal(err)
		}
		awaitBundleJob(t, pair[1].Runtime, incoming.ID)
	}
	for _, owner := range []offlineIntegrationNode{a.node, b.node} {
		offlineIntegrationPackets(t, owner, 0)
	}
	senderMessages, err = a.node.Messages(t.Context(), b.node.id.NostrPublicKey().Hex())
	if err != nil || len(senderMessages) != 1 || senderMessages[0].Status != "delivered" || senderMessages[0].FirstPath != events.PathBundle {
		t.Fatal("actual device confirmation did not retain its manual arrival", senderMessages, err)
	}
	for _, runtime := range []bundleRuntimeFixture{a, b} {
		if err := runtime.Close(); err != nil {
			t.Fatal(err)
		}
		entries, err := os.ReadDir(runtime.directory)
		if err != nil {
			t.Fatal(err)
		}
		for _, entry := range entries {
			if entry.Name() != "cache" {
				t.Fatal("stopped root retained an owned export workspace", entry.Name())
			}
		}
	}
}

// This controlled owner boundary verifies cancellation/join, not cryptography.
// The real encrypted integration above supplies the transfer acceptance proof.
type blockedBundleOwner struct {
	BundleEvents
	entered, canceled, release chan struct{}
}

func (b *blockedBundleOwner) OfflineEvents(ctx context.Context) ([][]byte, error) {
	close(b.entered)
	<-ctx.Done()
	close(b.canceled)
	<-b.release
	return nil, ctx.Err()
}

func TestRuntimeBundleJobCancellationKeepsAdmissionUntilRootJoins(t *testing.T) {
	node := newOfflineIntegrationNode(t)
	blocked := &blockedBundleOwner{entered: make(chan struct{}), canceled: make(chan struct{}), release: make(chan struct{})}
	directory := filepath.Join(filepath.Dir(node.path), "offline")
	r, err := NewRuntime(RuntimeOptions{
		Sites: func(context.Context) (SitesResources, error) { return SitesResources{}, nil },
		Bundles: &BundleOptions{Identity: node.id, Directory: directory, Events: blocked,
			SiteFolders: func() ([]string, error) { return nil, nil }},
	})
	if err != nil {
		t.Fatal(err)
	}
	request := BundleExportRequest{Messages: true, Passphrase: "public canceled runtime fixture"}
	if _, err := r.ExportBundle(t.Context(), request); !errors.Is(err, ErrBundleUnavailable) {
		t.Fatal("unstarted runtime admitted a job", err)
	}
	if err := r.Start(t.Context()); err != nil {
		t.Fatal(err)
	}
	var released bool
	t.Cleanup(func() {
		if !released {
			close(blocked.release)
		}
		if err := r.Close(); err != nil {
			t.Error(err)
		}
	})
	waitFor(t, r.Ready)
	job, err := r.ExportBundle(t.Context(), request)
	if err != nil {
		t.Fatal(err)
	}
	select {
	case <-blocked.entered:
	case <-time.After(5 * time.Second):
		t.Fatal("admitted job never reached its owner")
	}
	if _, err := r.ExportBundle(t.Context(), request); !errors.Is(err, ErrBundleBusy) {
		t.Fatal("overlapping jobs acquired a second owner", err)
	}
	if err := r.CancelBundle(t.Context(), job.ID); err != nil {
		t.Fatal(err)
	}
	select {
	case <-blocked.canceled:
	case <-time.After(5 * time.Second):
		t.Fatal("job cancellation did not reach its owner")
	}
	status, err := r.BundleJob(t.Context(), job.ID)
	if err != nil || status.State != "canceling" {
		t.Fatal("unjoined work was prematurely terminal", status.State, err)
	}
	if _, err := r.ExportBundle(t.Context(), request); !errors.Is(err, ErrBundleBusy) {
		t.Fatal("canceling work released admission before joining", err)
	}
	done := make(chan error, 1)
	go func() { done <- r.Close() }()
	select {
	case err := <-done:
		t.Fatal("root returned before its admitted job joined", err)
	default:
	}
	close(blocked.release)
	released = true
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("root did not join its released work")
	}
	if _, err := r.ExportBundle(t.Context(), request); !errors.Is(err, ErrBundleUnavailable) {
		t.Fatal("closed runtime admitted work", err)
	}
	if _, err := os.Lstat(directory); !os.IsNotExist(err) {
		t.Fatal("a canceled pre-file job left a workspace", err)
	}
}

func TestRuntimeBundleWorkspaceRefusesConfiguredSitesAndSymlinkAliasesBeforeWriting(t *testing.T) {
	for _, alias := range []bool{false, true} {
		t.Run(map[bool]string{false: "source folder", true: "directory alias"}[alias], func(t *testing.T) {
			site := t.TempDir()
			const marker = "this registered source must remain untouched"
			if err := os.WriteFile(filepath.Join(site, "index.html"), []byte(marker), 0600); err != nil {
				t.Fatal(err)
			}
			directory := filepath.Join(site, "offline")
			if alias {
				link := filepath.Join(t.TempDir(), "source-alias")
				if err := os.Symlink(site, link); err != nil {
					t.Skipf("directory symlink unavailable: %v", err)
				}
				directory = filepath.Join(link, "offline")
			}
			node := newOfflineIntegrationNode(t)
			contacts := links.NewContactsService(node.id, filepath.Join(filepath.Dir(node.path), "contacts.db"))
			var policyReads atomic.Int32
			r, err := NewRuntime(RuntimeOptions{
				Sites: func(context.Context) (SitesResources, error) {
					return SitesResources{Options: beaconr.Options{Scanner: scanner.Options{Registered: []string{site}}}}, nil
				},
				Links: contacts,
				Bundles: &BundleOptions{Identity: node.id, Directory: directory, Contacts: contacts,
					SiteFolders: func() ([]string, error) { policyReads.Add(1); return []string{site}, nil }},
			})
			if err != nil || policyReads.Load() != 0 {
				t.Fatal("constructor read filesystem policy", err)
			}
			if err := r.Start(t.Context()); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() {
				if err := r.Close(); err != nil {
					t.Error(err)
				}
			})
			waitFor(t, func() bool { return r.Ready() && contacts.Ready() && len(r.Scan().Apps) == 1 })
			if policyReads.Load() != 0 {
				t.Fatal("unused job work started with the runtime")
			}
			job, err := r.ExportBundle(t.Context(), BundleExportRequest{AddressBook: true, Passphrase: "public refused workspace fixture"})
			if err != nil {
				t.Fatal(err)
			}
			job = awaitBundleTerminal(t, r, job.ID)
			if job.State != "failed" || policyReads.Load() == 0 {
				t.Fatal("unsafe configured workspace was not refused by policy", job.State)
			}
			if err := r.Close(); err != nil {
				t.Fatal(err)
			}
			entries, err := os.ReadDir(site)
			if err != nil || len(entries) != 1 || entries[0].Name() != "index.html" {
				t.Fatal("job created a file in the registered source", entries, err)
			}
			sourceRoot, err := os.OpenRoot(site)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = sourceRoot.Close() }()
			data, err := sourceRoot.ReadFile("index.html")
			if err != nil || string(data) != marker {
				t.Fatal("job modified the registered source", err)
			}
		})
	}
}

type panickingBundleOwner struct{ BundleEvents }

func (panickingBundleOwner) OfflineEvents(context.Context) ([][]byte, error) {
	panic("private worker panic must never reach status 99453")
}

func TestRuntimeBundleWorkerPanicIsContainedAndBookOnlyWorkKeepsItsOwnOwner(t *testing.T) {
	node := newOfflineIntegrationNode(t)
	contacts := links.NewContactsService(node.id, filepath.Join(filepath.Dir(node.path), "contacts.db"))
	r, err := NewRuntime(RuntimeOptions{
		Sites: func(context.Context) (SitesResources, error) { return SitesResources{}, nil }, Links: contacts,
		Bundles: &BundleOptions{Identity: node.id, Directory: filepath.Join(filepath.Dir(node.path), "offline"),
			Events: panickingBundleOwner{}, Contacts: contacts, SiteFolders: func() ([]string, error) { return nil, nil }},
	})
	if err != nil {
		t.Fatal(err)
	}
	rootContext, cancelRoot := context.WithCancel(t.Context())
	defer cancelRoot()
	if err := r.Start(rootContext); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := r.Close(); err != nil {
			t.Error(err)
		}
	})
	waitFor(t, func() bool { return r.Ready() && contacts.Ready() })
	const passphrase = "public worker containment fixture"
	job, err := r.ExportBundle(t.Context(), BundleExportRequest{Messages: true, Passphrase: passphrase})
	if err != nil {
		t.Fatal(err)
	}
	job = awaitBundleTerminal(t, r, job.ID)
	if job.State != "failed" || strings.Contains(job.Failure("en"), "99453") || job.Failure("en") == job.Failure("bn") {
		t.Fatal("worker panic leaked data or lost selected error copy", job.State)
	}
	for name, status := range r.Services().Snapshot() {
		if status.Failures != 0 || status.State != "running" {
			t.Fatal("job panic failed a service", name, status)
		}
	}
	bookOnly, err := r.ExportBundle(t.Context(), BundleExportRequest{AddressBook: true, Passphrase: passphrase})
	if err != nil {
		t.Fatal(err)
	}
	bookOnly = awaitBundleJob(t, r, bookOnly.ID)
	if _, err := r.ReadBundle(t.Context(), bookOnly.ID, -1, 1); err == nil {
		t.Fatal("negative file offset accepted")
	}
	if _, err := r.ReadBundle(t.Context(), bookOnly.ID, 0, MaxBundleChunkBytes+1); err == nil {
		t.Fatal("oversized file chunk accepted")
	}
	if _, err := r.ReadBundle(t.Context(), job.ID, 0, 1); !errors.Is(err, ErrBundleNotFound) {
		t.Fatal("replaced job retained private result access", err)
	}
	chunk, err := r.ReadBundle(t.Context(), bookOnly.ID, 0, MaxBundleChunkBytes)
	if err != nil || !bytes.HasPrefix(chunk.Data, []byte("age-encryption.org/v1\n")) || int64(len(chunk.Data)) != bookOnly.Result.Bytes {
		t.Fatal("book-only export depended on the unavailable Events owner", err)
	}
	assertBundleWorkspaceAliasRefused(t, r, bookOnly)
	cancelRoot()
	select {
	case <-r.done:
	case <-time.After(5 * time.Second):
		t.Fatal("parent cancellation did not finish the root")
	}
	entries, err := os.ReadDir(r.bundles.options.Directory)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Fatal("completed export survived the root lifetime", entries)
	}
}

func assertBundleWorkspaceAliasRefused(t *testing.T, r *Runtime, job BundleJobStatus) {
	t.Helper()
	// A completed job ID must not become authority to read another directory
	// after replacement of the workspace's pathname with an outside symlink.
	outside := t.TempDir()
	foreignRoot, err := os.OpenRoot(outside)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = foreignRoot.Close() }()
	if err := foreignRoot.WriteFile("transfer.age", bytes.Repeat([]byte("x"), int(job.Result.Bytes)), 0600); err != nil {
		t.Fatal(err)
	}
	work := r.bundles.workspace.Directory
	parentRoot, err := os.OpenRoot(filepath.Dir(work))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = parentRoot.Close() }()
	name := filepath.Base(work)
	parked := name + "-parked"
	if err := parentRoot.Rename(name, parked); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, work); err != nil {
		if restoreErr := parentRoot.Rename(parked, name); restoreErr != nil {
			t.Fatal(restoreErr)
		}
		t.Skipf("workspace symlink unavailable: %v", err)
	}
	defer func() {
		if err := parentRoot.Remove(name); err != nil {
			t.Error(err)
		}
		if err := parentRoot.Rename(parked, name); err != nil {
			t.Error(err)
		}
	}()
	if _, err := r.ReadBundle(t.Context(), job.ID, 0, MaxBundleChunkBytes); err == nil {
		t.Fatal("completed job pathname escaped its opened private workspace")
	}
}
