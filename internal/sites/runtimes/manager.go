package runtimes

import (
	"context"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/tanzir71/beacon/internal/i18n"
	phpfastcgi "github.com/tanzir71/beacon/internal/sites/php"
)

// PHPRuntime is the app-facing portion of a supervised php-cgi pool.
type PHPRuntime interface {
	Handler(documentRoot, slug string) http.Handler
	Close() error
}

// DatabaseRuntime is one supervised local database process.
type DatabaseRuntime interface {
	Running() bool
	Connection() string
	Close() error
}

// AddonStatus is the current dashboard-safe state of one optional pack.
type AddonStatus struct {
	Name           string
	Title          string
	Version        string
	Description    string
	DescriptionKey string `json:"-"`
	Diagnostic     error  `json:"-"`
	Available      bool
	Installed      bool
	Running        bool
	Busy           bool
	Progress       int
	Connection     string
	Message        string
}

// ManagerOptions configures optional runtimes below Beacon's state directory.
type ManagerOptions struct {
	Context         context.Context
	StateDirectory  string
	Packs           []Pack
	Client          HTTPClient
	Source          SourceResolver
	Output          io.Writer
	OnChange        func()
	PHPStarter      func(context.Context, string, string, io.Writer) (PHPRuntime, error)
	DatabaseStarter func(context.Context, Pack, string, string, io.Writer) (DatabaseRuntime, error)
}

// Manager installs optional packs and owns their supervised processes.
type Manager struct {
	mu              sync.Mutex
	changes         sync.WaitGroup
	ctx             context.Context
	cancel          context.CancelFunc
	stateDirectory  string
	runtimeRoot     string
	packs           map[string]Pack
	order           []string
	client          HTTPClient
	source          SourceResolver
	output          io.Writer
	onChange        func()
	phpStarter      func(context.Context, string, string, io.Writer) (PHPRuntime, error)
	databaseStarter func(context.Context, Pack, string, string, io.Writer) (DatabaseRuntime, error)
	php             PHPRuntime
	databases       map[string]DatabaseRuntime
	busy            map[string]bool
	progress        map[string]int
	diagnostics     map[string]error
	closed          bool
}

// NewManager discovers already installed packs and starts an installed PHP pack.
func NewManager(options ManagerOptions) (*Manager, error) {
	if options.StateDirectory == "" {
		return nil, i18n.Errorf("runtime.errorCreateAddOnManagerStateDirectoryIsRequired")
	}
	root, err := filepath.Abs(options.StateDirectory)
	if err != nil {
		return nil, i18n.Errorf("runtime.errorCreateAddOnManagerResolveStateDirectory", err)
	}
	parent := options.Context
	if parent == nil {
		parent = context.Background()
	}
	ctx, cancel := context.WithCancel(parent)
	packs := options.Packs
	if packs == nil {
		packs = CurrentAddonPacks()
	}
	manager := &Manager{
		ctx: ctx, cancel: cancel, stateDirectory: root, runtimeRoot: filepath.Join(root, "runtimes"),
		packs: make(map[string]Pack, len(packs)), client: options.Client, output: options.Output,
		source:   options.Source,
		onChange: options.OnChange, phpStarter: options.PHPStarter, databaseStarter: options.DatabaseStarter,
		databases: make(map[string]DatabaseRuntime), busy: make(map[string]bool),
		progress: make(map[string]int), diagnostics: make(map[string]error),
	}
	if manager.output == nil {
		manager.output = io.Discard
	}
	if manager.phpStarter == nil {
		manager.phpStarter = startPHPRuntime
	}
	if manager.databaseStarter == nil {
		manager.databaseStarter = startDatabaseRuntime
	}
	for _, pack := range packs {
		if err := validatePackMetadata(pack); err != nil {
			cancel()
			return nil, i18n.Errorf("runtime.errorCreateAddOnManager", err)
		}
		if _, found := manager.packs[pack.Name]; found {
			cancel()
			return nil, i18n.Errorf("runtime.errorCreateAddOnManagerDuplicatePack", pack.Name)
		}
		manager.packs[pack.Name] = pack
		manager.order = append(manager.order, pack.Name)
	}
	if pack, found := manager.packs["php"]; found {
		_, installed, inspectErr := InstalledExecutable(manager.runtimeRoot, pack)
		switch {
		case inspectErr != nil:
			manager.diagnostics[pack.Name] = inspectErr
		case installed:
			if startErr := manager.start(pack); startErr != nil {
				manager.diagnostics[pack.Name] = i18n.Errorf("runtime.errorCouldNotStartPHP", startErr)
			}
		}
	}
	return manager, nil
}

