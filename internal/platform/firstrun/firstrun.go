// Package firstrun owns the one-time, identity-first setup screen.
package firstrun

import (
	"context"
	"crypto/rand"
	"embed"
	"errors"
	"html/template"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/tanzir71/beacon/internal/i18n"
	"github.com/tanzir71/beacon/internal/identity"
	"github.com/tanzir71/beacon/internal/platform/config"
	"github.com/tanzir71/beacon/internal/platform/state"
	"github.com/tanzir71/beacon/internal/platform/statelock"
	"github.com/tanzir71/beacon/internal/platform/statepaths"
)

//go:embed assets/*.html assets/*.css
var assets embed.FS

var wizardTemplate = template.Must(template.New("wizard.html").Option("missingkey=error").ParseFS(assets, "assets/wizard.html"))

// Options supplies the private paths and platform actions used during setup.
type Options struct {
	Theme              string
	StatePath          string
	ConfigPath         string
	DefaultAppsRoot    string // Retained for callers; setup never preselects a folder.
	Executable         string
	OpenBrowser        func(string) error
	EnableAutostart    func(string) error
	PreviousConfigPath string // Optional earlier settings candidate; read only after Review.
	routePrefix        string // Invocation-only private setup capability, assigned by Run.
}

// Result describes whether setup was shown and the choices that were saved.
type Result struct {
	Shown           bool
	DisplayName     string
	IdentityKeyPath string
	AppsRoot        string // Explicit folder or first selected imported folder; read-only.
	Autostart       bool
}

type completion struct {
	result Result
	err    error
}

type wizardData struct {
	Language, Locale, Theme string
	Styles                  template.CSS
	DisplayName             string
	AppsRoot                string
	Autostart               bool
	Complete                bool
	Message                 string
	Text                    map[string]string
	FormPrefix              string
	RecoveryAllowed         bool
	RecoveryCode            string
	Recovered               bool
	PreviousPath            string
	Previous                *previousPlan
	Import                  previousSelection
	PreviousTheme           string
}

// Needed reports true only when the state file is absent.
func Needed(statePath string) (bool, error) {
	info, err := os.Stat(statePath)
	if errors.Is(err, os.ErrNotExist) {
		return true, nil
	}
	if err != nil {
		return false, i18n.Errorf("platform.errorInspectFirstRunState", statePath, err)
	}
	if info.IsDir() {
		return false, i18n.Errorf("platform.errorFirstRunStatePathIsADirectory", statePath)
	}
	return false, nil
}

// Run serves the first-run screen until setup succeeds. A present state file
// returns immediately without inspecting or repairing any setup output.
func Run(ctx context.Context, options Options) (Result, error) {
	needed, err := Needed(options.StatePath)
	if err != nil || !needed {
		return Result{}, err
	}
	if options.OpenBrowser == nil {
		return Result{}, i18n.Errorf("platform.errorFirstRunBrowserOpenerIsNotConfigured")
	}
	if err := ctx.Err(); err != nil {
		return Result{}, err
	}

	var listenConfig net.ListenConfig
	listener, err := listenConfig.Listen(ctx, "tcp4", "127.0.0.1:0")
	if err != nil {
		return Result{}, i18n.Errorf("platform.errorStartFirstRunScreen", err)
	}
	completed := make(chan completion, 1)
	origin := "http://" + listener.Addr().String()
	options.routePrefix = "/setup/" + rand.Text() + "/"
	if options.PreviousConfigPath == "" {
		options.PreviousConfigPath = previousDefaultPath()
	}
	server := &http.Server{
		Handler:           setupHandler(ctx, options, origin, completed),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       30 * time.Second,
		MaxHeaderBytes:    1 << 20,
	}
	serveResult := make(chan error, 1)
	go func() {
		err := server.Serve(listener)
		if errors.Is(err, http.ErrServerClosed) {
			err = nil
		}
		serveResult <- err
	}()
	address := origin + options.routePrefix
	if err := options.OpenBrowser(address); err != nil {
		_ = server.Close()
		return Result{}, i18n.Errorf("platform.errorOpenFirstRunScreen", err)
	}

	select {
	case outcome := <-completed:
		shutdownContext, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := server.Shutdown(shutdownContext); err != nil {
			return Result{}, i18n.Errorf("platform.errorCloseFirstRunScreen", err)
		}
		return outcome.result, outcome.err
	case err := <-serveResult:
		return Result{}, err
	case <-ctx.Done():
		_ = server.Close()
		return Result{}, ctx.Err()
	}
}

