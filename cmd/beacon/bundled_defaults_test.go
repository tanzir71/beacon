package main

import (
	"net/http"
	"path/filepath"
	"testing"
	"time"

	"github.com/tanzir71/beacon/internal/identity"
	"github.com/tanzir71/beacon/internal/links/addressbook"
	"github.com/tanzir71/beacon/internal/links/defaultseeds"
	"github.com/tanzir71/beacon/internal/platform/config"
	"github.com/tanzir71/beacon/internal/platform/statepaths"
)

// Isolated application fixtures make an explicit durable owner choice before
// startup. They still use the real compiled document, encrypted book and root;
// there is no environment/configuration/transport override for publisher data.
func disableFixtureBundledDefaults(t *testing.T, directory string, configuration config.Config) {
	t.Helper()
	if err := statepaths.ValidateSources(directory, configuration.Server.AppsRoots, configuration.Server.RegisteredApps); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	wire, review, err := addressbook.ReviewBundledInternetSeeds(defaultseeds.Document(), now)
	if err != nil {
		t.Fatal(err)
	}
	if wire == nil || !review.Valid {
		return
	}
	id, err := identity.Open(filepath.Join(directory, "identity.key"))
	if err != nil {
		t.Fatal(err)
	}
	book, err := addressbook.Open(t.Context(), filepath.Join(directory, "contacts.db"), id)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := book.Close(); err != nil {
			t.Error(err)
		}
	}()
	lists, err := book.SeedBundles(t.Context(), now)
	if err != nil {
		t.Fatal(err)
	}
	for _, list := range lists {
		if list.Key == review.Key {
			return
		}
	}
	if err := book.InstallBundledInternetSeeds(t.Context(), wire, now); err != nil {
		t.Fatal(err)
	}
	lists, err = book.SeedBundles(t.Context(), now)
	if err != nil {
		t.Fatal(err)
	}
	for _, list := range lists {
		if list.Key == review.Key {
			if _, err := book.SetSeedEnabled(t.Context(), review.Key, false, now); err != nil {
				t.Fatal(err)
			}
			return
		}
	}
}

// Existing seed tests retain their assertions about explicit imports while also
// checking that the new, explicitly disabled compiled baseline was untouched.
func explicitFixtureSeeds(t *testing.T, lists []addressbook.SeedSummary) []addressbook.SeedSummary {
	t.Helper()
	_, compiled, err := addressbook.ReviewBundledInternetSeeds(defaultseeds.Document(), time.Now())
	if err != nil {
		t.Fatal(err)
	}
	var result []addressbook.SeedSummary
	found := false
	for _, list := range lists {
		if list.Included {
			if found || list.Key != compiled.Key || list.Digest != compiled.Digest || list.Enabled {
				t.Fatal("fixture publisher baseline changed", list)
			}
			found = true
		} else {
			result = append(result, list)
		}
	}
	if !found {
		t.Fatal("compiled fixture baseline disappeared")
	}
	return result
}

func TestApprovedDefaultsBootstrapAndPreserveDisableInActualRootSmoke(t *testing.T) {
	directory := t.TempDir()
	configure := func(c *config.Config) { c.Messages.DeliveryMode = "beacon" }
	first := startPathApplicationProfile(t, directory, configure, true)
	read := func(app pathApplication) []addressbook.SeedSummary {
		t.Helper()
		api, err := newLocalAPI(app.State)
		if err != nil {
			t.Fatal(err)
		}
		defer api.client.CloseIdleConnections()
		waitSeedApplication(t, api)
		var value struct {
			Lists []addressbook.SeedSummary `json:"lists"`
		}
		if err := api.get(t.Context(), "/_beacon/api/network/seeds", &value); err != nil {
			t.Fatal(err)
		}
		return value.Lists
	}
	lists := read(first)
	if len(lists) != 1 || !lists[0].Included || !lists[0].Installed || !lists[0].Enabled || !lists[0].Valid || len(lists[0].InternetEndpoints) != 3 {
		t.Fatal("fresh root did not install approved defaults", lists)
	}
	original := lists[0]
	api, err := newLocalAPI(first.State)
	if err != nil {
		t.Fatal(err)
	}
	if code, raw := seedApplicationRequest(t, api, http.MethodPost, "/enabled", map[string]any{"key": original.Key, "enabled": false}, true); code != http.StatusOK {
		t.Fatal("disable approved default", code, string(raw))
	}
	api.client.CloseIdleConnections()
	first.Stop()
	second := startPathApplicationProfile(t, directory, configure, true)
	lists = read(second)
	if len(lists) != 1 || lists[0].Enabled || lists[0].Key != original.Key || lists[0].Digest != original.Digest || lists[0].ApprovedAt != original.ApprovedAt {
		t.Fatal("restart overwrote the owner's disabled choice", lists)
	}
}
