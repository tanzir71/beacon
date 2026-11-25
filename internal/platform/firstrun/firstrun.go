// Package firstrun owns the one-time, identity-first setup screen.
package firstrun

import (
	"bytes"
	"context"
	"embed"
	"errors"
	"fmt"
	"html/template"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/tanzir71/beacon/internal/identity"
	"github.com/tanzir71/beacon/internal/platform/config"
	"github.com/tanzir71/beacon/internal/platform/state"
)

//go:embed assets/wizard.html
var assets embed.FS

var wizardTemplate = template.Must(template.ParseFS(assets, "assets/wizard.html"))

// Kept together so B1 can replace this table with shared translations.
var setupText = map[string]string{
	"title":           "Set up Blackout Beacon",
	"heading":         "Start with your name",
	"intro":           "One identity for your people, messages and sites. No account or phone number needed.",
	"name":            "Display name",
	"nameHint":        "What people will call you. You can change it later.",
	"folder":          "Add a site folder (optional)",
	"folderHint":      "Choose an existing folder, or leave this blank. Beacon only reads its files; nothing is created or changed inside it.",
	"autostart":       "Start Beacon when I log in",
	"start":           "Start Beacon",
	"note":            "Your identity key stays on this computer. You can add people and sites after setup. Release checks are optional and never install updates.",
	"originError":     "Open setup in the Beacon tab on this computer before submitting.",
	"formError":       "That form could not be read or was too large. Try again.",
	"folderError":     "Beacon could not understand that folder. Choose an existing location.",
	"completionError": "Beacon could not finish setup: %v",
	"renderError":     "Beacon could not draw the setup screen.",
	"completeTitle":   "Beacon is starting",
	"completeBody":    "Your identity is ready. Reachable now will open in a moment. You can close this tab.",
}

// Options supplies the private paths and platform actions used during setup.
type Options struct {
	StatePath       string
	ConfigPath      string
	DefaultAppsRoot string // Retained for callers; setup never preselects a folder.
	Executable      string
	OpenBrowser     func(string) error
	EnableAutostart func(string) error
}

// Result describes whether setup was shown and the choices that were saved.
type Result struct {
	Shown           bool
	DisplayName     string
	IdentityKeyPath string
	AppsRoot        string // Optional existing site folder, registered read-only.
	Autostart       bool
}

type completion struct {
	result Result
	err    error
}

type wizardData struct {
	DisplayName string
	AppsRoot    string
	Autostart   bool
	Complete    bool
	Message     string
	Text        map[string]string
}

