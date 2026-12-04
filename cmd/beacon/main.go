// Command beacon is the Beacon command-line entry point.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	application "github.com/tanzir71/beacon/internal/app"
	"github.com/tanzir71/beacon/internal/i18n"
	"github.com/tanzir71/beacon/internal/links/discovery"
	"github.com/tanzir71/beacon/internal/links/router"
	"github.com/tanzir71/beacon/internal/platform/access"
	"github.com/tanzir71/beacon/internal/platform/autostart"
	"github.com/tanzir71/beacon/internal/platform/config"
	"github.com/tanzir71/beacon/internal/platform/doctor"
	"github.com/tanzir71/beacon/internal/platform/firstrun"
	"github.com/tanzir71/beacon/internal/platform/httptransport"
	"github.com/tanzir71/beacon/internal/platform/installstop"
	"github.com/tanzir71/beacon/internal/platform/launch"
	"github.com/tanzir71/beacon/internal/platform/state"
	"github.com/tanzir71/beacon/internal/platform/statelock"
	"github.com/tanzir71/beacon/internal/platform/statepaths"
	"github.com/tanzir71/beacon/internal/platform/systemmemory"
	"github.com/tanzir71/beacon/internal/platform/updatecheck"
	"github.com/tanzir71/beacon/internal/platform/version"
	"github.com/tanzir71/beacon/internal/safety"
	"github.com/tanzir71/beacon/internal/shelf"
	"github.com/tanzir71/beacon/internal/sites/app"
	"github.com/tanzir71/beacon/internal/sites/gateway"
	"github.com/tanzir71/beacon/internal/sites/ports"
	"github.com/tanzir71/beacon/internal/sites/runtimes"
	"github.com/tanzir71/beacon/internal/sites/scanner"
	beaconr "github.com/tanzir71/beacon/internal/sites/server"
	"github.com/tanzir71/beacon/internal/sites/supervisor"
	"github.com/tanzir71/beacon/internal/ui"
	"github.com/tanzir71/beacon/internal/ui/dashboard"
	"github.com/tanzir71/beacon/internal/ui/phone"
)

var usage = i18n.Text("en", "cli.help")

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	return runWithConfigPath(args, stdout, stderr, "")
}

func runWithConfigPath(args []string, stdout, stderr io.Writer, configPath string) int {
	// The fixed installer helper acts only on its own executable directory. It
	// must not load user configuration, create identity/state or accept a target.
	if len(args) > 0 && args[0] == "_stop-installation" {
		if len(args) != 1 {
			return 2
		}
		if err := installstop.Stop(context.Background()); err != nil {
			_, _ = fmt.Fprintln(stderr, err)
			return 1
		}
		return 0
	}
	language, parsed, languageErr := commandLanguage(args, configPath)
	explicitLanguage := len(parsed) != len(args)
	stdout, stderr = commandOutput{Writer: stdout, language: language, explicit: explicitLanguage}, commandOutput{Writer: stderr, language: language, explicit: explicitLanguage}
	if languageErr != nil {
		_, _ = commandPrintf(stderr, "cli.languageError", languageErr)
		return 2
	}
	args = parsed
	if len(args) == 0 {
		return defaultCommand(stdout, stderr, configPath)
	}
	if args[0] == "help" || args[0] == "--help" || args[0] == "-h" {
		if _, err := fmt.Fprint(stdout, commandText(stdout, "cli.help")); err != nil {
			return 1
		}
		return 0
	}
	if args[0] == "--background" {
		if err := writeBackgroundConsoleProbe(); err != nil {
			if _, writeErr := commandPrintf(stderr, "cli.beaconCouldNotWriteItsBackgroundConsoleProbe", err); writeErr != nil {
				return 1
			}
			return 1
		}
		return serveCommand(args[1:], stdout, stderr, configPath)
	}

	switch args[0] {
	case "serve":
		return serveCommand(args[1:], stdout, stderr, configPath)
	case "sites", "people", "messages", "network":
		return areaCommand(args[0], args[1:], stdout, stderr)
	case "bundle":
		return bundleCommandWithInput(context.Background(), args[1:], os.Stdin, stdout, stderr)
	case "status":
		return statusCommand(args[1:], stdout, stderr)
	case "open":
		return openCommand(args[1:], stdout, stderr)
	case "apps":
		return appsCommand(args[1:], stdout, stderr)
	case "logs":
		return logsCommand(args[1:], stdout, stderr)
	case "restart":
		return restartCommand(args[1:], stdout, stderr)
	case "healthz":
		return healthzCommand(args[1:], stdout, stderr)
	case "doctor":
		return doctorCommand(args[1:], stdout, stderr, configPath)
	case "autostart":
		return autostartCommand(args[1:], stdout, stderr)
	case "trust":
		return trustCommand(args[1:], stdout, stderr)
	case "firewall":
		return firewallCommand(args[1:], stdout, stderr)
	case "tailscale":
		return tailscaleCommand(args[1:], stdout, stderr)
	case "runtime":
		return runtimeCommand(args[1:], stdout, stderr)
	case "config":
		return configCommand(args[1:], stdout, stderr, configPath)
	case "version", "--version", "-v":
		if _, err := fmt.Fprintf(stdout, "beacon %s (%s)\n", version.Version, version.Commit); err != nil {
			return 1
		}
		return 0
	case "add":
		if len(args) != 2 {
			if _, err := fmt.Fprintln(stderr, commandText(stderr, "cli.chooseOneAppFolderBeaconAddPath")); err != nil {
				return 1
			}
			return 2
		}
		if configPath == "" {
			var err error
			configPath, err = config.DefaultPath()
			if err != nil {
				if _, writeErr := commandPrintf(stderr, "cli.beaconCouldNotFindItsConfigFolder", err); writeErr != nil {
					return 1
				}
				return 1
			}
		}
		registeredPath, changed, err := config.Register(configPath, args[1])
		if err != nil {
			if _, writeErr := commandPrintf(stderr, "cli.beaconCouldNotAddThatFolder", err); writeErr != nil {
				return 1
			}
			return 1
		}
		if changed {
			if _, err := commandPrintf(stdout, "cli.addedBeaconWillServeItWithoutMovingOrChanging", registeredPath); err != nil {
				return 1
			}
		} else if _, err := commandPrintf(stdout, "cli.isAlreadyRegistered", registeredPath); err != nil {
			return 1
		}
		return 0
	default:
		if _, err := commandPrintf(stderr, "cli.unknownCommandRunBeaconHelpToSeeTheAvailable", args[0]); err != nil {
			return 1
		}
		return 2
	}
}

