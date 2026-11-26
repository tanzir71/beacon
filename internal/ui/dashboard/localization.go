package dashboard

import (
	"bytes"
	"html/template"
	"net/http"
	"strings"

	"github.com/tanzir71/beacon/internal/app/delivery"
	"github.com/tanzir71/beacon/internal/i18n"
	"github.com/tanzir71/beacon/internal/sites/indexer"
)

func localizedMessage(request *http.Request, key string, arguments ...any) string {
	return i18n.Text(i18n.Select(request), key, arguments...)
}

func localizedDiagnostic(request *http.Request, err error) string {
	return i18n.ErrorText(i18n.Select(request), err)
}

func localizedEntries(request *http.Request, entries []indexer.Entry) []indexer.Entry {
	owned := indexer.CloneEntries(entries)
	for index := range owned {
		owned[index].Detection = owned[index].DetectionCopy.Text(i18n.Select(request), owned[index].Detection)
	}
	return owned
}

// RenderIndex renders all fallback copy and the active catalog from one source.
// The static demo generator uses this same renderer as the installed app.
func RenderIndex(locale, title, theme string) ([]byte, error) {
	return renderPage("assets/index.html", locale, title, theme)
}

func renderPage(name, locale, title, theme string) ([]byte, error) {
	markup, err := assets.ReadFile(name)
	if err != nil {
		return nil, err
	}
	translations := i18n.Table(locale)
	page, err := template.New("dashboard").Funcs(template.FuncMap{
		"t": func(key string) (string, error) {
			if value, ok := translations[key]; ok {
				return value, nil
			}
			return "", i18n.Errorf("service.errorMissingInterfaceKey", locale, key)
		},
	}).Parse(string(markup))
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(title) == "" {
		title = i18n.Text(locale, "uiBeacon")
	}
	if theme != "light" && theme != "dark" {
		theme = "auto"
	}
	var result bytes.Buffer
	// #nosec G203 -- i18n.JSON is json.Marshal output from bundled plain-text tables;
	// it escapes HTML/script delimiters and contains no user-provided content.
	data := struct {
		Language, Locale, Title, Theme string
		Catalog                        template.JS
		MaxMessageBodyBytes            int
	}{i18n.Language(locale), i18n.Normalize(locale), title, theme, template.JS(i18n.JSONFor(locale, "")), delivery.MaxBodyBytes}
	if err := page.Execute(&result, data); err != nil {
		return nil, err
	}
	return result.Bytes(), nil
}
