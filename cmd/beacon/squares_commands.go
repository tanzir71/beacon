package main

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/tanzir71/beacon/internal/app/delivery"
	"github.com/tanzir71/beacon/internal/i18n"
	"github.com/tanzir71/beacon/internal/links/peerhttp"
	"github.com/tanzir71/beacon/internal/sites/snapshot"
	"github.com/tanzir71/beacon/internal/squares"
)

func squareCommand(arguments []string, options map[string]string, stdout, stderr io.Writer) int {
	fail := func(code int, err error) int {
		_, _ = commandPrintf(stderr, "cli.beacon", "messages squares", err)
		return code
	}
	if len(arguments) == 0 {
		arguments = []string{"list"}
	}
	action := arguments[0]
	switch action {
	case "list", "join", "leave", "post", "mute", "unmute", "open-site", "keep-site":
	default:
		return fail(2, i18n.Errorf("cli.unknownCommandUseHelp", "messages squares "+action))
	}
	if action == "list" && len(arguments) > 2 || action != "list" && len(arguments) != 2 {
		return fail(2, i18n.Errorf("cli.invalidArgumentsForUseHelp", "messages squares "+action))
	}
	for key := range options {
		if key != "--state" && (action != "post" || key != "--body") && (action != "join" || key != "--confirm") {
			return fail(2, i18n.Errorf("cli.isNotAnOptionFor", key, "messages squares "+action))
		}
	}
	value := ""
	if len(arguments) == 2 {
		value = arguments[1]
	}
	if action == "mute" || action == "unmute" || action == "open-site" || action == "keep-site" {
		value = strings.ToLower(value)
		if (action == "open-site" || action == "keep-site") && !squares.ValidID(value) || (action == "mute" || action == "unmute") && !squares.ValidPublic(value) {
			return fail(2, squares.ErrPost)
		}
	} else if (action != "list" || value != "") && !squares.ValidScope(value) {
		return fail(2, squares.ErrScope)
	}
	if action == "join" && options["--confirm"] != "public" {
		return fail(2, i18n.Errorf("squares.confirmPublic"))
	}
	if action == "post" && (strings.TrimSpace(options["--body"]) == "" || len(options["--body"]) > delivery.MaxBodyBytes || !utf8.ValidString(options["--body"])) {
		return fail(2, squares.ErrPost)
	}
	api, err := newLocalAPI(options["--state"], commandLocale(stderr))
	if err != nil {
		return fail(1, err)
	}
	defer api.client.CloseIdleConnections()
	requestTimeout := 8 * time.Second
	if action == "open-site" {
		requestTimeout = 30 * time.Second
	}
	ctx, cancel := context.WithTimeout(context.Background(), requestTimeout)
	defer cancel()
	const root = "/_beacon/api/squares"
	var result any
	switch action {
	case "keep-site":
		var raw json.RawMessage
		err = api.postJSONStatus(ctx, root+"/keep-site", map[string]string{"id": value}, &raw, http.StatusAccepted)
		result = raw
	case "open-site":
		var site peerhttp.RemoteSite
		var opened snapshot.OpenResult
		opened, err = api.openSiteResult(ctx, root+"/open-site", map[string]string{"id": value})
		if err == nil && opened.Job != nil {
			result = *opened.Job
			break
		}
		if err == nil && opened.Site != nil {
			site = *opened.Site
		}
		if err == nil {
			err = validatePeerLauncher(site, site.Peer, site.Slug)
			if site.Listing != value || !squares.ValidScope(site.Scope) || (!site.Live && !site.Saved) {
				err = squares.ErrPost
			}
		}
		result = site
	case "list":
		path := root
		if value != "" {
			path += "?scope=" + url.QueryEscape(value)
		}
		var raw json.RawMessage
		err = api.get(ctx, path, &raw)
		result = raw
	case "join":
		err = api.post(ctx, root+"/join", map[string]any{"scope": value, "confirmed": true})
		result = map[string]any{"joined": true, "scope": value}
	case "leave":
		err = api.post(ctx, root+"/leave", map[string]string{"scope": value})
		result = map[string]any{"left": true, "scope": value}
	case "post":
		var raw json.RawMessage
		err = api.postJSONStatus(ctx, root+"/post", map[string]string{"scope": value, "body": options["--body"]}, &raw, http.StatusAccepted)
		result = raw
	case "mute", "unmute":
		err = api.post(ctx, root+"/mute", map[string]any{"author": value, "muted": action == "mute"})
		result = map[string]any{"author": value, "muted": action == "mute"}
	}
	if err != nil {
		return fail(1, err)
	}
	if err := json.NewEncoder(stdout).Encode(result); err != nil {
		return fail(1, err)
	}
	return 0
}