func defaultCommand(stdout, stderr io.Writer, configPath string) int {
	if configPath == "" {
		var err error
		configPath, err = config.DefaultPath()
		if err != nil {
			if _, writeErr := commandPrintf(stderr, "cli.beaconCouldNotFindItsConfigFolder", err); writeErr != nil {
				return 1
			}
			return 1
		}
	}
	statePath, err := state.DefaultPath()
	if err != nil {
		if _, writeErr := commandPrintf(stderr, "cli.beaconCouldNotFindItsStateFolder", err); writeErr != nil {
			return 1
		}
		return 1
	}
	configuration, err := config.Load(configPath)
	if err != nil {
		if _, writeErr := commandPrintf(stderr, "cli.beaconCouldNotReadItsConfig", err); writeErr != nil {
			return 1
		}
		return 1
	}
	appsRoot := ""
	if len(configuration.Server.AppsRoots) != 0 {
		appsRoot = configuration.Server.AppsRoots[0]
	} else if len(configuration.Server.RegisteredApps) != 0 {
		appsRoot = configuration.Server.RegisteredApps[0]
	}
	executable, err := os.Executable()
	if err != nil {
		if _, writeErr := commandPrintf(stderr, "cli.beaconCouldNotFindItsExecutable", err); writeErr != nil {
			return 1
		}
		return 1
	}
	executable = backgroundExecutable(executable)
	ctx, stop := signal.NotifyContext(context.Background(), commandSignals()...)
	defer stop()
	setupResult, err := firstrun.Run(ctx, firstrun.Options{
		Theme:           configuration.Dashboard.Theme,
		StatePath:       statePath,
		ConfigPath:      configPath,
		DefaultAppsRoot: appsRoot,
		Executable:      executable,
		OpenBrowser: func(address string) error {
			if _, writeErr := commandPrintf(stdout, "cli.beaconSetupIsAt", address); writeErr != nil {
				return writeErr
			}
			if openErr := launch.OpenURL(address); openErr != nil {
				_, _ = commandPrintf(stderr, "cli.openInABrowserToFinishSetup", address)
			}
			return nil
		},
		EnableAutostart: autostart.Enable,
	})
	if err != nil {
		if _, writeErr := commandPrintf(stderr, "cli.beaconCouldNotCompleteFirstRunSetup", err); writeErr != nil {
			return 1
		}
		return 1
	}
	appsRoot = desktopAppsRoot(appsRoot, setupResult)
	if setupResult.Shown {
		stdout, stderr = setupCommandOutputs(stdout, stderr, configPath)
	}
	return runDefaultMode(ctx, defaultModeOptions{
		ServeArguments: []string{
			"--config", configPath,
			"--state", statePath,
			"--open",
		},
		ConfigPath: configPath,
		StatePath:  statePath,
		AppsRoot:   appsRoot,
		Executable: executable,
		Stdout:     stdout,
		Stderr:     stderr,
	})
}

func desktopAppsRoot(configuredRoot string, setupResult firstrun.Result) string {
	if setupResult.Shown && setupResult.AppsRoot != "" {
		return setupResult.AppsRoot
	}
	return configuredRoot
}

func autostartCommand(arguments []string, stdout, stderr io.Writer) int {
	if len(arguments) != 1 {
		if _, err := fmt.Fprintln(stderr, commandText(stderr, "cli.chooseAnAutostartActionBeaconAutostartEnableDisableStatus")); err != nil {
			return 1
		}
		return 2
	}

	switch arguments[0] {
	case "enable":
		executable, err := os.Executable()
		if err == nil {
			err = autostart.Enable(backgroundExecutable(executable))
		}
		if err != nil {
			if _, writeErr := commandPrintf(stderr, "cli.beaconCouldNotEnableAutostart", err); writeErr != nil {
				return 1
			}
			return 1
		}
		if _, err := fmt.Fprintln(stdout, commandText(stdout, "cli.beaconWillStartWhenYouLogIn")); err != nil {
			return 1
		}
		if note := autostart.EnableNote(); note != "" {
			if _, err := fmt.Fprintln(stdout, note); err != nil {
				return 1
			}
		}
		return 0
	case "disable":
		if err := autostart.Disable(); err != nil {
			if _, writeErr := commandPrintf(stderr, "cli.beaconCouldNotDisableAutostart", err); writeErr != nil {
				return 1
			}
			return 1
		}
		if _, err := fmt.Fprintln(stdout, commandText(stdout, "cli.beaconWillNotStartAutomatically")); err != nil {
			return 1
		}
		return 0
	case "status":
		enabled, err := autostart.Enabled()
		if err != nil {
			if _, writeErr := commandPrintf(stderr, "cli.beaconCouldNotReadAutostartStatus", err); writeErr != nil {
				return 1
			}
			return 1
		}
		status := commandText(stdout, "cli.disabled")
		if enabled {
			status = commandText(stdout, "cli.enabled")
		}
		if _, err := fmt.Fprintln(stdout, status); err != nil {
			return 1
		}
		return 0
	default:
		if _, err := fmt.Fprintln(stderr, commandText(stderr, "cli.chooseAnAutostartActionBeaconAutostartEnableDisableStatus")); err != nil {
			return 1
		}
		return 2
	}
}

type rootFlags []string

func (roots *rootFlags) String() string {
	return strings.Join(*roots, ",")
}

func (roots *rootFlags) Set(value string) error {
	if value == "" {
		return i18n.Errorf("cli.rootPathCannotBeEmpty")
	}
	*roots = append(*roots, value)
	return nil
}

func serveCommand(arguments []string, stdout, stderr io.Writer, injectedConfigPath string) int {
	ctx, stop := signal.NotifyContext(context.Background(), commandSignals()...)
	defer stop()
	return serveCommandContext(ctx, arguments, stdout, stderr, injectedConfigPath)
}

func commandSignals() []os.Signal {
	return []os.Signal{os.Interrupt, syscall.SIGTERM}
}

func serveCommandContext(
	ctx context.Context,
	arguments []string,
	stdout io.Writer,
	stderr io.Writer,
	injectedConfigPath string,
) int {
	return serveCommandContextWithReady(ctx, arguments, stdout, stderr, injectedConfigPath, nil, nil, nil)
}

