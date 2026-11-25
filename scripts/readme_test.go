package main

import (
	"os"
	"strings"
	"testing"
)

func TestNoSupersededHostingLandingIsPublished(t *testing.T) {
	t.Parallel()
	readme, err := os.ReadFile("../README.md") // #nosec G304 -- fixed checked-in README.
	if err != nil {
		t.Fatalf("read README: %v", err)
	}
	if strings.Contains(string(readme), "docs/screenshots/") {
		t.Error("README still advertises the superseded hosting dashboard")
	}
	for _, path := range []string{"../docs/screenshots"} {
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Errorf("superseded hosting page/image path remains published: %s (%v)", path, err)
		}
	}
	landing, err := os.ReadFile("../docs/index.html")
	if err != nil {
		t.Fatal("the handover's /docs landing page is missing:", err)
	}
	for _, marker := range []string{`<title>Blackout Beacon`, `id="off-grid"`, `data-feature="lan-chat"`, `data-feature="internet-delivery"`, `href="./demo/"`, `data-release-path="releases.json"`} {
		if !strings.Contains(string(landing), marker) {
			t.Errorf("/docs landing page does not describe the current product: missing %s", marker)
		}
	}
	for _, old := range []string{"dropserve", "docs/screenshots/", "screenshots/dashboard"} {
		if strings.Contains(strings.ToLower(string(landing)), old) {
			t.Errorf("superseded hosting content remains published: %s", old)
		}
	}
}

func TestREADMEPublishesKeylessReleaseVerificationCommand(t *testing.T) {
	t.Parallel()
	readme, err := os.ReadFile("../README.md") // #nosec G304 -- fixed checked-in README.
	if err != nil {
		t.Fatalf("read README: %v", err)
	}
	text := string(readme)
	for _, marker := range []string{
		"cosign verify-blob",
		"--bundle \"$ARTIFACT.sigstore.json\"",
		"--certificate-identity-regexp",
		"--certificate-oidc-issuer https://token.actions.githubusercontent.com",
	} {
		if !strings.Contains(text, marker) {
			t.Errorf("README verification instructions are missing %q", marker)
		}
	}
}
