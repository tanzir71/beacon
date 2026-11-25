package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestFeatureLedgerAndVisibleComingLabels(t *testing.T) {
	ledger, err := readStatus("../..")
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"../../index.html", "../../en/index.html", "../../bn/index.html", "../../docs/index.html", "../../docs/en/index.html", "../../docs/bn/index.html"} {
		data, err := os.ReadFile(name) // #nosec G304 -- fixed generated landing pages.
		if err != nil {
			t.Fatal(err)
		}
		if err := validateFeatures(data, ledger); err != nil {
			t.Errorf("%s: %v", name, err)
		}
		if !strings.Contains(string(data), `data-feature="internet-delivery"`) || !strings.Contains(string(data), `data-feature="lan-chat"`) {
			t.Errorf("%s has no explicit feature markers", name)
		}
	}
}

func TestDocsPagesSourceIsSelfContained(t *testing.T) {
	for _, name := range []string{"index.html", "en/index.html", "bn/index.html", ".nojekyll", "i18n/en.json", "i18n/bn.json", "assets/landing.js", "assets/landing.css", "assets/anek-latin.woff2", "assets/favicon.svg", "assets/favicon.ico", "favicon.ico", "assets/OFL-Anek-Latin.txt"} {
		if _, err := os.Stat("../../docs/" + name); err != nil {
			t.Errorf("missing /docs publication input %s: %v", name, err)
		}
	}
	index, err := os.ReadFile("../../docs/index.html")
	if err != nil {
		t.Fatal(err)
	}
	for _, marker := range []string{`href="./demo/"`, `data-release-path="releases.json"`, `<html lang="bn-Latn"`} {
		if !strings.Contains(string(index), marker) {
			t.Errorf("/docs index lacks %s", marker)
		}
	}
}

func TestHonestyGateRejectsUnlabelledAndUnknownFeatures(t *testing.T) {
	ledger := featureStatus{Shipped: []string{}, Features: featureIDs}
	for _, fragment := range []string{
		`<article data-feature="phone-join"><h3>Phone joining</h3></article>`,
		`<article data-feature="unknown"><span data-coming>Coming</span></article>`,
		`<article data-feature="phone-join"><span data-coming hidden>Coming</span></article>`,
		`<article data-feature="phone-join"><span data-coming></span></article>`,
		`<article data-feature="phone-join" style="display:block"><h3>Phone joining</h3></article>`,
		`<article data-feature="phone-join"><span data-coming style="display:none">Coming</span></article>`,
		`<article data-feature="phone-join"><div style="display:none"><span data-coming>Coming</span></div></article>`,
		`<article data-feature="phone-join"><template><span data-coming>Coming</span></template></article>`,
	} {
		if err := validateFeatures([]byte(fragment), ledger); err == nil {
			t.Errorf("accepted dishonest feature: %s", fragment)
		}
	}
	if err := validateFeatures([]byte(`<article data-feature="phone-join"><span data-coming>Coming</span></article>`), ledger); err != nil {
		t.Fatal(err)
	}
	ledger.Shipped = []string{"phone-join"}
	if err := validateFeatures([]byte(`<article data-feature="phone-join"><h3>Phone joining</h3></article>`), ledger); err != nil {
		t.Fatal(err)
	}
}

func TestFeatureLedgerRejectsMalformedOrUnknownStates(t *testing.T) {
	valid, err := json.Marshal(featureStatus{Schema: 1, Features: featureIDs, Shipped: []string{}})
	if err != nil {
		t.Fatal(err)
	}
	for _, data := range []string{
		`null`, `not JSON`, string(valid) + `{}`, strings.Replace(string(valid), `"schema_version":1`, `"schema_version":2`, 1),
		strings.Replace(string(valid), `"shipped":[]`, `"shipped":null`, 1),
		strings.Replace(string(valid), `"shipped":[]`, `"shipped":["unknown"]`, 1),
		strings.Replace(string(valid), `"shipped":[]`, `"shipped":["phone-join","phone-join"]`, 1),
		strings.Replace(string(valid), `"schema_version":1`, `"schema_version":1,"unexpected":true`, 1),
		strings.Replace(string(valid), `"features":[`, `"features":["phone-join",`, 1),
		strings.Repeat(" ", 16385),
	} {
		root := t.TempDir()
		if err := os.Mkdir(filepath.Join(root, "docs"), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, "docs/status.json"), []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := readStatus(root); err == nil {
			t.Errorf("accepted malformed feature ledger %.100s", data)
		}
	}
}