func serveCommandContextWithReady(
	ctx context.Context,
	arguments []string,
	stdout io.Writer,
	stderr io.Writer,
	injectedConfigPath string,
	ready func(string),
	publicSharingChanged func(bool),
	updateChanged func(dashboard.UpdateNotice),
	routerFactories ...router.Factory,
) int {
	ctx, cancelServe := context.WithCancel(ctx)
	var background sync.WaitGroup
	var stateOwner *statelock.Lock
	defer func() { cancelServe(); background.Wait(); _ = stateOwner.Close() }()
	flags := commandFlags("serve", stderr)
	flags.SetOutput(stderr)
	listenAddress := flags.String("listen", "", commandText(stderr, "cli.listenerAddressUse1270010For"))
	bindAddress := flags.String("bind", "", commandText(stderr, "cli.listenerHostOrIPDefaultsToTheConfiguredBind"))
	configPath := flags.String("config", injectedConfigPath, commandText(stderr, "cli.configurationFile"))
	statePath := flags.String("state", "", commandText(stderr, "cli.runtimeStateFile"))
	openDashboard := flags.Bool("open", false, commandText(stderr, "cli.openTheDashboardAfterStartup"))
	var roots rootFlags
	flags.Var(&roots, "root", "Apps folder; repeat to use more than one")
	if err := flags.Parse(arguments); err != nil {
		return 2
	}
	if flags.NArg() != 0 {
		if _, err := fmt.Fprintln(stderr, commandText(stderr, "cli.theServeCommandAcceptsFlagsOnlyRunBeaconHelp")); err != nil {
			return 1
		}
		return 2
	}

	configuration := config.Default()
	shouldLoadConfig := *configPath != "" || len(roots) == 0
	if shouldLoadConfig {
		if *configPath == "" {
			var err error
			*configPath, err = config.DefaultPath()
			if err != nil {
				if _, writeErr := commandPrintf(stderr, "cli.beaconCouldNotFindItsConfigFolder", err); writeErr != nil {
					return 1
				}
				return 1
			}
		}
		loaded, err := config.Load(*configPath)
		if err != nil {
			if _, writeErr := commandPrintf(stderr, "cli.beaconCouldNotReadItsConfig", err); writeErr != nil {
				return 1
			}
			return 1
		}
		configuration = loaded
	}
	if len(roots) != 0 {
		configuration.Server.AppsRoots = append([]string(nil), roots...)
	}
	if *bindAddress == "" {
		*bindAddress = configuration.Server.Bind
	}
	var liveConfiguration atomic.Pointer[config.Config]
	liveConfiguration.Store(&configuration)
	if *statePath == "" && *listenAddress == "" {
		var err error
		*statePath, err = state.DefaultPath()
		if err != nil {
			if _, writeErr := commandPrintf(stderr, "cli.beaconCouldNotFindItsStateFolder", err); writeErr != nil {
				return 1
			}
			return 1
		}
	}
	indexPath := ""
	networkStatePath := ""
	funnelStatePath := ""
	stateDirectory := ""
	bundleDirectory := ""
	if *statePath != "" {
		stateDirectory = filepath.Dir(*statePath)
		if err := statepaths.ValidateSources(stateDirectory, configuration.Server.AppsRoots, configuration.Server.RegisteredApps); err != nil {
			_, _ = commandPrintf(stderr, "cli.beacon", "safety", err)
			return 1
		}
		indexPath = filepath.Join(stateDirectory, "index.json")
		networkStatePath = filepath.Join(stateDirectory, "network.json")
		funnelStatePath = filepath.Join(stateDirectory, "funnel.json")
		var pathErr error
		bundleDirectory, pathErr = filepath.Abs(filepath.Join(stateDirectory, ".beacon-offline"))
		if pathErr == nil {
			pathErr = application.ValidateBundleSourceConfiguration(bundleDirectory, scanner.Options{Roots: configuration.Server.AppsRoots, Registered: configuration.Server.RegisteredApps})
		}
		if pathErr != nil {
			_, _ = commandPrintf(stderr, "cli.beacon", "bundle", pathErr)
			return 1
		}
	}

	if stateDirectory != "" {
		owner, err := statelock.Acquire(stateDirectory, *statePath, *configPath)
		if err != nil {
			_, _ = commandPrintf(stderr, "cli.beacon", "safety", err)
			return 1
		}
		// The first defer releases ownership after every file-using owner joins.
		stateOwner = owner
	}
	listener, err := acquireMainListener(ctx, *listenAddress, *bindAddress, *statePath, configuration)
	if err != nil {
		if _, writeErr := commandPrintf(stderr, "cli.beaconCouldNotStartItsHTTPListener", err); writeErr != nil {
			return 1
		}
		return 1
	}
	mainPort, err := listenerPort(listener.Addr())
	if err != nil {
		_ = listener.Close()
		if _, writeErr := commandPrintf(stderr, "cli.beaconCouldNotReadItsHTTPListener", err); writeErr != nil {
			return 1
		}
		return 1
	}
	defer func() { _ = listener.Close() }()
	probeLANIP := discovery.ProbeLANIP
	if listenerExcludesLAN(listener.Addr()) {
		probeLANIP = func() (netip.Addr, error) { return netip.Addr{}, nil }
	}
	lanIP, probeErr := probeLANIP()
	if probeErr != nil {
		_, _ = commandPrintf(stderr, "cli.beaconCouldNotSelectALANAddressLoopbackRemains", probeErr)
	}
	peers, cleanupPeers, err := newPeerRuntime(stateDirectory, !listenerExcludesLAN(listener.Addr()), func() config.Config { return *liveConfiguration.Load() }, routerFactories...)
	if err != nil {
		_, _ = commandPrintf(stderr, "cli.beaconCouldNotOpenItsInstallationIdentity", err)
		return 1
	}
	cleanupPeers = sync.OnceFunc(cleanupPeers)
	defer cleanupPeers()
	var safetyController *safety.Controller
	if stateDirectory != "" {
		stateFile, err := filepath.Abs(*statePath)
		if err != nil {
			return 1
		}
		directory, err := statepaths.Resolve(filepath.Dir(stateFile))
		if err != nil {
			return 1
		}
		safetyController = safety.New(directory, filepath.Join(directory, filepath.Base(stateFile)), peers.identity)
		if err := safetyController.Bind(); err != nil {
			_, _ = commandPrintf(stderr, "cli.beacon", "safety", err)
			return 1
		}
		background.Go(func() {
			select {
			case <-safetyController.Requested():
				cancelServe()
			case <-ctx.Done():
			}
		})
	}
	var runtimeWarnings atomic.Pointer[[]i18n.Notice]
	var handler *application.Runtime
	var servedHandler http.Handler
	var updateNotice atomic.Pointer[dashboard.UpdateNotice]
	var activeAddons atomic.Pointer[runtimes.Manager]
	addons := func() []dashboard.AddonStatus { return runtimeAddonStatuses(activeAddons.Load()) }
	changeAddon := func(ctx context.Context, name, action string) error {
		manager := activeAddons.Load()
		if manager == nil {
			return i18n.Errorf("cli.optionalAddOnsAreUnavailable")
		}
		return manager.ChangeAsync(ctx, name, action)
	}
	discoveryManager := discovery.NewManager(discovery.ManagerOptions{
		LANIP:        lanIP,
		HTTPPort:     mainPort,
		MDNSHostname: configuration.Discovery.MDNSName,
		NoticePath:   networkStatePath,
		Logf: func(format string, arguments ...any) {
			_, _ = fmt.Fprintf(stderr, format+"\n", arguments...)
		},
	})
	discoveryManager.SetTailscaleEnabled(configuration.Discovery.Tailscale)
	closeDiscovery := sync.OnceFunc(func() { discoveryManager.Close() })
	defer closeDiscovery()
	tailscaleProbes := discovery.TailscaleProbes{}
	probeTailscale := func(probeContext context.Context) (discovery.TailscaleStatus, error) {
		status, statusErr := discovery.ProbeTailscale(probeContext, tailscaleProbes)
		if statusErr != nil || !strings.EqualFold(status.BackendState, "running") {
			return status, statusErr
		}
		serveEnabled, serveErr := discovery.ProbeTailscaleServe(probeContext, mainPort, tailscaleProbes)
		if serveErr != nil {
			status = status.WithNotice("notice.tailscaleServeUnverified")
			_, _ = commandPrintf(stderr, "cli.beaconCouldNotReadTailscaleServeStatus", serveErr)
			return status, nil
		}
		status.ServeEnabled = serveEnabled
		return status, nil
	}
	funnel, funnelErr := discovery.NewFunnelManager(discovery.FunnelOptions{
		StatePath: funnelStatePath,
		Execute:   discovery.TailscaleFunnelExecutor(mainPort, tailscaleProbes),
		OnChange:  publicSharingChanged,
	})
	if funnelErr != nil {
		_, _ = commandPrintf(stderr, "cli.beaconDisabledTailscaleFunnelBecauseItsStateCouldNot", funnelErr)
		funnel = nil
	}
	httpsConfigPath := *configPath
	var httpsConfigPathErr error
	if httpsConfigPath == "" {
		httpsConfigPath, httpsConfigPathErr = config.DefaultPath()
	}
	hostname, _ := os.Hostname()
	httpsController := newLocalHTTPSController(localHTTPSOptions{
		Bind:           *bindAddress,
		PreferredPort:  configuration.Server.HTTPSPort,
		StateDirectory: stateDirectory,
		Hostname:       hostname,
		Addresses: func() []netip.Addr {
			snapshot := discoveryManager.Snapshot()
			if snapshot.LANIP.IsValid() {
				return []netip.Addr{snapshot.LANIP}
			}
			return nil
		},
		Handler: func() http.Handler {
			return servedHandler
		},
		PersistPort: func(port int) error {
			if httpsConfigPathErr != nil {
				return httpsConfigPathErr
			}
			updated, loadErr := config.Load(httpsConfigPath)
			if loadErr != nil {
				return loadErr
			}
			updated.Server.HTTPSPort = port
			if err := config.Save(httpsConfigPath, updated); err != nil {
				return err
			}
			return nil
		},
	})

	var monitor *discovery.Monitor
	var linksMu sync.RWMutex
	var linkContext atomic.Pointer[context.Context]
	setTailscaleServe := func(changeContext context.Context, enabled bool) error {
		active := linkContext.Load()
		if active == nil {
			return i18n.Errorf("cli.theNetworkServiceIsUnavailable")
		}
		changeContext, cancel := context.WithCancel(changeContext)
		stop := context.AfterFunc(*active, cancel)
		defer stop()
		defer cancel()
		live := liveConfiguration.Load()
		if live == nil || !live.Discovery.Tailscale {
			return i18n.Errorf("cli.tailscaleIntegrationIsDisabledInConfigToml")
		}
		if err := discovery.SetTailscaleServe(changeContext, mainPort, enabled, tailscaleProbes); err != nil {
			return err
		}
		return discoveryManager.SetTailscaleServeEnabled(enabled)
	}
	saveDeliveryMode, saveCautious := deliverySettingsSavers(*configPath)
	var bundleOptions *application.BundleOptions
	boundHost, _, _ := net.SplitHostPort(listener.Addr().String())
	boundIP, _ := netip.ParseAddr(boundHost)
	phoneUI := phone.New(phone.Options{Store: peers.events,
		Scope:         phone.LANScope{Port: mainPort, Bound: boundIP, Preferred: func() netip.Addr { return discoveryManager.Snapshot().LANIP }},
		HostName:      func() string { return liveConfiguration.Load().People.DisplayName },
		Language:      func() string { return liveConfiguration.Load().People.Language },
		RemotePeers:   peers.phoneRemotePeers,
		Installers:    func() shelf.Summary { return handler.InstallerShelf() },
		InstallerHTTP: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { handler.ServeInstaller(w, r) }),
	})
	if stateDirectory != "" {
		bundleOptions = &application.BundleOptions{Identity: peers.identity, Directory: bundleDirectory, Events: peers.events, Contacts: peers.contacts,
			Sources: &scanner.Options{Roots: configuration.Server.AppsRoots, Registered: configuration.Server.RegisteredApps},
			SiteFolders: func() ([]string, error) {
				live := liveConfiguration.Load()
				return application.BundleSourceFolders(bundleDirectory, scanner.Options{Roots: live.Server.AppsRoots, Registered: live.Server.RegisteredApps})
			},
		}
	}
	handler, err = application.NewRuntime(application.RuntimeOptions{
		ManagedStateDirectory: stateDirectory,
		Safety:                safetyController,
		Bundles:               bundleOptions,
		Drill:                 peers.drill,
		PeerSites:             gateway.Options{RoundTrip: peers.siteRoundTrip, Connected: peers.sitePeerConnected, ProbeAllowed: peers.activity.KeepaliveAllowed},
		SquareSites:           application.SquareSiteOptions{Access: peers.events.SquareAccess, Publish: peers.events.SquarePost, Resolve: peers.events.ResolveSquareSite, ResolveListing: peers.events.ResolveSquareListing, CopyCandidates: peers.events.SquareCopyCandidates, CopyAccess: peers.events.SquareCopyAccess, Prepare: peers.prepareSquareSite},
		SiteProviders:         peers.squarePeers,
		KeepContact:           peers.contacts.Accepted,
		Events:                peers.events,
		Sites: func(siteContext context.Context) (application.SitesResources, error) {
			live := liveConfiguration.Load()
			var manager *runtimes.Manager
			var warnings []i18n.Notice
			if stateDirectory != "" {
				var managerErr error
				manager, managerErr = runtimes.NewManager(runtimes.ManagerOptions{
					Context: siteContext, StateDirectory: stateDirectory, Output: stderr,
					Source: peers.runtimeDownloadSource,
					OnChange: func() {
						if handler != nil {
							_ = handler.Reconcile()
						}
					},
				})
				if managerErr != nil {
					warnings = append(warnings, i18n.ErrorNotice(i18n.Errorf("runtime.errorPrepareOptionalAddons", managerErr)))
				}
			}
			runtimeWarnings.Store(&warnings)
			activeAddons.Store(manager)
			var phpHandler func(app.App) (http.Handler, error)
			if manager != nil {
				phpHandler = func(application app.App) (http.Handler, error) {
					return manager.PHPHandler(application.Path, application.Slug)
				}
			}
			return application.SitesResources{
				Options: beaconr.Options{
					SnapshotIdentity:  peers.identity,
					SnapshotDirectory: bundleDirectory,
					Scanner:           scanner.Options{Roots: live.Server.AppsRoots, Registered: live.Server.RegisteredApps, LazyStartCommands: globalLazyStart(live.Runtimes.LazyStart)},
					IndexPath:         indexPath, AsyncCommandStart: true, PHPHandler: phpHandler,
					Supervisor: supervisor.Options{FirstPort: live.Server.AppPortRange[0], LastPort: live.Server.AppPortRange[1]},
				},
				Close: func() error {
					if manager == nil {
						return nil
					}
					activeAddons.CompareAndSwap(manager, nil)
					return manager.Close()
				},
			}, nil
		},
		Links: application.ServiceFunc(func(linkCtx context.Context) error {
			if monitor == nil {
				return i18n.Errorf("cli.theNetworkMonitorIsNotConfigured")
			}
			linksMu.Lock()
			linkContext.Store(&linkCtx)
			live := liveConfiguration.Load()
			discoveryManager.SetTailscaleEnabled(live.Discovery.Tailscale)
			discoveryManager.ConfigureMDNS(live.Discovery.MDNS && !live.Safety.Cautious, live.Discovery.MDNSName)
			linksMu.Unlock()
			defer func() {
				linksMu.Lock()
				linkContext.Store(nil)
				discoveryManager.Close()
				linksMu.Unlock()
			}()
			if live.Discovery.Tailscale {
				if status, probeErr := probeTailscale(linkCtx); probeErr == nil {
					discoveryManager.UpdateTailscale(status)
				}
			}
			return runNetworkWorkers(linkCtx, peers.runLinks, func(ctx context.Context) error { monitor.Run(ctx); return nil })
		}),
		UI: ui.ServiceOptions{IndexPath: indexPath, Phone: phoneUI, Dashboard: func() dashboard.Options {
			live := liveConfiguration.Load()
			var warnings []i18n.Notice
			if current := runtimeWarnings.Load(); current != nil {
				warnings = append(warnings, (*current)...)
			}
			return dashboard.Options{
				People: peers.people, Messages: peers.messages, SendMessage: peers.send,
				SendAttachments: peers.sendAttachments,
				Attachments:     dashboard.AttachmentActions{Stage: peers.events.StageAttachment, Status: peers.events.AttachmentStorage, Fetch: peers.events.StartAttachmentFetch, Cancel: peers.events.CancelAttachmentFetch, Download: peers.events.ReadAttachmentFile, Clear: peers.events.ClearAttachments, ClearHosted: peers.events.ClearHostedAttachments},
				Squares:         dashboard.SquareActions{Snapshot: peers.events.Squares, Join: peers.events.JoinSquare, Leave: peers.events.LeaveSquare, Post: peers.events.SquarePost, Mute: peers.events.MuteSquareAuthor},
				Contacts:        dashboard.ContactActions{List: peers.contactSnapshot, Invite: peers.createInvite, SMSInvite: peers.createSMSInvite, PhoneInvite: phoneUI.Invitation, Phones: peers.events.PhoneGuests, SpokenTargets: peers.links.SpokenTargets, SpokenOffer: peers.links.OfferSpoken, SpokenJoin: peers.acceptSpoken, SpokenCancel: peers.links.CancelSpoken, Accept: peers.contacts.Accept, Confirm: peers.contacts.Confirm},
				Seeds:           dashboard.SeedActions{List: peers.contacts.SeedBundles, Import: peers.contacts.ImportSeedBundle, Enabled: peers.contacts.SetSeedEnabled, Export: peers.contacts.ExportSeedBundle, Sign: peers.contacts.SignSeedBundle, Edit: peers.contacts.EditInternetSeedBundle, Replace: peers.contacts.ReplaceInternetSeedBundle},
				Lighthouse:      dashboard.LighthouseActions{Snapshot: peers.lighthouseSnapshot, Enable: peers.enableLighthouse, Disable: peers.disableLighthouse, DisableRole: peers.disableLighthouseRole},
				Router:          dashboard.RouterActions{Snapshot: peers.routerSnapshot, Enable: peers.enableRouter, Disable: peers.disableRouter},
				DeliveryPaths:   peers.savedDeliveryPaths(*configPath), ChangeDeliveryMode: saveDeliveryMode, ChangeCautious: saveCautious, NetworkReach: peers.networkReach,
				Title: live.Dashboard.Title, Theme: live.Dashboard.Theme, Language: live.People.Language, Warnings: warnings,
				Discovery:            discoveryManager.Snapshot,
				Funnel:               funnel,
				SetTailscaleServe:    setTailscaleServe,
				LocalHTTPSStatus:     httpsController.Status,
				SetLocalHTTPS:        httpsController.SetEnabled,
				SetLocalTrust:        httpsController.SetTrust,
				RootCertificate:      httpsController.RootCertificate,
				DismissNetworkChange: discoveryManager.DismissNetworkChange,
				Addons:               addons,
				ChangeAddon:          changeAddon,
				OpenFolder: func(_ context.Context, slug string) error {
					path := ""
					live := liveConfiguration.Load()
					if slug == "" && live != nil && len(live.Server.AppsRoots) != 0 {
						path = live.Server.AppsRoots[0]
					}
					if slug != "" && handler != nil {
						for _, application := range handler.Scan().Apps {
							if application.Slug == slug {
								path = application.Path
								break
							}
						}
					}
					if path == "" {
						return i18n.Errorf("cli.theRequestedAppsFolderWasNotFound")
					}
					if info, statErr := os.Stat(path); statErr == nil && !info.IsDir() {
						path = filepath.Dir(path)
					}
					return launch.OpenPath(path)
				},
				Update: func() dashboard.UpdateNotice {
					current := updateNotice.Load()
					if current == nil {
						return dashboard.UpdateNotice{}
					}
					return *current
				},
			}
		}},
	})
	if err != nil {
		_ = listener.Close()
		if _, writeErr := commandPrintf(stderr, "cli.beaconCouldNotScanYourAppFolders", err); writeErr != nil {
			return 1
		}
		return 1
	}
	defer func() { _ = handler.Close() }()
	if *statePath != "" {
		credential, credentialErr := peers.identity.Signer().Encrypt(ctx, handler.OperatorToken(), peers.identity.NostrPublicKey())
		if credentialErr != nil {
			_, _ = commandPrintf(stderr, "cli.beaconCouldNotProtectOperatorAccess", credentialErr)
			return 1
		}
		snapshot, credentialErr := state.Load(*statePath)
		if credentialErr == nil {
			snapshot.OperatorCredential = credential
			snapshot.HTTPPort = mainPort
			credentialErr = state.Save(*statePath, snapshot)
		}
		if credentialErr != nil {
			_, _ = commandPrintf(stderr, "cli.beaconCouldNotSaveProtectedOperatorAccess", credentialErr)
			return 1
		}
	}
	peers.siteHTTP = http.HandlerFunc(handler.PeerSiteHTTP)
	accessGate, err := access.New(handler.Handler(), configuration.Security.PINEnabled, configuration.Security.PINHash)
	if err != nil {
		_ = listener.Close()
		_, _ = commandPrintf(stderr, "cli.beaconCouldNotApplyItsPINLock", err)
		return 1
	}
	servedHandler = http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		if safetyController.Active() {
			if request.URL.Path == "/_beacon/api/safety" {
				handler.ServeSafetyStatus(response, request)
			} else {
				response.Header().Set("Cache-Control", "no-store")
				response.WriteHeader(http.StatusServiceUnavailable)
			}
			return
		}
		// An explicit one-use phone invitation/session grants only the phone
		// namespace. It neither shares the PIN nor unlocks sites/operator APIs.
		if phone.IsRequest(request.URL.Path) || phone.GuestDashboardMutation(request) {
			handler.Handler().ServeHTTP(response, request)
			return
		}
		accessGate.ServeHTTP(response, request)
	})
	updateTriggers := make(chan struct{}, 1)
	if !strings.HasPrefix(version.Version, "0.0.0-") {
		background.Go(func() {
			monitorUpdates(ctx, version.Version, &updateNotice, updateChanged, handler.Reconcile, func() bool {
				live := liveConfiguration.Load()
				return live != nil && live.Updates.Check
			}, updateTriggers, peers.checkReviewedUpdate, peers.contacts.ResourceSeedUpdates())
		})
	}

	listenerRuntime := httptransport.NewListenerRuntime(servedHandler)
	defer func() {
		_ = handler.Close()
		shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = httpsController.Shutdown(shutdown)
		_ = listenerRuntime.Shutdown(shutdown)
	}()
	var serving atomic.Bool
	monitorOptions := discovery.MonitorOptions{
		Manager:         discoveryManager,
		ProbeLANIP:      probeLANIP,
		ListenerHealthy: func() bool { return !serving.Load() || listenerRuntime.Healthy() },
		RecoverListener: func(recoveryContext context.Context) error {
			currentConfiguration := configuration
			if live := liveConfiguration.Load(); live != nil {
				currentConfiguration = *live
			}
			recovered, recoveryErr := acquireMainListener(
				recoveryContext,
				*listenAddress,
				*bindAddress,
				*statePath,
				currentConfiguration,
			)
			if recoveryErr != nil {
				return recoveryErr
			}
			listenerRuntime.Start(recovered)
			return nil
		},
		Logf: func(format string, arguments ...any) {
			_, _ = fmt.Fprintf(stderr, format+"\n", arguments...)
		},
	}
	monitorOptions.ProbeTailscale = func(probeContext context.Context) (discovery.TailscaleStatus, error) {
		live := liveConfiguration.Load()
		if live == nil || !live.Discovery.Tailscale {
			return discovery.TailscaleStatus{}, nil
		}
		return probeTailscale(probeContext)
	}
	if funnel != nil {
		monitorOptions.ExpireFunnels = funnel.Expire
	}
	monitorOptions.UpdateTLSAddresses = httpsController.UpdateAddresses
	monitor = discovery.NewMonitor(monitorOptions)
	if err := handler.Start(ctx); err != nil {
		_, _ = commandPrintf(stderr, "cli.beaconCouldNotStartItsApplicationServices", err)
		return 1
	}
	interfaceCheck := time.NewTicker(10 * time.Millisecond)
	for !handler.StartupReady() && handler.Services().Snapshot()["ui"].Failures == 0 {
		select {
		case <-ctx.Done():
			interfaceCheck.Stop()
			return 0
		case <-interfaceCheck.C:
		}
	}
	interfaceCheck.Stop()
	listenerRuntime.Start(listener)
	serving.Store(true)
	if configuration.Server.HTTPSPort > 0 {
		if httpsErr := httpsController.SetEnabled(ctx, true); httpsErr != nil {
			_, _ = commandPrintf(stderr, "cli.httpsPortIsUnavailableSoHTTPIsStillAvailable", configuration.Server.HTTPSPort, httpsErr)
		}
	}

	if *configPath != "" {
		background.Go(func() {
			watchErr := config.Watch(ctx, *configPath, func(updated config.Config) {
				if len(roots) != 0 {
					updated.Server.AppsRoots = append([]string(nil), roots...)
				}
				if err := statepaths.ValidateSources(stateDirectory, updated.Server.AppsRoots, updated.Server.RegisteredApps); err != nil {
					_, _ = commandPrintf(stderr, "cli.beacon", "safety", err)
					return
				}
				if policyErr := applyDeliveryConfiguration(&liveConfiguration, updated, func() error {
					peers.refreshPaths()
					return nil
				}); policyErr != nil {
					_, _ = commandPrintf(stderr, "paths.restartFailed", policyErr)
				}
				if len(roots) != 0 {
					updated.Server.AppsRoots = append([]string(nil), roots...)
				}
				scannerOptions := scanner.Options{
					Roots:             updated.Server.AppsRoots,
					Registered:        updated.Server.RegisteredApps,
					LazyStartCommands: globalLazyStart(updated.Runtimes.LazyStart),
				}
				if updateErr := handler.UpdateConfiguration(
					scannerOptions,
					updated.Dashboard.Title,
					updated.Dashboard.Theme,
					updated.Dashboard.PinToRoot,
					updated.Server.AppPortRange[0],
					updated.Server.AppPortRange[1],
				); updateErr != nil {
					_, _ = commandPrintf(stderr, "cli.beaconIgnoredAConfigEditAndKeptTheLast", updateErr)
					return
				}
				if updateErr := accessGate.Update(updated.Security.PINEnabled, updated.Security.PINHash); updateErr != nil {
					_, _ = commandPrintf(stderr, "cli.beaconIgnoredAPINConfigEditAndKeptThe", updateErr)
					return
				}
				previous := liveConfiguration.Load()
				liveConfiguration.Store(&updated)
				peers.events.RefreshSquares()
				handler.RefreshInterface()
				if previous != nil && previous.Updates.Check != updated.Updates.Check {
					peers.invalidateResourceInvocations("updates")
					if updated.Updates.Check {
						select {
						case updateTriggers <- struct{}{}:
						default:
						}
					} else {
						cleared := dashboard.UpdateNotice{}
						updateNotice.Store(&cleared)
						if updateChanged != nil {
							updateChanged(cleared)
						}
						_ = handler.Reconcile()
					}
				}
				linksMu.RLock()
				if linkContext.Load() != nil {
					discoveryManager.SetTailscaleEnabled(updated.Discovery.Tailscale)
					discoveryManager.ConfigureMDNS(updated.Discovery.MDNS && !updated.Safety.Cautious, updated.Discovery.MDNSName)
				}
				linksMu.RUnlock()
				if updated.Discovery.Tailscale && (previous == nil || !previous.Discovery.Tailscale) {
					background.Go(func() {
						active := linkContext.Load()
						if active == nil {
							return
						}
						status, probeErr := probeTailscale(*active)
						if probeErr == nil && active == linkContext.Load() {
							discoveryManager.UpdateTailscale(status)
						}
					})
				}
				if previous != nil && (updated.Server.Bind != previous.Server.Bind || updated.Server.HTTPPort != previous.Server.HTTPPort || updated.Server.HTTPSPort != previous.Server.HTTPSPort) {
					_, _ = fmt.Fprintln(stderr, commandText(stderr, "cli.beaconReloadedConfigTomlListenerBindAndPortChanges"))
				} else {
					_, _ = fmt.Fprintln(stderr, commandText(stderr, "cli.beaconReloadedConfigToml"))
				}
			}, func(loadErr error) {
				_, _ = commandPrintf(stderr, "cli.beaconIgnoredAMalformedConfigEditAndKeptThe", loadErr)
			})
			if watchErr != nil && ctx.Err() == nil {
				_, _ = commandPrintf(stderr, "cli.beaconCouldNotWatchConfigToml", watchErr)
			}
		})
	}

	address := listenerURL(listener.Addr())
	readiness := commandText(stdout, "cli.ready")
	if !handler.StartupReady() {
		readiness = commandText(stdout, "cli.recovering")
	}
	if _, err := commandPrintf(stdout, "cli.beaconIsAt", readiness, address); err != nil {
		return 1
	}
	if *openDashboard {
		if err := launch.OpenURL(operatorAddress(address, handler.OperatorToken())); err != nil {
			if _, writeErr := commandPrintf(stderr, "cli.beaconCouldNotOpenTheDashboardAutomatically", err); writeErr != nil {
				return 1
			}
		}
	}
	if ready != nil {
		ready(address)
	}
	<-ctx.Done()
	wipeFailed := false
	if safetyController.Active() {
		wipeCtx, stopWipe := context.WithTimeout(context.Background(), 30*time.Second)
		err := safetyController.Perform(wipeCtx, func(stopCtx context.Context) error {
			cancelServe()
			serviceErr := handler.Close()
			httpsErr := httpsController.Shutdown(stopCtx)
			closeDiscovery()
			cleanupPeers()
			background.Wait()
			return errors.Join(serviceErr, httpsErr)
		})
		stopWipe()
		if err != nil {
			wipeFailed = true
			_, _ = commandPrintf(stderr, "cli.beacon", "safety", err)
		}
		select {
		case <-safetyController.Observed():
			timer := time.NewTimer(500 * time.Millisecond)
			<-timer.C
		case <-time.After(3 * time.Second):
		}
	}
	if err := handler.Close(); err != nil {
		_, _ = commandPrintf(stderr, "cli.beaconServiceShutdown", err)
	}
	shutdownContext, cancelShutdown := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancelShutdown()
	if err := httpsController.Shutdown(shutdownContext); err != nil {
		_, _ = commandPrintf(stderr, "cli.beaconCouldNotStopItsHTTPSListenerCleanly", err)
	}
	if err := listenerRuntime.Shutdown(shutdownContext); err != nil {
		_, _ = commandPrintf(stderr, "cli.beaconCouldNotStopItsHTTPListenerCleanly", err)
		return 1
	}
	if wipeFailed {
		return 1
	}
	return 0
}

