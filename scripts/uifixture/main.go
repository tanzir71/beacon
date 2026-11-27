// Command uifixture supplies the production-rendered pages to browser API fixtures.
package main

import (
	"encoding/json"
	"fmt"
	"os"

	"github.com/tanzir71/beacon/internal/i18n"
	"github.com/tanzir71/beacon/internal/ui/dashboard"
)

func main() {
	pages := make(map[string]string)
	for _, locale := range []string{"en", "bn"} {
		page, err := dashboard.RenderIndex(locale, "", "auto")
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		pages[locale] = string(page)
	}
	catalogs := func(scope string) map[string]map[string]string {
		return map[string]map[string]string{"en": i18n.TableFor("en", scope), "bn": i18n.TableFor("bn", scope)}
	}
	if err := json.NewEncoder(os.Stdout).Encode(struct {
		Pages    map[string]string            `json:"pages"`
		Catalogs map[string]map[string]string `json:"catalogs"`
		Paths    map[string]map[string]string `json:"paths"`
		Contacts map[string]map[string]string `json:"contacts"`
		Seeds    map[string]map[string]string `json:"seeds"`
		Delivery map[string]map[string]string `json:"delivery"`
		Bundles  map[string]map[string]string `json:"bundles"`
		Drills   map[string]map[string]string `json:"drills"`
	}{pages, catalogs(""), catalogs("paths"), catalogs("contacts"), catalogs("seeds"), catalogs("delivery"), catalogs("bundles"), catalogs("drills")}); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
