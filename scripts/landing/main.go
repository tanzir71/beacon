// Command landing generates the /docs Pages site and current root entrypoints.
package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"html/template"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

const repoSlug = "tanzir71/beacon"

func main() {
	check := flag.Bool("check", false, "fail if generated pages are stale")
	root := flag.String("root", ".", "repository root")
	flag.Parse()
	if err := generate(*root, *check); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func generate(root string, check bool) error {
	status, err := readStatus(root)
	if err != nil {
		return err
	}
	owner, repository, _ := strings.Cut(repoSlug, "/")
	site := "https://" + owner + ".github.io/" + repository + "/"
	locales := make(map[string]map[string]string)
	for _, locale := range []string{"en", "bn"} {
		data, err := os.ReadFile(filepath.Join(root, "web/landing/i18n", locale+".json")) // #nosec G304 -- caller supplies repository root.
		if err != nil {
			return err
		}
		var text map[string]string
		if err := json.Unmarshal(data, &text); err != nil {
			return err
		}
		locales[locale] = text
	}
	keys := func(values map[string]string) []string {
		result := make([]string, 0, len(values))
		for key := range values {
			result = append(result, key)
		}
		slices.Sort(result)
		return result
	}
	if !slices.Equal(keys(locales["en"]), keys(locales["bn"])) {
		return errors.New("landing keys differ between English and Banglish")
	}
	for _, prefix := range []string{"", "docs"} {
		for _, output := range []struct{ path, locale, base string }{
			{"index.html", "bn", "./"}, {"en/index.html", "en", "../"}, {"bn/index.html", "bn", "../"},
		} {
			text := locales[output.locale]
			page, err := template.New("landing.html").Funcs(template.FuncMap{
				"coming":       func(id string) bool { return !slices.Contains(status.Shipped, id) },
				"featureID":    func(index int) string { return []string{"lan-chat", "peer-sites", "phone-join", "lighthouse"}[index-1] },
				"offFeatureID": func(index int) string { return []string{"lan-chat", "lan-chat", "usb", "self-install"}[index-1] },
				"t": func(key string) (string, error) {
					value, found := text[key]
					if !found || strings.TrimSpace(value) == "" {
						return "", fmt.Errorf("missing %s landing key %s", output.locale, key)
					}
					return value, nil
				},
				"seq": func(count int) []int {
					values := make([]int, count)
					for index := range values {
						values[index] = index + 1
					}
					return values
				},
				"sub": func(value, amount int) int { return value - amount },
				"arc": func(level int) string {
					return []string{"M5 13.5a5.5 5.5 0 0 1 5.5 5.5", "M5 9.5A9.5 9.5 0 0 1 14.5 19", "M5 5.5A13.5 13.5 0 0 1 18.5 19", "M5 1.5A17.5 17.5 0 0 1 22.5 19"}[level-1]
				},
				"statusRows": func() []struct{ Key, State string } {
					if len(status.Shipped) == len(status.Features) {
						return []struct{ Key, State string }{
							{"status.sites", "status.preview"}, {"status.interface", "status.preview"},
							{"status.messages", "status.preview"}, {"status.internet", "status.preview"},
							{"status.phones", "status.preview"}, {"status.offgrid", "status.preview"},
						}
					}
					return []struct{ Key, State string }{
						{"status.sites", "status.progress"}, {"status.interface", "status.progress"},
						{"status.messages", "status.progress"}, {"status.internet", "status.planned"},
						{"status.phones", "status.planned"}, {"status.offgrid", "status.planned"},
					}
				},
			}).ParseFiles(filepath.Join(root, "web/landing/landing.html"))
			if err != nil {
				return err
			}
			var buffer bytes.Buffer
			demoPath, releasePath := "docs/demo/", "docs/releases.json"
			if prefix == "docs" {
				demoPath, releasePath = "demo/", "releases.json"
			}
			if err := page.Execute(&buffer, struct {
				Base, Locale, GitHub, Canonical, Demo, ReleasePath string
				Root                                               bool
			}{Base: output.base, Locale: output.locale, GitHub: "https://github.com/" + repoSlug,
				Canonical: site + strings.TrimSuffix(output.path, "index.html"), Root: output.path == "index.html", Demo: demoPath, ReleasePath: releasePath}); err != nil {
				return err
			}
			if err := validateFeatures(buffer.Bytes(), status); err != nil {
				return fmt.Errorf("%s: %w", output.path, err)
			}
			if err := writeGenerated(root, filepath.Join(prefix, output.path), buffer.Bytes(), check); err != nil {
				return err
			}
		}
	}
	icon, err := os.ReadFile(filepath.Join(root, "assets/favicon.ico")) // #nosec G304 -- fixed source asset under the explicitly supplied repository root.
	if err != nil {
		return err
	}
	for _, name := range []string{"favicon.ico", "docs/favicon.ico"} {
		if err := writeGenerated(root, name, icon, check); err != nil {
			return err
		}
	}
	for _, name := range []string{"assets/landing.js", "assets/landing.css", "assets/anek-latin.woff2", "assets/favicon.svg", "assets/favicon.ico", "assets/OFL-Anek-Latin.txt", "web/landing/i18n/en.json", "web/landing/i18n/bn.json"} {
		data, err := os.ReadFile(filepath.Join(root, name)) // #nosec G304 -- fixed source assets for the /docs publication tree.
		if err != nil {
			return err
		}
		output := strings.TrimPrefix(name, "web/landing/")
		if err := writeGenerated(root, filepath.Join("docs", output), data, check); err != nil {
			return err
		}
	}
	return writeGenerated(root, "docs/.nojekyll", []byte{}, check)
}

func writeGenerated(root, name string, data []byte, check bool) error {
	directory, err := os.OpenRoot(root)
	if err != nil {
		return err
	}
	defer func() { _ = directory.Close() }()
	if check {
		current, err := directory.ReadFile(name)
		if err != nil || !bytes.Equal(current, data) {
			return fmt.Errorf("%s is stale; run make landing", name)
		}
		return nil
	}
	if err := directory.MkdirAll(filepath.Dir(name), 0750); err != nil {
		return err
	}
	return directory.WriteFile(name, data, 0600)
}