func globalLazyStart(setting string) bool {
	switch strings.ToLower(strings.TrimSpace(setting)) {
	case "always":
		return true
	case "auto":
		return systemmemory.LowMemory()
	default:
		return false
	}
}

func monitorUpdates(
	ctx context.Context,
	currentVersion string,
	notice *atomic.Pointer[dashboard.UpdateNotice],
	notify func(dashboard.UpdateNotice),
	onChange func() error,
	enabled func() bool,
	trigger <-chan struct{},
	checkUpdate func(context.Context, updatecheck.Options) (updatecheck.Notification, error),
	resourceChanges ...<-chan struct{},
) {
	var sourcesChanged <-chan struct{}
	if len(resourceChanges) > 0 {
		sourcesChanged = resourceChanges[0]
	}
	check := func() {
		if enabled != nil && !enabled() {
			return
		}
		checkContext, cancel := context.WithTimeout(ctx, 5*time.Second)
		defer cancel()
		latest, err := checkUpdate(checkContext, updatecheck.Options{CurrentVersion: currentVersion})
		if err != nil {
			return
		}
		current := dashboard.UpdateNotice{Available: latest.Available, Version: latest.Version, URL: latest.URL}
		notice.Store(&current)
		if notify != nil {
			notify(current)
		}
		if onChange != nil {
			_ = onChange()
		}
	}
	check()
	ticker := time.NewTicker(24 * time.Hour)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-trigger:
			check()
		case <-sourcesChanged:
			check()
		case <-ticker.C:
			check()
		}
	}
}

