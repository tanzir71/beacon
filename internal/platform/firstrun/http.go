package firstrun

import (
	"bytes"
	"context"
	"fmt"
	"html/template"
	"net/http"
	"path/filepath"
	"strings"
	"sync"

	"github.com/tanzir71/beacon/internal/i18n"
	"github.com/tanzir71/beacon/internal/platform/config"
	"github.com/tanzir71/beacon/internal/ui/resources"
)

type setupPreferences struct{ Language, Theme string }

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
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", func(response http.ResponseWriter, request *http.Request) {
		renderWizard(response, request, options, wizardData{}, http.StatusOK)
	})
	handleForm := func(response http.ResponseWriter, request *http.Request, finish bool) {
		locale := i18n.Select(request)
		if len(request.Header.Values("Origin")) != 1 || request.Header.Get("Origin") != origin || request.Header.Get("Sec-Fetch-Site") == "cross-site" {
			http.Error(response, i18n.Text(locale, "setup.originError"), http.StatusForbidden)
			return
		}
		submitMu.Lock()
		defer submitMu.Unlock()
		request.Body = http.MaxBytesReader(response, request.Body, 16<<10)
		if err := request.ParseForm(); err != nil {
			renderWizard(response, request, options, wizardData{Message: i18n.Text(locale, "setup.formError")}, http.StatusBadRequest)
			return
		}
		data := wizardData{DisplayName: request.PostForm.Get("display_name"), AppsRoot: request.PostForm.Get("apps_root"), Autostart: request.PostForm.Get("autostart") == "on"}
		if !finish {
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
		initialized, err := completeWithPreferences(ctx, options, displayName, appsRoot, data.Autostart, setupPreferences{locale, setupTheme(request, options.Theme)})
		if err != nil {
			data.Message = i18n.Text(locale, "setup.completionError", err)
			renderWizard(response, request, options, data, http.StatusBadRequest)
			return
		}
		renderWizard(response, request, options, wizardData{Complete: true}, http.StatusOK)
		_ = http.NewResponseController(response).Flush()
		result := Result{}
		if initialized {
			result = Result{Shown: true, DisplayName: displayName, IdentityKeyPath: filepath.Join(filepath.Dir(options.StatePath), "identity.key"), AppsRoot: appsRoot, Autostart: data.Autostart}
		}
		select {
		case completed <- completion{result: result}:
		default:
		}
	}
	mux.HandleFunc("POST /preferences", func(response http.ResponseWriter, request *http.Request) { handleForm(response, request, false) })
	mux.HandleFunc("POST /start", func(response http.ResponseWriter, request *http.Request) { handleForm(response, request, true) })
	return http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		response.Header().Set("Cache-Control", "no-store")
		response.Header().Set("X-Content-Type-Options", "nosniff")
		response.Header().Set("Content-Security-Policy", "default-src 'none'; img-src 'self'; font-src 'self'; style-src 'unsafe-inline'; form-action 'self'; frame-ancestors 'none'; base-uri 'none'")
		if "http://"+request.Host != origin {
			http.Error(response, i18n.Text(i18n.Select(request), "setup.originError"), http.StatusForbidden)
			return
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
		mux.ServeHTTP(response, request)
	})
}

func renderWizard(response http.ResponseWriter, request *http.Request, options Options, data wizardData, status int) {
	locale := i18n.Select(request)
	data.Language, data.Locale, data.Theme = i18n.Language(locale), locale, setupTheme(request, options.Theme)
	data.Text = i18n.TableFor(locale, "setup")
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