// Needed reports true only when the state file is absent.
func Needed(statePath string) (bool, error) {
	info, err := os.Stat(statePath)
	if errors.Is(err, os.ErrNotExist) {
		return true, nil
	}
	if err != nil {
		return false, fmt.Errorf("inspect first-run state %q: %w", statePath, err)
	}
	if info.IsDir() {
		return false, fmt.Errorf("first-run state path %q is a directory", statePath)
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
		return Result{}, errors.New("first-run browser opener is not configured")
	}
	if err := ctx.Err(); err != nil {
		return Result{}, err
	}

	var listenConfig net.ListenConfig
	listener, err := listenConfig.Listen(ctx, "tcp4", "127.0.0.1:0")
	if err != nil {
		return Result{}, fmt.Errorf("start first-run screen: %w", err)
	}
	completed := make(chan completion, 1)
	origin := "http://" + listener.Addr().String()
	var submitMu sync.Mutex
	mux := http.NewServeMux()
	mux.HandleFunc("GET /", func(response http.ResponseWriter, _ *http.Request) {
		renderWizard(response, "", "", false, "")
	})
	mux.HandleFunc("POST /start", func(response http.ResponseWriter, request *http.Request) {
		if len(request.Header.Values("Origin")) != 1 || request.Header.Get("Origin") != origin || request.Header.Get("Sec-Fetch-Site") == "cross-site" {
			http.Error(response, setupText["originError"], http.StatusForbidden)
			return
		}
		submitMu.Lock()
		defer submitMu.Unlock()
		request.Body = http.MaxBytesReader(response, request.Body, 16<<10)
		if err := request.ParseForm(); err != nil {
			response.WriteHeader(http.StatusBadRequest)
			renderWizard(response, "", "", false, setupText["formError"])
			return
		}
		displayName := strings.TrimSpace(request.PostForm.Get("display_name"))
		appsRoot := strings.TrimSpace(request.PostForm.Get("apps_root"))
		startAtLogin := request.PostForm.Get("autostart") == "on"
		if err := config.ValidateDisplayName(displayName); err != nil {
			response.WriteHeader(http.StatusBadRequest)
			renderWizard(response, displayName, appsRoot, startAtLogin, err.Error())
			return
		}
		if appsRoot != "" {
			absolute, err := filepath.Abs(appsRoot)
			if err != nil {
				response.WriteHeader(http.StatusBadRequest)
				renderWizard(response, displayName, appsRoot, startAtLogin, setupText["folderError"])
				return
			}
			appsRoot = absolute
		}
		initialized, err := complete(ctx, options, displayName, appsRoot, startAtLogin)
		if err != nil {
			response.WriteHeader(http.StatusBadRequest)
			renderWizard(response, displayName, appsRoot, startAtLogin, fmt.Sprintf(setupText["completionError"], err))
			return
		}
		if !initialized {
			writeSetupComplete(response)
			select {
			case completed <- completion{result: Result{}}:
			default:
			}
			return
		}
		writeSetupComplete(response)
		select {
		case completed <- completion{result: Result{Shown: true, DisplayName: displayName,
			IdentityKeyPath: filepath.Join(filepath.Dir(options.StatePath), "identity.key"), AppsRoot: appsRoot, Autostart: startAtLogin}}:
		default:
		}
	})

	server := &http.Server{
		Handler: http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
			response.Header().Set("Content-Type", "text/html; charset=utf-8")
			response.Header().Set("Cache-Control", "no-store")
			response.Header().Set("X-Content-Type-Options", "nosniff")
			response.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; form-action 'self'; frame-ancestors 'none'; base-uri 'none'")
			if request.Host != listener.Addr().String() {
				http.Error(response, setupText["originError"], http.StatusForbidden)
				return
			}
			mux.ServeHTTP(response, request)
		}),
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
	address := "http://" + listener.Addr().String() + "/"
	if err := options.OpenBrowser(address); err != nil {
		_ = server.Close()
		return Result{}, fmt.Errorf("open first-run screen: %w", err)
	}

	select {
	case outcome := <-completed:
		shutdownContext, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := server.Shutdown(shutdownContext); err != nil {
			return Result{}, fmt.Errorf("close first-run screen: %w", err)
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
	if appsRoot != "" {
		info, err := os.Stat(appsRoot) // #nosec G703 -- The loopback, exact-Origin/Host setup form explicitly selects this absolute folder; Stat only checks existence/type without writing it.
		if err != nil {
			return false, fmt.Errorf("open site folder: %w", err)
		}
		if !info.IsDir() {
			return false, errors.New("choose an existing site folder, not a file")
		}
	}
	configuration, err := config.Load(options.ConfigPath)
	if err != nil {
		return false, err
	}
	configuration.People.DisplayName = displayName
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
	if _, err := identity.Open(filepath.Join(filepath.Dir(options.StatePath), "identity.key")); err != nil {
		return false, fmt.Errorf("open installation identity: %w", err)
	}
	if err := config.Save(options.ConfigPath, configuration); err != nil {
		return false, err
	}
	if startAtLogin {
		if options.EnableAutostart == nil {
			return false, errors.New("start-at-login support is not configured")
		}
		if err := options.EnableAutostart(options.Executable); err != nil {
			return false, fmt.Errorf("enable start at login: %w", err)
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

func renderWizard(response http.ResponseWriter, displayName, appsRoot string, autostart bool, message string) {
	response.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := wizardTemplate.Execute(response, wizardData{DisplayName: displayName, AppsRoot: appsRoot, Autostart: autostart, Message: message, Text: setupText}); err != nil {
		http.Error(response, setupText["renderError"], http.StatusInternalServerError)
	}
}

func writeSetupComplete(response http.ResponseWriter) {
	response.Header().Set("Content-Type", "text/html; charset=utf-8")
	// Buffer the complete page so flushing it before shutdown cannot truncate it.
	var page bytes.Buffer
	if err := wizardTemplate.Execute(&page, wizardData{Complete: true, Text: setupText}); err != nil {
		http.Error(response, setupText["renderError"], http.StatusInternalServerError)
		return
	}
	response.Header().Set("Content-Length", fmt.Sprint(page.Len()))
	_, _ = response.Write(page.Bytes())
	_ = http.NewResponseController(response).Flush()
}