func acquireMainListener(
	ctx context.Context,
	listenAddress string,
	bindAddress string,
	statePath string,
	configuration config.Config,
) (net.Listener, error) {
	if listenAddress != "" {
		var listenConfig net.ListenConfig
		listener, err := listenConfig.Listen(ctx, "tcp", listenAddress)
		if err != nil {
			return nil, i18n.Errorf("cli.use", listenAddress, err)
		}
		return listener, nil
	}

	if statePath == "" {
		var err error
		statePath, err = state.DefaultPath()
		if err != nil {
			return nil, err
		}
	}
	persisted, err := state.Load(statePath)
	if err != nil {
		return nil, err
	}
	preferredPort := configuration.Server.HTTPPort
	if preferredPort == 0 {
		preferredPort = persisted.HTTPPort
	}
	listener, selection, err := ports.Acquire(ctx, bindAddress, preferredPort)
	if err != nil {
		return nil, err
	}
	snapshot := persisted
	snapshot.HTTPPort = selection.Port
	snapshot.Warnings = nil
	if selection.Fallback {
		snapshot.Warnings = []state.Warning{{Code: "port_fallback", Message: selection.Message, Copy: selection.Copy.Clone()}}
	} else if configuration.Server.HTTPPort == 0 && selection.Port == persisted.HTTPPort {
		snapshot.Warnings = persisted.Warnings
	}
	if err := state.Save(statePath, snapshot); err != nil {
		_ = listener.Close()
		return nil, err
	}
	return listener, nil
}