func complete(ctx context.Context, options Options, displayName, appsRoot string, startAtLogin bool) (bool, error) {
	return completeWithPreferences(ctx, options, displayName, appsRoot, startAtLogin, setupPreferences{})
}

func completeWithPreferences(ctx context.Context, options Options, displayName, appsRoot string, startAtLogin bool, preferences setupPreferences) (bool, error) {
	needed, err := Needed(options.StatePath)
	if err != nil || !needed {
		return false, err
	}
	if err := ctx.Err(); err != nil {
		return false, err
	}
	if err := config.ValidateDisplayName(displayName); err != nil {
		return false, err
	}
	if err := preferences.Previous.validate(ctx, options); err != nil {
		return false, err
	}
	if appsRoot != "" {
		if err := statepaths.ValidateSources(filepath.Dir(options.StatePath), nil, []string{appsRoot}); err != nil {
			return false, err
		}
		info, err := os.Stat(appsRoot) // #nosec G703 -- The loopback, exact-Origin/Host setup form explicitly selects this absolute folder; Stat only checks existence/type without writing it.
		if err != nil {
			return false, i18n.Errorf("platform.errorOpenSiteFolder", err)
		}
		if !info.IsDir() {
			return false, i18n.Errorf("platform.errorChooseAnExistingSiteFolderNotAFile")
		}
	}
	// An existing Beacon config can also name sources. Refuse overlap before
	// even the ownership lock creates a managed entry inside one of those trees.
	initial, err := config.Load(options.ConfigPath)
	if err != nil {
		return false, err
	}
	if err := statepaths.ValidateSources(filepath.Dir(options.StatePath), initial.Server.AppsRoots, initial.Server.RegisteredApps); err != nil {
		return false, err
	}
	owner, err := statelock.Acquire(filepath.Dir(options.StatePath), options.StatePath, options.ConfigPath)
	if err != nil {
		return false, err
	}
	defer func() { _ = owner.Close() }()
	needed, err = Needed(options.StatePath)
	if err != nil || !needed {
		return false, err
	}
	configuration, err := config.Load(options.ConfigPath)
	if err != nil {
		return false, err
	}
	preferences.Previous.apply(&configuration)
	configuration.People.DisplayName = displayName
	if preferences.Language != "" {
		configuration.People.Language = preferences.Language
	}
	if preferences.Theme != "" && (preferences.Previous == nil || !preferences.Previous.Appearance) {
		configuration.Dashboard.Theme = preferences.Theme
	}
	if appsRoot != "" {
		found := false
		for _, registered := range configuration.Server.RegisteredApps {
			if filepath.Clean(registered) == filepath.Clean(appsRoot) {
				found = true
			}
		}
		if !found {
			configuration.Server.RegisteredApps = append(configuration.Server.RegisteredApps, appsRoot)
		}
	}
	if err := config.Validate(configuration); err != nil {
		return false, err
	}
	if err := statepaths.ValidateSources(filepath.Dir(options.StatePath), configuration.Server.AppsRoots, configuration.Server.RegisteredApps); err != nil {
		return false, err
	}
	if _, err := identity.Open(filepath.Join(filepath.Dir(options.StatePath), "identity.key")); err != nil {
		return false, i18n.Errorf("platform.errorOpenInstallationIdentity", err)
	}
	if err := config.Save(options.ConfigPath, configuration); err != nil {
		return false, err
	}
	if startAtLogin {
		if options.EnableAutostart == nil {
			return false, i18n.Errorf("platform.errorStartAtLoginSupportIsNotConfigured")
		}
		if err := options.EnableAutostart(options.Executable); err != nil {
			return false, i18n.Errorf("platform.errorEnableStartAtLogin", err)
		}
	}
	if err := ctx.Err(); err != nil {
		return false, err
	}
	if err := state.Save(options.StatePath, state.State{}); err != nil {
		return false, err
	}
	return true, nil
}
