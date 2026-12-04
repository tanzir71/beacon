package main

import (
	"encoding/json"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/tanzir71/beacon/internal/identity"
	"github.com/tanzir71/beacon/internal/links/addressbook"
)

func freshHostAudit() *hostAudit {
	return &hostAudit{positions: token.NewFileSet(), sources: map[string]hostSource{}, keys: map[string]bool{"paths.title": true}, classified: map[string]int{}}
}

func TestHostLiteralBoundaryRejectsMovedEncodedAndNumericTargetsSmoke(t *testing.T) {
	for _, fixture := range []struct{ path, code string }{
		{"internal/new/source.go", `package p; const target="wss://unintroduced.example/"`},
		{"internal/new/source.go", `package p; const target="https://"+"unintroduced.example/"`},
		{"internal/new/source.go", `package p; func f(){net.Dial("tcp","198.51.100.1:80")}`},
		{"internal/new/source.go", `package p; func f(){net.IPv4(198,51,100,1)}`},
		{"internal/new/source.go", `package p; func f(){netip.AddrFrom4([4]byte{198,51,100,1})}`},
		{"internal/new/source.go", `package p; const target="config.json";func f(){net.JoinHostPort(target,"443")}`},
		{"internal/new/source.go", `package p; const target="config.json";func f(){const target="other.json";net.JoinHostPort(target,"443")}`},
		{"internal/new/source.go", `package p;func f(){net.LookupHost("paths.title")}`},
		{"internal/platform/autostart/autostart_windows.go", `package p;func makeTaskXML(){http.Get("http://schemas.microsoft.com/windows/2004/02/mit/task")}`},
	} {
		a := freshHostAudit()
		file, err := parser.ParseFile(a.positions, fixture.path, fixture.code, 0)
		if err != nil {
			t.Fatal(err)
		}
		a.checkGo(hostSource{path: fixture.path, wire: []byte(fixture.code), file: file})
		if len(a.problems) == 0 {
			t.Errorf("moved/default target escaped inspection: %s", fixture.code)
		}
	}
	for _, fixture := range []struct{ path, code string }{
		{"internal/ui/dashboard/modules/new.js", `fetch("https://unintroduced.example/")`},
		{"internal/ui/dashboard/modules/new.js", `fetch("\x68ttps://unintroduced.example/")`},
		{"internal/ui/dashboard/modules/new.js", `fetch("https:\/\/unintroduced.example/")`},
		{"internal/ui/dashboard/modules/new.js", `fetch("//unintroduced.example/")`},
		{"internal/ui/dashboard/modules/new.css", `body{background:url(//unintroduced.example/image)}`},
		{"internal/ui/dashboard/assets/new.html", `<script src="//unintroduced.example/a.js"></script>`},
		{"internal/ui/dashboard/assets/new.html", `<img src="http://www.w3.org/2000/svg">`},
		{"internal/ui/dashboard/assets/new.html", `<link rel="stylesheet" href="https://unintroduced.example/style.css">`},
		{"internal/ui/dashboard/assets/new.json", `{"endpoint":"https://unintroduced.example/"}`},
	} {
		a := freshHostAudit()
		if err := a.checkAsset(hostSource{path: fixture.path, wire: []byte(fixture.code)}); err != nil {
			t.Fatal(err)
		}
		if len(a.problems) == 0 {
			t.Errorf("embedded source escaped inspection: %s", fixture.code)
		}
	}
	wire, err := os.ReadFile("../internal/ui/dashboard/source/sites.js")
	if err != nil {
		t.Fatal(err)
	}
	start, end := manualGuideRange(string(wire))
	if start < 0 {
		t.Fatal("manual DOM factory not recognized")
	}
	helper := string(wire[start:end])
	for _, code := range []string{helper + `fetch("https://nodejs.org/en/download")`, helper + `fetch(hostingManualGuide('node','Node').href)`, strings.Replace(helper, "document.createElement('a')", "fetch('https://nodejs.org/en/download')", 1), strings.Replace(helper, "return anchor;", "document.location = targets.node; return anchor;", 1)} {
		a := freshHostAudit()
		if err := a.checkAsset(hostSource{path: "internal/ui/dashboard/source/sites.js", wire: []byte(code)}); err != nil {
			t.Fatal(err)
		}
		if len(a.problems) == 0 {
			t.Fatal("navigation role admitted active/global side effects")
		}
	}
	if err := freshHostAudit().checkAsset(hostSource{path: "assets/landing.js", wire: []byte(`const COUNTRY_LOOKUP = "https://get.geojs.io/v1/ip/country.json"; fetch(page.dataset.otherEndpoint);`)}); err == nil {
		t.Fatal("landing lookup exception admitted an unrelated request")
	}
}