func statusCommand(arguments []string, stdout, stderr io.Writer) int {
	flags := commandFlags("status", stderr)
	flags.SetOutput(stderr)
	statePath := flags.String("state", "", commandText(stderr, "cli.runtimeStateFile"))
	if err := flags.Parse(arguments); err != nil {
		return 2
	}
	if flags.NArg() != 0 {
		if _, err := fmt.Fprintln(stderr, commandText(stderr, "cli.theStatusCommandAcceptsFlagsOnly")); err != nil {
			return 1
		}
		return 2
	}
	if *statePath == "" {
		var err error
		*statePath, err = state.DefaultPath()
		if err != nil {
			if _, writeErr := commandPrintf(stderr, "cli.beaconCouldNotFindItsStateFolder", err); writeErr != nil {
				return 1
			}
			return 1
		}
	}
	snapshot, err := state.Load(*statePath)
	if err != nil {
		if _, writeErr := commandPrintf(stderr, "cli.beaconCouldNotReadItsRuntimeState", err); writeErr != nil {
			return 1
		}
		return 1
	}
	if snapshot.HTTPPort > 0 && snapshot.HTTPPort <= 65535 {
		api := localAPIForPort(snapshot.HTTPPort, commandLocale(stderr))
		var live map[string]any
		if liveErr := api.get(context.Background(), "/_beacon/api/status", &live); liveErr == nil {
			var applications []cliApp
			if appsErr := api.get(context.Background(), "/_beacon/api/apps", &applications); appsErr != nil {
				_, _ = commandPrintf(stderr, "cli.beaconCouldNotReadItsLiveAppList", appsErr)
				return 1
			}
			live["apps"] = applications
			live["port"] = snapshot.HTTPPort
			live["running"] = true
			warnings := state.LocalizedWarnings(snapshot.Warnings, commandLocale(stdout))
			if liveWarnings, ok := live["warnings"].([]any); ok {
				for _, item := range liveWarnings {
					if message, valid := item.(string); valid && message != "" {
						warnings = append(warnings, state.Warning{Code: "runtime_status", Message: message})
					}
				}
			}
			live["warnings"] = warnings
			live["discovery"] = map[string]any{"network": live["network"], "sharing": live["sharing"]}
			delete(live, "csrf_token")
			if err := json.NewEncoder(stdout).Encode(live); err != nil {
				return 1
			}
			return 0
		}
	}
	output := struct {
		Version  string          `json:"version"`
		Commit   string          `json:"commit"`
		Port     int             `json:"port"`
		Warnings []state.Warning `json:"warnings"`
		Apps     []cliApp        `json:"apps"`
		Running  bool            `json:"running"`
	}{
		Version:  version.Version,
		Commit:   version.Commit,
		Port:     snapshot.HTTPPort,
		Warnings: state.LocalizedWarnings(snapshot.Warnings, commandLocale(stdout)),
	}
	if err := json.NewEncoder(stdout).Encode(output); err != nil {
		return 1
	}
	return 0
}

