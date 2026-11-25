package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"time"

	"github.com/tanzir71/beacon/internal/i18n"
	"github.com/tanzir71/beacon/internal/platform/httptransport"
	"github.com/tanzir71/beacon/internal/platform/state"
	"github.com/tanzir71/beacon/internal/platform/tlsca"
	"github.com/tanzir71/beacon/internal/ui/dashboard"
)

type localHTTPSOptions struct {
	Bind           string
	PreferredPort  int
	StateDirectory string
	Hostname       string
	Addresses      func() []netip.Addr
	Handler        func() http.Handler
	PersistPort    func(int) error
	TrustStore     tlsca.TrustStore
}

type localHTTPSController struct {
	mu             sync.RWMutex
	options        localHTTPSOptions
	authority      *tlsca.Authority
	runtime        *httptransport.HTTPSRuntime
	listener       net.Listener
	port           int
	trustInstalled bool
	warning        error
}

func newLocalHTTPSController(options localHTTPSOptions) *localHTTPSController {
	return &localHTTPSController{options: options}
}

func (controller *localHTTPSController) Status() dashboard.LocalHTTPSStatus {
	controller.mu.RLock()
	defer controller.mu.RUnlock()
	enabled := controller.runtime != nil && controller.runtime.Healthy()
	warning := controller.warning
	if warning != nil {
		key := "platform.errorHTTPSOff"
		if enabled {
			key = "platform.errorHTTPSAttention"
		}
		warning = i18n.Errorf(key, warning)
	}
	if controller.runtime != nil && !enabled {
		if failure := controller.runtime.LastError(); failure != nil {
			warning = i18n.Errorf("platform.errorHTTPSListenerStopped", failure)
		}
	}
	rootAvailable := false
	trustInstalled := controller.trustInstalled
	if controller.options.StateDirectory != "" {
		_, rootErr := os.Stat(controller.rootPath())
		rootAvailable = rootErr == nil
		if controller.options.TrustStore == nil {
			// Memory of an earlier action cannot verify a missing or unreadable
			// root. An installation that has never enabled HTTPS stays quiet.
			trustInstalled = false
			if rootAvailable || controller.trustInstalled || !errors.Is(rootErr, os.ErrNotExist) {
				if installed, trustErr := tlsca.IsTrusted(controller.rootPath()); trustErr == nil {
					trustInstalled = installed
				} else if warning == nil {
					warning = i18n.Errorf("platform.errorReadLocalTrustStatus", trustErr)
				}
			}
		}
	}
	return dashboard.LocalHTTPSStatus{
		Enabled:        enabled,
		Port:           controller.port,
		TrustInstalled: trustInstalled,
		RootAvailable:  rootAvailable,
		Warning:        i18n.ErrorText("en", warning),
		Diagnostic:     warning,
	}
}

func (controller *localHTTPSController) SetEnabled(ctx context.Context, enabled bool) error {
	controller.mu.Lock()
	defer controller.mu.Unlock()
	if enabled {
		return controller.enableLocked(ctx)
	}
	return controller.disableLocked()
}

func (controller *localHTTPSController) enableLocked(ctx context.Context) error {
	if controller.runtime != nil && controller.runtime.Healthy() {
		return nil
	}
	if controller.options.StateDirectory == "" {
		return controller.failLocked(i18n.Errorf("cli.aStatePathIsRequiredToStoreLocalHTTPS"))
	}
	if controller.options.Handler == nil || controller.options.Handler() == nil {
		return controller.failLocked(i18n.Errorf("cli.theBeaconHandlerIsNotReady"))
	}
	port := controller.options.PreferredPort
	if port == 0 {
		port = 443
	}
	if port < 1 || port > 65_535 {
		return controller.failLocked(i18n.Errorf("cli.httpsPortIsInvalid", port))
	}
	listener, err := (&net.ListenConfig{}).Listen(
		ctx,
		"tcp",
		net.JoinHostPort(controller.options.Bind, strconv.Itoa(port)),
	)
	if err != nil {
		return controller.failLocked(i18n.Errorf("cli.openHTTPSPort", port, err))
	}
	addresses := []netip.Addr{}
	if controller.options.Addresses != nil {
		addresses = controller.options.Addresses()
	}
	authority, err := tlsca.New(tlsca.Options{
		Directory: filepath.Join(controller.options.StateDirectory, "ca"),
		Hostname:  controller.options.Hostname,
		Addresses: addresses,
	})
	if err != nil {
		_ = listener.Close()
		return controller.failLocked(err)
	}
	if controller.options.PersistPort != nil {
		if err := controller.options.PersistPort(port); err != nil {
			_ = listener.Close()
			return controller.failLocked(i18n.Errorf("cli.saveHTTPSSetting", err))
		}
	}
	runtime := httptransport.NewHTTPSRuntime(controller.options.Handler(), authority.TLSCertificate)
	runtime.Start(listener)
	controller.authority = authority
	controller.runtime = runtime
	controller.listener = listener
	controller.port = port
	controller.options.PreferredPort = port
	controller.warning = nil
	return nil
}

