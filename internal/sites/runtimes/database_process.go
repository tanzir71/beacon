package runtimes

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"sync"
	"time"

	"github.com/tanzir71/beacon/internal/i18n"
)

const databaseStartTimeout = 20 * time.Second

type childDatabase struct {
	mu         sync.Mutex
	command    *exec.Cmd
	done       chan error
	connection string
	closed     bool
}

func startDatabaseRuntime(ctx context.Context, pack Pack, executable, dataDirectory string, output io.Writer) (DatabaseRuntime, error) {
	if pack.Name != "mariadb" && pack.Name != "postgres" {
		return nil, i18n.Errorf("runtime.errorUnsupportedDatabaseAddOn", pack.Name)
	}
	if err := initializeDatabase(ctx, pack.Name, executable, dataDirectory, output); err != nil {
		return nil, err
	}
	port, err := availableDatabasePort(ctx)
	if err != nil {
		return nil, i18n.Errorf("runtime.errorReservePort", pack.Name, err)
	}
	arguments := databaseArguments(pack.Name, executable, dataDirectory, port)
	command := exec.CommandContext(ctx, executable, arguments...) // #nosec G204 -- executable is from a verified pinned pack.
	command.Stdout = output
	command.Stderr = output
	configureRuntimeCommand(command)
	if err := command.Start(); err != nil {
		return nil, i18n.Errorf("runtime.errorStart", addonTitle(pack.Name), err)
	}
	process := &childDatabase{command: command, done: make(chan error, 1)}
	if pack.Name == "mariadb" {
		process.connection = fmt.Sprintf("mysql://root@127.0.0.1:%d/", port)
	} else {
		process.connection = fmt.Sprintf("postgresql://postgres@127.0.0.1:%d/postgres", port)
	}
	go func() {
		process.done <- command.Wait()
		close(process.done)
	}()
	if err := waitForDatabase(ctx, process, port, databaseStartTimeout); err != nil {
		_ = process.Close()
		return nil, i18n.Errorf("runtime.errorStart", addonTitle(pack.Name), err)
	}
	return process, nil
}

func initializeDatabase(ctx context.Context, name, executable, dataDirectory string, output io.Writer) error {
	marker := filepath.Join(dataDirectory, ".beacon-initialized")
	if _, err := os.Stat(marker); err == nil {
		return nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return i18n.Errorf("runtime.errorInspectData", addonTitle(name), err)
	}
	var initializer string
	var arguments []string
	switch name {
	case "mariadb":
		initializer = filepath.Join(filepath.Dir(executable), "mariadb-install-db.exe")
		arguments = []string{"--datadir=" + dataDirectory, "--password="}
	case "postgres":
		initializer = filepath.Join(filepath.Dir(executable), "initdb.exe")
		arguments = []string{"-D", dataDirectory, "-U", "postgres", "--auth=trust", "--encoding=UTF8", "--no-locale"}
	default:
		return i18n.Errorf("runtime.errorUnsupportedDatabaseAddOn", name)
	}
	if _, err := os.Stat(initializer); err != nil {
		return i18n.Errorf("runtime.errorFindInitializer", addonTitle(name), err)
	}
	command := exec.CommandContext(ctx, initializer, arguments...) // #nosec G204 -- initializer is adjacent to a verified pinned executable.
	command.Stdout = output
	command.Stderr = output
	configureRuntimeCommand(command)
	if err := command.Run(); err != nil {
		return i18n.Errorf("runtime.errorInitializeData", addonTitle(name), err)
	}
	if err := os.WriteFile(marker, []byte("managed by Beacon\n"), 0o600); err != nil {
		return i18n.Errorf("runtime.errorRecordInitialization", addonTitle(name), err)
	}
	return nil
}

func databaseArguments(name, executable, dataDirectory string, port int) []string {
	switch name {
	case "mariadb":
		baseDirectory := filepath.Dir(filepath.Dir(executable))
		return []string{
			"--basedir=" + baseDirectory,
			"--datadir=" + dataDirectory,
			"--bind-address=127.0.0.1",
			"--port=" + strconv.Itoa(port),
			"--skip-name-resolve",
			"--console",
		}
	case "postgres":
		return []string{"-D", dataDirectory, "-h", "127.0.0.1", "-p", strconv.Itoa(port)}
	default:
		return nil
	}
}

func availableDatabasePort(ctx context.Context) (int, error) {
	listener, err := (&net.ListenConfig{}).Listen(ctx, "tcp", "127.0.0.1:0")
	if err != nil {
		return 0, err
	}
	port := listener.Addr().(*net.TCPAddr).Port
	if err := listener.Close(); err != nil {
		return 0, err
	}
	return port, nil
}

func waitForDatabase(ctx context.Context, process *childDatabase, port int, timeout time.Duration) error {
	deadline := time.NewTimer(timeout)
	defer deadline.Stop()
	ticker := time.NewTicker(50 * time.Millisecond)
	defer ticker.Stop()
	address := net.JoinHostPort("127.0.0.1", strconv.Itoa(port))
	for {
		connection, err := (&net.Dialer{Timeout: 150 * time.Millisecond}).DialContext(ctx, "tcp", address)
		if err == nil {
			_ = connection.Close()
			return nil
		}
		select {
		case processErr := <-process.done:
			return i18n.Errorf("runtime.errorProcessExitedBeforeAcceptingConnections", processErr)
		case <-ctx.Done():
			return ctx.Err()
		case <-deadline.C:
			return i18n.Errorf("runtime.errorDidNotListenOnWithin", address, timeout)
		case <-ticker.C:
		}
	}
}

func (process *childDatabase) Running() bool {
	process.mu.Lock()
	defer process.mu.Unlock()
	if process.closed {
		return false
	}
	select {
	case exitErr := <-process.done:
		_ = exitErr // Running reports liveness, not the child's exit status.
		return false
	default:
		return true
	}
}

func (process *childDatabase) Connection() string { return process.connection }

func (process *childDatabase) Close() error {
	process.mu.Lock()
	if process.closed {
		process.mu.Unlock()
		return nil
	}
	process.closed = true
	command := process.command
	process.mu.Unlock()
	select {
	case exitErr := <-process.done:
		_ = exitErr // A child that already exited needs no shutdown action.
		return nil
	default:
	}
	if command.Process != nil {
		if err := command.Process.Kill(); err != nil && !errors.Is(err, os.ErrProcessDone) {
			return i18n.Errorf("runtime.errorStopDatabaseProcess", err)
		}
	}
	select {
	case exitErr := <-process.done:
		_ = exitErr // Killing the child intentionally produces a nonzero exit status.
		return nil
	case <-time.After(5 * time.Second):
		return i18n.Errorf("runtime.errorDatabaseProcessDidNotExitWithin5s")
	}
}