func healthzCommand(arguments []string, stdout, stderr io.Writer) int {
	flags := commandFlags("healthz", stderr)
	flags.SetOutput(stderr)
	statePath := flags.String("state", "", commandText(stderr, "cli.runtimeStateFile"))
	if err := flags.Parse(arguments); err != nil {
		return 2
	}
	if flags.NArg() != 0 {
		_, _ = fmt.Fprintln(stderr, commandText(stderr, "cli.theHealthzCommandAcceptsFlagsOnly"))
		return 2
	}
	if *statePath == "" {
		var err error
		*statePath, err = state.DefaultPath()
		if err != nil {
			_, _ = commandPrintf(stderr, "cli.beaconCouldNotFindItsStateFolder", err)
			return 1
		}
	}
	snapshot, err := state.Load(*statePath)
	if err != nil {
		_, _ = commandPrintf(stderr, "cli.beaconCouldNotReadItsRuntimeState", err)
		return 1
	}
	if snapshot.HTTPPort < 1 || snapshot.HTTPPort > 65535 {
		_, _ = fmt.Fprintln(stderr, commandText(stderr, "cli.beaconIsNotHealthyNoRunningHTTPPortIs"))
		return 1
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	requestURL := fmt.Sprintf("http://127.0.0.1:%d/_beacon/healthz", snapshot.HTTPPort)
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, requestURL, nil)
	if err != nil {
		_, _ = commandPrintf(stderr, "cli.beaconIsNotHealthy", err)
		return 1
	}
	transport := &http.Transport{Proxy: nil}
	defer transport.CloseIdleConnections()
	response, err := (&http.Client{Transport: transport}).Do(request)
	if err != nil {
		_, _ = commandPrintf(stderr, "cli.beaconIsNotHealthy", err)
		return 1
	}
	defer func() { _ = response.Body.Close() }()
	body, err := io.ReadAll(io.LimitReader(response.Body, 16))
	if err != nil || response.StatusCode != http.StatusOK || strings.TrimSpace(string(body)) != "ok" {
		_, _ = commandPrintf(stderr, "cli.beaconIsNotHealthyLocalHealthCheckReturnedHTTP", response.StatusCode)
		return 1
	}
	if _, err := fmt.Fprintln(stdout, "ok"); err != nil {
		return 1
	}
	return 0
}