func TestHostLiteralGraphIncludesPlatformSDKAndHiddenEmbedInputsSmoke(t *testing.T) {
	root := t.TempDir()
	files := map[string]string{
		"cmd/beacon/main.go":                             `package main; import _ "github.com/tanzir71/beacon/internal/future"`,
		"internal/future/owner.go":                       "package future\nimport _ \"embed\"\nimport _ \"fiatjaf.com/nostr/helper\"\n//go:embed all:payload\nvar payload string\n",
		"internal/future/native_darwin.go":               "//go:build darwin\n\npackage future\nconst host=\"wss://platform.example\"\n",
		"internal/future/ignored_test.go":                `package future;const host="wss://test.example"`,
		"internal/future/payload/_hidden/new.js":         `fetch("https://embedded.example/")`,
		"internal/events/upstream/nostr/helper/owner.go": `package helper;const host="wss://sdk.example"`,
		"internal/not_imported/debug.go":                 `package debug;const host="wss://not-shipped.example"`,
	}
	for name, code := range files {
		path := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(code), 0600); err != nil {
			t.Fatal(err)
		}
	}
	a := freshHostAudit()
	if err := a.collect(root, "cmd/beacon"); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"internal/future/native_darwin.go", "internal/future/payload/_hidden/new.js", "internal/events/upstream/nostr/helper/owner.go"} {
		if _, ok := a.sources[name]; !ok {
			t.Fatal("shipped input was not reached", name)
		}
	}
	for _, name := range []string{"internal/future/ignored_test.go", "internal/not_imported/debug.go"} {
		if _, ok := a.sources[name]; ok {
			t.Fatal("non-shipped/test source entered inventory", name)
		}
	}
}

func TestHostLiteralSeedDataRequiresActualSDKProofSmoke(t *testing.T) {
	id, err := identity.Open(filepath.Join(t.TempDir(), "identity.key"))
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	wire, err := addressbook.CreateSeedBundle(t.Context(), id, addressbook.SeedManifest{Version: 2, ID: "host-contract", Name: "Signed source fixture", IssuedAt: now.Unix(), ExpiresAt: now.Add(time.Hour).Unix(), Entries: []addressbook.SeedEntry{}, InternetEndpoints: []string{"wss://signed.example"}}, now)
	if err != nil {
		t.Fatal(err)
	}
	a := freshHostAudit()
	if err := a.checkAsset(hostSource{path: "new/seed.json", wire: wire}); err != nil || a.classified["SDK-signed seed data"] != 1 {
		t.Fatal("signed data not verified", err)
	}
	var edited addressbook.SeedBundle
	if err := json.Unmarshal(wire, &edited); err != nil {
		t.Fatal(err)
	}
	edited.Manifest.InternetEndpoints[0] = "wss://edited.example"
	changed, _ := json.Marshal(edited)
	if err := freshHostAudit().checkAsset(hostSource{path: "new/seed.json", wire: changed}); err == nil {
		t.Fatal("path/name alone excused unsigned endpoint data")
	}
}