// Statuses returns stable manifest order for the Add-ons dashboard.
func (manager *Manager) Statuses() []AddonStatus {
	manager.mu.Lock()
	defer manager.mu.Unlock()
	statuses := make([]AddonStatus, 0, len(manager.order))
	for _, name := range manager.order {
		pack := manager.packs[name]
		_, installed, err := InstalledExecutable(manager.runtimeRoot, pack)
		status := AddonStatus{
			Name: name, Title: addonTitle(name), Version: pack.Version, Description: i18n.Text("en", addonDescriptionKey(name)), DescriptionKey: addonDescriptionKey(name),
			Available: true, Installed: installed, Busy: manager.busy[name], Progress: manager.progress[name],
			Diagnostic: manager.diagnostics[name],
		}
		if err != nil {
			status.Diagnostic = err
		}
		status.Message = i18n.ErrorText("en", status.Diagnostic)
		if name == "php" {
			status.Running = manager.php != nil
		} else if process := manager.databases[name]; process != nil {
			status.Running = process.Running()
			if status.Running {
				status.Connection = process.Connection()
			}
		}
		statuses = append(statuses, status)
	}
	return statuses
}

// Change performs one explicit install, remove, start, or stop action and waits
// for it to finish.
func (manager *Manager) Change(ctx context.Context, name, action string) error {
	pack, err := manager.beginChange(name, action)
	if err != nil {
		return err
	}
	return manager.runChange(ctx, name, action, pack)
}

// ChangeAsync queues one explicit add-on action against the manager lifetime.
// The caller can poll Statuses for progress and the terminal result.
func (manager *Manager) ChangeAsync(_ context.Context, name, action string) error {
	pack, err := manager.beginChange(name, action)
	if err != nil {
		return err
	}
	go func() {
		_ = manager.runChange(manager.ctx, name, action, pack)
	}()
	return nil
}

func (manager *Manager) beginChange(name, action string) (Pack, error) {
	switch action {
	case "install", "remove", "start", "stop":
	default:
		return Pack{}, i18n.Errorf("runtime.errorUnknownAddOnAction", action)
	}
	manager.mu.Lock()
	pack, found := manager.packs[name]
	if !found {
		manager.mu.Unlock()
		return Pack{}, i18n.Errorf("runtime.errorUnknownAddOn", name)
	}
	if manager.closed {
		manager.mu.Unlock()
		return Pack{}, i18n.Errorf("runtime.errorAddOnManagerIsClosed")
	}
	if manager.busy[name] {
		manager.mu.Unlock()
		return Pack{}, i18n.Errorf("runtime.errorAddOnIsAlreadyChanging", name)
	}
	manager.busy[name] = true
	manager.progress[name] = 0
	manager.diagnostics[name] = nil
	manager.changes.Add(1)
	manager.mu.Unlock()
	return pack, nil
}

func (manager *Manager) runChange(ctx context.Context, name, action string, pack Pack) (changeErr error) {
	defer func() {
		manager.mu.Lock()
		manager.busy[name] = false
		if changeErr != nil {
			manager.diagnostics[name] = changeErr
		}
		manager.mu.Unlock()
		manager.notify()
		manager.changes.Done()
	}()

	switch action {
	case "install":
		_, installed, err := InstalledExecutable(manager.runtimeRoot, pack)
		if err != nil {
			return err
		}
		if installed {
			manager.mu.Lock()
			manager.progress[name] = 100
			manager.mu.Unlock()
			if name == "php" {
				return manager.start(pack)
			}
			return nil
		}
		installer := Installer{Root: manager.runtimeRoot, Client: manager.client, Source: manager.source, Progress: func(progress Progress) {
			percent := 0
			if progress.Total > 0 {
				percent = int(min(int64(99), progress.Downloaded*100/progress.Total))
			}
			manager.mu.Lock()
			manager.progress[name] = percent
			manager.mu.Unlock()
		}}
		if _, err := installer.Install(ctx, pack); err != nil {
			return err
		}
		manager.mu.Lock()
		manager.progress[name] = 100
		manager.mu.Unlock()
		if name == "php" {
			return manager.start(pack)
		}
		return nil
	case "remove":
		if err := manager.stop(name); err != nil {
			return err
		}
		if err := (Installer{Root: manager.runtimeRoot}).Remove(pack); err != nil {
			return err
		}
		if name == "php" {
			return manager.removeManagedState("php")
		}
		return manager.removeDatabaseData(name)
	case "start":
		return manager.start(pack)
	case "stop":
		return manager.stop(name)
	}
	return nil
}

// PHPHandler returns nil when PHP is not installed or is not running.
func (manager *Manager) PHPHandler(documentRoot, slug string) (http.Handler, error) {
	manager.mu.Lock()
	defer manager.mu.Unlock()
	if manager.php == nil {
		return nil, nil
	}
	return manager.php.Handler(documentRoot, slug), nil
}

