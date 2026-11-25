package config

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/pelletier/go-toml/v2"

	"github.com/tanzir71/beacon/internal/i18n"
)

func TestPeopleLanguageValidationAndRoundTrip(t *testing.T) {
	t.Parallel()
	for _, language := range []string{"", "en", "bn", "bn-Latn", "fr", "bn-unknown"} {
		configuration := Default()
		configuration.People.Language = language
		err := Validate(configuration)
		if language == "fr" || language == "bn-unknown" {
			if err == nil || !strings.Contains(err.Error(), "people.language") {
				t.Errorf("unsupported language %q accepted: %v", language, err)
			}
			continue
		}
		if err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(t.TempDir(), "config.toml")
		if err := Save(path, configuration); err != nil {
			t.Fatal(err)
		}
		loaded, err := Load(path)
		if err != nil || loaded.People.Language != language {
			t.Fatalf("language %q did not round trip: %q %v", language, loaded.People.Language, err)
		}
	}
}

func TestUpdateChecksDefaultOffAndPreserveExplicitOptIn(t *testing.T) {
	if Default().Updates.Check {
		t.Fatal("update checks must not cause unsolicited internet connections")
	}
	path := filepath.Join(t.TempDir(), "config.toml")
	for _, content := range []string{
		"[updates]\ncheck = true\n", "[network.updates]\ncheck = true\n",
		"[updates]\ncheck = false\n", "[network.updates]\ncheck = false\n",
	} {
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		configuration, err := Load(path)
		if err != nil {
			t.Fatalf("load update setting: %v", err)
		}
		if configuration.Updates.Check != strings.Contains(content, "true") {
			t.Fatalf("explicit update setting was ignored: %q", content)
		}
	}
}

