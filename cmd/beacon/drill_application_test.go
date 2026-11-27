package main

import (
	"bytes"
	"net/http"
	"os"
	"testing"
	"time"

	"github.com/tanzir71/beacon/internal/app/drill"
	"github.com/tanzir71/beacon/internal/links/reach"
	"github.com/tanzir71/beacon/internal/platform/config"
	"github.com/tanzir71/beacon/internal/ui/dashboard"
)

func TestProductionDrillRestrictsLivePolicyWithoutWritingOrRestoringOldSettings(t *testing.T) {
	application := startPathApplication(t)
	api, err := newLocalAPI(application.State)
	if err != nil {
		t.Fatal(err)
	}
	defer api.client.CloseIdleConnections()
	read := func() drill.Snapshot {
		t.Helper()
		var value drill.Snapshot
		if err := api.get(t.Context(), "/_beacon/api/drill", &value); err != nil || !value.Available {
			t.Fatal("production app did not install the root drill owner", err, value)
		}
		return value
	}
	if read().Current != nil {
		t.Fatal("a drill began without explicit admission")
	}
	original, err := os.ReadFile(application.Config)
	if err != nil {
		t.Fatal(err)
	}
	var accepted struct {
		ID string `json:"id"`
	}
	if err := api.postJSONStatus(t.Context(), "/_beacon/api/drill/start", map[string]int{"duration_seconds": 30}, &accepted, http.StatusAccepted); err != nil {
		t.Fatal(err)
	}
	var current drill.Status
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if value := read(); value.Current != nil && value.Current.State == "running" {
			current = *value.Current
			break
		}
		time.Sleep(time.Millisecond)
	}
	if current.ID == "" || current.ID != accepted.ID {
		t.Fatal("production restriction did not become active")
	}
	var paths dashboard.DeliveryPaths
	if err := api.get(t.Context(), "/_beacon/api/network/paths", &paths); err != nil || !paths.Policy.InternetPaused || paths.Internet.Allowed || !paths.LAN.Allowed || paths.SavedMode != "automatic" {
		t.Fatal("drill did not restrict the real current policy", paths, err)
	}
	unchanged, err := os.ReadFile(application.Config)
	if err != nil || !bytes.Equal(original, unchanged) {
		t.Fatal("starting a drill rewrote saved settings", err)
	}
	if err := api.post(t.Context(), "/_beacon/api/network/paths", map[string]string{"mode": "internet"}); err != nil {
		t.Fatal(err)
	}
	deadline = time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if err := api.get(t.Context(), "/_beacon/api/network/paths", &paths); err != nil {
			t.Fatal(err)
		}
		if paths.Policy.Mode == "internet" {
			break
		}
		time.Sleep(time.Millisecond)
	}
	if paths.Policy.Mode != "internet" || !paths.Policy.InternetPaused || paths.Internet.Allowed || paths.LAN.Allowed {
		t.Fatal("editing the saved mode bypassed the pause or enabled another family", paths)
	}
	if err := api.postJSONStatus(t.Context(), "/_beacon/api/drill/stop", map[string]string{"id": current.ID}, &accepted, http.StatusAccepted); err != nil {
		t.Fatal(err)
	}
	deadline = time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if err := api.get(t.Context(), "/_beacon/api/network/paths", &paths); err != nil {
			t.Fatal(err)
		}
		if !paths.Policy.InternetPaused {
			break
		}
		time.Sleep(time.Millisecond)
	}
	saved, err := config.Load(application.Config)
	if err != nil || paths.Policy.InternetPaused || paths.Policy.Mode != "internet" || !paths.Internet.Allowed || paths.LAN.Allowed || saved.Messages.DeliveryMode != "internet" {
		t.Fatal("ending a drill restored stale settings or retained its restriction", paths, err)
	}
}

