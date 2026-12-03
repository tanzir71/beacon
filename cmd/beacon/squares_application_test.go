package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/tanzir71/beacon/internal/events"
	"github.com/tanzir71/beacon/internal/platform/config"
	"github.com/tanzir71/beacon/internal/squares"
)

func TestSquaresApplicationSmoke(t *testing.T) {
	first, second := startPathApplication(t), startPathApplication(t)
	apiA, err := newLocalAPI(first.State)
	if err != nil {
		t.Fatal(err)
	}
	defer apiA.client.CloseIdleConnections()
	apiB, err := newLocalAPI(second.State)
	if err != nil {
		t.Fatal(err)
	}
	defer apiB.client.CloseIdleConnections()
	response, err := http.Get(first.URL + "/_beacon/api/squares")
	if err != nil {
		t.Fatal(err)
	}
	_ = response.Body.Close()
	if response.StatusCode != http.StatusForbidden {
		t.Fatal("Squares metadata was public", response.StatusCode)
	}
	hello, err := squares.Encode(squares.Exchange{Domain: squares.Domain, Scopes: []string{}})
	if err != nil {
		t.Fatal(err)
	}
	response, err = http.Post(first.URL+squares.Endpoint, "application/json", bytes.NewReader(hello))
	if err != nil {
		t.Fatal(err)
	}
	_ = response.Body.Close()
	if response.StatusCode != http.StatusMethodNotAllowed {
		t.Fatal("ordinary browser HTTP exposed the secured peer exchange", response.StatusCode)
	}
	const scope = "network:smoke"
	command := func(state string, args ...string) []byte {
		t.Helper()
		var output, diagnostic bytes.Buffer
		arguments := append([]string{"squares"}, args...)
		arguments = append(arguments, "--state", state)
		if code := areaCommand("messages", arguments, &output, &diagnostic); code != 0 {
			t.Fatal("Squares CLI failed", code, diagnostic.String())
		}
		return output.Bytes()
	}
	for _, api := range []*localAPI{apiA, apiB} {
		deadline := time.Now().Add(5 * time.Second)
		for {
			var ready events.SquareSnapshot
			err := api.get(t.Context(), "/_beacon/api/squares", &ready)
			if err == nil && ready.Available {
				break
			}
			if time.Now().After(deadline) {
				t.Fatal("Squares owner not ready", err)
			}
			time.Sleep(10 * time.Millisecond)
		}
	}
	var noConsentOut, noConsentError bytes.Buffer
	if code := areaCommand("messages", []string{"squares", "join", scope, "--state", first.State}, &noConsentOut, &noConsentError); code != 2 {
		t.Fatal("CLI joined without explicit public confirmation", code)
	}
	command(first.State, "join", scope, "--confirm", "public")
	command(second.State, "join", scope, "--confirm", "public")
	var post squares.Post
	if err := json.Unmarshal(command(first.State, "post", scope, "--body", "Public post over the real secured peer stream"), &post); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(20 * time.Second)
	var view events.SquareSnapshot
	for {
		if err := apiB.get(t.Context(), "/_beacon/api/squares?scope="+scope, &view); err != nil {
			t.Fatal(err)
		}
		if len(view.Posts) == 1 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("native public post did not arrive", view)
		}
		time.Sleep(20 * time.Millisecond)
	}
	if view.Posts[0].ID != post.ID || view.Posts[0].Author != post.Author || view.Posts[0].Body != post.Body || view.Posts[0].Hops != 1 {
		t.Fatal("native post evidence changed", view)
	}
	if err := json.Unmarshal(command(second.State, "list", scope), &view); err != nil || len(view.Posts) != 1 {
		t.Fatal("CLI list lost native posts", err)
	}
	command(second.State, "mute", strings.ToUpper(post.Author))
	if err := apiB.get(t.Context(), "/_beacon/api/squares?scope="+scope, &view); err != nil || len(view.Posts) != 0 {
		t.Fatal("native API rendered a muted author", view, err)
	}
	command(second.State, "unmute", post.Author)
	if err := json.Unmarshal(command(second.State, "list", scope), &view); err != nil || len(view.Posts) != 1 {
		t.Fatal("CLI unmute lost retained posts", err)
	}
	command(second.State, "leave", scope)
	apiA.token = ""
	for _, enabled := range []bool{false, true} {
		configuration, err := config.Load(first.Config)
		if err != nil {
			t.Fatal(err)
		}
		configuration.Messages.Squares = enabled
		if err := config.Save(first.Config, configuration); err != nil {
			t.Fatal(err)
		}
		deadline := time.Now().Add(5 * time.Second)
		for {
			if err := apiA.get(t.Context(), "/_beacon/api/squares", &view); err != nil {
				t.Fatal(err)
			}
			if view.Enabled == enabled && len(view.Scopes) == 0 {
				break
			}
			if time.Now().After(deadline) {
				t.Fatal("feature flag did not revoke session joins", enabled, view)
			}
			time.Sleep(10 * time.Millisecond)
		}
	}
}
