package main

import (
	"bytes"
	"net/http"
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
	for _, api := range []*localAPI{apiA, apiB} {
		api.token = ""
		if err := api.post(t.Context(), "/_beacon/api/squares/join", map[string]any{"scope": scope, "confirmed": true}); err != nil {
			t.Fatal(err)
		}
	}
	var post squares.Post
	if err := apiA.postJSONStatus(t.Context(), "/_beacon/api/squares/post", map[string]string{"scope": scope, "body": "Public post over the real secured peer stream"}, &post, http.StatusAccepted); err != nil {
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
	apiB.token = ""
	if err := apiB.post(t.Context(), "/_beacon/api/squares/mute", map[string]any{"author": post.Author, "muted": true}); err != nil {
		t.Fatal(err)
	}
	if err := apiB.get(t.Context(), "/_beacon/api/squares?scope="+scope, &view); err != nil || len(view.Posts) != 0 {
		t.Fatal("native API rendered a muted author", view, err)
	}
	apiB.token = ""
	if err := apiB.post(t.Context(), "/_beacon/api/squares/leave", map[string]string{"scope": scope}); err != nil {
		t.Fatal(err)
	}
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
