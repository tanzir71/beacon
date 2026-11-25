package supervisor

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"sync"

	"github.com/tanzir71/beacon/internal/i18n"
)

const (
	firstAppPort = 7400
	lastAppPort  = 7999
)

type portRegistry struct {
	path     string
	assigned map[string]int
	first    int
	last     int
}

var processPortReservations = struct {
	sync.Mutex
	owners map[int]*portRegistry
}{owners: make(map[int]*portRegistry)}

func newPortRegistry(path string, first, last int) (*portRegistry, error) {
	if first == 0 {
		first = firstAppPort
	}
	if last == 0 {
		last = lastAppPort
	}
	registry := &portRegistry{path: path, assigned: make(map[string]int), first: first, last: last}
	if path == "" {
		return registry, nil
	}
	// #nosec G304 -- path is derived from Beacon's configured state directory.
	content, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return registry, nil
	}
	if err != nil {
		return nil, i18n.Errorf("service.errorReadAppPorts", err)
	}
	if err := json.Unmarshal(content, &registry.assigned); err != nil {
		return nil, i18n.Errorf("service.errorParseAppPorts", err)
	}
	for slug, port := range registry.assigned {
		if port < registry.first || port > registry.last {
			delete(registry.assigned, slug)
		}
	}
	return registry, nil
}

func (registry *portRegistry) assign(slug string) (int, error) {
	processPortReservations.Lock()
	defer processPortReservations.Unlock()
	if persisted := registry.assigned[slug]; persisted != 0 && registry.canClaim(persisted) {
		processPortReservations.owners[persisted] = registry
		return persisted, nil
	}
	used := make(map[int]struct{}, len(registry.assigned))
	for assignedSlug, port := range registry.assigned {
		if assignedSlug != slug {
			used[port] = struct{}{}
		}
	}
	for port := registry.first; port <= registry.last; port++ {
		if _, found := used[port]; found || !registry.canClaim(port) {
			continue
		}
		registry.assigned[slug] = port
		processPortReservations.owners[port] = registry
		if err := registry.save(); err != nil {
			delete(processPortReservations.owners, port)
			return 0, err
		}
		return port, nil
	}
	return 0, i18n.Errorf("service.errorNoAppPortIsAvailableFromThrough", registry.first, registry.last)
}

func (registry *portRegistry) canClaim(port int) bool {
	owner := processPortReservations.owners[port]
	return (owner == nil || owner == registry) && portAvailable(port)
}

func (registry *portRegistry) release() {
	processPortReservations.Lock()
	defer processPortReservations.Unlock()
	for port, owner := range processPortReservations.owners {
		if owner == registry {
			delete(processPortReservations.owners, port)
		}
	}
}

func (registry *portRegistry) save() error {
	if registry.path == "" {
		return nil
	}
	content, err := json.MarshalIndent(registry.assigned, "", "  ")
	if err != nil {
		return i18n.Errorf("service.errorEncodeAppPorts", err)
	}
	content = append(content, '\n')
	directory := filepath.Dir(registry.path)
	if err := os.MkdirAll(directory, 0o700); err != nil {
		return i18n.Errorf("service.errorCreateAppPortStateDirectory", err)
	}
	temporary, err := os.CreateTemp(directory, "ports-*.tmp")
	if err != nil {
		return i18n.Errorf("service.errorCreateTemporaryAppPorts", err)
	}
	temporaryPath := temporary.Name()
	defer func() {
		_ = os.Remove(temporaryPath)
	}()
	if err := temporary.Chmod(0o600); err != nil {
		_ = temporary.Close()
		return i18n.Errorf("service.errorProtectTemporaryAppPorts", err)
	}
	if _, err := temporary.Write(content); err != nil {
		_ = temporary.Close()
		return i18n.Errorf("service.errorWriteTemporaryAppPorts", err)
	}
	if err := temporary.Sync(); err != nil {
		_ = temporary.Close()
		return i18n.Errorf("service.errorSyncTemporaryAppPorts", err)
	}
	if err := temporary.Close(); err != nil {
		return i18n.Errorf("service.errorCloseTemporaryAppPorts", err)
	}
	backup := registry.path + ".bak"
	_ = os.Remove(backup)
	if err := os.Rename(registry.path, backup); err != nil && !errors.Is(err, os.ErrNotExist) {
		return i18n.Errorf("service.errorBackUpAppPorts", err)
	}
	if err := os.Rename(temporaryPath, registry.path); err != nil {
		_ = os.Rename(backup, registry.path)
		return i18n.Errorf("service.errorReplaceAppPorts", err)
	}
	_ = os.Remove(backup)
	return nil
}

func portAvailable(port int) bool {
	var listenConfig net.ListenConfig
	listener, err := listenConfig.Listen(
		context.Background(),
		"tcp",
		net.JoinHostPort("127.0.0.1", strconv.Itoa(port)),
	)
	if err != nil {
		return false
	}
	return listener.Close() == nil
}
