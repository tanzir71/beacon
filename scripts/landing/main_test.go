package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func TestPublishedLandingIsCurrent(t *testing.T) {
	if err := generate("../..", true); err != nil {
		t.Fatal(err)
	}
}

func TestDefaultLandingStartsInBanglish(t *testing.T) {
	content, err := os.ReadFile("../../index.html")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(content), `<html lang="bn-Latn" data-locale="bn"`) {
		t.Fatal("the default document must start in Banglish before JavaScript or a country lookup")
	}
}

func TestReleaseMetadataAndStaticDownloadFallback(t *testing.T) {
	content, err := os.ReadFile("../../docs/releases.json")
	if err != nil {
		t.Fatal(err)
	}
	var metadata any
	if err := json.Unmarshal(content, &metadata); err != nil {
		t.Fatalf("release metadata is not JSON: %v", err)
	}
	for _, file := range []string{"index.html", "en/index.html", "bn/index.html"} {
		content, err := os.ReadFile(filepath.Join("../..", file)) // #nosec G304 -- fixed generated landing files.
		if err != nil {
			t.Fatal(err)
		}
		text := string(content)
		if !strings.Contains(text, "data-download-primary disabled") || !strings.Contains(text, "data-release-options hidden") || strings.Contains(text, "data-release-asset") {
			t.Errorf("%s invents a release before metadata is loaded", file)
		}
	}
}

func TestLandingLoadsOnlyLocalResourcesAndOneLookup(t *testing.T) {
	externalResource := regexp.MustCompile(`(?is)<(?:script|img|source|video|audio|iframe)\b[^>]*\bsrc\s*=\s*["'](?:https?:)?//`)
	externalLink := regexp.MustCompile(`(?is)<link\b[^>]*\brel=["'](?:stylesheet|preload|preconnect|dns-prefetch)["'][^>]*\bhref=["'](?:https?:)?//`)
	for _, file := range []string{"index.html", "en/index.html", "bn/index.html"} {
		content, err := os.ReadFile(filepath.Join("../..", file)) // #nosec G304 -- fixed generated landing outputs.
		if err != nil {
			t.Fatal(err)
		}
		if externalResource.Match(content) || externalLink.Match(content) {
			t.Errorf("%s loads an outside resource", file)
		}
	}
	content, err := os.ReadFile("../../assets/landing.js")
	if err != nil {
		t.Fatal(err)
	}
	urls := regexp.MustCompile(`https?://[^"'\s]+`).FindAllString(string(content), -1)
	if len(urls) != 1 || urls[0] != "https://get.geojs.io/v1/ip/country.json" {
		t.Fatalf("landing script must keep one country endpoint: %v", urls)
	}
	content, err = os.ReadFile("../../assets/landing.css")
	if err != nil {
		t.Fatal(err)
	}
	if regexp.MustCompile(`(?i)(?:https?:)?//`).Match(content) {
		t.Fatal("landing CSS references an outside resource")
	}
}

func TestPagesRootHasAnActualBilingualLanding(t *testing.T) {
	for _, path := range []string{"index.html", "en/index.html", "bn/index.html", "docs/index.html", "docs/en/index.html", "docs/bn/index.html"} {
		data, err := os.ReadFile(filepath.Join("../..", path)) // #nosec G304 -- fixed repository outputs.
		if err != nil {
			t.Fatal(err)
		}
		for _, marker := range []string{"<!DOCTYPE html>", "<h1>", "id=\"build\"", "data-language=\"bn\"", "data-language=\"en\""} {
			if !strings.Contains(string(data), marker) {
				t.Errorf("%s lacks %q", path, marker)
			}
		}
		if strings.Count(string(data), "<details>") != 6 || strings.Contains(string(data), "/releases/latest/download/") {
			t.Errorf("%s has incomplete FAQs or an unverified download", path)
		}
		base := "../"
		localPath := strings.TrimPrefix(path, "docs/")
		if localPath == "index.html" {
			base = "./"
		}
		if !strings.Contains(string(data), `<link rel="icon" type="image/svg+xml" href="`+base+`assets/favicon.svg">`) {
			t.Errorf("%s lacks its relative SVG favicon link", path)
		}
		total := len(data)
		for _, asset := range []string{"assets/landing.css", "assets/landing.js", "assets/anek-latin.woff2", "assets/favicon.svg", "assets/favicon.ico", "docs/releases.json"} {
			if strings.HasPrefix(path, "docs/") && asset != "docs/releases.json" {
				asset = "docs/" + asset
			}
			info, err := os.Stat(filepath.Join("../..", asset))
			if err != nil {
				t.Fatal(err)
			}
			total += int(info.Size())
		}
		if total > 150*1024 {
			t.Errorf("%s initial assets = %d bytes, over 150 KiB", path, total)
		}
		t.Logf("%s initial HTML, CSS, JS, font, favicon and metadata: %d bytes", path, total)
	}
}
