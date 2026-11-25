// Package i18n owns the application's plain-text interface copy.
package i18n

import (
	"embed"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
)

//go:embed en.json bn.json
var files embed.FS

var tables, encoded = load()

func load() (map[string]map[string]string, map[string][]byte) {
	tables := make(map[string]map[string]string)
	encoded := make(map[string][]byte)
	for _, locale := range []string{"en", "bn"} {
		data, err := files.ReadFile(locale + ".json")
		if err != nil {
			panic(err)
		}
		var table map[string]string
		if err := json.Unmarshal(data, &table); err != nil {
			panic(err)
		}
		tables[locale] = table
		encoded[locale], err = json.Marshal(table)
		if err != nil {
			panic(err)
		}
	}
	return tables, encoded
}

// Normalize returns a supported catalog ID, or empty for an unsupported locale.
func Normalize(locale string) string {
	locale = strings.ToLower(strings.TrimSpace(locale))
	if locale == "en" || strings.HasPrefix(locale, "en-") {
		return "en"
	}
	if locale == "bn" || strings.HasPrefix(locale, "bn-") {
		return "bn"
	}
	return ""
}

// Select honors an explicit supported query before weighted browser languages.
func Select(request *http.Request) string {
	if locale := Normalize(request.URL.Query().Get("lang")); locale != "" {
		return locale
	}
	selected, best := "en", 0.0
	for _, entry := range strings.Split(request.Header.Get("Accept-Language"), ",") {
		parts := strings.Split(entry, ";")
		locale := Normalize(parts[0])
		quality := 1.0
		for _, parameter := range parts[1:] {
			if name, value, ok := strings.Cut(strings.TrimSpace(parameter), "="); ok && name == "q" {
				parsed, err := strconv.ParseFloat(value, 64)
				if err != nil || parsed < 0 || parsed > 1 {
					quality = 0
				} else {
					quality = parsed
				}
			}
		}
		if locale != "" && quality > best {
			selected, best = locale, quality
		}
	}
	return selected
}

// Language returns the HTML language tag for a catalog ID.
func Language(locale string) string {
	if Normalize(locale) == "bn" {
		return "bn-Latn"
	}
	return "en"
}

// Table returns a copy so callers cannot modify the shared catalog.
func Table(locale string) map[string]string {
	result := make(map[string]string)
	for key, value := range table(locale) {
		result[key] = value
	}
	return result
}

// TableFor returns one screen's catalog, with its namespace removed. Empty
// namespace selects the original dashboard keys. Other screen copy stays out of
// the dashboard's initial response while all tables share the same source.
func TableFor(locale, namespace string) map[string]string {
	result := make(map[string]string)
	for key, value := range table(locale) {
		if namespace == "" {
			if !strings.Contains(key, ".") {
				result[key] = value
			}
		} else if rest, ok := strings.CutPrefix(key, namespace+"."); ok {
			result[rest] = value
		}
	}
	return result
}

// JSONFor encodes a scoped catalog with the same HTML escaping as JSON.
func JSONFor(locale, namespace string) []byte {
	data, err := json.Marshal(TableFor(locale, namespace))
	if err != nil {
		panic(err) // A map of bundled strings is always JSON-encodable.
	}
	return data
}

func table(locale string) map[string]string {
	if Normalize(locale) == "bn" {
		return tables["bn"]
	}
	return tables["en"]
}

// JSON returns a compact, HTML-safe copy of the catalog's JSON encoding.
func JSON(locale string) []byte {
	if Normalize(locale) != "bn" {
		locale = "en"
	} else {
		locale = "bn"
	}
	return append([]byte(nil), encoded[locale]...)
}

// Text interpolates numbered plain-text arguments without interpreting markup.
func Text(locale, key string, arguments ...any) string {
	value, ok := table(locale)[key]
	if !ok {
		return key
	}
	replacements := make([]string, 0, len(arguments)*2)
	for index, argument := range arguments {
		replacements = append(replacements, "{"+strconv.Itoa(index)+"}", fmt.Sprint(localizedArgument(locale, argument)))
	}
	return strings.NewReplacer(replacements...).Replace(value)
}
