package shelf

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/tanzir71/beacon/internal/identity"
)

func TestInstallerShelfSmoke(t *testing.T) {
	id, err := identity.Open(filepath.Join(t.TempDir(), "identity.key"))
	if err != nil {
		t.Fatal(err)
	}
	source := t.TempDir()
	files := map[string][]byte{"beacon_0.1.0_windows_amd64_setup.exe": bytes.Repeat([]byte("inert installer fixture\x00"), 15000), "beacon_0.1.0_linux_arm64.tar.gz": []byte("inert Linux archive fixture"), "beacon_0.1.0_darwin_arm64.tar.gz": []byte("inert macOS archive fixture")}
	var checksums string
	for name, data := range files {
		if err := os.WriteFile(filepath.Join(source, name), data, 0600); err != nil {
			t.Fatal(err)
		}
		checksums += fmt.Sprintf("%s  %s\n", hash(data), name)
	}
	if err := os.WriteFile(filepath.Join(source, "checksums.txt"), []byte(checksums), 0600); err != nil {
		t.Fatal(err)
	}
	var archive bytes.Buffer
	proof, err := Pack(t.Context(), source, "checksums.txt", "0.1.0", id, &archive)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "installers.beacon-shelf")
	if err := os.WriteFile(path, archive.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	directory := filepath.Join(t.TempDir(), "shelf")
	open := func() *Manager {
		t.Helper()
		manager := New(directory, id, func() error { return nil })
		manager.Start(t.Context())
		t.Cleanup(func() { _ = manager.Close() })
		deadline := time.Now().Add(3 * time.Second)
		for !manager.Ready() {
			if time.Now().After(deadline) {
				t.Fatal("shelf did not warm")
			}
			time.Sleep(time.Millisecond)
		}
		return manager
	}
	manager := open()
	if len(manager.Snapshot().Files) != 0 {
		t.Fatal("default shelf is not empty")
	}
	wrong, err := identity.Open(filepath.Join(t.TempDir(), "wrong.key"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := manager.Import(t.Context(), path, wrong.NostrPublicKey().Hex()); err == nil {
		t.Fatal("unexpected signer accepted")
	}
	if _, err := manager.Import(t.Context(), path, id.NostrPublicKey().Hex()); err != nil {
		t.Fatal(err)
	}
	if len(manager.Snapshot().Files) != 3 {
		t.Fatal("platforms omitted", manager.Snapshot())
	}
	if err := manager.Close(); err != nil {
		t.Fatal(err)
	}
	manager = open()
	for name, data := range files {
		response := httptest.NewRecorder()
		request := httptest.NewRequest(http.MethodGet, "http://localhost/_beacon/phone/installers/"+proof.ID+"/"+name, nil)
		manager.ServeHTTP(response, request)
		if response.Code != 200 || !bytes.Equal(response.Body.Bytes(), data) || response.Header().Get("X-Beacon-SHA256") != hash(data) {
			t.Fatal("offline installer bytes", name, response.Code)
		}
	}
	name := "beacon_0.1.0_windows_amd64_setup.exe"
	response := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "http://localhost/_beacon/phone/installers/"+proof.ID+"/"+name, nil)
	request.Header.Set("Range", "bytes=262140-262160")
	manager.ServeHTTP(response, request)
	if response.Code != 206 || !bytes.Equal(response.Body.Bytes(), files[name][262140:262161]) {
		t.Fatal("verified range crossed chunks incorrectly", response.Code)
	}
	// Mutating an archive's signed bytes cannot replace the selected good shelf.
	damaged := bytes.Clone(archive.Bytes())
	needle := files["beacon_0.1.0_linux_arm64.tar.gz"]
	offset := bytes.Index(damaged, needle)
	if offset < 0 {
		t.Fatal("missing fixture bytes")
	}
	damaged[offset] ^= 1
	if err := os.WriteFile(path, damaged, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := manager.Import(context.Background(), path, id.NostrPublicKey().Hex()); err == nil {
		t.Fatal("tampered archive accepted")
	}
	if manager.Snapshot().ID != proof.ID {
		t.Fatal("failed import destroyed selected shelf")
	}
}
