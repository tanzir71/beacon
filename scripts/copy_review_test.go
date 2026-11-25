package main

import (
	"os"
	"strings"
	"testing"

	"github.com/tanzir71/beacon/internal/i18n"
)

func TestPrimaryCopyFollowsTheVoiceRules(t *testing.T) {
	t.Parallel()
	files := map[string][]string{
		"../cmd/beacon/local_https.go": {
			"local certificate authority",
			"trust store",
		},
		"../README.md": {
			"document root",
			"Edit vhost",
			"several hundred MB",
		},
		"../internal/ui/dashboard/assets/app.js": {
			"Optional Beacon runtime.",
			"Not available on this platform",
			"Click to copy connection string",
			"HTTP ${response.status}",
		},
		"../internal/ui/dashboard/assets/index.html": {
			"certificate authority created on this computer",
			"trust store",
		},
		"../internal/ui/dashboard/dashboard.go": {
			"app slug exactly",
			"Tailscale Funnel is not available",
			"Tailscale Serve is not available",
		},
		"../internal/links/discovery/funnel.go": {"app slug exactly"},
		"../internal/platform/firstrun/assets/wizard.html": {
			"document root",
			"web server",
		},
		"../internal/sites/php/pool.go": {"PHP runtime is not running"},
		"../internal/sites/runtimes/manager.go": {
			"FastCGI worker pool",
			"Optional Beacon runtime.",
		},
		"../internal/sites/scanner/scanner.go": {
			"Apps root",
			"URL-safe",
			"was not mounted",
		},
		"../internal/platform/doctor/doctor.go": {"✅", "⚠️", "❌"},
	}
	for path, forbidden := range files {
		content, err := os.ReadFile(path) // #nosec G304 -- paths are fixed checked-in product copy sources.
		if err != nil {
			t.Fatalf("read %s: %v", path, err)
		}
		// Review the text bound by this source as well as its literals. Moving
		// copy into the catalog must not make forbidden wording invisible.
		source := string(content)
		for _, locale := range []string{"en", "bn"} {
			for key, copy := range i18n.Table(locale) {
				if strings.Contains(source, `"`+key+`"`) || strings.Contains(source, "'"+key+"'") {
					content = append(content, []byte("\n"+copy)...)
				}
			}
		}
		for _, phrase := range forbidden {
			if strings.Contains(string(content), phrase) {
				t.Errorf("%s still contains §9 violation %q", path, phrase)
			}
		}
	}

	dashboard, err := os.ReadFile("../internal/ui/dashboard/assets/app.js") // #nosec G304 -- fixed checked-in UI source.
	if err != nil {
		t.Fatalf("read dashboard copy: %v", err)
	}
	for _, name := range []string{"chat.js", "sites.js"} {
		module, err := os.ReadFile("../internal/ui/dashboard/modules/" + name) // #nosec G304 -- fixed shipped module names.
		if err != nil {
			t.Fatal(err)
		}
		dashboard = append(dashboard, module...)
	}
	for _, required := range []string{
		"Removing the PHP pack deletes the downloaded PHP files. Your apps and their files are untouched.",
		"Beacon-managed database data. Your apps and their files are untouched.",
		"Stopping trust makes browsers on this computer warn about Beacon again. Local HTTPS, Beacon's certificate files, and your apps are unchanged.",
	} {
		// JavaScript compaction uses single-quoted strings and escapes apostrophes;
		// review the displayed copy rather than its incidental quote delimiter.
		wired := false
		for key, copy := range i18n.Table("en") {
			if strings.Contains(copy, required) && strings.Contains(string(dashboard), "'"+key+"'") {
				wired = true
			}
		}
		if !wired {
			t.Errorf("destructive add-on copy no longer explains what remains: missing %q", required)
		}
	}
	for _, required := range []string{"warningDismiss", "dismissedWarningText"} {
		if !strings.Contains(string(dashboard), required) {
			t.Errorf("ordinary dashboard warnings are not dismissible: missing %q", required)
		}
	}
	dashboardHTML, err := os.ReadFile("../internal/ui/dashboard/assets/index.html") // #nosec G304 -- fixed checked-in UI source.
	if err != nil {
		t.Fatalf("read dashboard HTML copy: %v", err)
	}
	if !strings.Contains(string(dashboardHTML), `id="warning-dismiss"`) {
		t.Error("ordinary dashboard warning has no Dismiss action")
	}

	trustCommand, err := os.ReadFile("../cmd/beacon/local_https.go") // #nosec G304 -- fixed checked-in CLI source.
	if err != nil {
		t.Fatalf("read trust command copy: %v", err)
	}
	const removalKey = "cli.thisComputerNoLongerTrustsBeaconSLocalHTTPS"
	if !strings.Contains(string(trustCommand), `commandText(stdout, "`+removalKey+`")`) ||
		!strings.Contains(i18n.Text("en", removalKey), "Beacon's certificate files and your apps are unchanged.") {
		t.Error("trust removal copy does not explain what remains unchanged")
	}
}
