package i18n

import (
	"encoding/json"
	"net/http/httptest"
	"regexp"
	"slices"
	"strings"
	"testing"
)

func TestScopedCatalogsKeepSetupCopyOutOfDashboard(t *testing.T) {
	t.Parallel()
	for _, locale := range []string{"en", "bn"} {
		setup, dashboard := TableFor(locale, "setup"), TableFor(locale, "")
		if setup["heading"] != Text(locale, "setup.heading") || dashboard["home"] != Text(locale, "home") {
			t.Fatal("scope lost its interface copy")
		}
		for key := range dashboard {
			if strings.Contains(key, ".") {
				t.Errorf("dashboard includes namespaced key %q", key)
			}
		}
		if _, ok := setup["home"]; ok {
			t.Fatal("setup received dashboard copy")
		}
		var decoded map[string]string
		if err := json.Unmarshal(JSONFor(locale, "setup"), &decoded); err != nil || decoded["heading"] != setup["heading"] {
			t.Fatalf("encoded scope differs: %v", err)
		}
		setup["heading"] = "changed"
		if TableFor(locale, "setup")["heading"] == "changed" {
			t.Fatal("scope caller mutated the shared catalog")
		}
	}
}

func TestCatalogsHaveMatchingKeysAndArguments(t *testing.T) {
	t.Parallel()
	en, bn := Table("en"), Table("bn")
	if len(en) != len(bn) {
		t.Fatalf("English keys %d, Banglish keys %d", len(en), len(bn))
	}
	arguments := regexp.MustCompile(`\{\d+\}`)
	for key, english := range en {
		banglish, ok := bn[key]
		if !ok || english == "" || banglish == "" {
			t.Errorf("missing/empty catalog entry %q", key)
		}
		left, right := arguments.FindAllString(english, -1), arguments.FindAllString(banglish, -1)
		slices.Sort(left)
		slices.Sort(right)
		if !slices.Equal(left, right) {
			t.Errorf("%s: English arguments %v, Banglish arguments %v", key, left, right)
		}
	}
	en["home"] = "changed"
	if Text("en", "home") != "Reachable now" {
		t.Fatal("caller modified the shared catalog")
	}
}

func TestSelectHonorsExplicitLanguageAndBrowserQuality(t *testing.T) {
	t.Parallel()
	for _, test := range []struct{ query, accept, want string }{
		{"", "bn-BD,bn;q=0.9,en;q=0.8", "bn"},
		{"?lang=en", "bn-BD", "en"},
		{"?lang=bn", "en-US", "bn"},
		{"", "bn;q=0,en;q=0.8", "en"},
		{"", "en;q=0.1,bn-Latn;q=0.9", "bn"},
		{"", "bn;q=broken,en", "en"},
		{"?lang=unknown", "fr", "en"},
	} {
		request := httptest.NewRequestWithContext(t.Context(), "GET", "http://beacon.test/"+test.query, nil)
		request.Header.Set("Accept-Language", test.accept)
		if got := Select(request); got != test.want {
			t.Errorf("%s %q = %q, want %q", test.query, test.accept, got, test.want)
		}
	}
}

func TestInterpolationDoesNotInterpretOrReprocessArguments(t *testing.T) {
	t.Parallel()
	if got := Text("en", "uiShare0Publicly", "<img>{0}"); got != "Share <img>{0} publicly?" {
		t.Fatalf("interpolation reinterpreted an argument: %q", got)
	}
}