func TestProductionDrillKeepsLANDeliveryAndReportsConfirmedResponses(t *testing.T) {
	a, b := startPathApplication(t), startPathApplication(t)
	apiA, err := newLocalAPI(a.State)
	if err != nil {
		t.Fatal(err)
	}
	defer apiA.client.CloseIdleConnections()
	apiB, err := newLocalAPI(b.State)
	if err != nil {
		t.Fatal(err)
	}
	defer apiB.client.CloseIdleConnections()
	var peopleA, peopleB dashboard.PeopleSnapshot
	if err := apiA.get(t.Context(), "/_beacon/api/people", &peopleA); err != nil {
		t.Fatal(err)
	}
	if err := apiB.get(t.Context(), "/_beacon/api/people", &peopleB); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(5 * time.Second)
	found := false
	for time.Now().Before(deadline) {
		var current dashboard.PeopleSnapshot
		if err := apiA.get(t.Context(), "/_beacon/api/people", &current); err != nil {
			t.Fatal(err)
		}
		for _, person := range current.People {
			if person.ID == peopleB.Identity.PublicKey && person.Reachable {
				found = true
			}
		}
		if found {
			break
		}
		time.Sleep(time.Millisecond)
	}
	if !found {
		t.Fatal("two actual app nodes did not establish their LAN evidence")
	}
	var admitted struct {
		ID string `json:"id"`
	}
	if err := apiA.postJSONStatus(t.Context(), "/_beacon/api/drill/start", map[string]int{"duration_seconds": 8}, &admitted, http.StatusAccepted); err != nil {
		t.Fatal(err)
	}
	read := func() drill.Status {
		t.Helper()
		var value drill.Snapshot
		if err := apiA.get(t.Context(), "/_beacon/api/drill", &value); err != nil || value.Current == nil || value.Current.ID != admitted.ID {
			t.Fatal("root drill disappeared", value, err)
		}
		return *value.Current
	}
	deadline = time.Now().Add(5 * time.Second)
	for read().State != "running" && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	if read().State != "running" {
		t.Fatal("drill did not reach its active restriction")
	}
	// Unix-second evidence from before admission cannot prove an in-drill answer.
	// Send after that first second, while the actual Internet family is paused.
	time.Sleep(1100 * time.Millisecond)
	const body = "genuine LAN delivery while the Internet message path is paused"
	var sent dashboard.Message
	if err := apiA.postJSONStatus(t.Context(), "/_beacon/api/messages", map[string]string{"recipient": peopleB.Identity.PublicKey, "body": body}, &sent, http.StatusAccepted); err != nil {
		t.Fatal(err)
	}
	deadline = time.Now().Add(5 * time.Second)
	delivered := false
	for time.Now().Before(deadline) {
		var messages struct {
			Messages []dashboard.Message `json:"messages"`
		}
		if err := apiA.get(t.Context(), "/_beacon/api/messages?peer="+peopleB.Identity.PublicKey, &messages); err != nil {
			t.Fatal(err)
		}
		for _, message := range messages.Messages {
			if message.ID == sent.ID && message.Status == "delivered" && message.FirstPath == "beacon" {
				delivered = true
			}
		}
		if delivered {
			break
		}
		time.Sleep(time.Millisecond)
	}
	if !delivered {
		t.Fatal("an Internet-only pause prevented the actual LAN exchange")
	}
	var received struct {
		Messages []dashboard.Message `json:"messages"`
	}
	if err := apiB.get(t.Context(), "/_beacon/api/messages?peer="+peopleA.Identity.PublicKey, &received); err != nil || len(received.Messages) != 1 || received.Messages[0].Body != body {
		t.Fatal("recipient did not commit the real LAN message", received, err)
	}
	deadline = time.Now().Add(10 * time.Second)
	for read().State != "completed" && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	finished := read()
	if finished.State != "completed" || finished.After.State != reach.LAN || !finished.After.Coverage.LAN {
		t.Fatal("expiry did not retain actual LAN reach evidence", finished)
	}
	reported := false
	for _, evidence := range finished.Answered {
		if evidence.Target == peopleB.Identity.PublicKey && evidence.Source == reach.Contact && evidence.Scope == reach.ScopeLAN && evidence.Transport == reach.LANStream && evidence.Answered && evidence.At > finished.StartedAt {
			reported = true
		}
	}
	if !reported {
		t.Fatal("report lost the genuine peer response observed during the drill", finished)
	}
}
