package server

import (
	"bytes"
	"html/template"
	"net/http"
	"strconv"

	"github.com/tanzir71/beacon/internal/i18n"
	"github.com/tanzir71/beacon/internal/ui/resources"
)

var phpPage = template.Must(template.New("php-needed").Parse(`<!doctype html><html lang="{{.Language}}"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1"><title>{{.Title}}</title><style>{{.Theme}}
*{box-sizing:border-box}body{margin:0;padding:32px 16px;background:var(--bg-canvas);color:var(--text-primary)}main{max-width:640px;margin:auto;padding:24px;border:1px solid var(--line-hairline);border-radius:var(--radius-panel);background:var(--bg-surface);overflow-wrap:anywhere}h1{margin-top:0;line-height:1.2}p{color:var(--text-secondary)}
</style></head><body><main><h1>{{.Heading}}</h1><p>{{.Help}}</p></main></body></html>`))

func needsPHPRuntimeHandler() http.Handler {
	return http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		locale := i18n.Select(request)
		var content bytes.Buffer
		if err := phpPage.Execute(&content, struct {
			Language, Title, Heading, Help string
			Theme                          template.CSS
		}{i18n.Language(locale), i18n.Text(locale, "runtime.pagePHPNeededTitle"), i18n.Text(locale, "runtime.pagePHPNeededHeading"), i18n.Text(locale, "runtime.pagePHPNeededHelp"), resources.InlineThemeCSS()}); err != nil {
			writeControlError(response, request, "runtime.pagePHPNeededHeading", http.StatusInternalServerError)
			return
		}
		response.Header().Set("Content-Type", "text/html; charset=utf-8")
		response.Header().Set("Content-Language", i18n.Language(locale))
		response.Header().Add("Vary", "Accept-Language")
		response.Header().Set("Content-Length", strconv.Itoa(content.Len()))
		if request.Method != http.MethodHead {
			_, _ = response.Write(content.Bytes())
		}
	})
}
