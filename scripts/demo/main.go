// Command demo prepares the static, explicitly labelled dashboard preview.
package main

import (
	"bytes"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/tanzir71/beacon/internal/i18n"
	"github.com/tanzir71/beacon/internal/ui/dashboard"
)

func main() {
	root := flag.String("root", ".", "repository root")
	check := flag.Bool("check", false, "fail if the generated demo is stale")
	flag.Parse()
	if err := generate(*root, *check); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func generate(root string, check bool) error {
	outputs := map[string][]byte{}
	read := func(name string) ([]byte, error) {
		return os.ReadFile(filepath.Join(root, name)) // #nosec G304 -- fixed repository inputs supplied below.
	}
	for _, name := range []string{"app.js", "app.css", "anek-latin.woff2", "jetbrains-mono.woff2", "beam.svg", "OFL-Anek-Latin.txt", "OFL-JetBrains-Mono.txt"} {
		source := "internal/ui/dashboard/assets/" + name
		if strings.HasSuffix(name, ".woff2") || strings.HasPrefix(name, "OFL-") {
			source = "internal/ui/resources/fonts/" + name
		} else if name == "beam.svg" {
			source = "internal/ui/resources/beam.svg"
		}
		data, err := read(source)
		if err != nil {
			return err
		}
		if name == "app.css" {
			// Only rebase the existing font URL for a static project subdirectory.
			data = bytes.ReplaceAll(data, []byte("/_beacon/"), nil)
		}
		outputs["_beacon/"+name] = data
	}
	for _, name := range []string{"chat.js", "sites.js", "peer-sites.js", "network.js", "contacts.js", "contacts.css", "seeds.js", "seeds.css", "bundles.js", "bundles.css", "drills.js", "drills.css", "lighthouse.js", "lighthouse.css", "safety.js", "safety.css", "squares.js", "squares.css"} {
		data, err := read("internal/ui/dashboard/modules/" + name)
		if err != nil {
			return err
		}
		outputs["_beacon/"+name] = data
	}
	for _, locale := range []string{"en", "bn"} {
		outputs["_beacon/i18n/squares/"+locale+".json"] = i18n.JSONFor(locale, "squares")
		outputs["_beacon/i18n/safety/"+locale+".json"] = i18n.JSONFor(locale, "safety")
		outputs["_beacon/i18n/"+locale+".json"] = i18n.JSONFor(locale, "")
		outputs["_beacon/i18n/paths/"+locale+".json"] = i18n.JSONFor(locale, "paths")
		outputs["_beacon/i18n/sites/"+locale+".json"] = i18n.JSONFor(locale, "sites")
		outputs["_beacon/i18n/contacts/"+locale+".json"] = i18n.JSONFor(locale, "contacts")
		outputs["_beacon/i18n/lighthouse/"+locale+".json"] = i18n.JSONFor(locale, "lighthouse")
		outputs["_beacon/i18n/seeds/"+locale+".json"] = i18n.JSONFor(locale, "seeds")
		outputs["_beacon/i18n/bundles/"+locale+".json"] = i18n.JSONFor(locale, "bundles")
		outputs["_beacon/i18n/drills/"+locale+".json"] = i18n.JSONFor(locale, "drills")
		outputs["_beacon/i18n/delivery/"+locale+".json"] = i18n.JSONFor(locale, "delivery")
	}
	for _, name := range []string{"demo.js", "demo.css", "fixtures.json", "site.html"} {
		data, err := read("web/demo/" + name)
		if err != nil {
			return err
		}
		outputs[name] = data
	}
	index, err := dashboard.RenderIndex("en", "", "auto")
	if err != nil {
		return err
	}
	page := strings.ReplaceAll(string(index), `="/_beacon/`, `="_beacon/`)
	page = strings.Replace(page, "<!doctype html>", "<!DOCTYPE html>", 1)
	page = strings.ReplaceAll(page, `href="_beacon/api/status"`, `href="#network"`)
	page = strings.ReplaceAll(page, `href="_beacon/help/dhcp-reservation"`, `href="#network"`)
	page = strings.Replace(page, "<head>", `<head><meta http-equiv="Content-Security-Policy" content="default-src 'self'; script-src 'self'; style-src 'self'; img-src 'self'; font-src 'self'; connect-src 'self'; object-src 'none'; base-uri 'none'; form-action 'none'; frame-src 'none'"><meta name="robots" content="noindex">`, 1)
	page = strings.Replace(page, "</head>", `<link rel="stylesheet" href="demo.css"><script src="demo.js" defer></script></head>`, 1)
	page = strings.Replace(page, `<main id="main" tabindex="-1">`, `<main id="main" tabindex="-1"><aside id="demo-notice" aria-labelledby="demo-title"><strong id="demo-title">Demo with sample data</strong><p id="demo-description">No messages leave this page. Changes reset on reload. Hosting controls are unavailable.</p><button id="demo-reset" class="mini-button" type="button">Reset sample data</button><p id="demo-action-state" role="status"></p></aside>`, 1)
	page = strings.Replace(page, "<title>Beacon</title>", "<title>Beacon — Demo with sample data</title>", 1)
	outputs["index.html"] = []byte(page)
	names := make([]string, 0, len(outputs))
	for name := range outputs {
		names = append(names, name)
	}
	slices.Sort(names)
	for _, name := range names {
		data := outputs[name]
		destination := filepath.Join(root, "docs/demo", name)
		if check {
			current, err := os.ReadFile(destination) // #nosec G304 -- fixed generated paths in the repository.
			if err != nil || !bytes.Equal(current, data) {
				return fmt.Errorf("demo %s is stale; run make demo", name)
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(destination), 0750); err != nil {
			return err
		}
		if err := os.WriteFile(destination, data, 0600); err != nil {
			return err
		}
	}
	directory := filepath.Join(root, "docs/demo")
	return filepath.WalkDir(directory, func(name string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		relative, err := filepath.Rel(directory, name)
		if err != nil {
			return err
		}
		if _, exists := outputs[filepath.ToSlash(relative)]; !exists {
			return fmt.Errorf("unexpected demo file %s; remove it explicitly", relative)
		}
		return nil
	})
}