func (controller *localHTTPSController) disableLocked() error {
	if controller.options.PersistPort != nil {
		if err := controller.options.PersistPort(0); err != nil {
			return controller.failLocked(i18n.Errorf("cli.saveHTTPSSetting", err))
		}
	}
	runtime := controller.runtime
	listener := controller.listener
	controller.runtime = nil
	controller.listener = nil
	controller.port = 0
	controller.options.PreferredPort = 0
	controller.warning = nil
	if listener != nil {
		_ = listener.Close()
	}
	if runtime != nil {
		go func() {
			shutdownContext, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			_ = runtime.Shutdown(shutdownContext)
		}()
	}
	return nil
}

func (controller *localHTTPSController) SetTrust(installed bool) error {
	controller.mu.Lock()
	defer controller.mu.Unlock()
	if controller.options.StateDirectory == "" {
		return controller.failLocked(i18n.Errorf("cli.enableLocalHTTPSBeforeChangingTrust"))
	}
	rootPath := controller.rootPath()
	if _, err := os.Stat(rootPath); err != nil {
		return controller.failLocked(i18n.Errorf("cli.enableLocalHTTPSBeforeChangingTrust2", err))
	}
	trust := tlsca.NewTrustController(rootPath, controller.options.TrustStore)
	var err error
	if installed {
		err = trust.Install()
	} else {
		err = trust.Uninstall()
	}
	if err != nil {
		return controller.failLocked(err)
	}
	controller.trustInstalled = installed
	controller.warning = nil
	return nil
}

func (controller *localHTTPSController) RootCertificate() ([]byte, error) {
	controller.mu.RLock()
	defer controller.mu.RUnlock()
	if controller.options.StateDirectory == "" {
		return nil, i18n.Errorf("cli.enableLocalHTTPSBeforeDownloadingItsCertificate")
	}
	content, err := os.ReadFile(controller.rootPath()) // #nosec G304 -- fixed filename under Beacon's state directory.
	if err != nil {
		return nil, i18n.Errorf("cli.readLocalRootCertificate", err)
	}
	return content, nil
}

func (controller *localHTTPSController) UpdateAddresses(addresses []netip.Addr) error {
	controller.mu.RLock()
	authority := controller.authority
	controller.mu.RUnlock()
	if authority == nil {
		return nil
	}
	_, err := authority.UpdateAddresses(addresses)
	return err
}

func (controller *localHTTPSController) Shutdown(ctx context.Context) error {
	controller.mu.Lock()
	runtime := controller.runtime
	listener := controller.listener
	controller.runtime = nil
	controller.listener = nil
	controller.port = 0
	controller.mu.Unlock()
	if listener != nil {
		_ = listener.Close()
	}
	if runtime == nil {
		return nil
	}
	return runtime.Shutdown(ctx)
}

func (controller *localHTTPSController) rootPath() string {
	return filepath.Join(controller.options.StateDirectory, "ca", "root.pem")
}

func (controller *localHTTPSController) failLocked(err error) error {
	controller.warning = err
	return err
}

func trustCommand(arguments []string, stdout, stderr io.Writer) int {
	statePath, err := state.DefaultPath()
	if err != nil {
		_, _ = commandPrintf(stderr, "cli.beaconCouldNotFindItsStateFolder", err)
		return 1
	}
	return trustCommandWithStore(arguments, stdout, stderr, statePath, nil)
}

func trustCommandWithStore(
	arguments []string,
	stdout io.Writer,
	stderr io.Writer,
	statePath string,
	store tlsca.TrustStore,
) int {
	if len(arguments) != 1 {
		_, _ = fmt.Fprintln(stderr, commandText(stderr, "cli.chooseATrustActionBeaconTrustInstallUninstallOr"))
		return 2
	}
	rootPath := filepath.Join(filepath.Dir(statePath), "ca", "root.pem")
	if _, err := os.Stat(rootPath); err != nil {
		_, _ = fmt.Fprintln(stderr, commandText(stderr, "cli.enableLocalHTTPSBeforeChangingTrustItsCertificateFiles"))
		return 1
	}
	controller := tlsca.NewTrustController(rootPath, store)
	switch arguments[0] {
	case "--install", "install":
		if err := controller.Install(); err != nil {
			_, _ = commandPrintf(stderr, "cli.beaconCouldNotAddItsLocalHTTPSCertificateTo", err)
			return 1
		}
		_, _ = fmt.Fprintln(stdout, commandText(stdout, "cli.thisComputerNowTrustsBeaconSLocalHTTPSCertificate"))
		return 0
	case "--uninstall", "uninstall":
		if err := controller.Uninstall(); err != nil {
			_, _ = commandPrintf(stderr, "cli.beaconCouldNotStopThisComputerFromTrustingIts", err)
			return 1
		}
		_, _ = fmt.Fprintln(stdout, commandText(stdout, "cli.thisComputerNoLongerTrustsBeaconSLocalHTTPS"))
		return 0
	case "status", "--status":
		installed, err := tlsca.IsTrusted(rootPath)
		if err != nil {
			_, _ = commandPrintf(stderr, "cli.beaconCouldNotReadLocalHTTPSTrust", err)
			return 1
		}
		if installed {
			_, _ = fmt.Fprintln(stdout, commandText(stdout, "cli.trusted"))
		} else {
			_, _ = fmt.Fprintln(stdout, commandText(stdout, "cli.notTrusted"))
		}
		return 0
	default:
		_, _ = fmt.Fprintln(stderr, commandText(stderr, "cli.chooseATrustActionBeaconTrustInstallUninstallOr"))
		return 2
	}
}
