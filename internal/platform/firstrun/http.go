package firstrun

import (
	"bytes"
	"context"
	"fmt"
	"html/template"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"
	"sync"

	"github.com/tanzir71/beacon/internal/i18n"
	"github.com/tanzir71/beacon/internal/identity"
	"github.com/tanzir71/beacon/internal/platform/config"
	"github.com/tanzir71/beacon/internal/platform/statelock"
	"github.com/tanzir71/beacon/internal/ui/resources"
)

type setupPreferences struct {
	Language, Theme string
	Previous        *previousSelection
}

func setupTheme(request *http.Request, fallback string) string {
	value := request.URL.Query().Get("theme")
	if value != "auto" && value != "light" && value != "dark" {
		value = fallback
	}
	if value != "light" && value != "dark" {
		value = "auto"
	}
	return value
}

func setupHandler(ctx context.Context, options Options, origin string, completed chan<- completion) http.Handler {
	var submitMu sync.Mutex
	var previous *previousPlan
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", func(response http.ResponseWriter, request *http.Request) {
		renderWizard(response, request, options, wizardData{PreviousPath: options.PreviousConfigPath}, http.StatusOK)
	})
	handleForm := func(response http.ResponseWriter, request *http.Request, action string) {
		locale := i18n.Select(request)
		if len(request.Header.Values("Origin")) != 1 || request.Header.Get("Origin") != origin || request.Header.Get("Sec-Fetch-Site") == "cross-site" {
			http.Error(response, i18n.Text(locale, "setup.originError"), http.StatusForbidden)
			return
		}
		submitMu.Lock()
		defer submitMu.Unlock()
		if ctx.Err() != nil || request.Context().Err() != nil {
			http.Error(response, i18n.Text(locale, "setup.recoveryUnavailable"), http.StatusServiceUnavailable)
			return
		}
		request.Body = http.MaxBytesReader(response, request.Body, 16<<10)
		if err := request.ParseForm(); err != nil {
			renderWizard(response, request, options, wizardData{Message: i18n.Text(locale, "setup.formError")}, http.StatusBadRequest)
			return
		}
		for field, values := range request.PostForm {
			allowed := field == "display_name" || field == "apps_root" || field == "autostart" || field == "recovery_code" || field == "previous_config" || field == "import_token" || field == "import_appearance" || field == "import_sites" || field == "import_discovery" || field == "import_access" || field == "import_updates" || field == "import_network" || field == "import_folder"
			if !allowed || field != "import_folder" && len(values) != 1 || len(values) > maxPreviousFolders {
				http.Error(response, i18n.Text(locale, "setup.formError"), http.StatusBadRequest)
				return
			}
		}
		data := wizardData{DisplayName: request.PostForm.Get("display_name"), AppsRoot: request.PostForm.Get("apps_root"), Autostart: request.PostForm.Get("autostart") == "on", PreviousPath: request.PostForm.Get("previous_config")}
		if previous != nil && request.PostForm.Get("import_token") == previous.Token && filepath.Clean(data.PreviousPath) == previous.Path {
			data.Previous = previous
			data.Import = previousSelection{Plan: previous, Appearance: request.PostForm.Get("import_appearance") == "on", Sites: request.PostForm.Get("import_sites") == "on", Discovery: request.PostForm.Get("import_discovery") == "on", Access: request.PostForm.Get("import_access") == "on", Updates: request.PostForm.Get("import_updates") == "on", Network: request.PostForm.Get("import_network") == "on"}
			seen := make(map[int]bool)
			for _, value := range request.PostForm["import_folder"] {
				index, err := strconv.Atoi(value)
				if err != nil || strconv.Itoa(index) != value || index < 0 || index >= len(previous.Folders) || seen[index] {
					http.Error(response, i18n.Text(locale, "setup.formError"), http.StatusBadRequest)
					return
				}
				seen[index] = true
				data.Import.Folders = append(data.Import.Folders, index)
			}
		}
		if action == "review-import" {
			if options.routePrefix == "" {
				http.Error(response, i18n.Text(locale, "setup.originError"), http.StatusForbidden)
				return
			}
			plan, err := reviewPrevious(request.Context(), strings.TrimSpace(data.PreviousPath))
			if err != nil {
				data.Message = i18n.ErrorText(locale, err)
				renderWizard(response, request, options, data, http.StatusBadRequest)
				return
			}
			previous = plan
			data.Previous, data.PreviousPath, data.Import = plan, plan.Path, previousSelection{Plan: plan}
			renderWizard(response, request, options, data, http.StatusOK)
			return
		}
		if action == "backup" || action == "restore" {
			if options.routePrefix == "" {
				http.Error(response, i18n.Text(locale, "setup.originError"), http.StatusForbidden)
				return
			}
			owner, err := statelock.Acquire(filepath.Dir(options.StatePath), options.StatePath, options.ConfigPath)
			if err != nil {
				data.Message = i18n.ErrorText(locale, err)
				renderWizard(response, request, options, data, http.StatusConflict)
				return
			}
			defer func() { _ = owner.Close() }()
			needed, err := Needed(options.StatePath)
			if err != nil || !needed {
				http.Error(response, i18n.Text(locale, "setup.recoveryUnavailable"), http.StatusConflict)
				return
			}
			path := filepath.Join(filepath.Dir(options.StatePath), "identity.key")
			var id *identity.Identity
			if action == "restore" {
				id, err = identity.RestoreCode(path, request.PostForm.Get("recovery_code"))
				data.Recovered = err == nil
			} else {
				id, err = identity.Open(path)
				if err == nil {
					data.RecoveryCode, err = id.RecoveryCode()
				}
			}
			if err != nil {
				data.Message = i18n.ErrorText(locale, err)
				renderWizard(response, request, options, data, http.StatusBadRequest)
				return
			}
			renderWizard(response, request, options, data, http.StatusOK)
			return
		}
		if action != "start" {
			renderWizard(response, request, options, data, http.StatusOK)
			return
		}
		displayName, appsRoot := strings.TrimSpace(data.DisplayName), strings.TrimSpace(data.AppsRoot)
		if err := config.ValidateDisplayName(displayName); err != nil {
			data.Message = i18n.Text(locale, "setup.nameError")
			renderWizard(response, request, options, data, http.StatusBadRequest)
			return
		}
		if appsRoot != "" {
			absolute, err := filepath.Abs(appsRoot)
			if err != nil {
				data.Message = i18n.Text(locale, "setup.folderError")
				renderWizard(response, request, options, data, http.StatusBadRequest)
				return
			}
			appsRoot = absolute
		}
		var selected *previousSelection
		for field := range request.PostForm {
			if strings.HasPrefix(field, "import_") && field != "import_token" {
				if data.Previous == nil {
					data.Message = i18n.ErrorText(locale, errPreviousChanged)
					renderWizard(response, request, options, data, http.StatusBadRequest)
					return
				}
				selected = &data.Import
			}
		}
		initialized, err := completeWithPreferences(ctx, options, displayName, appsRoot, data.Autostart, setupPreferences{Language: locale, Theme: setupTheme(request, options.Theme), Previous: selected})
		if err != nil {
			data.Message = i18n.Text(locale, "setup.completionError", err)
			renderWizard(response, request, options, data, http.StatusBadRequest)
			return
		}
		renderWizard(response, request, options, wizardData{Complete: true}, http.StatusOK)
		_ = http.NewResponseController(response).Flush()
		result := Result{}
		if initialized {
			if appsRoot == "" && selected != nil && len(selected.Folders) > 0 {
				appsRoot = selected.Plan.Folders[selected.Folders[0]].Path
			}
			result = Result{Shown: true, DisplayName: displayName, IdentityKeyPath: filepath.Join(filepath.Dir(options.StatePath), "identity.key"), AppsRoot: appsRoot, Autostart: data.Autostart}
		}
		select {
		case completed <- completion{result: result}:
		default:
		}
	}
	mux.HandleFunc("POST /preferences", func(response http.ResponseWriter, request *http.Request) {
		handleForm(response, request, "preferences")
	})
	mux.HandleFunc("POST /start", func(response http.ResponseWriter, request *http.Request) { handleForm(response, request, "start") })
	mux.HandleFunc("POST /backup", func(response http.ResponseWriter, request *http.Request) { handleForm(response, request, "backup") })
	mux.HandleFunc("POST /restore", func(response http.ResponseWriter, request *http.Request) { handleForm(response, request, "restore") })
	mux.HandleFunc("POST /review-import", func(response http.ResponseWriter, request *http.Request) {
		handleForm(response, request, "review-import")
	})
	return http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		response.Header().Set("Cache-Control", "no-store")
		response.Header().Set("X-Content-Type-Options", "nosniff")
		// no-referrer changes a normal HTML form POST's Origin to null. Keep the
		// exact-Origin guard and disclose no private path to another origin.
		response.Header().Set("Referrer-Policy", "same-origin")
		response.Header().Set("Content-Security-Policy", "default-src 'none'; img-src 'self'; font-src 'self'; style-src 'unsafe-inline'; form-action 'self'; frame-ancestors 'none'; base-uri 'none'")
		if "http://"+request.Host != origin {
			http.Error(response, i18n.Text(i18n.Select(request), "setup.originError"), http.StatusForbidden)
			return
		}
		authorized := options.routePrefix == "" || strings.HasPrefix(request.URL.Path, options.routePrefix)
		if options.routePrefix != "" && authorized {
			copy := request.Clone(request.Context())
			url := *request.URL
			url.Path = "/" + strings.TrimPrefix(url.Path, options.routePrefix)
			url.RawPath = ""
			copy.URL = &url
			request = copy
		}
		name, contentType := "", "font/woff2"
		switch request.URL.Path {
		case "/_beacon/anek-latin.woff2":
			name = "fonts/anek-latin.woff2"
		case "/_beacon/jetbrains-mono.woff2":
			name = "fonts/jetbrains-mono.woff2"
		case "/_beacon/OFL-Anek-Latin.txt":
			name, contentType = "fonts/OFL-Anek-Latin.txt", "text/plain; charset=utf-8"
		case "/_beacon/OFL-JetBrains-Mono.txt":
			name, contentType = "fonts/OFL-JetBrains-Mono.txt", "text/plain; charset=utf-8"
		case "/_beacon/beam.svg":
			name, contentType = "beam.svg", "image/svg+xml"
		}
		if name != "" && (request.Method == http.MethodGet || request.Method == http.MethodHead) {
			content, err := resources.Read(name)
			if err != nil {
				http.NotFound(response, request)
				return
			}
			response.Header().Set("Content-Type", contentType)
			response.Header().Set("Cache-Control", "public, max-age=3600")
			response.Header().Set("Content-Length", fmt.Sprint(len(content)))
			if request.Method != http.MethodHead {
				_, _ = response.Write(content)
			}
			return
		}
		if !authorized {
			http.Error(response, i18n.Text(i18n.Select(request), "setup.originError"), http.StatusForbidden)
			return
		}
		mux.ServeHTTP(response, request)
	})
}