func (manager *Manager) start(pack Pack) error {
	executable, installed, err := InstalledExecutable(manager.runtimeRoot, pack)
	if err != nil {
		return err
	}
	if !installed {
		return i18n.Errorf("runtime.errorInstallBeforeStartingIt", addonTitle(pack.Name))
	}
	manager.mu.Lock()
	if pack.Name == "php" && manager.php != nil {
		manager.mu.Unlock()
		return nil
	}
	if process := manager.databases[pack.Name]; process != nil && process.Running() {
		manager.mu.Unlock()
		return nil
	}
	manager.mu.Unlock()
	if pack.Name == "php" {
		iniPath := filepath.Join(manager.stateDirectory, "php", "php.ini")
		if err := phpfastcgi.WriteINI(iniPath, time.Now().Location().String()); err != nil {
			return err
		}
		pool, err := manager.phpStarter(manager.ctx, executable, iniPath, manager.output)
		if err != nil {
			return err
		}
		manager.mu.Lock()
		manager.php = pool
		manager.mu.Unlock()
		return nil
	}
	dataDirectory, err := DatabaseDataDirectory(manager.stateDirectory, pack.Name)
	if err != nil {
		return err
	}
	process, err := manager.databaseStarter(manager.ctx, pack, executable, dataDirectory, manager.output)
	if err != nil {
		return err
	}
	manager.mu.Lock()
	manager.databases[pack.Name] = process
	manager.mu.Unlock()
	return nil
}

func (manager *Manager) stop(name string) error {
	manager.mu.Lock()
	if name == "php" {
		pool := manager.php
		manager.php = nil
		manager.mu.Unlock()
		if pool != nil {
			return pool.Close()
		}
		return nil
	}
	process := manager.databases[name]
	delete(manager.databases, name)
	manager.mu.Unlock()
	if process != nil {
		return process.Close()
	}
	return nil
}

func (manager *Manager) removeDatabaseData(name string) error {
	if name != "mariadb" && name != "postgres" {
		return i18n.Errorf("runtime.errorRefuseToRemoveDataForUnknownDatabaseEngine", name)
	}
	dataRoot := filepath.Join(manager.stateDirectory, "databases")
	target := filepath.Join(dataRoot, name)
	relative, err := filepath.Rel(dataRoot, target)
	if err != nil || relative == "." || filepath.IsAbs(relative) || relative == ".." {
		return i18n.Errorf("runtime.errorRefuseToRemoveDatabaseDataOutsideTheStateDirectory")
	}
	if err := os.RemoveAll(target); err != nil {
		return i18n.Errorf("runtime.errorRemoveData", name, err)
	}
	return nil
}

func (manager *Manager) removeManagedState(name string) error {
	if name != "php" {
		return i18n.Errorf("runtime.errorRefuseToRemoveManagedStateForUnknownAddOn", name)
	}
	target := filepath.Join(manager.stateDirectory, name)
	relative, err := filepath.Rel(manager.stateDirectory, target)
	if err != nil || relative != name {
		return i18n.Errorf("runtime.errorRefuseToRemoveAddOnStateOutsideTheStateDirectory")
	}
	if err := os.RemoveAll(target); err != nil {
		return i18n.Errorf("runtime.errorRemoveState", name, err)
	}
	return nil
}

func (manager *Manager) notify() {
	if manager.onChange != nil {
		manager.onChange()
	}
}

// Close stops all optional child processes.
func (manager *Manager) Close() error {
	manager.mu.Lock()
	if manager.closed {
		manager.mu.Unlock()
		return nil
	}
	manager.closed = true
	manager.cancel()
	manager.mu.Unlock()
	manager.changes.Wait()

	manager.mu.Lock()
	phpPool := manager.php
	manager.php = nil
	processes := make([]DatabaseRuntime, 0, len(manager.databases))
	for _, process := range manager.databases {
		processes = append(processes, process)
	}
	manager.databases = make(map[string]DatabaseRuntime)
	manager.mu.Unlock()
	var closeErrors []error
	if phpPool != nil {
		closeErrors = append(closeErrors, phpPool.Close())
	}
	for _, process := range processes {
		closeErrors = append(closeErrors, process.Close())
	}
	return i18n.Join(closeErrors...)
}

func startPHPRuntime(ctx context.Context, executable, iniPath string, output io.Writer) (PHPRuntime, error) {
	return phpfastcgi.StartPool(ctx, phpfastcgi.PoolOptions{Executable: executable, INIPath: iniPath, Output: output})
}

func addonTitle(name string) string {
	switch name {
	case "php":
		return "PHP"
	case "mariadb":
		return "MariaDB"
	case "postgres":
		return "PostgreSQL"
	default:
		return name
	}
}

func addonDescriptionKey(name string) string {
	switch name {
	case "php":
		return "runtime.descriptionPHP"
	case "mariadb":
		return "runtime.descriptionMariaDB"
	case "postgres":
		return "runtime.descriptionPostgres"
	default:
		return "runtime.descriptionOther"
	}
}
