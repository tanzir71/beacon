package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/tanzir71/beacon/internal/platform/config"
	"github.com/tanzir71/beacon/internal/ui/dashboard"
)

func TestCautiousControlsApplicationSmoke(t *testing.T) {
	app := startPathApplication(t)
	api, err := newLocalAPI(app.State)
	if err != nil {
		t.Fatal(err)
	}
	defer api.client.CloseIdleConnections()
	command := func(value string) {
		t.Helper()
		var output, diagnostic bytes.Buffer
		if code := areaCommand("network", []string{"paths", "--cautious", value, "--state", app.State}, &output, &diagnostic); code != 0 {
			t.Fatal("cautious command failed", code, diagnostic.String())
		}
		var result struct {
			Saved     bool `json:"saved"`
			Requested bool `json:"requested_cautious"`
		}
		if err := json.Unmarshal(output.Bytes(), &result); err != nil || !result.Saved || result.Requested != (value == "on") {
			t.Fatal("command did not acknowledge the saved choice", err)
		}
	}
	wait := func(enabled bool) dashboard.DeliveryPaths {
		t.Helper()
		deadline := time.Now().Add(5 * time.Second)
		for {
			var paths dashboard.DeliveryPaths
			err := api.get(t.Context(), "/_beacon/api/network/paths", &paths)
			if err == nil && paths.SavedPolicy != nil && paths.SavedPolicy.Cautious == enabled && paths.Policy.Cautious == enabled && paths.Policy.MailboxOnly == enabled && paths.Policy.Mode == "beacon" {
				if enabled && !paths.LAN.Running && paths.LAN.Connections+paths.Internet.Connections == 0 || !enabled && paths.LAN.Running {
					return paths
				}
			}
			if time.Now().After(deadline) {
				t.Fatal("saved choice did not reach the live transport", enabled, paths, err)
			}
			time.Sleep(10 * time.Millisecond)
		}
	}
	for _, raw := range []string{`{}`, `{"enabled":null}`, `{"enabled":true,"enabled":false}`} {
		var status struct {
			Token string `json:"csrf_token"`
		}
		if err := api.get(t.Context(), "/_beacon/api/status", &status); err != nil {
			t.Fatal(err)
		}
		request, err := http.NewRequestWithContext(t.Context(), http.MethodPost, api.baseURL+"/_beacon/api/safety/cautious", strings.NewReader(raw))
		if err != nil {
			t.Fatal(err)
		}
		request.Header.Set("Content-Type", "application/json")
		request.Header.Set("Origin", api.baseURL)
		request.Header.Set("X-Beacon-CSRF", status.Token)
		response, err := api.client.Do(request)
		if err != nil {
			t.Fatal(err)
		}
		_ = response.Body.Close()
		if response.StatusCode != http.StatusBadRequest {
			t.Fatal("invalid cautious mutation was not refused", response.StatusCode)
		}
	}
	command("on")
	if paths := wait(true); paths.LAN.Allowed || paths.Internet.Allowed {
		t.Fatal("cautious policy left a direct path allowed", paths)
	}
	saved, err := config.Load(app.Config)
	if err != nil || !saved.Safety.Cautious || !saved.Safety.MailboxOnly || saved.Messages.DeliveryMode != "beacon" || saved.People.DisplayName != "Network fixture" {
		t.Fatal("cautious settings were not saved together or changed profile", err)
	}
	api.token = ""
	if err := api.post(t.Context(), "/_beacon/api/network/paths", map[string]string{"mode": "internet"}); err == nil {
		t.Fatal("mode mutation bypassed cautious policy")
	}
	command("off")
	if paths := wait(false); !paths.LAN.Allowed || paths.Internet.Allowed {
		t.Fatal("disabling cautious widened the saved Beacon mode", paths)
	}
}