func renderWizard(response http.ResponseWriter, request *http.Request, options Options, data wizardData, status int) {
	locale := i18n.Select(request)
	data.Language, data.Locale, data.Theme = i18n.Language(locale), locale, setupTheme(request, options.Theme)
	data.Text = i18n.TableFor(locale, "setup")
	if data.Previous != nil {
		key := "setup.themeAuto"
		if data.Previous.Configuration.Dashboard.Theme == "dark" {
			key = "setup.themeDark"
		}
		if data.Previous.Configuration.Dashboard.Theme == "light" {
			key = "setup.themeLight"
		}
		data.PreviousTheme = i18n.Text(locale, key)
	}
	data.FormPrefix = options.routePrefix
	if data.FormPrefix == "" {
		data.FormPrefix = "/"
	}
	data.RecoveryAllowed = options.routePrefix != ""
	common, _ := resources.Read("theme.css")
	own, _ := assets.ReadFile("assets/wizard.css")
	// #nosec G203 -- both stylesheets are bundled static resources, with no form data.
	data.Styles = template.CSS(string(common) + string(own))
	var page bytes.Buffer
	if err := wizardTemplate.Execute(&page, data); err != nil {
		http.Error(response, i18n.Text(locale, "setup.renderError"), http.StatusInternalServerError)
		return
	}
	response.Header().Set("Content-Type", "text/html; charset=utf-8")
	response.Header().Set("Content-Language", data.Language)
	response.Header().Set("Content-Length", fmt.Sprint(page.Len()))
	response.WriteHeader(status)
	_, _ = response.Write(page.Bytes())
}