func doctorCommand(arguments []string, stdout, stderr io.Writer, injectedConfigPath string) int {
	return doctorCommandWithProbes(arguments, stdout, stderr, injectedConfigPath, doctor.Probes{})
}

func doctorCommandWithProbes(
	arguments []string,
	stdout io.Writer,
	stderr io.Writer,
	injectedConfigPath string,
	probes doctor.Probes,
) int {
	flags := commandFlags("doctor", stderr)
	flags.SetOutput(stderr)
	configPath := flags.String("config", injectedConfigPath, commandText(stderr, "cli.configurationFile"))
	statePath := flags.String("state", "", commandText(stderr, "cli.runtimeStateFile"))
	logDirectory := flags.String("logs", "", commandText(stderr, "cli.applicationLogDirectory"))
	if err := flags.Parse(arguments); err != nil {
		return 2
	}
	if flags.NArg() != 0 {
		if _, err := fmt.Fprintln(stderr, commandText(stderr, "cli.theDoctorCommandAcceptsFlagsOnly")); err != nil {
			return 1
		}
		return 2
	}
	if *configPath == "" {
		var err error
		*configPath, err = config.DefaultPath()
		if err != nil {
			if _, writeErr := commandPrintf(stderr, "cli.beaconDoctorCouldNotFindItsConfigFolder", err); writeErr != nil {
				return 1
			}
			return 1
		}
	}
	if probes.Services == nil {
		probes.Services = func() (map[string]doctor.ServiceStatus, error) {
			return localDoctorServices(*statePath, commandLocale(stderr))
		}
	}
	report := doctor.Diagnose(doctor.Options{
		ConfigPath:   *configPath,
		StatePath:    *statePath,
		LogDirectory: *logDirectory,
		Version:      version.Version,
		Commit:       version.Commit,
	}, probes)
	if err := report.Write(stdout, commandLocale(stdout)); err != nil {
		return 1
	}
	if report.RequiredFailure() {
		return 1
	}
	return 0
}

func listenerURL(address net.Addr) string {
	host, port, err := net.SplitHostPort(address.String())
	if err != nil {
		return "http://" + address.String()
	}
	if host == "" || host == "0.0.0.0" || host == "::" {
		host = "127.0.0.1"
	}
	return "http://" + net.JoinHostPort(host, port)
}

func listenerPort(address net.Addr) (int, error) {
	_, rawPort, err := net.SplitHostPort(address.String())
	if err != nil {
		return 0, i18n.Errorf("cli.parseListenerAddress", address.String(), err)
	}
	port, err := strconv.Atoi(rawPort)
	if err != nil {
		return 0, i18n.Errorf("cli.parseListenerPort", rawPort, err)
	}
	return port, nil
}

func listenerExcludesLAN(address net.Addr) bool {
	host, _, err := net.SplitHostPort(address.String())
	if err != nil {
		return false
	}
	parsed := net.ParseIP(host)
	return parsed != nil && parsed.IsLoopback()
}
