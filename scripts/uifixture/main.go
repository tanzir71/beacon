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
	if err := json.NewEncoder(os.Stdout).Encode(struct {
		Pages    map[string]string            `json:"pages"`
		Catalogs map[string]map[string]string `json:"catalogs"`
	}{pages, map[string]map[string]string{"en": i18n.TableFor("en", ""), "bn": i18n.TableFor("bn", "")}}); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