func TestWatchKeepsLastGoodConfigAcrossMalformedEdit(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	if err := Save(path, Default()); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	valid := make(chan Config, 1)
	invalid := make(chan error, 1)
	done := make(chan error, 1)
	go func() {
		done <- Watch(ctx, path, func(configuration Config) { valid <- configuration }, func(err error) { invalid <- err })
	}()
	time.Sleep(100 * time.Millisecond)
	if err := os.WriteFile(path, []byte("[sites.dashboard\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-invalid:
		if err == nil {
			t.Fatal("malformed edit reported nil error")
		}
		if translated := i18n.ErrorText("bn", err); !strings.Contains(translated, "Config") || !strings.Contains(translated, "bujhe pora jayni") || !strings.Contains(translated, "config.toml") {
			t.Fatalf("watch callback flattened its diagnostic: %q", translated)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("config watcher did not report malformed edit")
	}
	updated := Default()
	updated.Dashboard.Title = "Reloaded"
	updated.People.DisplayName = "Reloaded person"
	updated.Messages.DeliveryMode = "beacon"
	if err := Save(path, updated); err != nil {
		t.Fatal(err)
	}
	select {
	case configuration := <-valid:
		if configuration.Dashboard.Title != "Reloaded" {
			t.Fatalf("reloaded config = %#v", configuration)
		}
		if configuration.People != updated.People || configuration.Messages != updated.Messages {
			t.Fatalf("profile or delivery setting did not reload: %#v", configuration)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("config watcher did not publish corrected edit")
	}
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("watch shutdown: %v", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("config watcher did not stop with its context")
	}
}

func TestExplicitLegacyBeaconConfigurationLoadsAndValidates(t *testing.T) {
	pin := sha256.Sum256([]byte("123456"))
	content := `[server]
apps_roots = ["C:\\Apps"]
http_port = 8080
https_port = 8443
bind = "127.0.0.1"
app_port_range = [7500, 7600]

[dashboard]
title = "My Apps"
theme = "dark"
pin_to_root = "notes"

[discovery]
mdns = false
mdns_name = "my-beacon"
tailscale = false

[security]
pin_enabled = true
pin_hash = "` + hex.EncodeToString(pin[:]) + `"

[runtimes]
php_version = "8.3"
lazy_start = "always"

[updates]
check = false
`
	path := filepath.Join(t.TempDir(), "config.toml")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	configuration, err := Load(path)
	if err != nil {
		t.Fatalf("load reference schema: %v", err)
	}
	if configuration.Dashboard.Title != "My Apps" || configuration.Dashboard.Theme != "dark" || configuration.Dashboard.PinToRoot != "notes" {
		t.Fatalf("dashboard config = %#v", configuration.Dashboard)
	}
	if configuration.Discovery.MDNS || configuration.Discovery.Tailscale || configuration.Discovery.MDNSName != "my-beacon" {
		t.Fatalf("discovery config = %#v", configuration.Discovery)
	}
	if !configuration.Security.PINEnabled || configuration.Runtimes.LazyStart != "always" || configuration.Updates.Check {
		t.Fatalf("remaining config = %#v", configuration)
	}
	unchanged, err := os.ReadFile(path) // #nosec G304 -- fixed file under this test's private temporary directory.
	if err != nil || string(unchanged) != content {
		t.Fatalf("Load rewrote legacy config: %v", err)
	}
	if configuration.Messages.DeliveryMode != "automatic" || configuration.People.DisplayName != "" {
		t.Fatalf("legacy defaults = %#v", configuration)
	}
	if err := Save(path, configuration); err != nil {
		t.Fatal(err)
	}
	reloaded, err := Load(path)
	// TOML encodes nil lists as empty arrays; compare the persisted values.
	before, _ := toml.Marshal(toUserConfig(configuration))
	after, _ := toml.Marshal(toUserConfig(reloaded))
	if err != nil || string(before) != string(after) {
		t.Fatalf("legacy-to-canonical round trip lost values: %#v, %v", reloaded, err)
	}
}

func TestInvalidSemanticConfigurationKeepsAUsefulError(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	if err := os.WriteFile(path, []byte("[sites.dashboard]\ntheme = \"ultraviolet\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(path); err == nil || !strings.Contains(err.Error(), "dashboard.theme") {
		t.Fatalf("semantic validation error = %v", err)
	}
}

func TestSaveWritesOnlyFiveCanonicalSectionsAndRoundTripsEveryField(t *testing.T) {
	c := Default()
	c.People.DisplayName = "Samira"
	c.Messages.DeliveryMode = "beacon"
	c.Safety = Safety{Cautious: true, MailboxOnly: true}
	c.Server = Server{AppsRoots: []string{"C:\\Sites"}, RegisteredApps: []string{"C:\\External"},
		HTTPPort: 8080, HTTPSPort: 8443, Bind: "127.0.0.1", AppPortRange: []int{7500, 7600}}
	c.Dashboard = Dashboard{Title: "On this computer", Theme: "dark", PinToRoot: "notes"}
	c.Discovery = Discovery{MDNS: false, MDNSName: "my-beacon", Tailscale: false}
	c.Security = Security{PINEnabled: true, PINHash: strings.Repeat("ab", 32)}
	c.Runtimes = Runtimes{PHPVersion: "8.3", LazyStart: "never"}
	c.Updates.Check = false
	path := filepath.Join(t.TempDir(), "config.toml")
	if err := Save(path, c); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path) // #nosec G304 -- fixed file under this test's private temporary directory.
	if err != nil {
		t.Fatal(err)
	}
	var document map[string]any
	if err := toml.Unmarshal(data, &document); err != nil {
		t.Fatal(err)
	}
	if len(document) != 5 {
		t.Fatalf("top-level sections = %#v", document)
	}
	for _, section := range []string{"sites", "people", "messages", "network", "safety"} {
		if _, exists := document[section]; !exists {
			t.Errorf("missing [%s]", section)
		}
	}
	reloaded, err := Load(path)
	if err != nil || !reflect.DeepEqual(reloaded, c) {
		t.Fatalf("round trip = %#v, %v; want %#v", reloaded, err, c)
	}
	entries, err := os.ReadDir(filepath.Dir(path))
	if err != nil || len(entries) != 1 {
		t.Fatalf("extra config files = %v, %v", entries, err)
	}
}

func TestPartialCanonicalConfigUsesDefaults(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	if err := os.WriteFile(path, []byte("[people]\ndisplay_name = 'Rafi'\n[network.updates]\ncheck = false\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	c, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	want := Default()
	want.People.DisplayName = "Rafi"
	want.Updates.Check = false
	if !reflect.DeepEqual(c, want) {
		t.Fatalf("partial config = %#v; want %#v", c, want)
	}
}

func TestDeliveryAndDisplayNameValidation(t *testing.T) {
	if Default().Messages.DeliveryMode != "automatic" {
		t.Fatal("delivery does not default to automatic")
	}
	for _, mode := range []string{"automatic", "internet", "beacon"} {
		c := Default()
		c.Messages.DeliveryMode = mode
		if err := Validate(c); err != nil {
			t.Fatalf("%s: %v", mode, err)
		}
	}
	for _, name := range []string{"", " ", "hello\nthere", "hello\x00", "hidden\u202ename", strings.Repeat("x", 65), string([]byte{0xff})} {
		if err := ValidateDisplayName(name); err == nil {
			t.Errorf("accepted invalid display name %q", name)
		}
	}
	for _, name := range []string{"Samira", "Rafi Ahmed", "বাংলা", strings.Repeat("é", 64)} {
		if err := ValidateDisplayName(name); err != nil {
			t.Errorf("rejected display name %q: %v", name, err)
		}
	}
	for _, change := range []func(*Config){
		func(c *Config) { c.People.DisplayName = "\t" },
		func(c *Config) { c.Messages.DeliveryMode = "unknown" },
		func(c *Config) { c.Messages.DeliveryMode = "" },
		func(c *Config) { c.Safety.Cautious = true },
		func(c *Config) { c.Safety = Safety{Cautious: true, MailboxOnly: true} },
		func(c *Config) { c.Safety.Cautious = true; c.Messages.DeliveryMode = "beacon" },
	} {
		c := Default()
		change(&c)
		if err := Validate(c); err == nil {
			t.Errorf("accepted invalid config %#v", c)
		}
		path := filepath.Join(t.TempDir(), "config.toml")
		if err := Save(path, c); err == nil {
			t.Fatal("Save accepted invalid config")
		}
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Fatal("invalid config persisted")
		}
	}
	c := Default()
	c.Messages.DeliveryMode = "beacon"
	c.Safety = Safety{Cautious: true, MailboxOnly: true}
	if err := Validate(c); err != nil {
		t.Fatalf("valid cautious config: %v", err)
	}
}

func TestLoadRejectsMixedSchemaInsteadOfSilentlyDiscardingValues(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	if err := os.WriteFile(path, []byte("[people]\ndisplay_name = 'Name'\n[server]\nhttp_port = 8080\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(path); err == nil || !strings.Contains(err.Error(), "mixes") {
		t.Fatalf("mixed schema error = %v", err)
	}
}

func TestCanonicalRegisterPreservesIdentityAndDoesNotWriteSiteFolder(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	c := Default()
	c.People.DisplayName = "Name"
	c.Messages.DeliveryMode = "internet"
	if err := Save(path, c); err != nil {
		t.Fatal(err)
	}
	folder := t.TempDir()
	if _, changed, err := Register(path, folder); err != nil || !changed {
		t.Fatalf("Register = %v, %v", changed, err)
	}
	if _, changed, err := Register(path, folder); err != nil || changed {
		t.Fatalf("duplicate Register = %v, %v", changed, err)
	}
	loaded, err := Load(path)
	if err != nil || loaded.People != c.People || loaded.Messages != c.Messages || len(loaded.Server.RegisteredApps) != 1 {
		t.Fatalf("registered config = %#v, %v", loaded, err)
	}
	entries, err := os.ReadDir(folder)
	if err != nil || len(entries) != 0 {
		t.Fatalf("site folder modified: %v, %v", entries, err)
	}
}

func TestV1ConfigRejectsAnUnavailablePHPSeries(t *testing.T) {
	configuration := Default()
	configuration.Runtimes.PHPVersion = "8.5"
	if err := Validate(configuration); err == nil || !strings.Contains(err.Error(), "runtimes.php_version") {
		t.Fatalf("unavailable PHP series error = %v", err)
	}
}
