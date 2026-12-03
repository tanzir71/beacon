package gateway

import (
	"crypto/rand"
	"encoding/base64"
	"html/template"
	"net/http"
	"strings"
	"time"

	"github.com/tanzir71/beacon/internal/i18n"
	"github.com/tanzir71/beacon/internal/ui/resources"
)

var launcher = template.Must(template.New("peer-site").Parse(`<!doctype html><html lang="{{.Language}}"{{if .Theme}} data-beacon-theme="{{.Theme}}"{{end}}><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>{{.Name}} · Beacon</title><style nonce="{{.Nonce}}">{{.CSS}}
*{box-sizing:border-box}body{margin:0;background:var(--bg-canvas);color:var(--text-primary)}main{max-width:680px;margin:10vh auto;padding:24px}header{display:flex;align-items:center;gap:12px;margin-bottom:40px}header svg{width:48px;height:48px}header span{font-size:20px;font-weight:600}h1{font-size:40px;line-height:1.15;overflow-wrap:anywhere;margin:12px 0 24px}p{color:var(--text-secondary);margin:12px 0}code{font-family:"JetBrains Mono",monospace;font-size:13px;overflow-wrap:anywhere;color:var(--text-primary)}.status{display:inline-block;font-weight:600;color:var(--text-primary)}.status[data-live="true"]{color:var(--signal-positive)}.actions{display:flex;gap:12px;flex-wrap:wrap;margin:28px 0}a{color:var(--text-accent)}.open,.refresh{display:inline-flex;align-items:center;justify-content:center;padding:12px 20px;border-radius:var(--radius-control);text-decoration:none;font-weight:600}.open{background:var(--signal-accent);color:var(--text-on-accent)}.refresh{background:var(--bg-selected);color:var(--text-primary)}a:focus-visible{outline:2px solid var(--signal-info);outline-offset:4px}.note{margin-top:40px;font-size:13px;line-height:18px}@media(max-width:480px){main{margin:24px auto;padding:20px}h1{font-size:28px}header{margin-bottom:28px}}
</style></head><body><main><header>{{.Mark}}<span>Blackout Beacon</span></header><p>{{.Eyebrow}}</p><h1>{{.Name}}</h1><p class="status" data-live="{{.Live}}" role="status">{{.Status}}</p><p>{{.HostLabel}}<br><code>{{.Peer}}</code></p>{{if .Observed}}<p>{{.Confirmed}} {{.Observed}}</p>{{end}}<div class="actions">{{if .Available}}<a class="open" id="peer-site-open" href="/">{{.Open}}</a>{{end}}<a class="refresh" href="{{.RefreshURL}}">{{.Refresh}}</a></div><p class="note">{{.Disclosure}}</p></main></body></html>`))

func (m *Manager) launch(w http.ResponseWriter, r *http.Request, e *entry) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	if m.ctx.Err() != nil {
		w.WriteHeader(http.StatusServiceUnavailable)
		return
	}
	// Opening the launcher is a deliberate fresh check, not a stale catalog claim.
	m.probe(r.Context(), e)
	fact := m.fact(e)
	locale := i18n.Select(r)
	t := func(key string) string { return i18n.Text(locale, key) }
	status := t("sites.remoteOffline")
	disclosure := t("sites.remoteDisclosure")
	confirmed := t("sites.remoteConfirmed")
	eyebrow := t("sites.remoteLauncher")
	hostLabel := t("sites.remoteHostedBy")
	if fact.Scope != "" {
		eyebrow = i18n.Text(locale, "sites.squareLauncher", fact.Scope)
	}
	if fact.Live {
		status = t("sites.remoteLive")
	}
	if fact.Saved {
		eyebrow = t("sites.savedLauncher")
		hostLabel = t("sites.savedPublisher")
		status = t("sites.savedLabel")
		disclosure = t("sites.savedDisclosure")
		confirmed = t("sites.savedAsOf")
	}
	nonceBytes := make([]byte, 18)
	if _, err := rand.Read(nonceBytes); err != nil {
		w.WriteHeader(http.StatusServiceUnavailable)
		return
	}
	nonce := base64.RawURLEncoding.EncodeToString(nonceBytes)
	theme := r.URL.Query().Get("theme")
	if theme != "light" && theme != "dark" {
		theme = ""
	}
	css, _ := resources.Read("theme.css")
	mark, _ := resources.Read("beam.svg")
	observed := ""
	if fact.ObservedAt > 0 {
		observed = time.Unix(fact.ObservedAt, 0).UTC().Format("02 Jan 2006 15:04:05 UTC")
	}
	if fact.Saved {
		observed = time.Unix(fact.SavedAt, 0).UTC().Format("02 Jan 2006 15:04:05 UTC")
	}
	w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'nonce-"+nonce+"'; font-src 'self'; img-src 'self'; base-uri 'none'; frame-ancestors 'none'; form-action 'none'")
	w.Header().Set("X-Frame-Options", "DENY")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if r.Method == http.MethodHead {
		return
	}
	data := struct {
		Language, Theme, Nonce, Name, Peer, Eyebrow, Status, HostLabel, Confirmed, Observed, Open, Refresh, RefreshURL, Disclosure string
		Live                                                                                                                       bool
		Available                                                                                                                  bool
		CSS                                                                                                                        template.CSS
		Mark                                                                                                                       template.HTML
	}{
		Language: i18n.Language(locale), Theme: theme, Nonce: nonce, Name: fact.Name, Peer: fact.Peer, Eyebrow: eyebrow, Status: status, HostLabel: hostLabel, Confirmed: confirmed, Observed: observed, Open: t("sites.remoteOpen"), Refresh: t("sites.remoteCheck"), RefreshURL: r.URL.RequestURI(), Disclosure: disclosure, Live: fact.Live, Available: fact.Live || fact.Saved,
		// #nosec G203 -- only fixed embedded product resources are trusted markup.
		CSS: template.CSS(css), Mark: template.HTML(mark),
	}
	_ = launcher.Execute(w, data)
}

func (m *Manager) serveResource(w http.ResponseWriter, r *http.Request) bool {
	var name, kind string
	switch r.URL.Path {
	case "/_beacon/anek-latin.woff2":
		name, kind = "fonts/anek-latin.woff2", "font/woff2"
	case "/_beacon/jetbrains-mono.woff2":
		name, kind = "fonts/jetbrains-mono.woff2", "font/woff2"
	case "/_beacon/beam.svg":
		name, kind = "beam.svg", "image/svg+xml"
	default:
		return false
	}
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return true
	}
	data, err := resources.Read(name)
	if err != nil {
		w.WriteHeader(http.StatusNotFound)
		return true
	}
	w.Header().Set("Content-Type", kind)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	if strings.HasSuffix(name, ".svg") {
		w.Header().Set("Content-Security-Policy", "default-src 'none'")
	}
	if r.Method != http.MethodHead {
		_, _ = w.Write(data)
	}
	return true
}
